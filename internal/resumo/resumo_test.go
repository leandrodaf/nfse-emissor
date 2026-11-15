package resumo

import (
	"strings"
	"testing"
)

func TestPreencherModeloDoLote(t *testing.T) {
	m := Padrao(Lote)
	v := map[string]string{"cliente": "Salão X", "mes": "novembro/2026", "quantidade": "30 notas", "total": "R$ 4.250,00",
		"tabela":     Tabela([]LinhaNota{{"1", "03/11/2026", "Maria Souza", "Corte", "R$ 85,00"}, {"12", "04/11/2026", "José da Conceição Ferreira Lima Neto", "Escova progressiva longa", "R$ 1.200,00"}}),
		"escritorio": "Escritório da Ana"}
	assunto := Preencher(m.Assunto, v)
	if assunto != "Notas emitidas — Salão X — novembro/2026 (30 notas, R$ 4.250,00)" {
		t.Fatalf("assunto = %q", assunto)
	}
	corpo := Preencher(m.Corpo, v)
	if strings.Contains(corpo, "{") || !strings.Contains(corpo, "Maria Souza") || strings.Contains(corpo, "\n\n\n") {
		t.Fatalf("corpo:\n%s", corpo)
	}
	// Colunas alinhadas: todas as linhas da tabela têm a mesma largura.
	linhas := strings.Split(strings.TrimRight(v["tabela"], "\n"), "\n")
	w := len([]rune(linhas[0]))
	for _, l := range linhas {
		if len([]rune(l)) != w {
			t.Fatalf("tabela desalinhada:\n%s", v["tabela"])
		}
	}
	if !strings.Contains(v["tabela"], "José da Conceição Ferreira…") {
		t.Fatalf("nome longo deve ser cortado:\n%s", v["tabela"])
	}
}

func TestConferirCampos(t *testing.T) {
	if r := Conferir(Lote, Padrao(Lote)); len(r) != 0 {
		t.Fatalf("padrão do lote: %v", r)
	}
	if r := Conferir(Fechamento, Padrao(Fechamento)); len(r) != 0 {
		t.Fatalf("padrão do fechamento: %v", r)
	}
	if r := Conferir(Diario, Padrao(Diario)); len(r) != 0 {
		t.Fatalf("padrão diário: %v", r)
	}
	r := Conferir(Lote, Modelo{Assunto: "{cliente} {honorario}", Corpo: "{xyz} {xyz}"})
	if len(r) != 2 || r[0] != "honorario" || r[1] != "xyz" {
		t.Fatalf("campos ruins: %v", r)
	}
}

func TestPendencias(t *testing.T) {
	if Pendencias(nil) != "" {
		t.Fatal("sem pendências fica vazio")
	}
	s := Pendencias([]Pendencia{{Valor: "R$ 85,00", Motivo: "CPF do tomador inválido"}})
	if !strings.Contains(s, "(1)") || !strings.Contains(s, "sem tomador — CPF do tomador inválido") {
		t.Fatal(s)
	}
}
