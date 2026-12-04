package rtc

import (
	"slices"
	"strings"
	"testing"
	"time"
)

func dia(s string) time.Time {
	d, err := time.ParseInLocation("2006-01-02", s, fuso)
	if err != nil {
		panic(err)
	}
	return d.Add(12 * time.Hour)
}

func TestTabelasEmbutidas(t *testing.T) {
	tb := Oficiais()
	if tb.Origem.VersaoBase == "" || tb.Origem.Commit == "" {
		t.Errorf("origem incompleta: %+v", tb.Origem)
	}
	if err := tb.Conferir(); err != nil {
		t.Fatal(err)
	}
	// Ordem por início de vigência: vigente() depende disso para pegar a última versão.
	for i := 1; i < len(tb.Classificacoes); i++ {
		a, b := tb.Classificacoes[i-1], tb.Classificacoes[i]
		if a.Codigo == b.Codigo && a.Inicio > b.Inicio {
			t.Fatalf("classificações fora de ordem: %v / %v", a, b)
		}
	}
	c, ok := tb.Classificacao("000001", dia("2026-11-30"))
	if !ok || c.CST != "000" || !strings.Contains(c.Descricao, "tributadas integralmente") {
		t.Errorf("000001: %+v %v", c, ok)
	}
	if _, ok := tb.Classificacao("011001", dia("2026-11-30")); ok {
		t.Error("011001 é da DERE, não da NFS-e")
	}
}

func TestItemDoCodigoTributacao(t *testing.T) {
	for c, quer := range map[string]string{"060101": "6.01", "171901": "17.19", "010701": "1.07",
		"990501": "99.05.01", "06010": "", "06A101": ""} {
		if got := ItemDoCodigoTributacao(c); got != quer {
			t.Errorf("%s → %q, quer %q", c, got, quer)
		}
	}
}

func TestVigenciaNoFusoDeBrasilia(t *testing.T) {
	v := Vigencia{Inicio: "2026-01-01", Fim: "2026-12-06"}
	// 02:00 UTC de 07/12 ainda é 06/12 em Brasília.
	if !v.Vale(time.Date(2026, 12, 7, 2, 0, 0, 0, time.UTC)) {
		t.Error("23h de 06/12 em Brasília ainda vale")
	}
	if v.Vale(time.Date(2026, 12, 7, 4, 0, 0, 0, time.UTC)) {
		t.Error("07/12 em Brasília não vale mais")
	}
	if (Vigencia{Inicio: "2027-01-01"}).Vale(dia("2026-12-31")) {
		t.Error("antes do início")
	}
}

func codigos(s []Sugestao) []string {
	var r []string
	for _, x := range s {
		r = append(r, x.CIndOp+"/"+x.CST+"/"+x.CClassTrib)
	}
	return r
}

func TestSugerirCabeleireiro(t *testing.T) {
	tb := Oficiais()
	// Até 06/12/2026 o Anexo VIII admitia quatro locais de incidência.
	antes := codigos(tb.Sugerir("060101", "126021000", dia("2026-11-30")))
	for _, c := range []string{"030101/000/000001", "030102/000/000001", "030103/000/000001", "030104/000/000001"} {
		if !slices.Contains(antes, c) {
			t.Errorf("faltou %s em %v", c, antes)
		}
	}
	// Até a troca, a sugestão avisa quando a combinação deixa de valer.
	for _, s := range tb.Sugerir("060101", "126021000", dia("2026-11-30")) {
		if s.ValeAte != "2026-12-06" {
			t.Errorf("%s: vale até %q, quer 2026-12-06", s.CIndOp, s.ValeAte)
		}
	}
	// A partir de 07/12/2026, só dois.
	depois := tb.Sugerir("060101", "126021000", dia("2026-12-10"))
	if got := codigos(depois); !slices.Equal(got, []string{"030101/000/000001", "030102/000/000001"}) {
		t.Errorf("depois de 07/12: %v", got)
	}
	if s := depois[0]; s.LocalIncidencia == "" || s.DescricaoCST == "" || s.DescricaoClass == "" || s.NBS != "126021000" {
		t.Errorf("sugestão sem descrições: %+v", s)
	}
	// Sem NBS: todas as NBS do item, sem repetir a combinação.
	sem := codigos(tb.Sugerir("060101", "", dia("2026-12-10")))
	if len(sem) != 2 {
		t.Errorf("sem NBS: %v", sem)
	}
	// NBS que não é do item: nada.
	if s := tb.Sugerir("060101", "113022100", dia("2026-12-10")); len(s) != 0 {
		t.Errorf("NBS de outro item: %v", codigos(s))
	}
}

func TestSugerirProfissaoIntelectual(t *testing.T) {
	got := codigos(Oficiais().Sugerir("171901", "113022100", dia("2026-12-10")))
	if !slices.Equal(got, []string{"100301/200/200052"}) {
		t.Errorf("17.19: %v", got)
	}
}

func TestConferirServico(t *testing.T) {
	tb := Oficiais()
	graves := func(p []Problema) (g []string) {
		for _, x := range p {
			if x.Grave {
				g = append(g, x.Campo+": "+x.Mensagem)
			}
		}
		return g
	}
	if p := tb.ConferirServico("060101", "126021000", "030101", "000", "000001", dia("2026-12-10")); len(p) != 0 {
		t.Errorf("combinação válida: %+v", p)
	}

	// cIndOp que saiu da tabela em 07/12/2026.
	p := tb.ConferirServico("060101", "126021000", "030103", "000", "000001", dia("2026-12-10"))
	if g := graves(p); len(g) != 1 || !strings.Contains(g[0], "valeu até 06/12/2026") {
		t.Errorf("cIndOp encerrado: %v", p)
	}

	// CST que não bate com a classificação.
	p = tb.ConferirServico("060101", "126021000", "030101", "200", "000001", dia("2026-12-10"))
	if g := graves(p); len(g) != 1 || !strings.Contains(g[0], "exige o CST 000") {
		t.Errorf("CST trocado: %v", p)
	}

	// Código inexistente.
	p = tb.ConferirServico("060101", "126021000", "030101", "000", "999999", dia("2026-12-10"))
	if g := graves(p); len(g) != 1 || !strings.Contains(g[0], "inexistente") {
		t.Errorf("cClassTrib inexistente: %v", p)
	}

	// Códigos válidos, mas a combinação não é do Anexo VIII para o serviço: só aviso.
	p = tb.ConferirServico("060101", "126021000", "100301", "200", "200052", dia("2026-12-10"))
	if len(p) != 1 || p[0].Grave || !strings.Contains(p[0].Mensagem, "Anexo VIII") {
		t.Errorf("fora do Anexo VIII: %+v", p)
	}
}

func TestLerRecusaTabelasQuebradas(t *testing.T) {
	if _, err := Ler([]byte("não é gzip")); err == nil {
		t.Error("aceitou lixo")
	}
	tb := *Oficiais()
	tb.Servicos = append(slices.Clone(tb.Servicos), Ligacao{ItemLC116: "6.01", NBS: "126021000", CIndOp: "000000", CClassTrib: "000001"})
	if err := tb.Conferir(); err == nil {
		t.Error("aceitou ligação para cIndOp inexistente")
	}
}
