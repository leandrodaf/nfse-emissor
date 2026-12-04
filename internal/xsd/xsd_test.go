package xsd

import (
	"errors"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/ambiente"
)

func lerReferencia(t *testing.T, nome string) []byte {
	t.Helper()
	b, err := os.ReadFile("../dps/testdata/" + nome)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestReferenciasValidasNaProducaoRestrita(t *testing.T) {
	for _, nome := range []string{"dps_mei.xml", "dps_meepp.xml", "dps_meepp_ibscbs.xml", "dps_mei_substituicao.xml"} {
		t.Run(nome, func(t *testing.T) {
			if err := ValidarDPS(ambiente.ProducaoRestrita, lerReferencia(t, nome)); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestReferenciaValidaNaProducao(t *testing.T) {
	// Até 06/12/2026 (NT 004): exige a correção do padrão de série (^...$)
	// aplicada ao pacote v1.01-20260209. A partir de 07/12/2026, NT 009.
	for _, nome := range []string{"dps_mei_producao.xml", "dps_mei_ibscbs_producao.xml",
		"dps_mei_ibscbs_producao_nt009.xml", "dps_meepp_ibscbs_producao_2027.xml",
		"dps_mei_substituicao_producao.xml"} {
		if err := ValidarDPS(ambiente.Producao, lerReferencia(t, nome)); err != nil {
			t.Fatalf("%s: %v", nome, err)
		}
	}
}

// Na produção, o esquema vem da hora da emissão (dhEmi): o XML da NT 009
// emitido antes de 07/12/2026 não passa, e o da NT 004 depois também não.
func TestProducaoEscolheEsquemaPeloDhEmi(t *testing.T) {
	nt009 := string(lerReferencia(t, "dps_mei_ibscbs_producao_nt009.xml"))
	cedo := strings.Replace(nt009, "<dhEmi>2026-12-07T10:30:00-03:00</dhEmi>", "<dhEmi>2026-12-06T23:59:00-03:00</dhEmi>", 1)
	cedo = strings.Replace(cedo, "<dCompet>2026-12-07</dCompet>", "<dCompet>2026-12-06</dCompet>", 1)
	if cedo == nt009 {
		t.Fatal("referência mudou: ajuste o teste")
	}
	err := ValidarDPS(ambiente.Producao, []byte(cedo))
	var ev *ErroValidacao
	if !errors.As(err, &ev) || ev.Leiaute != ambiente.LeiauteNT004 {
		t.Fatalf("NT 009 antes de 07/12 deveria cair no esquema da NT 004, veio %v", err)
	}
	nt004 := string(lerReferencia(t, "dps_mei_ibscbs_producao.xml"))
	tarde := strings.Replace(nt004, "<dhEmi>2026-11-15T10:30:00-03:00</dhEmi>", "<dhEmi>2026-12-07T08:00:00-03:00</dhEmi>", 1)
	err = ValidarDPS(ambiente.Producao, []byte(tarde))
	if !errors.As(err, &ev) || ev.Leiaute != ambiente.LeiauteNT009 {
		t.Fatalf("NT 004 depois de 07/12 deveria cair no esquema da NT 009, veio %v", err)
	}
	if !strings.Contains(err.Error(), "leiaute NT 009") {
		t.Fatalf("a mensagem deve dizer o leiaute: %v", err)
	}
}

// O formato do pacote PRODREST-20261020 (indDest dentro do IBSCBS) não vale
// mais: no 20261124 o indDest é obrigatório em infDPS (NT 009, item 2.11).
func TestIndDestFicouEmInfDPS(t *testing.T) {
	novo := string(lerReferencia(t, "dps_meepp_ibscbs.xml"))
	antigo := strings.Replace(novo, "</prest><indDest>0</indDest><serv>", "</prest><serv>", 1)
	antigo = strings.Replace(antigo, "<IBSCBS><cIndOp>030101</cIndOp>", "<IBSCBS><cIndOp>030101</cIndOp><indDest>0</indDest>", 1)
	if antigo == novo {
		t.Fatal("referência mudou: ajuste o teste")
	}
	if err := ValidarDPS(ambiente.ProducaoRestrita, []byte(antigo)); err == nil {
		t.Fatal("esquema da NT 009 aceitou o indDest dentro do IBSCBS")
	}
}

func TestInstante(t *testing.T) {
	brt := time.FixedZone("", -3*3600)
	if got := instante([]byte("<x><dhEmi>2026-12-07T00:00:00-03:00</dhEmi></x>"), "dhEmi"); !got.Equal(time.Date(2026, 12, 7, 0, 0, 0, 0, brt)) {
		t.Fatalf("dhEmi: %v", got)
	}
	if got := instante([]byte("<x><dhEvento>2026-12-06T21:00:00-03:00</dhEvento></x>"), "dhEvento"); !got.Equal(time.Date(2026, 12, 6, 21, 0, 0, 0, brt)) {
		t.Fatalf("dhEvento: %v", got)
	}
	antes := time.Now()
	if got := instante([]byte("<x><dhEmi>ontem</dhEmi></x>"), "dhEmi"); got.Before(antes) {
		t.Fatalf("ilegível deveria valer agora: %v", got)
	}
}

// O grupo IBSCBS de um leiaute não passa no esquema do outro.
func TestIBSCBSNaoSeMistura(t *testing.T) {
	if err := ValidarDPS(ambiente.Producao, lerReferencia(t, "dps_meepp_ibscbs.xml")); err == nil {
		t.Error("esquema de produção aceitou o IBSCBS da produção restrita")
	}
	if err := ValidarDPS(ambiente.ProducaoRestrita, lerReferencia(t, "dps_mei_ibscbs_producao.xml")); err == nil {
		t.Error("esquema da produção restrita aceitou o IBSCBS da produção")
	}
}

// O XML da produção restrita (NT 009) tem finNFSe em infDPS, que o esquema
// da NT 004 (produção até 06/12/2026) não conhece.
func TestLeiautesNaoSeMisturam(t *testing.T) {
	if err := ValidarDPS(ambiente.Producao, lerReferencia(t, "dps_mei.xml")); err == nil {
		t.Fatal("XML da produção restrita não deveria passar no esquema de produção")
	}
	if err := ValidarDPS(ambiente.ProducaoRestrita, lerReferencia(t, "dps_mei_producao.xml")); err == nil {
		t.Fatal("XML de produção não deveria passar no esquema da produção restrita")
	}
}

// O pacote de produção (fev/2026) ainda não aceita CNPJ alfanumérico.
func TestProducaoRecusaCNPJAlfanumerico(t *testing.T) {
	err := ValidarDPS(ambiente.Producao, lerReferencia(t, "dps_meepp.xml"))
	var ev *ErroValidacao
	if !errors.As(err, &ev) {
		t.Fatalf("esperava recusa do CNPJ alfanumérico no esquema de produção, veio %v", err)
	}
}

func TestElementoFaltando(t *testing.T) {
	xml := strings.Replace(string(lerReferencia(t, "dps_mei.xml")), "<tpEmit>1</tpEmit>", "", 1)
	err := ValidarDPS(ambiente.ProducaoRestrita, []byte(xml))
	var ev *ErroValidacao
	if !errors.As(err, &ev) || len(ev.Mensagens) == 0 {
		t.Fatalf("esperava erro de esquema, veio %v", err)
	}
	if !strings.Contains(err.Error(), "tpEmit") && !strings.Contains(err.Error(), "cLocEmi") {
		t.Fatalf("mensagem deveria apontar o elemento: %v", err)
	}
}

func TestPrefixoDeNamespaceForaDoEsquema(t *testing.T) {
	err := ValidarDPS(ambiente.ProducaoRestrita, []byte(`<?xml version="1.0"?><x/>`))
	if err == nil {
		t.Fatal("documento qualquer deveria ser recusado")
	}
}

func TestXMLMalFormado(t *testing.T) {
	err := ValidarDPS(ambiente.ProducaoRestrita, []byte(`<DPS><infDPS>`))
	if err == nil || !strings.Contains(err.Error(), "mal formado") {
		t.Fatalf("esperava 'mal formado', veio %v", err)
	}
}

// O esquema compilado é compartilhado: várias goroutines validam ao mesmo tempo.
// Rode com -race para conferir.
func TestValidacaoConcorrente(t *testing.T) {
	bom := lerReferencia(t, "dps_mei.xml")
	ruim := []byte(strings.Replace(string(bom), "<tpAmb>2</tpAmb>", "<tpAmb>9</tpAmb>", 1))
	var wg sync.WaitGroup
	erros := make(chan error, 64)
	for i := range 64 {
		wg.Go(func() {
			doc, deveFalhar := bom, false
			if i%2 == 1 {
				doc, deveFalhar = ruim, true
			}
			err := ValidarDPS(ambiente.ProducaoRestrita, doc)
			if (err != nil) != deveFalhar {
				erros <- err
			}
		})
	}
	wg.Wait()
	close(erros)
	for err := range erros {
		t.Errorf("resultado inesperado em validação concorrente: %v", err)
	}
}
