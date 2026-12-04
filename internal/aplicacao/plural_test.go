package aplicacao

import (
	"strings"
	"testing"
)

// Uma nota: "Emitir 1 nota", "1 emitida · ... · 0 precisam de atenção".
func TestTextosNoSingular(t *testing.T) {
	c := novoCenarioEmissao(t)
	id := c.clientePronto(t)
	_ = c.app.SalvarNota(id, NotaLinha{DataServico: hoje(), Valor: "85,00", ServicoID: "0"})
	if l, _ := c.app.Lancamento(id); !strings.HasPrefix(l.Total, "1 nota · ") {
		t.Fatalf("lançamento: %q", l.Total)
	}
	if rev, _ := c.app.Revisao(id); !strings.HasPrefix(rev.Confirmacao, "Emitir 1 nota de ") {
		t.Fatalf("confirmação: %q", rev.Confirmacao)
	}
	if r := c.app.Emitir(id, 1); !r.OK {
		t.Fatal(r)
	}
	esperar(t, "emitida", func() bool { r, _ := c.app.ResultadoLote(id); return r.Emitidas == 1 })
	if r, _ := c.app.ResultadoLote(id); !strings.HasPrefix(r.Resumo, "1 emitida · 0 na fila · 0 rejeitadas · 0 precisam de atenção") {
		t.Fatalf("resumo: %q", r.Resumo)
	}
}
