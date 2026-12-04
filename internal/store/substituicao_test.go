package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/ambiente"
	"github.com/leandrodaf/nfse-emissor/internal/notas"
)

// substitutaDe: rascunho que substitui a nota original (dados fictícios).
func substitutaDe(cli, original int64) *notas.Nota {
	n := notaDe(cli, 3, 9000)
	n.TomadorDoc, n.TomadorNome = "52998224725", "Maria"
	n.SubstituiNotaID, n.SubstMotivo, n.SubstJustificativa, n.SubstOrigem = original, "05",
		"O cliente pediu para corrigir o valor", "cliente"
	return n
}

// ligarDPS dá à nota uma DPS de produção com o número igual ao id da nota.
func ligarDPS(t *testing.T, s *Store, id int64) {
	t.Helper()
	ctx := context.Background()
	dpsID := fmt.Sprintf("DPS351380121122233300018100001%015d", id)
	if _, err := s.db.ExecContext(ctx, `INSERT INTO dps (id, ambiente, cnpj, municipio, serie, numero, estado, xml_assinado,
		chave_acesso, criado_em, atualizado_em) VALUES (?, 1, '11222333000181', '3513801', 1, ?, 'emitida', x'00', ?, '', '')`,
		dpsID, id, fmt.Sprintf("3513801211222333000181%028d", id)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE notas SET dps_id = ? WHERE id = ?`, dpsID, id); err != nil {
		t.Fatal(err)
	}
}

// O evento 105102 da original só é gravado quando a substituta vira emitida,
// na mesma transação; a original sai dos totais e do histórico de ativas.
func TestSubstituicaoRegistraEventoSoQuandoEmitida(t *testing.T) {
	s, cli := comCliente(t)
	ctx := context.Background()
	quando := time.Date(2026, 11, 5, 12, 0, 0, 0, time.UTC)
	orig := notaEm(t, s, cli, quando, true)  // R$ 85,00
	outra := notaEm(t, s, cli, quando, true) // R$ 85,00

	// Um cancelamento recusado não impede a substituição (e, depois, não
	// pode duplicar a linha da nota no histórico).
	ev, _, err := s.IniciarEvento(ctx, PedidoEvento{NotaID: orig, Tipo: TipoCancelamento, Motivo: "1",
		Justificativa: "Valor digitado errado", Origem: "escritorio", Usuario: "ana"})
	if err != nil {
		t.Fatal(err)
	}
	_ = s.ConcluirEvento(ctx, ev.ID, EventoRejeitado, nil, "prazo excedido")

	// Recusas.
	rasc := notaDe(cli, 4, 100)
	_ = s.SalvarNota(ctx, rasc)
	if err := s.CriarSubstituta(ctx, substitutaDe(cli, rasc.ID), "ana"); !errors.Is(err, ErrSubstNaoEmitida) {
		t.Fatalf("rascunho não é substituído: %v", err)
	}
	incompleta := substitutaDe(cli, orig)
	incompleta.SubstOrigem = ""
	if err := s.CriarSubstituta(ctx, incompleta, "ana"); !errors.Is(err, ErrSubstituicaoIncompleta) {
		t.Fatalf("sem origem: %v", err)
	}
	if err := s.CriarSubstituta(ctx, substitutaDe(cli, 9999), "ana"); !errors.Is(err, ErrNotaNaoEncontrada) {
		t.Fatalf("original inexistente: %v", err)
	}

	sub := substitutaDe(cli, orig)
	if err := s.CriarSubstituta(ctx, sub, "ana"); err != nil || sub.ID == 0 || sub.Estado != notas.Rascunho {
		t.Fatalf("criar: %+v %v", sub, err)
	}
	if err := s.CriarSubstituta(ctx, substitutaDe(cli, orig), "bia"); !errors.Is(err, ErrSubstitutaPendente) {
		t.Fatalf("segunda substituta: %v", err)
	}
	if _, _, err := s.IniciarEvento(ctx, PedidoEvento{NotaID: orig, Tipo: TipoCancelamento, Motivo: "1",
		Justificativa: "Valor digitado errado", Origem: "cliente", Usuario: "ana"}); !errors.Is(err, ErrCancelarComSubstituta) {
		t.Fatalf("cancelar com substituta pendente: %v", err)
	}
	lida, err := s.BuscarNota(ctx, sub.ID)
	if err != nil || lida.SubstituiNotaID != orig || lida.SubstMotivo != "05" || lida.SubstOrigem != "cliente" ||
		lida.SubstJustificativa != "O cliente pediu para corrigir o valor" {
		t.Fatalf("vínculo lido: %+v %v", lida, err)
	}
	if achada, _ := s.SubstitutaDaNota(ctx, orig); achada == nil || achada.ID != sub.ID {
		t.Fatalf("substituta da nota: %+v", achada)
	}
	if achada, _ := s.SubstitutaDaNota(ctx, outra); achada != nil {
		t.Fatal("nota sem substituta")
	}
	// Editar o rascunho mantém o vínculo.
	sub.Valor = 9500
	if err := s.SalvarNota(ctx, sub); err != nil {
		t.Fatal(err)
	}

	semEvento := func(etapa string) {
		t.Helper()
		if e, err := s.EventoDaNota(ctx, orig, TipoCancelamentoSubstituicao); err != nil || e != nil {
			t.Fatalf("%s: o evento 105102 só existe depois da emissão: %+v %v", etapa, e, err)
		}
	}
	// Atenção e rejeição (volta ao rascunho) não cancelam a original.
	_, _ = s.Enfileirar(ctx, cli, []int64{sub.ID})
	if err := s.FinalizarNota(ctx, sub.ID, notas.Atencao, "sem resposta"); err != nil {
		t.Fatal(err)
	}
	semEvento("atenção")
	_, _ = s.Enfileirar(ctx, cli, []int64{sub.ID})
	if err := s.FinalizarNota(ctx, sub.ID, notas.Rascunho, "rejeitada"); err != nil {
		t.Fatal(err)
	}
	semEvento("rejeitada")

	// Fora de rascunho, o vínculo não muda.
	_, _ = s.Enfileirar(ctx, cli, []int64{sub.ID})
	if _, err := s.db.ExecContext(ctx, `UPDATE notas SET subst_motivo = '01' WHERE id = ?`, sub.ID); err == nil {
		t.Fatal("vínculo de substituição mudou na fila")
	}

	ligarDPS(t, s, sub.ID)
	if err := s.FinalizarNota(ctx, sub.ID, notas.Emitida, "Emitida"); err != nil {
		t.Fatal(err)
	}
	ev, err = s.EventoDaNota(ctx, orig, TipoCancelamentoSubstituicao)
	if err != nil || ev == nil || ev.Estado != EventoRegistrado || ev.Motivo != "05" || ev.Origem != "cliente" ||
		ev.Usuario != "ana" || ev.Justificativa != "O cliente pediu para corrigir o valor" ||
		!strings.Contains(ev.Mensagem, fmt.Sprintf("nº %d", sub.ID)) {
		t.Fatalf("evento 105102: %+v %v", ev, err)
	}
	if c, _ := s.CancelamentoDaNota(ctx, orig); c == nil || c.Tipo != TipoCancelamentoSubstituicao {
		t.Fatalf("cancelamento da nota: %+v", c)
	}
	if c, _ := s.CancelamentoDaNota(ctx, outra); c != nil {
		t.Fatalf("nota sem cancelamento: %+v", c)
	}
	regs, _ := s.RegistrosDaNota(ctx, orig)
	if len(regs) == 0 || regs[len(regs)-1].Acao != "Nota cancelada por substituição" {
		t.Fatalf("registro de uso da original: %+v", regs)
	}
	// Idempotente: registrar de novo não duplica nem falha.
	tx, _ := s.db.BeginTx(ctx, nil)
	if err := registrarSubstituicao(ctx, tx, sub.ID, agoraTexto(s)); err != nil {
		t.Fatal(err)
	}
	_ = tx.Commit()
	if regs2, _ := s.RegistrosDaNota(ctx, orig); len(regs2) != len(regs) {
		t.Fatal("registro de uso duplicado")
	}

	// Depois de substituída: nem nova substituta nem cancelamento.
	if err := s.CriarSubstituta(ctx, substitutaDe(cli, orig), "ana"); !errors.Is(err, ErrJaSubstituida) {
		t.Fatalf("substituir de novo: %v", err)
	}
	if _, _, err := s.IniciarEvento(ctx, PedidoEvento{NotaID: orig, Tipo: TipoCancelamento, Motivo: "1",
		Justificativa: "Valor digitado errado", Origem: "cliente", Usuario: "ana"}); !errors.Is(err, ErrJaSubstituida) {
		t.Fatalf("cancelar substituída: %v", err)
	}

	// Totais sem a original: outra (85,00) + substituta (95,00).
	if got, err := s.FaturadoNoAno(ctx, cli, 2026, ambiente.Producao); err != nil || got != 18000 {
		t.Fatalf("faturado: %d %v", got, err)
	}
	hist, err := s.ListarHistorico(ctx, FiltroHistorico{ClienteID: cli})
	if err != nil || len(hist) != 3 {
		t.Fatalf("histórico (uma linha por nota): %d %v", len(hist), err)
	}
	for _, it := range hist {
		switch it.ID {
		case orig:
			if !it.Substituida() || it.NumeroSubstituta != sub.ID || it.NumeroSubstituida != 0 {
				t.Fatalf("original: %+v", it)
			}
		case sub.ID:
			if it.Substituida() || it.EstadoCancelamento != "" || it.NumeroSubstituida != orig {
				t.Fatalf("substituta: %+v", it)
			}
		}
	}
	if c, _ := s.ListarHistorico(ctx, FiltroHistorico{Situacao: "cancelada"}); len(c) != 1 || c[0].ID != orig {
		t.Fatalf("canceladas: %+v", c)
	}
	if c, _ := s.ListarHistorico(ctx, FiltroHistorico{Situacao: "emitida"}); len(c) != 2 {
		t.Fatalf("ativas: %+v", c)
	}
	mes, err := s.NotasDoMes(ctx, cli, "2026-11")
	if err != nil {
		t.Fatal(err)
	}
	canceladas := 0
	for _, n := range mes {
		if n.Cancelada {
			canceladas++
			if n.ID != orig || n.OrigemCancelamento != "cliente" {
				t.Fatalf("honorário: %+v", n)
			}
		}
	}
	if canceladas != 1 {
		t.Fatalf("honorário: %d canceladas", canceladas)
	}
}

// Original cancelada ou com cancelamento em andamento não é substituída.
func TestSubstituicaoRecusaOriginalCancelada(t *testing.T) {
	s, cli := comCliente(t)
	ctx := context.Background()
	a := notaEmitida(t, s, cli, 3, "Maria")
	b := notaEmitida(t, s, cli, 4, "João")
	cancelar(t, s, a, "cliente")
	if err := s.CriarSubstituta(ctx, substitutaDe(cli, a), "ana"); !errors.Is(err, ErrSubstCancelada) {
		t.Fatalf("cancelada: %v", err)
	}
	if _, _, err := s.IniciarEvento(ctx, PedidoEvento{NotaID: b, Tipo: TipoCancelamento, Motivo: "1",
		Justificativa: "Valor digitado errado", Origem: "cliente", Usuario: "ana"}); err != nil {
		t.Fatal(err)
	}
	if err := s.CriarSubstituta(ctx, substitutaDe(cli, b), "ana"); !errors.Is(err, ErrSubstCancelando) {
		t.Fatalf("cancelamento em andamento: %v", err)
	}
}
