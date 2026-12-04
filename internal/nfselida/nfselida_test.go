package nfselida

import (
	"bytes"
	"testing"
	"time"
)

// NFS-e no leiaute do governo (o simulador gera assim): a DPS vai dentro.
const nfse = `<?xml version="1.0" encoding="UTF-8"?><NFSe xmlns="http://www.sped.fazenda.gov.br/nfse" versao="1.01"><infNFSe Id="NFS35138012211222333000181000000000000126110000000017"><nNFSe>12</nNFSe><dhProc>2026-11-10T14:32:05-03:00</dhProc><DPS versao="1.01"><infDPS Id="DPS351380121122233300018100001000000000000012"><tpAmb>2</tpAmb><dhEmi>2026-11-10T14:30:00-03:00</dhEmi><verAplic>x</verAplic><serie>1</serie><nDPS>12</nDPS><dCompet>2026-11-03</dCompet><tpEmit>1</tpEmit><cLocEmi>3513801</cLocEmi><prest><CNPJ>11222333000181</CNPJ></prest><toma><CPF>52998224725</CPF><xNome>Maria Souza</xNome><email>maria@example.com</email></toma><serv><cServ><cTribNac>060101</cTribNac><xDescServ>Corte de cabelo</xDescServ></cServ></serv><valores><vServPrest><vServ>1234.50</vServ></vServPrest></valores></infDPS></DPS></infNFSe></NFSe>`

func TestLer(t *testing.T) {
	l, err := Ler([]byte(nfse))
	if err != nil {
		t.Fatal(err)
	}
	if l.DPSID != "DPS351380121122233300018100001000000000000012" || l.TipoAmbiente != 2 || l.CNPJ != "11222333000181" ||
		l.Municipio != "3513801" || l.Serie != 1 || l.Numero != 12 || l.Valor != 123450 || l.TomadorDoc != "52998224725" ||
		l.TomadorNome != "Maria Souza" || l.TomadorEmail != "maria@example.com" || l.Descricao != "Corte de cabelo" ||
		l.DataServico.Format("2006-01-02") != "2026-11-03" || l.ProcessadaEm.IsZero() {
		t.Fatalf("lida: %+v", l)
	}
	if !bytes.HasPrefix(l.DPSXML, []byte("<DPS")) || !bytes.Contains(l.DPSXML, []byte("<nDPS>12</nDPS>")) {
		t.Fatalf("DPS dentro: %s", l.DPSXML)
	}
	_ = time.Now
}

func TestLerRecusaOQueNaoEhNFSe(t *testing.T) {
	for _, x := range []string{"", "<x/>", "<NFSe><infNFSe/></NFSe>", "<DPS><infDPS/></DPS>"} {
		if _, err := Ler([]byte(x)); err == nil {
			t.Fatalf("aceitou %q", x)
		}
	}
}
