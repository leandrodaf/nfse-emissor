package xsd

import (
	"errors"
	"os"
	"strings"
	"sync"
	"testing"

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
	for _, nome := range []string{"dps_mei.xml", "dps_meepp.xml", "dps_meepp_ibscbs.xml"} {
		t.Run(nome, func(t *testing.T) {
			if err := ValidarDPS(ambiente.ProducaoRestrita, lerReferencia(t, nome)); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestReferenciaValidaNaProducao(t *testing.T) {
	// Exige a correção do padrão de série (^...$) aplicada ao pacote de produção.
	for _, nome := range []string{"dps_mei_producao.xml", "dps_mei_ibscbs_producao.xml"} {
		if err := ValidarDPS(ambiente.Producao, lerReferencia(t, nome)); err != nil {
			t.Fatalf("%s: %v", nome, err)
		}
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

// O XML da produção restrita tem finNFSe, que o esquema de produção não conhece.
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
