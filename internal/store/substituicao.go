package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/leandrodaf/nfse-emissor/internal/notas"
)

// Erros da substituição de nota.
var (
	ErrSubstNaoEmitida        = errors.New("só nota emitida pode ser substituída")
	ErrSubstCancelada         = errors.New("esta nota está cancelada: não dá para substituí-la")
	ErrSubstCancelando        = errors.New("há um cancelamento desta nota em andamento: espere a resposta do governo antes de substituí-la")
	ErrJaSubstituida          = errors.New("esta nota já foi substituída (o governo já a cancelou)")
	ErrSubstitutaPendente     = errors.New("esta nota já tem uma substituta em andamento (em rascunho, na fila ou esperando atenção)")
	ErrSubstOutroCliente      = errors.New("a substituta tem de ser do mesmo cliente da nota substituída")
	ErrSubstSemNotaOriginal   = errors.New("informe a nota que será substituída")
	ErrSubstituicaoIncompleta = errors.New("informe o motivo, a justificativa e quem originou a substituição")
)

// conferirSubstituivel: a nota original pode ganhar uma substituta agora?
// (emitida, não cancelada, sem cancelamento em andamento, nunca substituída e
// sem outra substituta pendente). Roda dentro da transação de quem chama.
func conferirSubstituivel(ctx context.Context, q interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}, originalID int64) (clienteID int64, err error) {
	var estado string
	err = q.QueryRowContext(ctx, `SELECT cliente_id, estado FROM notas WHERE id = ?`, originalID).Scan(&clienteID, &estado)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrNotaNaoEncontrada
	}
	if err != nil {
		return 0, err
	}
	if estado != string(notas.Emitida) {
		return 0, ErrSubstNaoEmitida
	}
	var tipo, estadoEv string
	err = q.QueryRowContext(ctx, `SELECT e.tipo, e.estado FROM notas n JOIN eventos e ON e.id = `+eventoQueCancela+`
		WHERE n.id = ?`, originalID).Scan(&tipo, &estadoEv)
	switch {
	case errors.Is(err, sql.ErrNoRows):
	case err != nil:
		return 0, err
	case tipo == TipoCancelamentoSubstituicao && estadoEv == string(EventoRegistrado):
		return 0, ErrJaSubstituida
	case estadoEv == string(EventoRegistrado):
		return 0, ErrSubstCancelada
	case estadoEv == string(EventoEnviando) || estadoEv == string(EventoIncerto):
		return 0, ErrSubstCancelando
	}
	var substituta string
	err = q.QueryRowContext(ctx, `SELECT estado FROM notas WHERE substitui_nota_id = ?`, originalID).Scan(&substituta)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return clienteID, nil
	case err != nil:
		return 0, err
	case substituta == string(notas.Emitida):
		return 0, ErrJaSubstituida
	default:
		return 0, ErrSubstitutaPendente
	}
}

// CriarSubstituta grava o rascunho n, que substitui a nota emitida
// n.SubstituiNotaID, conferindo na mesma transação que a original ainda pode
// ser substituída. usuario é quem pediu (vai no evento 105102 da original).
func (s *Store) CriarSubstituta(ctx context.Context, n *notas.Nota, usuario string) error {
	if n.SubstituiNotaID == 0 {
		return ErrSubstSemNotaOriginal
	}
	if n.SubstMotivo == "" || n.SubstJustificativa == "" || (n.SubstOrigem != "cliente" && n.SubstOrigem != "escritorio") {
		return ErrSubstituicaoIncompleta
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	clienteID, err := conferirSubstituivel(ctx, tx, n.SubstituiNotaID)
	if err != nil {
		return err
	}
	if clienteID != n.ClienteID {
		return ErrSubstOutroCliente
	}
	alertas, err := json.Marshal(orVazio(n.AlertasImportacao))
	if err != nil {
		return err
	}
	if err := inserirNota(ctx, tx, n, string(alertas), usuario, agoraTexto(s)); err != nil {
		// Dois pedidos ao mesmo tempo: o índice único segura o segundo.
		if strings.Contains(err.Error(), "substitui_nota_id") {
			return ErrSubstitutaPendente
		}
		return err
	}
	return tx.Commit()
}

// SubstitutaDaNota devolve a nota que substitui (ou vai substituir) a nota
// originalID, em qualquer estado (nil se não há).
func (s *Store) SubstitutaDaNota(ctx context.Context, originalID int64) (*NotaComDPS, error) {
	r, err := lerNota(s.db.QueryRowContext(ctx, `SELECT `+colunasNota+` FROM notas n
		LEFT JOIN dps d ON d.id = n.dps_id WHERE n.substitui_nota_id = ?`, originalID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("substituta da nota: %w", err)
	}
	return r, nil
}
