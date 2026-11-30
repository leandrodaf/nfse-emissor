package simulador

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/beevik/etree"

	"github.com/leandrodaf/nfse-emissor/internal/danfse"
)

const dpsAssinada = `<DPS xmlns="http://www.sped.fazenda.gov.br/nfse" versao="1.01"><infDPS Id="DPS351620021122233300018100001000000000000012"><tpAmb>2</tpAmb><dhEmi>2026-11-10T14:31:50-03:00</dhEmi><verAplic>t</verAplic><serie>1</serie><nDPS>12</nDPS><dCompet>2026-11-10</dCompet><tpEmit>1</tpEmit><cLocEmi>3516200</cLocEmi><prest><CNPJ>11222333000181</CNPJ><regTrib><opSimpNac>2</opSimpNac><regEspTrib>0</regEspTrib></regTrib></prest><serv><locPrest><cLocPrestacao>3516200</cLocPrestacao></locPrest><cServ><cTribNac>060101</cTribNac><xDescServ>Corte</xDescServ></cServ></serv><valores><vServPrest><vServ>90.00</vServ></vServPrest></valores></infDPS><Signature xmlns="http://www.w3.org/2000/09/xmldsig#"><SignedInfo>  <x/>  </SignedInfo></Signature></DPS>`

func TestNFSeSimulada(t *testing.T) {
	id := "DPS351620021122233300018100001000000000000012"
	chave := ChaveDe(id)
	x, err := nfseSimulada([]byte(dpsAssinada), chave, "SALÃO DA ANA LTDA", time.Date(2026, 11, 10, 17, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	doc := etree.NewDocument()
	if err := doc.ReadFromBytes(x); err != nil {
		t.Fatal(err)
	}
	for caminho, quer := range map[string]string{
		"./NFSe/infNFSe/emit/xNome":                     "SALÃO DA ANA LTDA",
		"./NFSe/infNFSe/emit/enderNac/UF":               "SP",
		"./NFSe/infNFSe/valores/vLiq":                   "90.00",
		"./NFSe/infNFSe/nNFSe":                          "12",
		"./NFSe/infNFSe/dhProc":                         "2026-11-10T14:00:00-03:00",
		"./NFSe/infNFSe/DPS/infDPS/serv/cServ/cTribNac": "060101",
	} {
		if e := doc.FindElement(caminho); e == nil || e.Text() != quer {
			t.Errorf("%s: quer %q", caminho, quer)
		}
	}
	if id := doc.FindElement("./NFSe/infNFSe").SelectAttrValue("Id", ""); id != "NFS"+chave {
		t.Errorf("Id = %q", id)
	}
	// A DPS assinada vai byte a byte (espaços inclusive), senão a assinatura quebra.
	if !strings.Contains(string(x), "<SignedInfo>  <x/>  </SignedInfo>") {
		t.Error("DPS reescrita dentro da NFS-e")
	}
	// E o DANFSe oficial aceita a nota simulada.
	if _, err := danfse.Gerar(context.Background(), x, danfse.Opcoes{}); err != nil {
		t.Fatalf("DANFSe da nota simulada: %v", err)
	}
}

func TestRazaoEUF(t *testing.T) {
	if r := razaoDoCertificado("EMPRESA TESTE LTDA:11222333000181"); r != "EMPRESA TESTE LTDA" {
		t.Error(r)
	}
	if r := razaoDoCertificado("SEM CNPJ"); r != "SEM CNPJ" {
		t.Error(r)
	}
	for cMun, uf := range map[string]string{"3516200": "SP", "4314902": "RS", "5300108": "DF", "": "SP"} {
		if got := ufDoMunicipio(cMun); got != uf {
			t.Errorf("%q → %s, quer %s", cMun, got, uf)
		}
	}
}
