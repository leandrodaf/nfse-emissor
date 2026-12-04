package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/dps"
	"github.com/leandrodaf/nfse-emissor/internal/notas"
	"github.com/leandrodaf/nfse-emissor/internal/recorrencia"
)

// O store é o adaptador SQLite da porta recorrencia.Repositorio.
var _ recorrencia.Repositorio = (*Store)(nil)

// ErrModeloNaoEncontrado: o modelo não existe neste cliente.
var ErrModeloNaoEncontrado = errors.New("modelo recorrente não encontrado")

const formatoMes = "2006-01"

const colunasRecorrente = `id, cliente_id, nome, tomador_doc, tomador_nome, tomador_email, servico_id, valor,
	descricao, dia, inicio, fim, ativo, profissional_cnpj`

func lerRecorrente(row interface{ Scan(...any) error }) (recorrencia.Modelo, error) {
	var (
		m           recorrencia.Modelo
		valor       int64
		inicio, fim string
	)
	if err := row.Scan(&m.ID, &m.ClienteID, &m.Nome, &m.TomadorDoc, &m.TomadorNome, &m.TomadorEmail, &m.ServicoID,
		&valor, &m.Descricao, &m.Dia, &inicio, &fim, &m.Ativo, &m.ProfissionalCNPJ); err != nil {
		return m, err
	}
	m.Valor = dps.Centavos(valor)
	m.Inicio, _ = time.ParseInLocation(formatoMes, inicio, dps.FusoBrasilia)
	if fim != "" {
		m.Fim, _ = time.ParseInLocation(formatoMes, fim, dps.FusoBrasilia)
	}
	return m, nil
}

func (s *Store) listarRecorrentes(ctx context.Context, onde string, args ...any) ([]recorrencia.Modelo, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+colunasRecorrente+` FROM recorrentes WHERE `+onde+
		` ORDER BY cliente_id, nome COLLATE NOCASE, id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var l []recorrencia.Modelo
	for rows.Next() {
		m, err := lerRecorrente(rows)
		if err != nil {
			return nil, err
		}
		l = append(l, m)
	}
	return l, rows.Err()
}

// ModelosDoCliente em ordem de nome.
func (s *Store) ModelosDoCliente(ctx context.Context, clienteID int64) ([]recorrencia.Modelo, error) {
	return s.listarRecorrentes(ctx, `cliente_id = ?`, clienteID)
}

// ModelosAtivos de todos os clientes.
func (s *Store) ModelosAtivos(ctx context.Context) ([]recorrencia.Modelo, error) {
	return s.listarRecorrentes(ctx, `ativo = 1`)
}

// SalvarModelo cria (ID 0) ou atualiza o modelo. Valide antes com Normalizar.
func (s *Store) SalvarModelo(ctx context.Context, m *recorrencia.Modelo) error {
	fim := ""
	if !m.Fim.IsZero() {
		fim = m.Fim.Format(formatoMes)
	}
	agora := agoraTexto(s)
	if m.ID == 0 {
		r, err := s.db.ExecContext(ctx, `INSERT INTO recorrentes (cliente_id, nome, tomador_doc, tomador_nome, tomador_email,
			servico_id, valor, descricao, dia, inicio, fim, ativo, profissional_cnpj, criado_em, atualizado_em)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			m.ClienteID, m.Nome, m.TomadorDoc, m.TomadorNome, m.TomadorEmail, m.ServicoID, int64(m.Valor), m.Descricao,
			m.Dia, m.Inicio.Format(formatoMes), fim, m.Ativo, m.ProfissionalCNPJ, agora, agora)
		if err != nil {
			return fmt.Errorf("gravar modelo recorrente: %w", err)
		}
		m.ID, err = r.LastInsertId()
		return err
	}
	r, err := s.db.ExecContext(ctx, `UPDATE recorrentes SET nome = ?, tomador_doc = ?, tomador_nome = ?, tomador_email = ?,
		servico_id = ?, valor = ?, descricao = ?, dia = ?, inicio = ?, fim = ?, ativo = ?, profissional_cnpj = ?, atualizado_em = ?
		WHERE id = ? AND cliente_id = ?`,
		m.Nome, m.TomadorDoc, m.TomadorNome, m.TomadorEmail, m.ServicoID, int64(m.Valor), m.Descricao, m.Dia,
		m.Inicio.Format(formatoMes), fim, m.Ativo, m.ProfissionalCNPJ, agora, m.ID, m.ClienteID)
	if err != nil {
		return fmt.Errorf("gravar modelo recorrente: %w", err)
	}
	if k, _ := r.RowsAffected(); k != 1 {
		return ErrModeloNaoEncontrado
	}
	return nil
}

// RemoverModelo apaga o modelo. As gerações ficam (guardam o nome): a nota
// gerada continua mostrando de qual modelo veio.
func (s *Store) RemoverModelo(ctx context.Context, clienteID, id int64) error {
	r, err := s.db.ExecContext(ctx, `DELETE FROM recorrentes WHERE id = ? AND cliente_id = ?`, id, clienteID)
	if err != nil {
		return err
	}
	if k, _ := r.RowsAffected(); k != 1 {
		return ErrModeloNaoEncontrado
	}
	return nil
}

// Geracoes da competência, por modelo (clienteID 0 = todos os clientes).
func (s *Store) Geracoes(ctx context.Context, clienteID int64, competencia string) (map[int64]recorrencia.Geracao, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT modelo_id, cliente_id, competencia, nome_modelo, coalesce(nota_id, 0),
		situacao, gerada_em, usuario FROM recorrentes_geracoes WHERE competencia = ? AND (? = 0 OR cliente_id = ?)`,
		competencia, clienteID, clienteID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	m := map[int64]recorrencia.Geracao{}
	for rows.Next() {
		var (
			g        recorrencia.Geracao
			situacao string
			quando   string
		)
		if err := rows.Scan(&g.ModeloID, &g.ClienteID, &g.Competencia, &g.NomeModelo, &g.NotaID, &situacao, &quando, &g.Usuario); err != nil {
			return nil, err
		}
		g.Situacao = recorrencia.Situacao(situacao)
		g.GeradaEm, _ = time.Parse(time.RFC3339Nano, quando)
		m[g.ModeloID] = g
	}
	return m, rows.Err()
}

// GerarRascunho grava a trava (modelo, competência) e o rascunho numa
// transação só. Trava já existente: nada é gravado e devolve false.
func (s *Store) GerarRascunho(ctx context.Context, g recorrencia.Geracao, n *notas.Nota) (bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	agora := agoraTexto(s)
	r, err := tx.ExecContext(ctx, `INSERT INTO recorrentes_geracoes (modelo_id, cliente_id, competencia, nome_modelo,
		situacao, gerada_em, usuario) VALUES (?, ?, ?, ?, 'gerada', ?, ?) ON CONFLICT (modelo_id, competencia) DO NOTHING`,
		g.ModeloID, g.ClienteID, g.Competencia, g.NomeModelo, agora, g.Usuario)
	if err != nil {
		return false, err
	}
	if k, _ := r.RowsAffected(); k != 1 {
		return false, nil
	}
	if n.Origem == "" {
		n.Origem = notas.OrigemManual
	}
	alertas, _ := json.Marshal(orVazio(n.AlertasImportacao))
	r, err = tx.ExecContext(ctx, `INSERT INTO notas (cliente_id, data_servico, valor, servico_id, descricao,
		tomador_doc, tomador_nome, tomador_email, profissional_cnpj, origem, importacao_id, linha, alertas, criado_em, atualizado_em)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, NULL, 0, ?, ?, ?)`,
		n.ClienteID, n.DataServico.Format(formatoDia), int64(n.Valor), n.ServicoID, n.Descricao,
		n.TomadorDoc, n.TomadorNome, n.TomadorEmail, n.ProfissionalCNPJ, n.Origem, string(alertas), agora, agora)
	if err != nil {
		return false, fmt.Errorf("gravar rascunho recorrente: %w", err)
	}
	id, err := r.LastInsertId()
	if err != nil {
		return false, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE recorrentes_geracoes SET nota_id = ? WHERE modelo_id = ? AND competencia = ?`,
		id, g.ModeloID, g.Competencia); err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	n.ID, n.Estado = id, notas.Rascunho
	return true, nil
}

// LiberarApagada tira a trava de um rascunho gerado que foi apagado.
func (s *Store) LiberarApagada(ctx context.Context, modeloID int64, competencia string) error {
	r, err := s.db.ExecContext(ctx, `DELETE FROM recorrentes_geracoes WHERE modelo_id = ? AND competencia = ?
		AND situacao = 'apagada'`, modeloID, competencia)
	if err != nil {
		return err
	}
	if k, _ := r.RowsAffected(); k != 1 {
		return errors.New("só o rascunho apagado pode ser gerado de novo")
	}
	return nil
}

// NomesPorNota: nota → nome do modelo que a gerou (clienteID 0 = todos).
func (s *Store) NomesPorNota(ctx context.Context, clienteID int64) (map[int64]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT nota_id, nome_modelo FROM recorrentes_geracoes
		WHERE nota_id IS NOT NULL AND (? = 0 OR cliente_id = ?)`, clienteID, clienteID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	m := map[int64]string{}
	for rows.Next() {
		var (
			id   int64
			nome string
		)
		if err := rows.Scan(&id, &nome); err != nil {
			return nil, err
		}
		m[id] = nome
	}
	return m, rows.Err()
}

// GerarSozinho: o cliente quer os rascunhos criados no dia, sem clicar.
func (s *Store) GerarSozinho(ctx context.Context, clienteID int64) (bool, error) {
	var v bool
	err := s.db.QueryRowContext(ctx, `SELECT gerar_sozinho FROM recorrentes_clientes WHERE cliente_id = ?`, clienteID).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return v, err
}

// DefinirGerarSozinho grava a preferência do cliente.
func (s *Store) DefinirGerarSozinho(ctx context.Context, clienteID int64, ligado bool) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO recorrentes_clientes (cliente_id, gerar_sozinho) VALUES (?, ?)
		ON CONFLICT (cliente_id) DO UPDATE SET gerar_sozinho = excluded.gerar_sozinho`, clienteID, ligado)
	return err
}
