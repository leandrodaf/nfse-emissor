package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/dps"
	"github.com/leandrodaf/nfse-emissor/internal/notas"
)

// Erros do cancelamento.
var (
	ErrCancelamentoEmAndamento = errors.New("já existe um cancelamento desta nota em andamento")
	ErrJaCancelada             = errors.New("esta nota já está cancelada")
	ErrNotaNaoEmitida          = errors.New("só nota emitida pode ser cancelada")
)

// EstadoEvento do pedido de evento.
type EstadoEvento string

const (
	EventoEnviando   EstadoEvento = "enviando"
	EventoIncerto    EstadoEvento = "incerto"
	EventoRegistrado EstadoEvento = "registrado"
	EventoRejeitado  EstadoEvento = "rejeitado"
)

// Evento de uma nota.
type Evento struct {
	ID            int64
	NotaID        int64
	Tipo          string
	Estado        EstadoEvento
	Motivo        string
	Justificativa string
	Origem        string
	IDPedido      string
	XMLPedido     []byte
	XMLEvento     []byte
	Mensagem      string
	Usuario       string
	CriadoEm      time.Time
	AtualizadoEm  time.Time
}

// PedidoEvento: dados de um novo pedido de evento.
type PedidoEvento struct {
	NotaID        int64
	Tipo          string
	Motivo        string
	Justificativa string
	Origem        string // cliente | escritorio
	Usuario       string
}

// IniciarEvento trava o evento da nota para envio (estado "enviando").
// Devolve o estado anterior ("" se é o primeiro pedido): se era "incerto",
// quem chamou tem de consultar o governo antes de reenviar.
func (s *Store) IniciarEvento(ctx context.Context, p PedidoEvento) (*Evento, EstadoEvento, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, "", err
	}
	defer tx.Rollback()

	var estadoNota string
	if err := tx.QueryRowContext(ctx, `SELECT estado FROM notas WHERE id = ?`, p.NotaID).Scan(&estadoNota); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, "", ErrNotaNaoEncontrada
		}
		return nil, "", err
	}
	if estadoNota != string(notas.Emitida) {
		return nil, "", ErrNotaNaoEmitida
	}

	agora := agoraTexto(s)
	var anterior string
	err = tx.QueryRowContext(ctx, `SELECT estado FROM eventos WHERE nota_id = ? AND tipo = ?`, p.NotaID, p.Tipo).Scan(&anterior)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		if _, err := tx.ExecContext(ctx, `INSERT INTO eventos (nota_id, tipo, estado, motivo, justificativa, origem,
			usuario, criado_em, atualizado_em) VALUES (?, ?, 'enviando', ?, ?, ?, ?, ?, ?)`,
			p.NotaID, p.Tipo, p.Motivo, p.Justificativa, p.Origem, p.Usuario, agora, agora); err != nil {
			return nil, "", err
		}
	case err != nil:
		return nil, "", err
	case anterior == string(EventoEnviando):
		return nil, "", ErrCancelamentoEmAndamento
	case anterior == string(EventoRegistrado):
		return nil, "", ErrJaCancelada
	default: // rejeitado ou incerto: tenta de novo, com os dados novos
		res, err := tx.ExecContext(ctx, `UPDATE eventos SET estado = 'enviando', motivo = ?, justificativa = ?,
			origem = ?, usuario = ?, mensagem = '', versao = versao + 1, atualizado_em = ?
			WHERE nota_id = ? AND tipo = ? AND estado = ?`,
			p.Motivo, p.Justificativa, p.Origem, p.Usuario, agora, p.NotaID, p.Tipo, anterior)
		if err != nil {
			return nil, "", err
		}
		if k, _ := res.RowsAffected(); k != 1 {
			return nil, "", ErrCancelamentoEmAndamento
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, "", err
	}
	ev, err := s.EventoDaNota(ctx, p.NotaID, p.Tipo)
	return ev, EstadoEvento(anterior), err
}

// GravarPedidoEvento guarda o pedido assinado (antes de enviar).
func (s *Store) GravarPedidoEvento(ctx context.Context, eventoID int64, idPedido string, xml []byte) error {
	_, err := s.db.ExecContext(ctx, `UPDATE eventos SET id_pedido = ?, xml_pedido = ?, atualizado_em = ?
		WHERE id = ? AND estado = 'enviando'`, idPedido, xml, agoraTexto(s), eventoID)
	return err
}

// ConcluirEvento grava o resultado do envio (só sai de "enviando").
func (s *Store) ConcluirEvento(ctx context.Context, eventoID int64, estado EstadoEvento, xmlEvento []byte, mensagem string) error {
	res, err := s.db.ExecContext(ctx, `UPDATE eventos SET estado = ?, xml_evento = coalesce(?, xml_evento),
		mensagem = ?, versao = versao + 1, atualizado_em = ? WHERE id = ? AND estado = 'enviando'`,
		string(estado), xmlEvento, mensagem, agoraTexto(s), eventoID)
	if err != nil {
		return err
	}
	if k, _ := res.RowsAffected(); k != 1 {
		return ErrEstadoMudou
	}
	return nil
}

// EventoDaNota devolve o evento do tipo (ou nil se não houver).
func (s *Store) EventoDaNota(ctx context.Context, notaID int64, tipo string) (*Evento, error) {
	var (
		e                Evento
		estado, cri, atu string
	)
	err := s.db.QueryRowContext(ctx, `SELECT id, nota_id, tipo, estado, motivo, justificativa, origem, id_pedido,
		xml_pedido, xml_evento, mensagem, usuario, criado_em, atualizado_em FROM eventos WHERE nota_id = ? AND tipo = ?`,
		notaID, tipo).Scan(&e.ID, &e.NotaID, &e.Tipo, &estado, &e.Motivo, &e.Justificativa, &e.Origem, &e.IDPedido,
		&e.XMLPedido, &e.XMLEvento, &e.Mensagem, &e.Usuario, &cri, &atu)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	e.Estado = EstadoEvento(estado)
	e.CriadoEm, _ = time.Parse(time.RFC3339Nano, cri)
	e.AtualizadoEm, _ = time.Parse(time.RFC3339Nano, atu)
	return &e, nil
}

// RecuperarEventos: ao abrir o app, evento que estava "enviando" vira "incerto".
func (s *Store) RecuperarEventos(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `UPDATE eventos SET estado = 'incerto', versao = versao + 1, atualizado_em = ?
		WHERE estado = 'enviando'`, agoraTexto(s))
	return err
}

// Auditar grava no registro de uso (só inclusão), sem pessoa da equipe
// identificada (rotinas automáticas, usuário do sistema).
func (s *Store) Auditar(ctx context.Context, usuario, acao string, clienteID, notaID int64, detalhe string) error {
	return s.AuditarPessoa(ctx, 0, usuario, acao, clienteID, notaID, detalhe)
}

// AuditarPessoa grava no registro de uso com a pessoa da equipe que agiu.
func (s *Store) AuditarPessoa(ctx context.Context, usuarioID int64, usuario, acao string, clienteID, notaID int64, detalhe string) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO auditoria (quando, usuario, usuario_id, acao, cliente_id, nota_id, detalhe)
		VALUES (?, ?, ?, ?, ?, ?, ?)`, agoraTexto(s), usuario, nulo(usuarioID), acao, nulo(clienteID), nulo(notaID), detalhe)
	return err
}

// RegistroUso é uma linha do registro de uso.
type RegistroUso struct {
	Quando  time.Time
	Usuario string
	Acao    string
	Detalhe string
}

// RegistrosDaNota em ordem cronológica.
func (s *Store) RegistrosDaNota(ctx context.Context, notaID int64) ([]RegistroUso, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT quando, usuario, acao, detalhe FROM auditoria
		WHERE nota_id = ? ORDER BY quando, id`, notaID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var lista []RegistroUso
	for rows.Next() {
		var (
			r      RegistroUso
			quando string
		)
		if err := rows.Scan(&quando, &r.Usuario, &r.Acao, &r.Detalhe); err != nil {
			return nil, err
		}
		r.Quando, _ = time.Parse(time.RFC3339Nano, quando)
		lista = append(lista, r)
	}
	return lista, rows.Err()
}

// FiltroHistorico das notas emitidas.
type FiltroHistorico struct {
	ClienteID int64
	// Mes: competência "AAAA-MM" (vazio = todos).
	Mes string
	// Situacao: "emitida" (ativas), "cancelada" ou "" (todas).
	Situacao string
	// Tomador: parte do nome ou do CPF/CNPJ.
	Tomador string
}

// ItemHistorico é uma nota emitida com o andamento do cancelamento.
type ItemHistorico struct {
	NotaComDPS
	RazaoSocial        string
	EmitidaEm          time.Time
	EstadoCancelamento EstadoEvento // "" se nunca pediram
}

// ListarHistorico devolve as notas emitidas (e as canceladas), mais recentes primeiro.
func (s *Store) ListarHistorico(ctx context.Context, f FiltroHistorico) ([]ItemHistorico, error) {
	cond := []string{"n.estado = 'emitida'"}
	var args []any
	if f.ClienteID != 0 {
		cond = append(cond, "n.cliente_id = ?")
		args = append(args, f.ClienteID)
	}
	if f.Mes != "" {
		cond = append(cond, "substr(n.data_servico, 1, 7) = ?")
		args = append(args, f.Mes)
	}
	switch f.Situacao {
	case "cancelada":
		cond = append(cond, "coalesce(e.estado, '') = 'registrado'")
	case "emitida":
		cond = append(cond, "coalesce(e.estado, '') <> 'registrado'")
	}
	if t := strings.TrimSpace(f.Tomador); t != "" {
		cond = append(cond, "(n.tomador_nome LIKE ? OR n.tomador_doc LIKE ?)")
		args = append(args, "%"+t+"%", "%"+strings.Map(soDigitoOuLetra, t)+"%")
	}
	q := `SELECT ` + colunasNota + `, c.razao_social, coalesce(n.emitida_em, n.atualizado_em), coalesce(e.estado, '')
		FROM notas n
		JOIN clientes c ON c.id = n.cliente_id
		LEFT JOIN dps d ON d.id = n.dps_id
		LEFT JOIN eventos e ON e.nota_id = n.id AND e.tipo = '101101'
		WHERE ` + strings.Join(cond, " AND ") + `
		ORDER BY coalesce(n.emitida_em, n.atualizado_em) DESC, n.id DESC LIMIT 5000`
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var lista []ItemHistorico
	for rows.Next() {
		var (
			it                 ItemHistorico
			data, alertas, cri string
			valor              int64
			estado, dpsEstado  string
			emitidaEm, canc    string
		)
		if err := rows.Scan(&it.ID, &it.ClienteID, &data, &valor, &it.ServicoID, &it.Descricao, &it.TomadorDoc,
			&it.TomadorNome, &it.TomadorEmail, &it.ProfissionalCNPJ, &it.Origem, &it.ImportacaoID, &it.Linha, &alertas, &estado,
			&it.DPSID, &it.Mensagem, &cri, &it.Tentativas, &dpsEstado, &it.DPSNumero, &it.ChaveAcesso,
			&it.RazaoSocial, &emitidaEm, &canc); err != nil {
			return nil, err
		}
		it.DataServico, _ = time.ParseInLocation(formatoDia, data, dps.FusoBrasilia)
		it.Valor = dps.Centavos(valor)
		it.Estado = notas.Estado(estado)
		it.DPSEstado = Estado(dpsEstado)
		it.EmitidaEm, _ = time.Parse(time.RFC3339Nano, emitidaEm)
		it.EstadoCancelamento = EstadoEvento(canc)
		lista = append(lista, it)
	}
	return lista, rows.Err()
}

// NFSeDaNota devolve o XML da NFS-e autorizada e o XML da DPS enviada.
func (s *Store) NFSeDaNota(ctx context.Context, notaID int64) (nfse, dpsXML []byte, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT d.nfse_xml, d.xml_assinado FROM notas n JOIN dps d ON d.id = n.dps_id
		WHERE n.id = ?`, notaID).Scan(&nfse, &dpsXML)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil, fmt.Errorf("a nota ainda não tem DPS")
	}
	return nfse, dpsXML, err
}

func soDigitoOuLetra(r rune) rune {
	if (r >= '0' && r <= '9') || (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') {
		return r
	}
	return -1
}
