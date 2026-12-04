package revisao

import (
	"testing"

	"github.com/leandrodaf/nfse-emissor/internal/clientes"
	"github.com/leandrodaf/nfse-emissor/internal/notas"
)

func TestProfissionalDaNota(t *testing.T) {
	l := []clientes.Profissional{{ID: 1, CNPJ: "45997418000153", Nome: "Ana"}, {ID: 2, CNPJ: "11222333000181", Nome: "Bia"}}
	if p := ProfissionalDaNota(notas.Nota{ProfissionalCNPJ: "11222333000181"}, l); p == nil || p.Nome != "Bia" {
		t.Fatalf("achou: %+v", p)
	}
	if ProfissionalDaNota(notas.Nota{ProfissionalCNPJ: "99999999000191"}, l) != nil {
		t.Fatal("CNPJ fora do cadastro não é profissional")
	}
	// Nota sem profissional não casa com cadastro de CNPJ vazio.
	if ProfissionalDaNota(notas.Nota{}, []clientes.Profissional{{Nome: "sem CNPJ"}}) != nil {
		t.Fatal("nota sem profissional")
	}
}

func TestTextosAuxiliares(t *testing.T) {
	if vezes(3) != "3 vezes" || vezes(1.5) != "1.5 vezes" || vezes(1.96) != "2 vezes" {
		t.Fatalf("vezes: %s %s %s", vezes(3), vezes(1.5), vezes(1.96))
	}
	casos := []struct {
		n    notas.Nota
		quer string
	}{
		{notas.Nota{TomadorNome: "Maria", TomadorDoc: "52998224725"}, "Maria"},
		{notas.Nota{TomadorDoc: "11222333000181"}, "11.222.333/0001-81"},
		{notas.Nota{TomadorDoc: "52998224725"}, "52998224725"},
	}
	for _, c := range casos {
		if got := nomeOuDoc(c.n); got != c.quer {
			t.Errorf("nomeOuDoc(%+v) = %q", c.n, got)
		}
	}
	if tipoDoc("11222333000181") != "CNPJ" || tipoDoc("52998224725") != "CPF" {
		t.Fatal("tipoDoc")
	}
}
