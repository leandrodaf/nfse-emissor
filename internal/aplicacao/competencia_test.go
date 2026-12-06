package aplicacao

import (
	"strings"
	"testing"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/dps"
	"github.com/leandrodaf/nfse-emissor/internal/notas"
)

// Tela 2: a competência escolhida no topo define a data das linhas novas
// (hoje no mês atual; o último dia nos meses passados). A revisão mostra a
// competência do lote.
func TestCompetenciaNoTopo(t *testing.T) {
	// Tudo relativo ao dia de hoje: o certificado de teste vale desde "ontem"
	// no relógio real, então uma data fixa no passado quebra com o tempo.
	c := novoCenarioEmissao(t)
	id := c.clientePronto(t)
	hoje := notas.Dia(time.Now())
	esteMes := time.Date(hoje.Year(), hoje.Month(), 1, 0, 0, 0, 0, dps.FusoBrasilia)
	fimAnterior := esteMes.AddDate(0, 0, -1)
	fimRetrasado := time.Date(fimAnterior.Year(), fimAnterior.Month(), 1, 0, 0, 0, 0, dps.FusoBrasilia).AddDate(0, 0, -1)
	meses := []string{"janeiro", "fevereiro", "março", "abril", "maio", "junho", "julho", "agosto",
		"setembro", "outubro", "novembro", "dezembro"}
	mesAnterior := meses[fimAnterior.Month()-1]
	const formato = "02/01/2006"

	tela, err := c.app.Lancamento(id)
	if err != nil {
		t.Fatal(err)
	}
	got := tela.Competencias
	if len(got) != 3 || got[0].Valor != esteMes.Format("2006-01") || got[0].DataPadrao != hoje.Format(formato) ||
		got[1].Valor != fimAnterior.Format("2006-01") || got[1].DataPadrao != fimAnterior.Format(formato) ||
		got[2].DataPadrao != fimRetrasado.Format(formato) ||
		!strings.HasPrefix(strings.ToLower(got[1].Rotulo), mesAnterior) {
		t.Fatalf("competências: %+v", got)
	}
	_ = c.app.SalvarNota(id, NotaLinha{DataServico: fimAnterior.Format(formato), Valor: "85,00", ServicoID: "0"})
	rev, _ := c.app.Revisao(id)
	if !strings.HasPrefix(rev.Competencia, "Competência: "+mesAnterior) {
		t.Fatalf("revisão: %q", rev.Competencia)
	}
	_ = c.app.SalvarNota(id, NotaLinha{DataServico: hoje.Format(formato), Valor: "90,00", ServicoID: "0"})
	rev, _ = c.app.Revisao(id)
	if !strings.Contains(rev.Competencia, "lote com mais de um mês") {
		t.Fatalf("revisão com dois meses: %q", rev.Competencia)
	}
}
