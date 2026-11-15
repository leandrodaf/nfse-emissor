package aplicacao

import (
	"bytes"
	"context"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/ambiente"
	"github.com/leandrodaf/nfse-emissor/internal/dps"
)

func TestHonorariosDoPlanoAoFechamento(t *testing.T) {
	var deslocamento atomic.Int64 // o relógio do app anda sem corrida com as goroutines
	c := novoCenarioEmissao(t, func(cfg *Config) {
		cfg.Agora = func() time.Time { return time.Now().Add(time.Duration(deslocamento.Load())) }
	})
	id := c.clientePronto(t)
	agora := time.Now().In(dps.FusoBrasilia)
	mes := agora.Format("2006-01")

	if s := c.app.contadorFaixa(id); !strings.Contains(s, "Ambiente de testes") {
		t.Fatalf("contador em testes: %q", s)
	}
	if err := c.app.banco.DefinirAmbiente(context.Background(), id, ambiente.Producao); err != nil {
		t.Fatal(err)
	}
	if s := c.app.contadorFaixa(id); s != "" {
		t.Fatalf("sem plano não mostra contador: %q", s)
	}

	// Plano: erros por campo, depois um válido (X 5,00 até 2 notas, Z 3,00, mensalidade 10,00).
	if r := c.app.SalvarPlano(id, PlanoForm{Vigencia: mes, ValorAte: "abc", Limite: "-1"}); r.OK || r.Erros["valorAte"] == "" || r.Erros["limite"] == "" {
		t.Fatalf("plano inválido: %+v", r)
	}
	if r := c.app.SalvarPlano(id, PlanoForm{Vigencia: mes, ValorAte: "5,00", Limite: "2", ValorAcima: "3,00", Mensalidade: "10,00", CanceladasContam: true}); !r.OK {
		t.Fatalf("plano: %+v", r)
	}
	tela, err := c.app.HonorarioDoCliente(id)
	if err != nil || len(tela.Planos) != 1 || !tela.Planos[0].Vigente || tela.Form.ValorAte != "5,00" || tela.Aviso != "" {
		t.Fatalf("aba honorário: %+v %v", tela, err)
	}

	itens := c.emitir(t, id, "85,00", "90,00", "95,00")
	if s := c.app.contadorFaixa(id); s != "Honorário: Faixa 2: 3 notas no mês (1 acima do limite de 2)" {
		t.Fatalf("contador: %q", s)
	}
	// Erro do escritório: a nota sai da conta (2 notas: 2 × 5 + 10 = 20).
	if r := c.app.CancelarNota(itens[0].NotaID, "1", "Valor digitado errado na nota", "escritorio"); !r.OK {
		t.Fatalf("cancelar: %+v", r)
	}
	if h, _ := c.app.Honorarios(mes); h.Linhas[0].Notas != 2 || h.Linhas[0].Honorario != "R$ 20,00" || h.PodeFechar || !h.Previa {
		t.Fatalf("mês corrente é prévia: %+v", h)
	}
	if r := c.app.FecharMes(mes); r.OK || !strings.Contains(r.Erro, "não terminou") {
		t.Fatalf("fechar mês corrente: %+v", r)
	}

	// Virou o mês.
	deslocamento.Store(int64(agora.AddDate(0, 1, 0).Sub(agora)))
	h, err := c.app.Honorarios("")
	if err != nil || h.Mes != mes || !h.PodeFechar || h.Previa || !strings.Contains(h.Lembrete, "terminou") || len(h.Linhas) != 1 {
		t.Fatalf("mês passado: %+v %v", h, err)
	}
	l := h.Linhas[0]
	if l.Notas != 2 || l.Faixa1 != 2 || l.Faixa2 != 0 || l.Honorario != "R$ 20,00" || l.Fechado || l.StatusTexto != "Aberto" ||
		!strings.Contains(l.Detalhe, "mensalidade R$ 10,00") {
		t.Fatalf("linha: %+v", l)
	}
	if r := c.app.FecharMes(mes); !r.OK || !strings.Contains(r.Mensagem, "fechado para 1 cliente") {
		t.Fatalf("fechar: %+v", r)
	}
	if r := c.app.FecharMes(mes); !r.OK || r.Mensagem != "Nenhum cliente fechado." {
		t.Fatalf("fechar de novo: %+v", r)
	}
	h, _ = c.app.Honorarios(mes)
	if !h.Linhas[0].Fechado || h.Linhas[0].StatusTexto != "Pendente" || h.PodeFechar || h.AReceber != "R$ 20,00" {
		t.Fatalf("depois de fechar: %+v", h)
	}
	// Reajuste não altera mês fechado.
	if r := c.app.SalvarPlano(id, PlanoForm{Vigencia: mes, ValorAte: "9,00", Limite: "2"}); r.OK || r.Erros["vigencia"] == "" {
		t.Fatalf("reajuste em mês fechado: %+v", r)
	}

	// Depois do fechamento: a pedido do cliente continua contando; erro do escritório vira ajuste no mês seguinte.
	if r := c.app.CancelarNota(itens[1].NotaID, "2", "Serviço não foi prestado ao cliente", "cliente"); !r.OK {
		t.Fatal(r)
	}
	if r := c.app.CancelarNota(itens[2].NotaID, "1", "Valor digitado errado na nota", "escritorio"); !r.OK {
		t.Fatal(r)
	}
	prox := agora.AddDate(0, 1, 0).Format("2006-01")
	h, _ = c.app.Honorarios(prox)
	// Mês seguinte sem notas: mensalidade 10 − ajuste de 5 (a nota saiu da faixa 1) = 5.
	if h.Linhas[0].Honorario != "R$ 5,00" || !strings.Contains(h.Linhas[0].Detalhe, "ajuste -R$ 5,00") {
		t.Fatalf("ajuste no mês seguinte: %+v", h.Linhas[0])
	}
	if h2, _ := c.app.Honorarios(mes); h2.Linhas[0].Honorario != "R$ 20,00" {
		t.Fatalf("mês fechado mudou: %+v", h2.Linhas[0])
	}

	// Cobrança e demonstrativo.
	if r := c.app.MudarStatusHonorario(id, mes, "pago"); !r.OK {
		t.Fatal(r)
	}
	if h, _ = c.app.Honorarios(mes); h.Recebido != "R$ 20,00" || h.AReceber != "R$ 0,00" || h.Linhas[0].Cor != "verde" {
		t.Fatalf("pago: %+v", h)
	}
	if r := c.app.MudarStatusHonorario(id, prox, "pago"); r.OK {
		t.Fatal("mês aberto não tem status de cobrança")
	}
	if r := c.app.SalvarDemonstrativo(id, mes); !r.OK || !bytes.HasPrefix(c.salvo, []byte("%PDF-")) {
		t.Fatalf("demonstrativo: %+v", r)
	}
	if v := c.app.VerDemonstrativo(id, mes); !v.OK || !strings.HasPrefix(v.Base64, "JVBERi0") {
		t.Fatalf("ver demonstrativo: %s", v.Erro)
	}
	if r := c.app.SalvarDemonstrativo(id, prox); !r.OK {
		t.Fatalf("demonstrativo prévia: %+v", r)
	}
	tela, _ = c.app.HonorarioDoCliente(id)
	if len(tela.Historico) != 1 || tela.Historico[0].StatusTexto != "Pago" || tela.Historico[0].Total != "R$ 20,00" ||
		tela.Form.Vigencia != prox || tela.Planos[0].PodeRemover {
		t.Fatalf("histórico do cliente: %+v", tela)
	}
}

func TestSimularPlano(t *testing.T) {
	c := novoCenarioEmissao(t)
	s := c.app.SimularPlano(PlanoForm{ValorAte: "5,00", Limite: "30", ValorAcima: "3,00"}, 40)
	if !s.OK || s.Total != "R$ 180,00" || s.Faixa != "faixa2" || len(s.Linhas) != 2 ||
		s.Frase != "R$ 5,00 por nota até 30 notas no mês; a partir da 31ª, R$ 3,00 por nota." {
		t.Fatalf("exemplo da spec: %+v", s)
	}
	if s.Linhas[1].Descricao != "10 notas × R$ 3,00 (acima de 30)" || s.PorNota != "R$ 4,50 por nota, em média" {
		t.Fatalf("linhas: %+v", s)
	}
	s = c.app.SimularPlano(PlanoForm{ValorAte: "5,00", Limite: "30", ValorAcima: "3,00", Mensalidade: "20,00", Minimo: "100,00"}, 4)
	if s.Total != "R$ 100,00" || s.Faixa != "faixa1" || !strings.Contains(s.Frase, "nunca menos que R$ 100,00") {
		t.Fatalf("mínimo: %+v", s)
	}
	if s := c.app.SimularPlano(PlanoForm{ValorAte: "abc", Limite: "30"}, 10); s.OK || s.Erros["valorAte"] == "" {
		t.Fatalf("erro: %+v", s)
	}
}
