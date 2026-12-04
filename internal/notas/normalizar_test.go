package notas

import (
	"strings"
	"testing"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/dps"
)

func TestNormalizarCasosDeBorda(t *testing.T) {
	agora := time.Date(2026, 11, 15, 12, 0, 0, 0, dps.FusoBrasilia)
	ontem := agora.Add(-24 * time.Hour)

	// Sem data, valor nem nada.
	vazia := Nota{}
	e := vazia.Normalizar(agora)
	if e["dataServico"] == "" || e["valor"] == "" {
		t.Fatalf("vazia: %v", e)
	}

	// CNPJ do tomador, profissional com máscara, e-mail limpo.
	n := Nota{DataServico: ontem, Valor: 100, TomadorDoc: "11.222.333/0001-81", TomadorNome: "Empresa",
		TomadorEmail: "  a@b.com ", ProfissionalCNPJ: " 45.997.418/0001-53 "}
	if e := n.Normalizar(agora); e != nil {
		t.Fatal(e)
	}
	if n.TomadorDoc != "11222333000181" || n.ProfissionalCNPJ != "45997418000153" || n.TomadorEmail != "a@b.com" {
		t.Fatalf("normalizou: %+v", n)
	}

	// Profissional em branco fica vazio; CPF sem tomador fica vazio.
	n = Nota{DataServico: ontem, Valor: 1, ProfissionalCNPJ: "   "}
	if e := n.Normalizar(agora); e != nil || n.ProfissionalCNPJ != "" || n.TomadorDoc != "" {
		t.Fatalf("em branco: %v %+v", e, n)
	}

	ruins := []struct {
		campo string
		nota  Nota
	}{
		{"profissionalCnpj", Nota{ProfissionalCNPJ: "11.111.111/1111-11"}},
		{"tomadorDoc", Nota{TomadorDoc: "111.111.111-11", TomadorNome: "X"}},
		{"tomadorDoc", Nota{TomadorDoc: "11.111.111/1111-11", TomadorNome: "X"}},
		{"tomadorNome", Nota{TomadorDoc: "529.982.247-25"}},
		{"tomadorNome", Nota{TomadorNome: strings.Repeat("n", 301)}},
		{"descricao", Nota{Descricao: strings.Repeat("d", 2001)}},
		{"tomadorEmail", Nota{TomadorEmail: "a@b.com, c@d.com"}},
		{"valor", Nota{Valor: -5}},
	}
	for _, r := range ruins {
		r.nota.DataServico, r.nota.Valor = ontem, max(r.nota.Valor, 1)
		if r.campo == "valor" {
			r.nota.Valor = -5
		}
		if e := r.nota.Normalizar(agora); e[r.campo] == "" {
			t.Errorf("%s: esperava erro, veio %v", r.campo, e)
		}
	}
}
