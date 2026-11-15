package store

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/honorario"
)

// notaEm cria uma nota emitida no horário dado; producao decide o ambiente da DPS.
func notaEm(t *testing.T, s *Store, cli int64, quando time.Time, producao bool) int64 {
	t.Helper()
	s.agora = func() time.Time { return quando }
	defer func() { s.agora = time.Now }()
	id := notaEmitida(t, s, cli, 3, "Maria")
	amb := 2
	if producao {
		amb = 1
	}
	dpsID := fmt.Sprintf("DPS351380121122233300018100001%015d", id)
	ctx := context.Background()
	if _, err := s.db.ExecContext(ctx, `INSERT INTO dps (id, ambiente, cnpj, municipio, serie, numero, estado, xml_assinado, criado_em, atualizado_em)
		VALUES (?, ?, '11222333000181', '3513801', 1, ?, 'emitida', x'00', '', '')`, dpsID, amb, id); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE notas SET dps_id = ? WHERE id = ?`, dpsID, id); err != nil {
		t.Fatal(err)
	}
	return id
}

func cancelar(t *testing.T, s *Store, notaID int64, origem string) {
	t.Helper()
	ctx := context.Background()
	ev, _, err := s.IniciarEvento(ctx, PedidoEvento{NotaID: notaID, Tipo: "101101", Motivo: "1",
		Justificativa: "Valor digitado errado", Origem: origem, Usuario: "ana"})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.ConcluirEvento(ctx, ev.ID, EventoRegistrado, []byte("<e/>"), ""); err != nil {
		t.Fatal(err)
	}
}

func TestPlanosComVigencia(t *testing.T) {
	s, cli := comCliente(t)
	ctx := context.Background()
	p := honorario.Plano{Vigencia: "2026-10", ValorAte: 500, Limite: 30, ValorAcima: 300, CanceladasContam: true}
	if err := s.SalvarPlano(ctx, cli, p); err != nil {
		t.Fatal(err)
	}
	p.ValorAte = 600 // mesma vigência: troca
	_ = s.SalvarPlano(ctx, cli, p)
	_ = s.SalvarPlano(ctx, cli, honorario.Plano{Vigencia: "2027-01", ValorAte: 700, Limite: 30})
	l, err := s.PlanosDoCliente(ctx, cli)
	if err != nil || len(l) != 2 || l[0].Vigencia != "2027-01" || l[1].ValorAte != 600 || !l[1].CanceladasContam {
		t.Fatalf("planos = %+v %v", l, err)
	}

	// Fechou outubro: plano com vigência até outubro não muda mais.
	f := &Fechamento{ClienteID: cli, Mes: "2026-10", Plano: l[1], Usuario: "ana"}
	if err := s.GravarFechamento(ctx, f); err != nil {
		t.Fatal(err)
	}
	if err := s.SalvarPlano(ctx, cli, p); !errors.Is(err, ErrVigenciaFechada) {
		t.Fatalf("reajuste em mês fechado: %v", err)
	}
	if err := s.RemoverPlano(ctx, cli, "2026-10"); !errors.Is(err, ErrVigenciaFechada) {
		t.Fatalf("remover plano usado: %v", err)
	}
	if err := s.RemoverPlano(ctx, cli, "2027-01"); err != nil {
		t.Fatal(err)
	}
	if err := s.GravarFechamento(ctx, &Fechamento{ClienteID: cli, Mes: "2026-10", Usuario: "ana"}); !errors.Is(err, ErrMesJaFechado) {
		t.Fatalf("fechar duas vezes: %v", err)
	}
	if u, _ := s.UltimoMesFechado(ctx, cli); u != "2026-10" {
		t.Fatalf("último fechado = %q", u)
	}
}

func TestNotasDoMesNoFusoDeSaoPaulo(t *testing.T) {
	s, cli := comCliente(t)
	ctx := context.Background()
	// 31/10 23:59 em São Paulo = 01/11 02:59 UTC: conta em outubro.
	a := notaEm(t, s, cli, time.Date(2026, 11, 1, 2, 59, 0, 0, time.UTC), true)
	// 01/11 00:00 em São Paulo = 03:00 UTC: novembro.
	b := notaEm(t, s, cli, time.Date(2026, 11, 1, 3, 0, 0, 500, time.UTC), true)
	teste := notaEm(t, s, cli, time.Date(2026, 10, 15, 12, 0, 0, 0, time.UTC), false)
	cancelar(t, s, teste, "cliente")

	out, err := s.NotasDoMes(ctx, cli, "2026-10")
	if err != nil || len(out) != 2 {
		t.Fatalf("outubro = %+v %v", out, err)
	}
	if out[0].ID != teste || out[0].Producao || !out[0].Cancelada || out[0].OrigemCancelamento != "cliente" {
		t.Fatalf("nota de teste = %+v", out[0])
	}
	if out[1].ID != a || !out[1].Producao || out[1].Cancelada {
		t.Fatalf("nota de produção = %+v", out[1])
	}
	nov, _ := s.NotasDoMes(ctx, cli, "2026-11")
	if len(nov) != 1 || nov[0].ID != b {
		t.Fatalf("novembro = %+v", nov)
	}
}

func TestFechamentoCongeladoStatusEAjustes(t *testing.T) {
	s, cli := comCliente(t)
	ctx := context.Background()
	p := honorario.Plano{Vigencia: "2026-01", ValorAte: 500, Limite: 1, ValorAcima: 300}
	n1 := notaEm(t, s, cli, time.Date(2026, 10, 5, 12, 0, 0, 0, time.UTC), true)
	n2 := notaEm(t, s, cli, time.Date(2026, 10, 6, 12, 0, 0, 0, time.UTC), true)

	f := &Fechamento{ClienteID: cli, Mes: "2026-10", Plano: p, Calculo: honorario.Calcular(p, 2, 0), Usuario: "ana",
		Notas: []NotaFechada{{Nota: honorario.Nota{ID: n1, Producao: true}, Contou: true}, {Nota: honorario.Nota{ID: n2, Producao: true}, Contou: true}}}
	if err := s.GravarFechamento(ctx, f); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE fechamentos SET total = 1`); err == nil {
		t.Fatal("números do fechamento não podem mudar")
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM fechamentos`); err == nil {
		t.Fatal("fechamento não pode ser apagado")
	}
	if err := s.MudarStatusFechamento(ctx, cli, "2026-10", honorario.Pago); err != nil {
		t.Fatal(err)
	}
	got, err := s.FechamentoDoMes(ctx, cli, "2026-10")
	if err != nil || got.Status != "pago" || got.PagoEm.IsZero() || got.Calculo.Total != 800 || len(got.Notas) != 2 {
		t.Fatalf("fechamento = %+v %v", got, err)
	}
	if err := s.MudarStatusFechamento(ctx, cli, "2026-09", honorario.Pago); !errors.Is(err, ErrSemFechamento) {
		t.Fatalf("mês sem fechamento: %v", err)
	}

	// Cancelada depois do fechamento: vira candidata a ajuste (uma vez só).
	if c, _ := s.CandidatasAjuste(ctx); len(c) != 0 {
		t.Fatalf("sem cancelamento não há candidata: %+v", c)
	}
	cancelar(t, s, n2, "escritorio")
	c, err := s.CandidatasAjuste(ctx)
	if err != nil || len(c) != 1 || c[0].Nota.ID != n2 || c[0].Origem != "escritorio" || c[0].Fechamento.Mes != "2026-10" {
		t.Fatalf("candidatas = %+v %v", c, err)
	}
	aj := Ajuste{ClienteID: cli, NotaID: n2, MesOrigem: "2026-10", Valor: -300, Descricao: "nota 2 cancelada"}
	_ = s.CriarAjuste(ctx, aj)
	_ = s.CriarAjuste(ctx, aj) // repetido: nada muda
	if c, _ := s.CandidatasAjuste(ctx); len(c) != 0 {
		t.Fatalf("com ajuste não é mais candidata: %+v", c)
	}
	if n, _ := s.AjustesDoMesOrigem(ctx, cli, "2026-10"); n != 1 {
		t.Fatalf("ajustes de outubro = %d", n)
	}
	pend, _ := s.AjustesPendentes(ctx, cli, "2026-11")
	if len(pend) != 1 || pend[0].Valor != -300 {
		t.Fatalf("pendentes = %+v", pend)
	}
	// Entra no fechamento de novembro e não fica mais pendente.
	nov := &Fechamento{ClienteID: cli, Mes: "2026-11", Plano: p, Calculo: honorario.Calcular(p, 0, -300), Ajustes: pend, Usuario: "ana"}
	if err := s.GravarFechamento(ctx, nov); err != nil {
		t.Fatal(err)
	}
	if pend, _ := s.AjustesPendentes(ctx, cli, "2026-12"); len(pend) != 0 {
		t.Fatalf("ajuste aplicado continua pendente: %+v", pend)
	}
	got, _ = s.FechamentoDoMes(ctx, cli, "2026-11")
	if len(got.Ajustes) != 1 || got.Ajustes[0].MesAplicado != "2026-11" {
		t.Fatalf("ajustes no fechamento = %+v", got.Ajustes)
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE ajustes_honorario SET valor = 0`); err == nil {
		t.Fatal("ajuste aplicado não muda")
	}
	if l, _ := s.Fechamentos(ctx, cli, ""); len(l) != 2 || l[0].Mes != "2026-11" {
		t.Fatalf("fechamentos do cliente = %d", len(l))
	}
}

func TestCancelamentoEmAndamentoNoMes(t *testing.T) {
	s, cli := comCliente(t)
	ctx := context.Background()
	id := notaEm(t, s, cli, time.Date(2026, 10, 5, 12, 0, 0, 0, time.UTC), true)
	if _, _, err := s.IniciarEvento(ctx, PedidoEvento{NotaID: id, Tipo: "101101", Motivo: "1",
		Justificativa: "Valor digitado errado", Origem: "cliente", Usuario: "ana"}); err != nil {
		t.Fatal(err)
	}
	if n, err := s.CancelamentosEmAndamento(ctx, cli, "2026-10"); err != nil || n != 1 {
		t.Fatalf("em andamento = %d %v", n, err)
	}
	if n, _ := s.CancelamentosEmAndamento(ctx, cli, "2026-11"); n != 0 {
		t.Fatalf("novembro = %d", n)
	}
}
