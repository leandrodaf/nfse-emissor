package paginacliente

import (
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/documentos"
	"github.com/leandrodaf/nfse-emissor/internal/dps"
)

const (
	chaveValida    = "35503082211222333000181000000000000126110000000017"
	chaveCancelada = "35503082211222333000181000000000000226110000000025"
)

func dia(m time.Month, d int) time.Time { return time.Date(2026, m, d, 12, 0, 0, 0, dps.FusoBrasilia) }

// Dados fictícios (CPF e CNPJ de exemplo, válidos só no formato).
func exemplo() Dados {
	return Dados{
		PrestadorRazao: "Salão da Ana", PrestadorCNPJ: "11222333000181", Escritorio: "Escritório Exemplo",
		Ano: 2026, LimiteAnual: 81_000_00, DAS: "DAS do MEI de março/2026: R$ 86,05.",
		GeradaEm: time.Date(2026, 12, 6, 17, 30, 0, 0, time.UTC),
		Notas: []Nota{
			{Numero: 1, DataServico: dia(1, 10), EmitidaEm: dia(1, 10), TomadorNome: "Maria Souza", TomadorDoc: "529.982.247-25",
				Valor: 85_00, ChaveAcesso: chaveValida},
			{Numero: 2, DataServico: dia(3, 5), EmitidaEm: dia(3, 6), TomadorNome: "<script>alert(1)</script>", TomadorDoc: "11222333000181",
				Valor: 1_200_00, ChaveAcesso: "35503082211222333000181000000000000326110000000033"},
			{Numero: 3, DataServico: dia(3, 7), EmitidaEm: dia(3, 7), TomadorNome: "João", Valor: 999_00,
				Situacao: Cancelada, ChaveAcesso: chaveCancelada},
		},
	}
}

func TestResumir(t *testing.T) {
	r := Resumir(exemplo())
	if r.Total != 1_285_00 || r.Quantidade != 2 || r.Canceladas != 1 || r.ValorForaDoTotal != 999_00 {
		t.Fatalf("resumo: %+v", r)
	}
	if len(r.Meses) != 3 || r.Meses[0].Quantidade != 1 || r.Meses[1].Quantidade != 0 || r.Meses[2].Total != 1_200_00 {
		t.Fatalf("meses: %+v", r.Meses)
	}
	if r.PercentualLimite != 1 {
		t.Fatalf("percentual: %d", r.PercentualLimite)
	}
}

func TestGerar(t *testing.T) {
	b, err := Gerar(exemplo())
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	for _, deve := range []string{
		"<!DOCTYPE html>", `<html lang="pt-BR">`, `<meta name="viewport"`, "@media print", "</html>",
		"Salão da Ana", "Notas fiscais de serviço de 2026", "11.222.333/0001-81", "Escritório Exemplo",
		"06/12/2026 às 14:30", // gerada em, no fuso de Brasília
		"Total emitido no ano", "R$ 1.285,00", "2 notas válidas", "1 cancelada (R$ 999,00), fora do total",
		"Uso do limite anual de R$ 81.000,00", "1% usado", "DAS do MEI de março/2026",
		"Mês a mês", "Março", "Notas emitidas", "Conferir no portal nacional",
		`href="` + strings.ReplaceAll(documentos.URLConsultaPublica, "&", "&amp;") + chaveValida + `"`,
		"Como ver suas notas no portal oficial", `href="https://www.nfse.gov.br"`, "conta gov.br",
		"Página gerada pelo escritório em 06/12/2026 às 14:30; notas emitidas depois disso não aparecem.",
		"529.***.***-25",         // CPF mascarado
		"11.222.333/0001-81",     // CNPJ do tomador inteiro
		"&lt;script&gt;alert(1)", // nome escapado
	} {
		if !strings.Contains(s, deve) {
			t.Errorf("faltou %q", deve)
		}
	}
	for _, nao := range []string{"<script>", "529.982.247-25", "52998224725", "SEM VALOR FISCAL"} {
		if strings.Contains(s, nao) {
			t.Errorf("não deveria ter %q", nao)
		}
	}
	// A cancelada aparece na lista, separada (selo próprio) e fora do total.
	if !strings.Contains(s, `<li class="cancelada">`) || !strings.Contains(s, ">Cancelada</span>") || strings.Contains(s, "R$ 2.284,00") {
		t.Error("a cancelada deveria aparecer marcada e fora do total")
	}
	// Autocontida: nada de script, folha de estilo, fonte ou imagem externa.
	for _, nao := range []string{"<script", "<link", "<img", "@import", "url("} {
		if strings.Contains(s, nao) {
			t.Errorf("página não autocontida: %q", nao)
		}
	}
	// Endereços externos: só o portal nacional (e a consulta pública dele).
	for _, u := range regexp.MustCompile(`https?://[^"'\s<>)]+`).FindAllString(s, -1) {
		if !strings.HasPrefix(u, "https://www.nfse.gov.br") {
			t.Errorf("endereço externo inesperado: %s", u)
		}
	}
}

func TestGerarTesteESemLimite(t *testing.T) {
	d := exemplo()
	d.Teste, d.LimiteAnual, d.DAS, d.Escritorio = true, 0, "", ""
	b, err := Gerar(d)
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	if !strings.Contains(s, "SEM VALOR FISCAL — teste") {
		t.Error("faltou a faixa de teste")
	}
	if strings.Contains(s, "limite anual") || strings.Contains(s, "Preparada por") || strings.Contains(s, `class="das"`) {
		t.Error("sem limite, sem escritório e sem DAS, os blocos não aparecem")
	}
	if _, err := Gerar(Dados{}); err == nil {
		t.Error("sem ano deveria falhar")
	}
}

func TestLimiteEstourado(t *testing.T) {
	d := exemplo()
	d.LimiteAnual = 1_000_00
	s := string(must(Gerar(d)))
	if !strings.Contains(s, "Passou do limite: 128% usado") || !strings.Contains(s, "width:100%") {
		t.Error("acima do limite: barra cheia e aviso")
	}
}

func TestSemNotas(t *testing.T) {
	s := string(must(Gerar(Dados{PrestadorRazao: "X", Ano: 2025})))
	if !strings.Contains(s, "Nenhuma nota neste ano.") || !strings.Contains(s, "R$ 0,00") {
		t.Error("ano vazio")
	}
}

func must(b []byte, err error) []byte {
	if err != nil {
		panic(err)
	}
	return b
}
