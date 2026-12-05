package resumo

import (
	"strings"
	"testing"
)

func TestHTMLDoResumo(t *testing.T) {
	m := Padrao(Lote)
	campos := map[string]string{"cliente": "Salão <X>", "mes": "novembro/2026", "quantidade": "2 notas", "total": "R$ 340,00",
		"tabela": MarcaTabela, "pendencias": MarcaPendencias, "escritorio": ""}
	linhas := []LinhaNota{{"2", "30/11/2026", "Rafael & Filhos", "Podologia", "R$ 170,00"}, {"3", "30/11/2026", "", "Podologia", "R$ 170,00"}}
	h := HTML(Cabecalho{Titulo: "Notas fiscais emitidas", Subtitulo: "Salão <X> · competência novembro/2026", Total: "R$ 340,00",
		Detalhe: "2 notas", Rodape: "Escritório"}, Preencher(m.Corpo, campos), linhas, "R$ 340,00", nil)
	for _, quer := range []string{"<table", "Rafael &amp; Filhos", "Salão &lt;X&gt;", SemTomador, "competência novembro/2026",
		">Total</td>", "Escritório"} {
		if !strings.Contains(h, quer) {
			t.Fatalf("faltou %q no HTML:\n%s", quer, h)
		}
	}
	if strings.Contains(h, "\x00") || strings.Contains(h, "<X>") {
		t.Fatal("marcador sobrando ou texto sem escapar")
	}
	if strings.Count(h, "<p ") < 2 {
		t.Fatal("o texto do modelo vira parágrafos")
	}
}

func TestHTMLComPendenciasETeste(t *testing.T) {
	h := HTML(Cabecalho{Titulo: "Notas", Teste: true}, "Olá\n\n"+MarcaPendencias, nil, "",
		[]Pendencia{{Valor: "R$ 10,00", Motivo: "rejeitada"}})
	if !strings.Contains(h, "ainda não foram emitidas (1)") || !strings.Contains(h, "não têm valor fiscal") {
		t.Fatalf("pendências e aviso de teste: %s", h)
	}
}
