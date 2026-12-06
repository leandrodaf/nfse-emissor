package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/ambiente"
	"github.com/leandrodaf/nfse-emissor/internal/notas"
)

// Erros do cancelamento.
var (
	ErrCancelamentoEmAndamento = errors.New("já existe um cancelamento desta nota em andamento")
	ErrJaCancelada             = errors.New("esta nota já está cancelada")
	ErrNotaNaoEmitida          = errors.New("só nota emitida pode ser cancelada")
	ErrCancelarComSubstituta   = errors.New("esta nota tem uma substituta em andamento (em rascunho, na fila ou esperando atenção): " +
		"quando a substituta for emitida, o governo cancela esta sozinho. Para cancelar esta nota, apague antes o rascunho da substituta")
)

// Tipos de evento que tiram a nota dos totais (a nota deixa de valer).
const (
	// TipoCancelamento: cancelamento pedido pelo app (101101).
	TipoCancelamento = "101101"
	// TipoCancelamentoSubstituicao: cancelamento por substituição (105102),
	// feito pelo próprio governo quando a nota substituta é emitida.
	TipoCancelamentoSubstituicao = "105102"
)

// eventoQueCancela escolhe, para a nota "n" da consulta, UM evento de
// cancelamento (101101 ou 105102): o registrado, se houver; senão o
// cancelamento comum. Use em "LEFT JOIN eventos e ON e.id = "+eventoQueCancela,
// que nunca duplica a linha da nota.
const eventoQueCancela = `(SELECT ec.id FROM eventos ec WHERE ec.nota_id = n.id
	AND ec.tipo IN ('` + TipoCancelamento + `', '` + TipoCancelamentoSubstituicao + `')
	ORDER BY ec.estado = 'registrado' DESC, ec.tipo LIMIT 1)`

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
	if p.Tipo == TipoCancelamento {
		// Nota substituída já foi cancelada pelo governo; com substituta a
		// caminho, cancelar agora faria a substituta ser recusada.
		var substituta string
		err := tx.QueryRowContext(ctx, `SELECT estado FROM notas WHERE substitui_nota_id = ?`, p.NotaID).Scan(&substituta)
		switch {
		case errors.Is(err, sql.ErrNoRows):
		case err != nil:
			return nil, "", err
		case substituta == string(notas.Emitida):
			return nil, "", ErrJaSubstituida
		default:
			return nil, "", ErrCancelarComSubstituta
		}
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

// CancelamentoDaNota devolve o evento que cancela a nota: o cancelamento por
// substituição (105102) ou o cancelamento comum (101101), preferindo o
// registrado (nil se não há nenhum).
func (s *Store) CancelamentoDaNota(ctx context.Context, notaID int64) (*Evento, error) {
	var tipo string
	err := s.db.QueryRowContext(ctx, `SELECT e.tipo FROM notas n JOIN eventos e ON e.id = `+eventoQueCancela+`
		WHERE n.id = ?`, notaID).Scan(&tipo)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return s.EventoDaNota(ctx, notaID, tipo)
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
	// Ano da competência (data do serviço); 0 = todos.
	Ano int
	// Ambiente da DPS; 0 = todos.
	Ambiente ambiente.Ambiente
}

// ItemHistorico é uma nota emitida com o andamento do cancelamento.
type ItemHistorico struct {
	NotaComDPS
	RazaoSocial        string
	EmitidaEm          time.Time
	EstadoCancelamento EstadoEvento // "" se nunca pediram
	// TipoEvento do cancelamento: TipoCancelamento ou
	// TipoCancelamentoSubstituicao ("" se não há).
	TipoEvento string
	// NumeroSubstituida: o número (DPS) da nota que esta substitui (0 = nenhuma).
	NumeroSubstituida int64
	// NumeroSubstituta: o número da nota que substituiu esta (0 = nenhuma ou
	// ainda não numerada).
	NumeroSubstituta int64
}

// Substituida diz se a nota foi cancelada por substituição.
func (it ItemHistorico) Substituida() bool {
	return it.EstadoCancelamento == EventoRegistrado && it.TipoEvento == TipoCancelamentoSubstituicao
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
	if f.Ano != 0 {
		cond = append(cond, "substr(n.data_servico, 1, 4) = ?")
		args = append(args, fmt.Sprintf("%04d", f.Ano))
	}
	if f.Ambiente != 0 {
		cond = append(cond, "d.ambiente = ?")
		args = append(args, int(f.Ambiente))
	}
	if t := strings.TrimSpace(f.Tomador); t != "" {
		cond = append(cond, "(n.tomador_nome LIKE ? OR n.tomador_doc LIKE ?)")
		args = append(args, "%"+t+"%", "%"+strings.Map(soDigitoOuLetra, t)+"%")
	}
	q := `SELECT ` + colunasNota + `, c.razao_social, coalesce(n.emitida_em, n.atualizado_em), coalesce(e.estado, ''),
			coalesce(e.tipo, ''), coalesce(od.numero, 0), coalesce(sd.numero, 0)
		FROM notas n
		JOIN clientes c ON c.id = n.cliente_id
		LEFT JOIN dps d ON d.id = n.dps_id
		LEFT JOIN eventos e ON e.id = ` + eventoQueCancela + `
		LEFT JOIN notas o ON o.id = n.substitui_nota_id
		LEFT JOIN dps od ON od.id = o.dps_id
		LEFT JOIN notas sn ON sn.substitui_nota_id = n.id
		LEFT JOIN dps sd ON sd.id = sn.dps_id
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
			it              ItemHistorico
			emitidaEm, canc string
		)
		r, err := lerNota(rows, &it.RazaoSocial, &emitidaEm, &canc, &it.TipoEvento, &it.NumeroSubstituida, &it.NumeroSubstituta)
		if err != nil {
			return nil, err
		}
		it.NotaComDPS = *r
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
