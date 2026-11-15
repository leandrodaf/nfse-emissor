package notas

import (
	"testing"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/dps"
)

func TestNormalizar(t *testing.T) {
	agora := time.Date(2026, 11, 15, 12, 0, 0, 0, dps.FusoBrasilia)
	n := Nota{DataServico: agora.Add(-48 * time.Hour), Valor: 8500, TomadorDoc: "529.982.247-25", TomadorNome: "  Maria   Souza "}
	if erros := n.Normalizar(agora); erros != nil {
		t.Fatal(erros)
	}
	if n.TomadorDoc != "52998224725" || n.TomadorNome != "Maria Souza" || n.DataServico.Hour() != 0 {
		t.Fatalf("normalização: %+v", n)
	}

	ruim := Nota{DataServico: agora.Add(48 * time.Hour), TomadorDoc: "123", TomadorEmail: "x"}
	erros := ruim.Normalizar(agora)
	for _, campo := range []string{"dataServico", "valor", "tomadorDoc", "tomadorEmail"} {
		if erros[campo] == "" {
			t.Errorf("esperava erro em %s: %v", campo, erros)
		}
	}
	semNome := Nota{DataServico: agora, Valor: 1, TomadorDoc: "11222333000181"}
	if erros := semNome.Normalizar(agora); erros["tomadorNome"] == "" {
		t.Fatalf("documento sem nome: %v", erros)
	}
}

func TestCompetencia(t *testing.T) {
	// 23:30 de 31/10 em Brasília é 02:30 UTC de 01/11: competência continua outubro.
	t1 := time.Date(2026, 11, 1, 2, 30, 0, 0, time.UTC)
	if c := Competencia(t1); c.Month() != time.October || c.Day() != 1 {
		t.Fatalf("competência: %v", c)
	}
}
