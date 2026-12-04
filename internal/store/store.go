// Package store guarda numeração e DPS no SQLite local (modernc.org/sqlite,
// Go puro).
//
// Regras de consistência (spec, seção "Consistência e idempotência"):
//   - WAL e BEGIN IMMEDIATE em toda escrita, com espera configurada;
//   - o número é reservado e a DPS assinada é gravada na MESMA transação:
//     se a montagem falhar, o número não é consumido;
//   - toda mudança de estado é condicional ao estado atual e sobe a versão;
//   - o banco recusa duplicidade, exclusão e troca do XML enviado (triggers).
package store

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"github.com/leandrodaf/nfse-emissor/internal/ambiente"
)

//go:embed migracoes/*.sql
var migracoes embed.FS

// Erros.
var (
	ErrNaoEncontrada   = errors.New("DPS não encontrada no banco")
	ErrEstadoMudou     = errors.New("a DPS mudou de estado enquanto isto acontecia; nada foi alterado")
	ErrTransicao       = errors.New("mudança de estado não permitida")
	ErrPastaSincronada = errors.New("o banco não pode ficar em pasta sincronizada (Google Drive, OneDrive, Dropbox, iCloud): a sincronização corrompe o SQLite")
)

// Estado da DPS.
type Estado string

const (
	Assinada  Estado = "assinada"  // gravada, ainda não enviada
	Enviando  Estado = "enviando"  // um trabalhador pegou para enviar
	Incerta   Estado = "incerta"   // enviada sem resposta: consultar antes de reenviar
	Emitida   Estado = "emitida"   // NFS-e gerada (tem chave de acesso)
	Rejeitada Estado = "rejeitada" // recusada com código; pode ser corrigida e reenviada
)

// transicoes permitidas (diagrama de estados da DPS).
var transicoes = map[Estado][]Estado{
	Assinada:  {Enviando},
	Enviando:  {Emitida, Rejeitada, Incerta},
	Incerta:   {Enviando, Emitida},
	Rejeitada: {Assinada}, // só pela correção (Corrigir)
}

// Registro é uma DPS gravada.
type Registro struct {
	ID          string
	Ambiente    ambiente.Ambiente
	CNPJ        string
	Municipio   string
	Serie       int
	Numero      int64
	Estado      Estado
	XMLAssinado []byte
	ChaveAcesso string
	NFSeXML     []byte
	Versao      int64
	CriadoEm    time.Time
}

// Store é o acesso ao banco. Seguro para várias goroutines.
type Store struct {
	db    *sql.DB
	agora func() time.Time
}

// Abrir abre (ou cria) o banco e aplica as migrações pendentes.
func Abrir(ctx context.Context, caminho string) (*Store, error) {
	if pastaSincronizada(caminho) {
		return nil, ErrPastaSincronada
	}
	abs, err := filepath.Abs(caminho)
	if err != nil {
		return nil, err
	}
	q := url.Values{}
	q.Add("_pragma", "journal_mode(WAL)")
	q.Add("_pragma", "busy_timeout(10000)")
	q.Add("_pragma", "foreign_keys(1)")
	q.Add("_pragma", "synchronous(NORMAL)")
	q.Set("_txlock", "immediate")
	db, err := sql.Open("sqlite", uriDoArquivo(abs)+"?"+q.Encode())
	if err != nil {
		return nil, fmt.Errorf("abrir banco: %w", err)
	}
	s := &Store{db: db, agora: time.Now}
	if err := s.migrar(ctx); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

// Fechar fecha o banco.
func (s *Store) Fechar() error { return s.db.Close() }

// uriDoArquivo monta a URI file: do SQLite para Linux, macOS e Windows
// (C:\Users\..., espaços e acentos são codificados).
func uriDoArquivo(abs string) string {
	caminho := filepath.ToSlash(abs)
	if !strings.HasPrefix(caminho, "/") {
		caminho = "/" + caminho // Windows: C:/x → /C:/x → file:///C:/x
	}
	return (&url.URL{Scheme: "file", Path: caminho}).String()
}

func pastaSincronizada(caminho string) bool {
	c := strings.ToLower(filepath.ToSlash(caminho))
	for _, marca := range []string{"google drive", "googledrive", "/my drive/", "meu drive", "onedrive", "dropbox", "icloud"} {
		if strings.Contains(c, marca) {
			return true
		}
	}
	return false
}

func (s *Store) migrar(ctx context.Context) error {
	if _, err := s.db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS versoes_schema (
		versao INTEGER PRIMARY KEY, aplicada_em TEXT NOT NULL) STRICT`); err != nil {
		return fmt.Errorf("preparar migrações: %w", err)
	}
	nomes, err := fs.Glob(migracoes, "migracoes/*.sql")
	if err != nil {
		return err
	}
	sort.Strings(nomes)
	for _, nome := range nomes {
		var versao int
		if _, err := fmt.Sscanf(filepath.Base(nome), "%04d_", &versao); err != nil {
			return fmt.Errorf("migração com nome inválido: %s", nome)
		}
		if err := s.aplicar(ctx, versao, nome); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) aplicar(ctx context.Context, versao int, nome string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var existe int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM versoes_schema WHERE versao = ?`, versao).Scan(&existe); err != nil {
		return err
	}
	if existe > 0 {
		return nil
	}
	sqlTexto, err := migracoes.ReadFile(nome)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, string(sqlTexto)); err != nil {
		return fmt.Errorf("migração %s: %w", nome, err)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO versoes_schema (versao, aplicada_em) VALUES (?, ?)`,
		versao, s.agora().UTC().Format(time.RFC3339Nano)); err != nil {
		return err
	}
	return tx.Commit()
}

// Reserva identifica a sequência de numeração.
type Reserva struct {
	Ambiente  ambiente.Ambiente
	CNPJ      string
	Municipio string
	Serie     int
}

// Montador recebe o número reservado e devolve o Id e o XML já assinado.
type Montador func(numero int64) (id string, xmlAssinado []byte, err error)

// Reservar pega o próximo número da série, monta e assina a DPS com ele e
// grava tudo numa transação só. Se montar falhar, nada é gravado e o número
// continua livre. Várias goroutines (ou processos) podem chamar ao mesmo
// tempo: o BEGIN IMMEDIATE serializa as reservas.
func (s *Store) Reservar(ctx context.Context, r Reserva, montar Montador) (*Registro, error) {
	return s.reservar(ctx, r, montar, nil)
}

// reservar faz a reserva; extra, se não for nil, roda na mesma transação
// depois de gravar a DPS (ex.: ligar a nota ao Id).
func (s *Store) reservar(ctx context.Context, r Reserva, montar Montador, extra func(*sql.Tx, string) error) (*Registro, error) {
	if !r.Ambiente.Valido() {
		return nil, errors.New("reserva sem ambiente")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("iniciar reserva: %w", err)
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, `INSERT INTO series_dps (cnpj, municipio, serie, proximo_numero)
		VALUES (?, ?, ?, 1) ON CONFLICT DO NOTHING`, r.CNPJ, r.Municipio, r.Serie); err != nil {
		return nil, fmt.Errorf("preparar série: %w", err)
	}
	var numero int64
	if err := tx.QueryRowContext(ctx, `SELECT proximo_numero FROM series_dps
		WHERE cnpj = ? AND municipio = ? AND serie = ?`, r.CNPJ, r.Municipio, r.Serie).Scan(&numero); err != nil {
		return nil, fmt.Errorf("ler próximo número: %w", err)
	}

	id, xml, err := montar(numero)
	if err != nil {
		return nil, err
	}
	sufixo := fmt.Sprintf("%05d%015d", r.Serie, numero)
	if !strings.HasSuffix(id, sufixo) || !strings.Contains(id, r.Municipio+"2"+r.CNPJ) {
		return nil, fmt.Errorf("o Id %s não corresponde à reserva (série %d, número %d)", id, r.Serie, numero)
	}

	agora := s.agora().UTC().Format(time.RFC3339Nano)
	if _, err := tx.ExecContext(ctx, `INSERT INTO dps
		(id, ambiente, cnpj, municipio, serie, numero, estado, xml_assinado, criado_em, atualizado_em)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, int(r.Ambiente), r.CNPJ, r.Municipio, r.Serie, numero, string(Assinada), xml, agora, agora); err != nil {
		return nil, fmt.Errorf("gravar DPS: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE series_dps SET proximo_numero = proximo_numero + 1
		WHERE cnpj = ? AND municipio = ? AND serie = ?`, r.CNPJ, r.Municipio, r.Serie); err != nil {
		return nil, fmt.Errorf("avançar numeração: %w", err)
	}
	if extra != nil {
		if err := extra(tx, id); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("confirmar reserva: %w", err)
	}
	return s.Buscar(ctx, id)
}

// Buscar devolve a DPS pelo Id.
func (s *Store) Buscar(ctx context.Context, id string) (*Registro, error) {
	var (
		reg      Registro
		amb      int
		estado   string
		chave    sql.NullString
		criadoEm string
	)
	err := s.db.QueryRowContext(ctx, `SELECT id, ambiente, cnpj, municipio, serie, numero, estado,
		xml_assinado, chave_acesso, nfse_xml, versao, criado_em FROM dps WHERE id = ?`, id).
		Scan(&reg.ID, &amb, &reg.CNPJ, &reg.Municipio, &reg.Serie, &reg.Numero, &estado,
			&reg.XMLAssinado, &chave, &reg.NFSeXML, &reg.Versao, &criadoEm)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNaoEncontrada
	}
	if err != nil {
		return nil, fmt.Errorf("buscar DPS: %w", err)
	}
	reg.Ambiente = ambiente.Ambiente(amb)
	reg.Estado = Estado(estado)
	reg.ChaveAcesso = chave.String
	reg.CriadoEm, _ = time.Parse(time.RFC3339Nano, criadoEm)
	return &reg, nil
}

// MudarEstado troca o estado só se o atual for "de". chaveAcesso é exigida
// ao passar para Emitida.
func (s *Store) MudarEstado(ctx context.Context, id string, de, para Estado, chaveAcesso string) error {
	if !permitida(de, para) || para == Assinada {
		return fmt.Errorf("%w: %s → %s", ErrTransicao, de, para)
	}
	if para == Emitida && chaveAcesso == "" {
		return errors.New("DPS emitida precisa da chave de acesso da NFS-e")
	}
	var chave any
	if chaveAcesso != "" {
		chave = chaveAcesso
	}
	res, err := s.db.ExecContext(ctx, `UPDATE dps SET estado = ?, chave_acesso = coalesce(?, chave_acesso),
		versao = versao + 1, atualizado_em = ? WHERE id = ? AND estado = ?`,
		string(para), chave, s.agora().UTC().Format(time.RFC3339Nano), id, string(de))
	if err != nil {
		return fmt.Errorf("mudar estado da DPS: %w", err)
	}
	return conferirAfetadas(ctx, s, res, id)
}

// RegistrarNFSe marca a DPS como Emitida guardando a chave de acesso e o
// XML da NFS-e autorizada devolvido pela Sefin.
func (s *Store) RegistrarNFSe(ctx context.Context, id string, de Estado, chaveAcesso string, nfseXML []byte) error {
	if !permitida(de, Emitida) {
		return fmt.Errorf("%w: %s → %s", ErrTransicao, de, Emitida)
	}
	if chaveAcesso == "" {
		return errors.New("DPS emitida precisa da chave de acesso da NFS-e")
	}
	res, err := s.db.ExecContext(ctx, `UPDATE dps SET estado = ?, chave_acesso = ?, nfse_xml = ?,
		versao = versao + 1, atualizado_em = ? WHERE id = ? AND estado = ?`,
		string(Emitida), chaveAcesso, nfseXML, s.agora().UTC().Format(time.RFC3339Nano), id, string(de))
	if err != nil {
		return fmt.Errorf("registrar NFS-e: %w", err)
	}
	return conferirAfetadas(ctx, s, res, id)
}

// Corrigir troca o XML de uma DPS rejeitada pelo XML corrigido, com o MESMO
// Id (nenhuma NFS-e foi gerada), e a devolve para Assinada.
func (s *Store) Corrigir(ctx context.Context, id string, novoXML []byte) error {
	res, err := s.db.ExecContext(ctx, `UPDATE dps SET xml_assinado = ?, estado = ?, versao = versao + 1,
		atualizado_em = ? WHERE id = ? AND estado = ?`,
		novoXML, string(Assinada), s.agora().UTC().Format(time.RFC3339Nano), id, string(Rejeitada))
	if err != nil {
		return fmt.Errorf("corrigir DPS: %w", err)
	}
	return conferirAfetadas(ctx, s, res, id)
}

// RegistrarTentativa grava no histórico (só inclusão) o resultado de um envio.
func (s *Store) RegistrarTentativa(ctx context.Context, id, resultado, detalhe string) error {
	return s.GravarTentativa(ctx, Tentativa{DPSID: id, Resultado: resultado, Detalhe: detalhe})
}

// Tentativa de envio de uma DPS ao governo (só inclusão).
type Tentativa struct {
	DPSID      string
	Quando     time.Time
	Resultado  string
	Detalhe    string
	XMLEnviado []byte // o XML exatamente como foi ao governo (nil em consultas)
	Resposta   string // o que o governo respondeu (corpo ou o erro de transporte)
}

// GravarTentativa registra a tentativa com o XML enviado e a resposta.
func (s *Store) GravarTentativa(ctx context.Context, t Tentativa) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO tentativas_dps (dps_id, quando, resultado, detalhe, xml_enviado, resposta)
		VALUES (?, ?, ?, ?, ?, ?)`, t.DPSID, s.agora().UTC().Format(time.RFC3339Nano), t.Resultado, t.Detalhe, t.XMLEnviado, t.Resposta)
	if err != nil {
		return fmt.Errorf("registrar tentativa: %w", err)
	}
	return nil
}

// TentativasDaDPS devolve as tentativas na ordem em que aconteceram.
func (s *Store) TentativasDaDPS(ctx context.Context, id string) ([]Tentativa, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT dps_id, quando, resultado, detalhe, xml_enviado, resposta
		FROM tentativas_dps WHERE dps_id = ? ORDER BY id`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var l []Tentativa
	for rows.Next() {
		var t Tentativa
		var quando string
		if err := rows.Scan(&t.DPSID, &quando, &t.Resultado, &t.Detalhe, &t.XMLEnviado, &t.Resposta); err != nil {
			return nil, err
		}
		t.Quando, _ = time.Parse(time.RFC3339Nano, quando)
		l = append(l, t)
	}
	return l, rows.Err()
}

func permitida(de, para Estado) bool {
	return slices.Contains(transicoes[de], para)
}

func conferirAfetadas(ctx context.Context, s *Store, res sql.Result, id string) error {
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 1 {
		return nil
	}
	if _, err := s.Buscar(ctx, id); errors.Is(err, ErrNaoEncontrada) {
		return ErrNaoEncontrada
	}
	return ErrEstadoMudou
}

// CopiaConsistente grava em 'destino' uma cópia íntegra do banco feita pelo
// próprio SQLite (VACUUM INTO), sem parar o app e sem copiar o arquivo aberto.
func (s *Store) CopiaConsistente(ctx context.Context, destino string) error {
	_, err := s.db.ExecContext(ctx, `VACUUM INTO ?`, destino)
	return err
}

// Contagens para o cabeçalho do backup.
func (s *Store) Contagens(ctx context.Context) (clientes, notas int, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM clientes), (SELECT count(*) FROM notas WHERE estado = 'emitida')`).
		Scan(&clientes, &notas)
	return clientes, notas, err
}

// Integro confere o banco (PRAGMA integrity_check).
func (s *Store) Integro(ctx context.Context) error {
	var r string
	if err := s.db.QueryRowContext(ctx, `PRAGMA integrity_check`).Scan(&r); err != nil {
		return err
	}
	if r != "ok" {
		return fmt.Errorf("banco danificado: %s", r)
	}
	return nil
}
