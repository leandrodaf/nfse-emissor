package recorrencia

import (
	"strings"
	"testing"
	"time"
)

func TestLerCompetenciaETextoDia(t *testing.T) {
	c, err := LerCompetencia(" 2026-11 ")
	if err != nil || c.Year() != 2026 || c.Month() != time.November || c.Day() != 1 {
		t.Fatalf("competência: %v %v", c, err)
	}
	for _, ruim := range []string{"", "11/2026", "2026-13", "2026"} {
		if _, err := LerCompetencia(ruim); err == nil {
			t.Errorf("%q deveria ser recusada", ruim)
		}
	}
	m := modelo()
	if m.TextoDia() != "dia 10" {
		t.Fatalf("texto: %q", m.TextoDia())
	}
	m.Dia = UltimoDia
	if m.TextoDia() != "último dia" {
		t.Fatalf("texto: %q", m.TextoDia())
	}
}

// Cada decisão vira uma frase para a tela, e Devido só vale para "gerar".
func TestExplicarEDevido(t *testing.T) {
	m := modelo()
	comp := dia(2026, 11, 1)
	casos := map[Decisao]string{
		Gerar:          "rascunho gerado para novembro/2026",
		JaGerada:       "já gerado em novembro/2026 (nada duplicado)",
		RascunhoApagou: "foi apagado; não gera de novo sozinho",
		Pausado:        "Aluguel: pausado",
		ForaDaVigencia: "fora da vigência em novembro/2026",
		AindaNaoVenceu: "vence no dia 10 (ainda não chegou)",
		Decisao("x"):   "Aluguel",
	}
	for d, quer := range casos {
		if got := Explicar(d, m, comp); !strings.Contains(got, quer) {
			t.Errorf("%s: %q", d, got)
		}
	}
	if !Devido(m, comp, dia(2026, 11, 20), nil) {
		t.Fatal("ativo, na vigência e vencido: devido")
	}
	if Devido(m, comp, dia(2026, 11, 5), nil) {
		t.Fatal("antes do dia 10 ainda não é devido")
	}
	if Devido(m, comp, dia(2026, 11, 20), &Geracao{ModeloID: m.ID}) {
		t.Fatal("já gerado não é devido")
	}
	m.Ativo = false
	if Devido(m, comp, dia(2026, 11, 20), nil) {
		t.Fatal("pausado não é devido")
	}
}
