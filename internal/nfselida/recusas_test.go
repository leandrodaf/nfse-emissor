package nfselida

import (
	"strings"
	"testing"
)

// Campos obrigatórios estragados: a nota não é trazida (melhor recusar que gravar errado).
func TestLerRecusaCamposInvalidos(t *testing.T) {
	for nome, troca := range map[string][2]string{
		"tpAmb":       {"<tpAmb>2</tpAmb>", "<tpAmb>x</tpAmb>"},
		"série":       {"<serie>1</serie>", "<serie>um</serie>"},
		"número":      {"<nDPS>12</nDPS>", "<nDPS>doze</nDPS>"},
		"competência": {"<dCompet>2026-11-03</dCompet>", "<dCompet>03/11/2026</dCompet>"},
		"valor zero":  {"<vServ>1234.50</vServ>", "<vServ>0.00</vServ>"},
		"valor lixo":  {"<vServ>1234.50</vServ>", "<vServ>abc</vServ>"},
		"sem Id":      {`<infDPS Id="DPS351380121122233300018100001000000000000012">`, "<infDPS>"},
	} {
		x := strings.Replace(nfse, troca[0], troca[1], 1)
		if x == nfse {
			t.Fatalf("%s: o trecho não está no XML de exemplo", nome)
		}
		if _, err := Ler([]byte(x)); err == nil {
			t.Errorf("%s: deveria recusar", nome)
		}
	}
}

// Tomador empresa (CNPJ) e NFS-e sem dhProc.
func TestLerTomadorCNPJESemProcessamento(t *testing.T) {
	x := strings.Replace(nfse, "<CPF>52998224725</CPF>", "<CNPJ>45997418000153</CNPJ>", 1)
	x = strings.Replace(x, "<dhProc>2026-11-10T14:32:05-03:00</dhProc>", "", 1)
	l, err := Ler([]byte(x))
	if err != nil || l.TomadorDoc != "45997418000153" || !l.ProcessadaEm.IsZero() {
		t.Fatalf("tomador CNPJ: %+v %v", l, err)
	}
}
