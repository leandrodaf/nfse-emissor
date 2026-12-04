package aplicacao

import (
	"context"
	"strings"
	"testing"

	"github.com/leandrodaf/nfse-emissor/internal/ambiente"
)

// A faixa do topo nunca diz "TESTES" quando há nota de verdade saindo.
func TestFaixaAmbientePorCliente(t *testing.T) {
	c := novoCenarioEmissao(t)
	a := c.clientePronto(t)
	f := c.app.NovoCliente()
	f.CNPJ, f.RazaoSocial = "45.997.418/0001-53", "Barbearia do Zé"
	r := c.app.SalvarCliente(f)
	if !r.OK {
		t.Fatal(r)
	}
	b := r.ID

	if x := c.app.FaixaAmbiente(0); x.Producao || !strings.Contains(x.Rotulo, "TESTES") {
		t.Fatalf("todos em testes: %+v", x)
	}
	if err := c.app.banco.DefinirAmbiente(context.Background(), a, ambiente.Producao); err != nil {
		t.Fatal(err)
	}
	if x := c.app.FaixaAmbiente(a); !x.Producao || x.Rotulo != "PRODUÇÃO" {
		t.Fatalf("dentro do cliente em produção: %+v", x)
	}
	if x := c.app.FaixaAmbiente(b); x.Producao {
		t.Fatalf("dentro do cliente em testes: %+v", x)
	}
	if x := c.app.FaixaAmbiente(0); !x.Producao || !strings.Contains(x.Rotulo, "PRODUÇÃO em 1 de 2 clientes") {
		t.Fatalf("fora de um cliente, com um em produção: %+v", x)
	}
	if x := c.app.FaixaAmbiente(999); !x.Producao {
		t.Fatalf("cliente inexistente cai no resumo: %+v", x)
	}
	_ = c.app.banco.DefinirAmbiente(context.Background(), b, ambiente.Producao)
	if x := c.app.FaixaAmbiente(0); !x.Producao || x.Rotulo != "PRODUÇÃO" {
		t.Fatalf("todos em produção: %+v", x)
	}
	c.app.Bloquear()
	if x := c.app.FaixaAmbiente(a); x.Producao {
		t.Fatalf("bloqueado não revela nada: %+v", x)
	}
}
