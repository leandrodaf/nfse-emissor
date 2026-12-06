package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/documento"
	"github.com/leandrodaf/nfse-emissor/internal/dps"
	"github.com/leandrodaf/nfse-emissor/internal/formato"
	"github.com/leandrodaf/nfse-emissor/internal/notas"
)

// Erros das notas.
var (
	ErrNotaNaoEncontrada  = errors.New("nota não encontrada")
	ErrNotaNaoEditavel    = errors.New("a nota não é mais rascunho: não pode ser alterada")
	ErrArquivoJaImportado = errors.New("este arquivo já foi importado antes (mesmo conteúdo)")
)

const formatoDia = "2006-01-02"

func agoraTexto(s *Store) string { return s.agora().UTC().Format(time.RFC3339Nano) }

// SalvarNota cria (ID 0) ou atualiza um rascunho. Valide antes com Normalizar.
func (s *Store) SalvarNota(ctx context.Context, n *notas.Nota) error {
	alertas, err := json.Marshal(orVazio(n.AlertasImportacao))
	if err != nil {
		return err
	}
	agora := agoraTexto(s)
	if n.ID == 0 {
		// Rascunho substituto só nasce com as conferências da substituição.
		if n.SubstituiNotaID != 0 {
			return s.CriarSubstituta(ctx, n, "")
		}
		return inserirNota(ctx, s.db, n, string(alertas), "", agora)
	}
	// Editar uma nota limpa as dúvidas da importação: quem editou já conferiu.
	res, err := s.db.ExecContext(ctx, `UPDATE notas SET data_servico = ?, valor = ?, servico_id = ?, descricao = ?,
		tomador_doc = ?, tomador_nome = ?, tomador_email = ?, profissional_cnpj = ?, alertas = '[]', versao = versao + 1, atualizado_em = ?
		WHERE id = ? AND cliente_id = ? AND estado = 'rascunho'`,
		n.DataServico.Format(formatoDia), int64(n.Valor), n.ServicoID, n.Descricao, n.TomadorDoc, n.TomadorNome,
		n.TomadorEmail, n.ProfissionalCNPJ, agora, n.ID, n.ClienteID)
	if err != nil {
		return fmt.Errorf("gravar nota: %w", err)
	}
	if k, _ := res.RowsAffected(); k != 1 {
		if _, err := s.BuscarNota(ctx, n.ID); errors.Is(err, ErrNotaNaoEncontrada) {
			return err
		}
		return ErrNotaNaoEditavel
	}
	n.AlertasImportacao = nil
	return nil
}

// executor é o que inserirNota precisa (banco ou transação).
type executor interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// inserirNota grava um rascunho novo (com o vínculo de substituição, se houver).
func inserirNota(ctx context.Context, db executor, n *notas.Nota, alertas, usuarioSubst, agora string) error {
	if n.Origem == "" {
		n.Origem = notas.OrigemManual
	}
	res, err := db.ExecContext(ctx, `INSERT INTO notas (cliente_id, data_servico, valor, servico_id, descricao,
		tomador_doc, tomador_nome, tomador_email, profissional_cnpj, origem, importacao_id, linha, alertas,
		substitui_nota_id, subst_motivo, subst_justificativa, subst_origem, subst_usuario, criado_em, atualizado_em)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		n.ClienteID, n.DataServico.Format(formatoDia), int64(n.Valor), n.ServicoID, n.Descricao,
		n.TomadorDoc, n.TomadorNome, n.TomadorEmail, n.ProfissionalCNPJ, n.Origem, nulo(n.ImportacaoID), n.Linha, alertas,
		nulo(n.SubstituiNotaID), n.SubstMotivo, n.SubstJustificativa, n.SubstOrigem, usuarioSubst, agora, agora)
	if err != nil {
		return fmt.Errorf("gravar nota: %w", err)
	}
	n.ID, err = res.LastInsertId()
	n.Estado = notas.Rascunho
	return err
}

// RemoverNota apaga um rascunho que ainda não tem número.
func (s *Store) RemoverNota(ctx context.Context, clienteID, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM notas WHERE id = ? AND cliente_id = ? AND estado = 'rascunho'
		AND dps_id IS NULL`, id, clienteID)
	if err != nil {
		return err
	}
	if k, _ := res.RowsAffected(); k != 1 {
		return errors.New("só rascunho ainda sem número pode ser apagado (nota numerada fica no histórico)")
	}
	return nil
}

// Importacao de um arquivo.
type Importacao struct {
	ClienteID   int64 // 0 = arquivo com vários clientes
	Hash        string
	NomeArquivo string
}

// ImportarNotas grava a importação e as notas numa transação só. O mesmo
// arquivo (mesmo hash) é recusado.
func (s *Store) ImportarNotas(ctx context.Context, imp Importacao, lista []notas.Nota) (int64, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	agora := agoraTexto(s)
	res, err := tx.ExecContext(ctx, `INSERT INTO importacoes (cliente_id, hash, nome_arquivo, linhas, importado_em)
		VALUES (?, ?, ?, ?, ?)`, nulo(imp.ClienteID), imp.Hash, imp.NomeArquivo, len(lista), agora)
	if err != nil {
		if strings.Contains(err.Error(), "importacoes.hash") {
			return 0, ErrArquivoJaImportado
		}
		return 0, err
	}
	impID, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	for i := range lista {
		n := &lista[i]
		alertas, _ := json.Marshal(orVazio(n.AlertasImportacao))
		r, err := tx.ExecContext(ctx, `INSERT INTO notas (cliente_id, data_servico, valor, servico_id, descricao,
			tomador_doc, tomador_nome, tomador_email, profissional_cnpj, origem, importacao_id, linha, alertas, criado_em, atualizado_em)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			n.ClienteID, n.DataServico.Format(formatoDia), int64(n.Valor), n.ServicoID, n.Descricao, n.TomadorDoc,
			n.TomadorNome, n.TomadorEmail, n.ProfissionalCNPJ, n.Origem, impID, n.Linha, string(alertas), agora, agora)
		if err != nil {
			return 0, fmt.Errorf("linha %d: %w", n.Linha, err)
		}
		n.ID, _ = r.LastInsertId()
		n.ImportacaoID = impID
		n.Estado = notas.Rascunho
	}
	return impID, tx.Commit()
}

// NotaComDPS é a nota com o andamento da DPS (para revisão e resultado).
type NotaComDPS struct {
	notas.Nota
	DPSEstado   Estado
	DPSNumero   int64
	ChaveAcesso string
	Tentativas  int
	// UltimaTentativa: quando a nota foi tentada pela última vez (zero = nunca).
	UltimaTentativa time.Time
	// ProximaTentativa: quando a fila tenta de novo (zero = assim que puder).
	ProximaTentativa time.Time
}

// colunasNota: as colunas que lerNota lê, nesta ordem (consulta com "notas n
// LEFT JOIN dps d"). Toda leitura de nota passa por lerNota: coluna nova entra
// aqui e no Scan de lerNota, e nenhum outro Scan precisa mudar.
const colunasNota = `n.id, n.cliente_id, n.data_servico, n.valor, n.servico_id, n.descricao, n.tomador_doc,
	n.tomador_nome, n.tomador_email, n.profissional_cnpj, n.origem, coalesce(n.importacao_id, 0), n.linha, n.alertas, n.estado,
	coalesce(n.dps_id, ''), n.mensagem, n.criado_em, n.tentativas,
	coalesce(n.substitui_nota_id, 0), n.subst_motivo, n.subst_justificativa, n.subst_origem,
	coalesce(d.estado, ''), coalesce(d.numero, 0), coalesce(d.chave_acesso, ''),
	coalesce(n.ultima_tentativa, ''), coalesce(n.proxima_tentativa, '')`

// lerNota lê as colunasNota e, depois delas, as colunas extras da consulta.
func lerNota(row interface{ Scan(...any) error }, extras ...any) (*NotaComDPS, error) {
	var (
		r                       NotaComDPS
		data, alertas, criadoEm string
		valor                   int64
		estado, dpsEstado       string
		ultima, proxima         string
	)
	destinos := append([]any{&r.ID, &r.ClienteID, &data, &valor, &r.ServicoID, &r.Descricao, &r.TomadorDoc,
		&r.TomadorNome, &r.TomadorEmail, &r.ProfissionalCNPJ, &r.Origem, &r.ImportacaoID, &r.Linha, &alertas, &estado,
		&r.DPSID, &r.Mensagem, &criadoEm, &r.Tentativas,
		&r.SubstituiNotaID, &r.SubstMotivo, &r.SubstJustificativa, &r.SubstOrigem,
		&dpsEstado, &r.DPSNumero, &r.ChaveAcesso, &ultima, &proxima}, extras...)
	if err := row.Scan(destinos...); err != nil {
		return nil, err
	}
	r.DataServico, _ = time.ParseInLocation(formatoDia, data, dps.FusoBrasilia)
	r.Valor = dps.Centavos(valor)
	r.Estado = notas.Estado(estado)
	r.DPSEstado = Estado(dpsEstado)
	r.CriadoEm, _ = time.Parse(time.RFC3339Nano, criadoEm)
	if ultima != "" {
		r.UltimaTentativa, _ = time.Parse(time.RFC3339Nano, ultima)
	}
	if proxima != "" {
		r.ProximaTentativa, _ = time.Parse(time.RFC3339Nano, proxima)
	}
	_ = json.Unmarshal([]byte(alertas), &r.AlertasImportacao)
	return &r, nil
}

// BuscarNota pelo ID.
func (s *Store) BuscarNota(ctx context.Context, id int64) (*NotaComDPS, error) {
	r, err := lerNota(s.db.QueryRowContext(ctx, `SELECT `+colunasNota+` FROM notas n
		LEFT JOIN dps d ON d.id = n.dps_id WHERE n.id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotaNaoEncontrada
	}
	return r, err
}

// FiltroNotas para listagem. Campos zerados não filtram.
type FiltroNotas struct {
	ClienteID int64
	Estados   []notas.Estado
	// EnfileiradasDesde traz notas que entraram na fila a partir desta hora.
	EnfileiradasDesde time.Time
}

// ListarNotas em ordem de data do serviço e lançamento.
func (s *Store) ListarNotas(ctx context.Context, f FiltroNotas) ([]NotaComDPS, error) {
	var (
		cond []string
		args []any
	)
	if f.ClienteID != 0 {
		cond = append(cond, "n.cliente_id = ?")
		args = append(args, f.ClienteID)
	}
	if len(f.Estados) > 0 {
		marcas := strings.TrimSuffix(strings.Repeat("?,", len(f.Estados)), ",")
		cond = append(cond, "n.estado IN ("+marcas+")")
		for _, e := range f.Estados {
			args = append(args, string(e))
		}
	}
	if !f.EnfileiradasDesde.IsZero() {
		cond = append(cond, "n.enfileirada_em >= ?")
		args = append(args, f.EnfileiradasDesde.UTC().Format(time.RFC3339Nano))
	}
	q := `SELECT ` + colunasNota + ` FROM notas n LEFT JOIN dps d ON d.id = n.dps_id`
	if len(cond) > 0 {
		q += " WHERE " + strings.Join(cond, " AND ")
	}
	q += " ORDER BY n.data_servico, n.id"
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var lista []NotaComDPS
	for rows.Next() {
		r, err := lerNota(rows)
		if err != nil {
			return nil, err
		}
		lista = append(lista, *r)
	}
	return lista, rows.Err()
}

// Confirmar grava a resposta "sim, está certo" a uma pergunta da revisão.
func (s *Store) Confirmar(ctx context.Context, notaID int64, chave, pergunta, usuario string) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO confirmacoes (nota_id, chave, pergunta, usuario, confirmada_em)
		VALUES (?, ?, ?, ?, ?) ON CONFLICT (nota_id, chave) DO NOTHING`, notaID, chave, pergunta, usuario, agoraTexto(s))
	return err
}

// Confirmadas devolve, por nota, as chaves de pergunta já respondidas.
func (s *Store) Confirmadas(ctx context.Context, clienteID int64) (map[int64]map[string]bool, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT c.nota_id, c.chave FROM confirmacoes c
		JOIN notas n ON n.id = c.nota_id WHERE n.cliente_id = ?`, clienteID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	m := map[int64]map[string]bool{}
	for rows.Next() {
		var (
			id    int64
			chave string
		)
		if err := rows.Scan(&id, &chave); err != nil {
			return nil, err
		}
		if m[id] == nil {
			m[id] = map[string]bool{}
		}
		m[id][chave] = true
	}
	return m, rows.Err()
}

// Enfileirar passa rascunhos para a fila. Só muda quem ainda é rascunho
// (clique duplo em "Emitir" não pega nada na segunda vez). Devolve quantas entraram.
func (s *Store) Enfileirar(ctx context.Context, clienteID int64, ids []int64) (int, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	agora := agoraTexto(s)
	total := 0
	for _, id := range ids {
		res, err := tx.ExecContext(ctx, `UPDATE notas SET estado = 'na_fila', mensagem = '', enfileirada_em = ?,
			proxima_tentativa = ?, tentativas = 0, consultas_negativas = 0, versao = versao + 1, atualizado_em = ?
			WHERE id = ? AND cliente_id = ? AND estado IN ('rascunho', 'atencao')`, agora, agora, agora, id, clienteID)
		if err != nil {
			return 0, err
		}
		k, _ := res.RowsAffected()
		total += int(k)
	}
	return total, tx.Commit()
}

// TirarDaFila devolve ao rascunho as notas da fila que ainda não foram numeradas.
func (s *Store) TirarDaFila(ctx context.Context, clienteID int64, ids []int64) (int, error) {
	total := 0
	for _, id := range ids {
		res, err := s.db.ExecContext(ctx, `UPDATE notas SET estado = 'rascunho', enfileirada_em = NULL,
			proxima_tentativa = NULL, versao = versao + 1, atualizado_em = ?
			WHERE id = ? AND cliente_id = ? AND estado = 'na_fila' AND dps_id IS NULL`, agoraTexto(s), id, clienteID)
		if err != nil {
			return total, err
		}
		k, _ := res.RowsAffected()
		total += int(k)
	}
	return total, nil
}

// ProximasDaFila devolve, para cada cliente, a nota da frente da fila se ela
// já pode ser tentada. Notas de um mesmo cliente saem uma de cada vez, na ordem
// em que entraram (a de trás espera a da frente, mesmo em nova tentativa).
func (s *Store) ProximasDaFila(ctx context.Context, agora time.Time, ignorarClientes []int64) ([]NotaComDPS, error) {
	q := `SELECT ` + colunasNota + ` FROM notas n LEFT JOIN dps d ON d.id = n.dps_id
		WHERE n.estado = 'na_fila'
		AND n.id = (SELECT n2.id FROM notas n2 WHERE n2.cliente_id = n.cliente_id AND n2.estado = 'na_fila'
		            ORDER BY n2.enfileirada_em, n2.id LIMIT 1)
		AND (n.proxima_tentativa IS NULL OR n.proxima_tentativa <= ?)`
	args := []any{agora.UTC().Format(time.RFC3339Nano)}
	if len(ignorarClientes) > 0 {
		q += " AND n.cliente_id NOT IN (" + strings.TrimSuffix(strings.Repeat("?,", len(ignorarClientes)), ",") + ")"
		for _, c := range ignorarClientes {
			args = append(args, c)
		}
	}
	q += " ORDER BY n.enfileirada_em, n.id"
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var lista []NotaComDPS
	for rows.Next() {
		r, err := lerNota(rows)
		if err != nil {
			return nil, err
		}
		lista = append(lista, *r)
	}
	return lista, rows.Err()
}

// ProximaTentativaDaFila é a hora da próxima nota agendada (zero se a fila está vazia).
func (s *Store) ProximaTentativaDaFila(ctx context.Context) (time.Time, error) {
	var t sql.NullString
	err := s.db.QueryRowContext(ctx, `SELECT min(coalesce(proximo, '')) FROM (
		SELECT n.proxima_tentativa AS proximo FROM notas n WHERE n.estado = 'na_fila'
		AND n.id = (SELECT n2.id FROM notas n2 WHERE n2.cliente_id = n.cliente_id AND n2.estado = 'na_fila'
		            ORDER BY n2.enfileirada_em, n2.id LIMIT 1))`).Scan(&t)
	if err != nil || !t.Valid || t.String == "" {
		return time.Time{}, err
	}
	return time.Parse(time.RFC3339Nano, t.String)
}

// ReservarParaNota numera a nota: reserva o número, monta e assina a DPS e liga
// a nota a ela, tudo na mesma transação. Uma nota já numerada é recusada.
func (s *Store) ReservarParaNota(ctx context.Context, notaID int64, r Reserva, montar Montador) (*Registro, error) {
	return s.reservar(ctx, r, montar, func(tx *sql.Tx, id string) error {
		res, err := tx.ExecContext(ctx, `UPDATE notas SET dps_id = ?, versao = versao + 1, atualizado_em = ?
			WHERE id = ? AND dps_id IS NULL AND estado = 'na_fila'`, id, agoraTexto(s), notaID)
		if err != nil {
			return err
		}
		if k, _ := res.RowsAffected(); k != 1 {
			return errors.New("a nota já foi numerada ou saiu da fila")
		}
		return nil
	})
}

// Agendar marca nova tentativa da nota (continua na fila). contarTentativa
// soma uma tentativa de envio; a consulta de uma DPS incerta não conta.
func (s *Store) Agendar(ctx context.Context, notaID int64, quando time.Time, consultasNegativas int, mensagem string, contarTentativa bool) error {
	soma := 0
	if contarTentativa {
		soma = 1
	}
	agora := agoraTexto(s)
	_, err := s.db.ExecContext(ctx, `UPDATE notas SET proxima_tentativa = ?, tentativas = tentativas + ?,
		consultas_negativas = ?, mensagem = ?, ultima_tentativa = ?, versao = versao + 1, atualizado_em = ?
		WHERE id = ? AND estado = 'na_fila'`, quando.UTC().Format(time.RFC3339Nano), soma, consultasNegativas, mensagem,
		agora, agora, notaID)
	return err
}

// AnteciparFila põe para agora a próxima tentativa das notas que estão na fila
// esperando nova tentativa (clienteID 0 = todos os clientes, ignorando os de
// ignorarClientes). Não mexe em notas que já estão prontas para sair, não
// conta tentativa e não muda a DPS: o reenvio segue as mesmas regras de
// sempre (mesmo Id, consulta antes de reenviar), então não duplica nota.
func (s *Store) AnteciparFila(ctx context.Context, clienteID int64, agora time.Time, ignorarClientes []int64) (int, error) {
	q := `UPDATE notas SET proxima_tentativa = ?, mensagem = ?, versao = versao + 1, atualizado_em = ?
		WHERE estado = 'na_fila' AND proxima_tentativa IS NOT NULL AND proxima_tentativa > ?`
	quando := agora.UTC().Format(time.RFC3339Nano)
	args := []any{quando, "Nova tentativa pedida agora.", agoraTexto(s), quando}
	if clienteID != 0 {
		q += " AND cliente_id = ?"
		args = append(args, clienteID)
	}
	if len(ignorarClientes) > 0 {
		q += " AND cliente_id NOT IN (" + strings.TrimSuffix(strings.Repeat("?,", len(ignorarClientes)), ",") + ")"
		for _, c := range ignorarClientes {
			args = append(args, c)
		}
	}
	res, err := s.db.ExecContext(ctx, q, args...)
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	return int(n), err
}

// ConsultasNegativas da nota (quantas vezes o governo disse que a DPS incerta não virou nota).
func (s *Store) ConsultasNegativas(ctx context.Context, notaID int64) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT consultas_negativas FROM notas WHERE id = ?`, notaID).Scan(&n)
	return n, err
}

// FinalizarNota tira a nota da fila: emitida, de volta ao rascunho (rejeitada,
// para corrigir) ou em atenção. Só age se ela ainda estiver na fila.
func (s *Store) FinalizarNota(ctx context.Context, notaID int64, estado notas.Estado, mensagem string) error {
	agora := agoraTexto(s)
	var emitidaEm any
	if estado == notas.Emitida {
		emitidaEm = agora
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `UPDATE notas SET estado = ?, mensagem = ?, proxima_tentativa = NULL,
		ultima_tentativa = ?, emitida_em = coalesce(?, emitida_em), versao = versao + 1, atualizado_em = ?
		WHERE id = ? AND estado = 'na_fila'`,
		string(estado), mensagem, agora, emitidaEm, agora, notaID)
	if err != nil {
		return err
	}
	if k, _ := res.RowsAffected(); k != 1 {
		return ErrEstadoMudou
	}
	if estado == notas.Emitida {
		if err := registrarSubstituicao(ctx, tx, notaID, agora); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// registrarSubstituicao: a nota notaID acabou de ser emitida; se ela
// substitui outra, o governo cancelou a anterior (evento 105102). Grava o
// evento, já registrado, e o registro de uso da nota anterior. Sem
// substituição, não faz nada. Idempotente (UNIQUE nota_id, tipo).
func registrarSubstituicao(ctx context.Context, tx *sql.Tx, notaID int64, agora string) error {
	// O CHECK de eventos.origem só aceita cliente/escritorio: o vínculo sem
	// origem (não deveria existir) conta como pedido do cliente, para nunca
	// travar a emissão já feita no governo.
	res, err := tx.ExecContext(ctx, `INSERT INTO eventos (nota_id, tipo, estado, motivo, justificativa, origem,
			mensagem, usuario, criado_em, atualizado_em)
		SELECT n.substitui_nota_id, '`+TipoCancelamentoSubstituicao+`', 'registrado', n.subst_motivo, n.subst_justificativa,
			CASE n.subst_origem WHEN 'escritorio' THEN 'escritorio' ELSE 'cliente' END,
			'Substituída pela nota nº ' || coalesce(d.numero, '?') || ' (chave ' || coalesce(d.chave_acesso, '') || ')',
			CASE n.subst_usuario WHEN '' THEN 'fila de emissão' ELSE n.subst_usuario END, ?, ?
		FROM notas n LEFT JOIN dps d ON d.id = n.dps_id
		WHERE n.id = ? AND n.substitui_nota_id IS NOT NULL
		ON CONFLICT (nota_id, tipo) DO NOTHING`, agora, agora, notaID)
	if err != nil {
		return fmt.Errorf("registrar a substituição: %w", err)
	}
	if k, _ := res.RowsAffected(); k == 0 {
		return nil
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO auditoria (quando, usuario, acao, cliente_id, nota_id, detalhe)
		SELECT ?, 'fila de emissão', 'Nota cancelada por substituição', n.cliente_id, n.substitui_nota_id,
			'Substituída pela nota nº ' || coalesce(d.numero, '?') || '; chave ' || coalesce(d.chave_acesso, '')
		FROM notas n LEFT JOIN dps d ON d.id = n.dps_id WHERE n.id = ?`, agora, notaID)
	return err
}

// RecuperarEnvios: ao abrir o app, toda DPS que estava "enviando" (o app
// fechou no meio) vira "incerta" e será conferida antes de qualquer reenvio.
func (s *Store) RecuperarEnvios(ctx context.Context) (int, error) {
	res, err := s.db.ExecContext(ctx, `UPDATE dps SET estado = 'incerta', versao = versao + 1, atualizado_em = ?
		WHERE estado = 'enviando'`, agoraTexto(s))
	if err != nil {
		return 0, err
	}
	k, _ := res.RowsAffected()
	return int(k), nil
}

// Configuracao lê uma configuração (vazio se não existe).
func (s *Store) Configuracao(ctx context.Context, chave string) (string, error) {
	var v string
	err := s.db.QueryRowContext(ctx, `SELECT valor FROM configuracoes WHERE chave = ?`, chave).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return v, err
}

// DefinirConfiguracao grava uma configuração.
func (s *Store) DefinirConfiguracao(ctx context.Context, chave, valor string) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO configuracoes (chave, valor) VALUES (?, ?)
		ON CONFLICT (chave) DO UPDATE SET valor = excluded.valor`, chave, valor)
	return err
}

// Historico do cliente que a revisão usa para as perguntas.
type Historico struct {
	// MediaValor das notas emitidas desde a data (0 se não houver).
	MediaValor dps.Centavos
	QtdNotas   int
	// MediaPorMes de notas emitidas nos meses considerados.
	MediaPorMes float64
	// NomePorDocumento: último nome usado para cada CPF/CNPJ de tomador.
	NomePorDocumento map[string]string
	// Existentes: chave "data|doc|valor" das notas emitidas ou na fila.
	Existentes map[string]int
}

// ChaveDuplicata identifica notas iguais (mesma data, tomador e valor).
func ChaveDuplicata(n notas.Nota) string {
	return n.DataServico.Format(formatoDia) + "|" + n.TomadorDoc + "|" + fmt.Sprint(int64(n.Valor))
}

// HistoricoCliente reúne o que a revisão precisa saber do passado do cliente.
func (s *Store) HistoricoCliente(ctx context.Context, clienteID int64, desde time.Time, meses int) (*Historico, error) {
	h := &Historico{NomePorDocumento: map[string]string{}, Existentes: map[string]int{}}
	// Média em centavos inteiros (soma ÷ quantidade, arredondada): nada de ponto flutuante.
	var soma int64
	if err := s.db.QueryRowContext(ctx, `SELECT coalesce(sum(valor), 0), count(*) FROM notas
		WHERE cliente_id = ? AND estado = 'emitida' AND data_servico >= ?`,
		clienteID, desde.Format(formatoDia)).Scan(&soma, &h.QtdNotas); err != nil {
		return nil, err
	}
	if h.QtdNotas > 0 {
		h.MediaValor = dps.Centavos(formato.DividirArredondado(soma, int64(h.QtdNotas)))
	}
	if meses > 0 {
		h.MediaPorMes = float64(h.QtdNotas) / float64(meses)
	}
	rows, err := s.db.QueryContext(ctx, `SELECT data_servico, tomador_doc, valor, tomador_nome, estado FROM notas
		WHERE cliente_id = ? AND estado IN ('emitida', 'na_fila', 'atencao') ORDER BY atualizado_em`, clienteID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var (
			data, doc, nome, estado string
			valor                   int64
		)
		if err := rows.Scan(&data, &doc, &valor, &nome, &estado); err != nil {
			return nil, err
		}
		h.Existentes[data+"|"+doc+"|"+fmt.Sprint(valor)]++
		if doc != "" && nome != "" {
			h.NomePorDocumento[doc] = nome
		}
	}
	return h, rows.Err()
}

func nulo(id int64) any {
	if id == 0 {
		return nil
	}
	return id
}

func orVazio(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// Tomador já atendido pelo cliente (para reconhecer "a Maria do salão").
type Tomador struct {
	Documento   string
	Nome        string
	Email       string
	Notas       int
	UltimaData  time.Time
	UltimoValor dps.Centavos
}

// TomadoresDoCliente lista quem já recebeu nota do cliente (emitida, na fila
// ou em atenção), do mais recente para o mais antigo. busca filtra por nome
// ou documento (vazio = todos).
func (s *Store) TomadoresDoCliente(ctx context.Context, clienteID int64, busca string, limite int) ([]Tomador, error) {
	if limite <= 0 || limite > 200 {
		limite = 50
	}
	termo := "%" + strings.ToLower(strings.TrimSpace(busca)) + "%"
	doc := documento.Limpar(busca)
	rows, err := s.db.QueryContext(ctx, `
		SELECT tomador_doc, tomador_nome, tomador_email, count(*), max(data_servico),
		       (SELECT n2.valor FROM notas n2 WHERE n2.cliente_id = n.cliente_id
		          AND n2.tomador_doc = n.tomador_doc AND n2.tomador_nome = n.tomador_nome
		          AND n2.estado IN ('emitida', 'na_fila', 'atencao')
		        ORDER BY n2.data_servico DESC, n2.id DESC LIMIT 1)
		FROM notas n
		WHERE cliente_id = ? AND estado IN ('emitida', 'na_fila', 'atencao') AND tomador_nome <> ''
		  AND (? = '' OR lower(tomador_nome) LIKE ? OR (? <> '' AND tomador_doc LIKE ?))
		GROUP BY tomador_doc, tomador_nome
		ORDER BY max(data_servico) DESC
		LIMIT ?`, clienteID, strings.TrimSpace(busca), termo, doc, "%"+doc+"%", limite)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var lista []Tomador
	for rows.Next() {
		var (
			t     Tomador
			data  string
			valor int64
		)
		if err := rows.Scan(&t.Documento, &t.Nome, &t.Email, &t.Notas, &data, &valor); err != nil {
			return nil, err
		}
		t.UltimaData, _ = time.ParseInLocation(formatoDia, data, dps.FusoBrasilia)
		t.UltimoValor = dps.Centavos(valor)
		lista = append(lista, t)
	}
	return lista, rows.Err()
}
