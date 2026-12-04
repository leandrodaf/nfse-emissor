package aplicacao

import (
	"context"
	"strings"
	"testing"
)

// Salão-parceiro de ponta a ponta: cadastro do profissional, nota com ele,
// cotas na revisão, emissão com a discriminação; sem profissional, aviso;
// profissional não cadastrado, bloqueio.
func TestSalaoParceiro(t *testing.T) {
	c := novoCenarioEmissao(t)
	id := c.clientePronto(t)
	d, _ := c.app.ObterCliente(id)
	f := d.Form
	f.SalaoParceiro = true
	if r := c.app.SalvarCliente(f); !r.OK {
		t.Fatal(r)
	}
	if r := c.app.SalvarProfissional(id, ProfissionalForm{Nome: "Ana Lima", CNPJ: "45.997.418/0001-53", Cota: "abc"}); r.OK || r.Erros["cota"] == "" {
		t.Fatalf("cota inválida: %+v", r)
	}
	if r := c.app.SalvarProfissional(id, ProfissionalForm{Nome: "Ana Lima", CNPJ: "45.997.418/0001-53", Cota: "60,00"}); !r.OK {
		t.Fatalf("profissional: %+v", r)
	}
	if r := c.app.SalvarProfissional(id, ProfissionalForm{Nome: "Outra", CNPJ: "45.997.418/0001-53", Cota: "50,00"}); r.OK || r.Erros["cnpj"] == "" {
		t.Fatalf("duplicado: %+v", r)
	}
	tela, _ := c.app.Lancamento(id)
	if len(tela.Profissionais) != 1 || tela.Profissionais[0].Rotulo != "Ana Lima (60,00%)" {
		t.Fatalf("opções: %+v", tela.Profissionais)
	}
	if r := c.app.SalvarNota(id, NotaLinha{DataServico: hoje(), Valor: "85,00", ServicoID: "0", ProfissionalCNPJ: tela.Profissionais[0].Valor}); !r.OK {
		t.Fatal(r)
	}
	if r := c.app.SalvarNota(id, NotaLinha{DataServico: hoje(), Valor: "40,00", ServicoID: "0"}); !r.OK {
		t.Fatal(r)
	}
	if r := c.app.SalvarNota(id, NotaLinha{DataServico: hoje(), Valor: "30,00", ServicoID: "0", ProfissionalCNPJ: "11.222.333/0001-81"}); !r.OK {
		t.Fatal(r)
	}
	rev, _ := c.app.Revisao(id)
	var cotas, aviso, bloqueio bool
	for _, it := range rev.Itens {
		if it.Nota.Cotas == "salão R$ 34,00 · Ana Lima R$ 51,00" {
			cotas = true
		}
		for _, a := range it.Avisos {
			aviso = aviso || strings.Contains(a, "sem profissional")
		}
		for _, b := range it.Bloqueios {
			bloqueio = bloqueio || strings.Contains(b, "não está cadastrado neste salão")
		}
	}
	if !cotas || !aviso || !bloqueio {
		t.Fatalf("revisão: cotas=%v aviso=%v bloqueio=%v %+v", cotas, aviso, bloqueio, rev.Itens)
	}
	// Emite as prontas (a bloqueada fica); a de R$ 85,00 sai com a discriminação.
	itens := c.emitir(t, id)
	_ = itens
	esperar(t, "emitidas", func() bool { l, _ := c.app.ResultadoLote(id); return l != nil && l.Emitidas == 2 })
	recebidos, _, _, _, _, _ := c.gov.Copia()
	var achou bool
	for _, x := range recebidos {
		achou = achou || strings.Contains(string(x), "cota-parte do profissional-parceiro Ana Lima, CNPJ 45.997.418/0001-53, R$ 51,00")
	}
	if !achou {
		t.Fatal("a DPS da nota com profissional leva a discriminação das cotas")
	}
	_ = context.Background
}
