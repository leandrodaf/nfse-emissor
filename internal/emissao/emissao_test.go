package emissao

import (
	"strings"
	"testing"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/ambiente"
	"github.com/leandrodaf/nfse-emissor/internal/cert"
	"github.com/leandrodaf/nfse-emissor/internal/cert/certteste"
	"github.com/leandrodaf/nfse-emissor/internal/clientes"
	"github.com/leandrodaf/nfse-emissor/internal/dps"
	"github.com/leandrodaf/nfse-emissor/internal/notas"
)

func TestPrepararNotaDeMEEPP(t *testing.T) {
	cad := certteste.Nova(t, certteste.Opcoes{})
	c, err := cert.Abrir(cad.PFX, certteste.Senha)
	if err != nil {
		t.Fatal(err)
	}
	p := dps.Percentual(600)
	cli := clientes.Cliente{CNPJ: "11222333000181", RazaoSocial: "Studio", Municipio: "3513801", Regime: dps.MEEPP,
		Apuracao: dps.ApuracaoTudoPeloSN, PercentualTributosSN: &p, Serie: 3, Ambiente: ambiente.ProducaoRestrita}
	sv := clientes.Servico{CodigoTributacaoNacional: "060101", CodigoNBS: "126011100", Descricao: "Corte de cabelo"}
	agora := time.Now()
	n := notas.Nota{DataServico: notas.Dia(agora), Valor: 8500, TomadorDoc: "52998224725", TomadorNome: "Maria"}

	id, xml, err := Preparar(DPS(Entrada{Cliente: cli, Servico: sv, Nota: n, Numero: 7, Agora: agora, VersaoAplicativo: "teste"}), c)
	if err != nil {
		t.Fatal(err)
	}
	if id != "DPS351380121122233300018100003000000000000007" {
		t.Fatalf("Id: %s", id)
	}
	x := string(xml)
	for _, trecho := range []string{"<xDescServ>Corte de cabelo</xDescServ>", "<cNBS>126011100</cNBS>",
		"<pTotTribSN>6.00</pTotTribSN>", "<CPF>52998224725</CPF>", "<vServ>85.00</vServ>", "<Signature"} {
		if !strings.Contains(x, trecho) {
			t.Errorf("XML sem %s", trecho)
		}
	}
	// A descrição da nota substitui a padrão do serviço.
	n.Descricao = "Corte e escova"
	_, xml, err = Preparar(DPS(Entrada{Cliente: cli, Servico: sv, Nota: n, Numero: 8, Agora: agora, VersaoAplicativo: "teste"}), c)
	if err != nil || !strings.Contains(string(xml), "<xDescServ>Corte e escova</xDescServ>") {
		t.Fatalf("descrição da nota: %v", err)
	}
}
