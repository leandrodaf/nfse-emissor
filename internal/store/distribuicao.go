package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/ambiente"
	"github.com/leandrodaf/nfse-emissor/internal/clientes"
	"github.com/leandrodaf/nfse-emissor/internal/distribuicao"
	"github.com/leandrodaf/nfse-emissor/internal/dps"
)

// ---------- Como acessar o governo (por cliente) ----------

// AcessoGoverno do cliente (sem escolha gravada = certificado do próprio cliente).
func (s *Store) AcessoGoverno(ctx context.Context, clienteID int64) (clientes.AcessoGoverno, error) {
	var (
		a      clientes.AcessoGoverno
		modo   string
		emitir int
	)
	err := s.db.QueryRowContext(ctx, `SELECT modo, emitir_por_procuracao FROM acesso_governo WHERE cliente_id = ?`, clienteID).
		Scan(&modo, &emitir)
	if errors.Is(err, sql.ErrNoRows) {
		return clientes.AcessoGoverno{Modo: clientes.AcessoProprio}, nil
	}
	if err != nil {
		return a, err
	}
	a.Modo, a.EmitirPorProcuracao = clientes.ModoAcesso(modo), emitir == 1
	return a, nil
}

// SalvarAcessoGoverno grava a escolha do cliente.
func (s *Store) SalvarAcessoGoverno(ctx context.Context, clienteID int64, a clientes.AcessoGoverno) error {
	if e := a.Normalizar(); e != nil {
		return e
	}
	emitir := 0
	if a.EmitirPorProcuracao {
		emitir = 1
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO acesso_governo (cliente_id, modo, emitir_por_procuracao, atualizado_em)
		VALUES (?, ?, ?, ?) ON CONFLICT (cliente_id) DO UPDATE SET modo = excluded.modo,
		emitir_por_procuracao = excluded.emitir_por_procuracao, atualizado_em = excluded.atualizado_em`,
		clienteID, string(a.Modo), emitir, s.agora().UTC().Format(time.RFC3339Nano))
	if err != nil {
		return fmt.Errorf("guardar o acesso ao governo: %w", err)
	}
	return nil
}

// ---------- Certificado do escritório ----------

// CertificadoEscritorio: o .pfx e a senha cifrados pelo cofre, com o resumo.
// No resumo, CNPJ guarda o documento do titular (CNPJ do e-CNPJ ou CPF do e-CPF).
type CertificadoEscritorio struct {
	clientes.Certificado
	PFXCifrado   []byte
	SenhaCifrada []byte
	ImportadoEm  time.Time
}

// SalvarCertificadoEscritorio guarda (ou troca) o certificado do escritório.
func (s *Store) SalvarCertificadoEscritorio(ctx context.Context, c CertificadoEscritorio) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO certificado_escritorio (id, pfx_cifrado, senha_cifrada, titular,
		emissor, documento, valido_de, valido_ate, importado_em) VALUES (1, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET pfx_cifrado = excluded.pfx_cifrado, senha_cifrada = excluded.senha_cifrada,
		titular = excluded.titular, emissor = excluded.emissor, documento = excluded.documento,
		valido_de = excluded.valido_de, valido_ate = excluded.valido_ate, importado_em = excluded.importado_em`,
		c.PFXCifrado, c.SenhaCifrada, c.Titular, c.Emissor, c.CNPJ,
		c.ValidoDe.UTC().Format(time.RFC3339), c.ValidoAte.UTC().Format(time.RFC3339),
		s.agora().UTC().Format(time.RFC3339Nano))
	if err != nil {
		return fmt.Errorf("guardar o certificado do escritório: %w", err)
	}
	return nil
}

// BuscarCertificadoEscritorio devolve o certificado do escritório (ErrSemCertificado se não há).
func (s *Store) BuscarCertificadoEscritorio(ctx context.Context) (*CertificadoEscritorio, error) {
	var (
		c               CertificadoEscritorio
		de, ate, quando string
	)
	err := s.db.QueryRowContext(ctx, `SELECT pfx_cifrado, senha_cifrada, titular, emissor, documento, valido_de,
		valido_ate, importado_em FROM certificado_escritorio WHERE id = 1`).
		Scan(&c.PFXCifrado, &c.SenhaCifrada, &c.Titular, &c.Emissor, &c.CNPJ, &de, &ate, &quando)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrSemCertificado
	}
	if err != nil {
		return nil, err
	}
	c.ValidoDe, _ = time.Parse(time.RFC3339, de)
	c.ValidoAte, _ = time.Parse(time.RFC3339, ate)
	c.ImportadoEm, _ = time.Parse(time.RFC3339Nano, quando)
	c.Procuracao = true
	return &c, nil
}

// RemoverCertificadoEscritorio apaga o certificado do escritório.
func (s *Store) RemoverCertificadoEscritorio(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM certificado_escritorio WHERE id = 1`)
	return err
}

// ClientesPorProcuracao conta os clientes que usam a procuração (para avisar antes de remover).
func (s *Store) ClientesPorProcuracao(ctx context.Context) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM acesso_governo WHERE modo = 'procuracao'`).Scan(&n)
	return n, err
}

// ---------- Distribuição: adaptador da porta distribuicao.Repositorio ----------

var _ distribuicao.Repositorio = (*Store)(nil)

// EstadoCaptura de um cliente num ambiente.
func (s *Store) EstadoCaptura(ctx context.Context, clienteID int64, amb ambiente.Ambiente) (distribuicao.Estado, error) {
	var (
		e                  distribuicao.Estado
		tentativa, sucesso string
	)
	err := s.db.QueryRowContext(ctx, `SELECT ultimo_nsu, ultima_tentativa, ultimo_sucesso, erro
		FROM distribuicao_estado WHERE cliente_id = ? AND ambiente = ?`, clienteID, int(amb)).
		Scan(&e.UltimoNSU, &tentativa, &sucesso, &e.Erro)
	if errors.Is(err, sql.ErrNoRows) {
		return e, nil
	}
	if err != nil {
		return e, err
	}
	e.UltimaTentativa, _ = time.Parse(time.RFC3339Nano, tentativa)
	e.UltimoSucesso, _ = time.Parse(time.RFC3339Nano, sucesso)
	return e, nil
}

// RegistrarCaptura anota a tentativa de captura (erro "" = sucesso).
func (s *Store) RegistrarCaptura(ctx context.Context, clienteID int64, amb ambiente.Ambiente, quando time.Time, erro string) error {
	q := quando.UTC().Format(time.RFC3339Nano)
	sucesso := ""
	if erro == "" {
		sucesso = q
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO distribuicao_estado (cliente_id, ambiente, ultima_tentativa, ultimo_sucesso, erro)
		VALUES (?, ?, ?, ?, ?) ON CONFLICT (cliente_id, ambiente) DO UPDATE SET ultima_tentativa = excluded.ultima_tentativa,
		ultimo_sucesso = CASE WHEN excluded.erro = '' THEN excluded.ultimo_sucesso ELSE ultimo_sucesso END,
		erro = excluded.erro`, clienteID, int(amb), q, sucesso, erro)
	return err
}

// GuardarLote grava os documentos novos e avança o último NSU numa transação.
// Documento repetido (mesmo NSU ou mesma chave de NFS-e) é ignorado.
func (s *Store) GuardarLote(ctx context.Context, clienteID int64, amb ambiente.Ambiente, docs []distribuicao.Recebido, ultimoNSU int64) (int, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	agora := s.agora().UTC().Format(time.RFC3339Nano)
	novos := 0
	chaves := map[string]bool{}
	for _, d := range docs {
		var (
			r        distribuicao.Resumo
			comp, em string
		)
		if d.Resumo != nil {
			r = *d.Resumo
		}
		if !r.Competencia.IsZero() {
			comp = r.Competencia.Format("2006-01-02")
		}
		if !r.EmitidaEm.IsZero() {
			em = r.EmitidaEm.UTC().Format(time.RFC3339)
		}
		gerado := ""
		if !d.GeradoEm.IsZero() {
			gerado = d.GeradoEm.UTC().Format(time.RFC3339)
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO notas_recebidas (cliente_id, ambiente, nsu, chave_acesso, tipo,
			tipo_evento, nota_do_evento, papel, numero, dps_id, prestador_doc, prestador_nome, tomador_doc,
			tomador_nome, intermediario_doc, intermediario_nome, valor, competencia, emitida_em, descricao,
			erro_leitura, xml, gerado_em, recebido_em)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT DO NOTHING`,
			clienteID, int(amb), d.NSU, d.ChaveAcesso, string(d.Tipo), d.TipoEvento, d.NotaDoEvento, string(d.Papel),
			r.Numero, r.DPSID, r.Prestador.Documento, r.Prestador.Nome, r.Tomador.Documento, r.Tomador.Nome,
			r.Intermediario.Documento, r.Intermediario.Nome, int64(r.Valor), comp, em, r.Descricao, d.Erro,
			d.XML, gerado, agora)
		if err != nil {
			return 0, fmt.Errorf("guardar o NSU %d: %w", d.NSU, err)
		}
		if n, _ := res.RowsAffected(); n == 1 {
			novos++
		}
		switch d.Tipo {
		case distribuicao.DocEvento:
			chaves[d.NotaDoEvento] = true
		default:
			chaves[d.ChaveAcesso] = true
		}
	}
	// Situação de cada nota tocada pelo lote, pelos eventos que ela tem.
	for chave := range chaves {
		if chave == "" {
			continue
		}
		if err := atualizarSituacao(ctx, tx, clienteID, amb, chave); err != nil {
			return 0, err
		}
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO distribuicao_estado (cliente_id, ambiente, ultimo_nsu) VALUES (?, ?, ?)
		ON CONFLICT (cliente_id, ambiente) DO UPDATE SET ultimo_nsu = max(ultimo_nsu, excluded.ultimo_nsu)`,
		clienteID, int(amb), ultimoNSU); err != nil {
		return 0, err
	}
	return novos, tx.Commit()
}

func atualizarSituacao(ctx context.Context, tx *sql.Tx, clienteID int64, amb ambiente.Ambiente, chave string) error {
	rows, err := tx.QueryContext(ctx, `SELECT tipo_evento FROM notas_recebidas
		WHERE cliente_id = ? AND ambiente = ? AND tipo = 'evento' AND nota_do_evento = ? ORDER BY nsu`, clienteID, int(amb), chave)
	if err != nil {
		return err
	}
	situacao := distribuicao.Valida
	for rows.Next() {
		var tipo string
		if err := rows.Scan(&tipo); err != nil {
			rows.Close()
			return err
		}
		if s, ok := distribuicao.SituacaoDoEvento(tipo); ok {
			situacao = s
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `UPDATE notas_recebidas SET situacao = ?
		WHERE cliente_id = ? AND ambiente = ? AND tipo = 'nfse' AND chave_acesso = ?`, string(situacao), clienteID, int(amb), chave)
	return err
}

// FiltroRecebidas da tela de notas recebidas.
type FiltroRecebidas struct {
	ClienteID int64
	Ambiente  ambiente.Ambiente
	Mes       string // AAAA-MM; "" = todos
	Papel     string // "" = todos
}

// NotaRecebida é uma NFS-e da distribuição, com o resumo.
type NotaRecebida struct {
	ID            int64
	NSU           int64
	ChaveAcesso   string
	Numero        string
	DPSID         string
	Papel         distribuicao.Papel
	Situacao      distribuicao.Situacao
	Prestador     distribuicao.Pessoa
	Tomador       distribuicao.Pessoa
	Intermediario distribuicao.Pessoa
	Valor         dps.Centavos
	Competencia   time.Time
	EmitidaEm     time.Time
	Descricao     string
	ErroLeitura   string
	// ForaDoNotefy: o cliente é o prestador e a nota não está no histórico do app.
	ForaDoNotefy bool
}

// ListarRecebidas devolve as NFS-e recebidas do filtro (os eventos não entram:
// eles mudam a situação da nota).
func (s *Store) ListarRecebidas(ctx context.Context, f FiltroRecebidas) ([]NotaRecebida, error) {
	q := `SELECT r.id, r.nsu, r.chave_acesso, r.numero, r.dps_id, r.papel, r.situacao, r.prestador_doc, r.prestador_nome,
		r.tomador_doc, r.tomador_nome, r.intermediario_doc, r.intermediario_nome, r.valor, r.competencia, r.emitida_em,
		r.descricao, r.erro_leitura,
		r.papel = 'prestador' AND NOT EXISTS (SELECT 1 FROM dps d WHERE (r.chave_acesso <> '' AND d.chave_acesso = r.chave_acesso)
			OR (r.dps_id <> '' AND d.id = r.dps_id AND d.estado = 'emitida'))
		FROM notas_recebidas r WHERE r.cliente_id = ? AND r.ambiente = ? AND r.tipo = 'nfse'`
	args := []any{f.ClienteID, int(f.Ambiente)}
	if f.Mes != "" {
		q += ` AND r.competencia LIKE ?`
		args = append(args, f.Mes+"-%")
	}
	if f.Papel != "" {
		q += ` AND r.papel = ?`
		args = append(args, f.Papel)
	}
	q += ` ORDER BY r.competencia DESC, r.nsu DESC`
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var l []NotaRecebida
	for rows.Next() {
		var (
			n               NotaRecebida
			papel, situacao string
			comp, em        string
			valor           int64
			fora            int
		)
		if err := rows.Scan(&n.ID, &n.NSU, &n.ChaveAcesso, &n.Numero, &n.DPSID, &papel, &situacao, &n.Prestador.Documento,
			&n.Prestador.Nome, &n.Tomador.Documento, &n.Tomador.Nome, &n.Intermediario.Documento, &n.Intermediario.Nome,
			&valor, &comp, &em, &n.Descricao, &n.ErroLeitura, &fora); err != nil {
			return nil, err
		}
		n.Papel, n.Situacao, n.Valor, n.ForaDoNotefy = distribuicao.Papel(papel), distribuicao.Situacao(situacao), dps.Centavos(valor), fora == 1
		n.Competencia, _ = time.ParseInLocation("2006-01-02", comp, dps.FusoBrasilia)
		n.EmitidaEm, _ = time.Parse(time.RFC3339, em)
		l = append(l, n)
	}
	return l, rows.Err()
}

// ErrRecebidaNaoEncontrada: a nota recebida não existe (ou é de outro cliente).
var ErrRecebidaNaoEncontrada = errors.New("nota recebida não encontrada")

// XMLRecebida devolve o XML da NFS-e recebida e, se houver, os dos eventos dela.
func (s *Store) XMLRecebida(ctx context.Context, clienteID, id int64) (nota NotaRecebida, xml []byte, eventos map[string][]byte, err error) {
	var (
		amb      int
		situacao string
	)
	err = s.db.QueryRowContext(ctx, `SELECT ambiente, chave_acesso, situacao, xml FROM notas_recebidas
		WHERE id = ? AND cliente_id = ? AND tipo = 'nfse'`, id, clienteID).Scan(&amb, &nota.ChaveAcesso, &situacao, &xml)
	if errors.Is(err, sql.ErrNoRows) {
		return nota, nil, nil, ErrRecebidaNaoEncontrada
	}
	if err != nil {
		return nota, nil, nil, err
	}
	nota.ID, nota.Situacao = id, distribuicao.Situacao(situacao)
	eventos = map[string][]byte{}
	if nota.ChaveAcesso == "" {
		return nota, xml, eventos, nil
	}
	rows, err := s.db.QueryContext(ctx, `SELECT nsu, tipo_evento, xml FROM notas_recebidas
		WHERE cliente_id = ? AND ambiente = ? AND tipo = 'evento' AND nota_do_evento = ? ORDER BY nsu`, clienteID, amb, nota.ChaveAcesso)
	if err != nil {
		return nota, nil, nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var (
			nsu  int64
			tipo string
			x    []byte
		)
		if err := rows.Scan(&nsu, &tipo, &x); err != nil {
			return nota, nil, nil, err
		}
		eventos[fmt.Sprintf("Evento-%s-%s-NSU%d.xml", strings.TrimPrefix(tipo, "e"), nota.ChaveAcesso, nsu)] = x
	}
	return nota, xml, eventos, rows.Err()
}

// MesesRecebidas: os meses (AAAA-MM) que têm notas recebidas, do mais novo ao mais antigo.
func (s *Store) MesesRecebidas(ctx context.Context, clienteID int64, amb ambiente.Ambiente) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT DISTINCT substr(competencia, 1, 7) FROM notas_recebidas
		WHERE cliente_id = ? AND ambiente = ? AND tipo = 'nfse' AND competencia <> '' ORDER BY 1 DESC`, clienteID, int(amb))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var l []string
	for rows.Next() {
		var m string
		if err := rows.Scan(&m); err != nil {
			return nil, err
		}
		l = append(l, m)
	}
	return l, rows.Err()
}
