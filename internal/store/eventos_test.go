package store

import (
	"context"
	"errors"
	"testing"

	"github.com/leandrodaf/nfse-emissor/internal/notas"
)

func notaEmitida(t *testing.T, s *Store, cli int64, dia int, nome string) int64 {
	t.Helper()
	ctx := context.Background()
	n := notaDe(cli, dia, 8500)
	n.TomadorDoc, n.TomadorNome = "52998224725", nome
	if err := s.SalvarNota(ctx, n); err != nil {
		t.Fatal(err)
	}
	_, _ = s.Enfileirar(ctx, cli, []int64{n.ID})
	if err := s.FinalizarNota(ctx, n.ID, notas.Emitida, ""); err != nil {
		t.Fatal(err)
	}
	return n.ID
}

func TestCancelamentoTravaEReenvio(t *testing.T) {
	s, cli := comCliente(t)
	ctx := context.Background()
	rasc := notaDe(cli, 2, 100)
	_ = s.SalvarNota(ctx, rasc)
	p := PedidoEvento{NotaID: rasc.ID, Tipo: "101101", Motivo: "1", Justificativa: "Valor digitado errado", Origem: "escritorio", Usuario: "ana"}
	if _, _, err := s.IniciarEvento(ctx, p); !errors.Is(err, ErrNotaNaoEmitida) {
		t.Fatalf("rascunho não cancela: %v", err)
	}

	id := notaEmitida(t, s, cli, 3, "Maria")
	p.NotaID = id
	ev, anterior, err := s.IniciarEvento(ctx, p)
	if err != nil || anterior != "" || ev.Estado != EventoEnviando {
		t.Fatalf("primeiro pedido: %+v %q %v", ev, anterior, err)
	}
	// Clique duplo / outra janela: recusado enquanto envia.
	if _, _, err := s.IniciarEvento(ctx, p); !errors.Is(err, ErrCancelamentoEmAndamento) {
		t.Fatalf("em dobro: %v", err)
	}
	_ = s.GravarPedidoEvento(ctx, ev.ID, "PRE123", []byte("<pedido/>"))
	_ = s.ConcluirEvento(ctx, ev.ID, EventoRejeitado, nil, "prazo excedido")
	// Rejeitado: pode tentar de novo, com dados novos.
	p.Justificativa = "Serviço não foi prestado ao cliente"
	ev, anterior, err = s.IniciarEvento(ctx, p)
	if err != nil || anterior != EventoRejeitado || ev.Justificativa != p.Justificativa || ev.Mensagem != "" {
		t.Fatalf("depois de rejeitado: %+v %q %v", ev, anterior, err)
	}
	_ = s.ConcluirEvento(ctx, ev.ID, EventoIncerto, nil, "sem resposta")
	_, anterior, _ = s.IniciarEvento(ctx, p)
	if anterior != EventoIncerto {
		t.Fatalf("depois de incerto o chamador precisa saber: %q", anterior)
	}
	// App fechou no meio: vira incerto ao abrir.
	_ = s.RecuperarEventos(ctx)
	ev, _ = s.EventoDaNota(ctx, id, "101101")
	if ev.Estado != EventoIncerto {
		t.Fatalf("recuperar: %s", ev.Estado)
	}
	_, _, _ = s.IniciarEvento(ctx, p)
	if err := s.ConcluirEvento(ctx, ev.ID, EventoRegistrado, []byte("<evento/>"), ""); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.IniciarEvento(ctx, p); !errors.Is(err, ErrJaCancelada) {
		t.Fatalf("já cancelada: %v", err)
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE eventos SET estado = 'rejeitado' WHERE id = ?`, ev.ID); err == nil {
		t.Fatal("evento registrado não pode mudar")
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM eventos`); err == nil {
		t.Fatal("evento não pode ser apagado")
	}
}

func TestHistoricoFiltrosEAuditoria(t *testing.T) {
	s, cli := comCliente(t)
	ctx := context.Background()
	a := notaEmitida(t, s, cli, 3, "Maria Souza")
	b := notaEmitida(t, s, cli, 4, "João Lima")
	ev, _, _ := s.IniciarEvento(ctx, PedidoEvento{NotaID: b, Tipo: "101101", Motivo: "2", Justificativa: "Serviço não prestado ao cliente", Origem: "cliente", Usuario: "ana"})
	_ = s.ConcluirEvento(ctx, ev.ID, EventoRegistrado, nil, "")

	todas, err := s.ListarHistorico(ctx, FiltroHistorico{ClienteID: cli, Mes: "2026-11"})
	if err != nil || len(todas) != 2 || todas[0].ID != b || todas[0].EmitidaEm.IsZero() || todas[0].RazaoSocial != "Salão da Ana" {
		t.Fatalf("histórico: %+v %v", todas, err)
	}
	if c, _ := s.ListarHistorico(ctx, FiltroHistorico{Situacao: "cancelada"}); len(c) != 1 || c[0].EstadoCancelamento != EventoRegistrado {
		t.Fatalf("canceladas: %+v", c)
	}
	if c, _ := s.ListarHistorico(ctx, FiltroHistorico{Situacao: "emitida"}); len(c) != 1 || c[0].ID != a {
		t.Fatalf("ativas: %+v", c)
	}
	if c, _ := s.ListarHistorico(ctx, FiltroHistorico{Tomador: "souza"}); len(c) != 1 {
		t.Fatalf("por nome: %+v", c)
	}
	if c, _ := s.ListarHistorico(ctx, FiltroHistorico{Tomador: "529.982"}); len(c) != 2 {
		t.Fatalf("por CPF com pontuação: %d", len(c))
	}
	if c, _ := s.ListarHistorico(ctx, FiltroHistorico{Mes: "2026-10"}); len(c) != 0 {
		t.Fatal("outro mês")
	}

	_ = s.Auditar(ctx, "ana", "Cancelamento solicitado", cli, b, "motivo 2")
	_ = s.Auditar(ctx, "sistema", "Cancelamento registrado", cli, b, "")
	r, _ := s.RegistrosDaNota(ctx, b)
	if len(r) != 2 || r[0].Acao != "Cancelamento solicitado" {
		t.Fatalf("registro de uso: %+v", r)
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM auditoria`); err == nil {
		t.Fatal("registro de uso não pode ser apagado")
	}
}
