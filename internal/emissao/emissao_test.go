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

// Com IBS/CBS no serviço, a DPS assinada leva o grupo no leiaute do ambiente e
// passa na conferência (assinatura + XSD) dos dois ambientes.
func TestPrepararComIBSCBS(t *testing.T) {
	cad := certteste.Nova(t, certteste.Opcoes{})
	c, err := cert.Abrir(cad.PFX, certteste.Senha)
	if err != nil {
		t.Fatal(err)
	}
	sv := clientes.Servico{CodigoTributacaoNacional: "060101", CodigoNBS: "126021000", Descricao: "Corte",
		CIndOp: "030101", CST: "000", CClassTrib: "000001"}
	agora := time.Now()
	n := notas.Nota{DataServico: notas.Dia(agora), Valor: 8500}
	quer := map[ambiente.Ambiente]string{
		ambiente.ProducaoRestrita: "<IBSCBS><cIndOp>030101</cIndOp><indDest>0</indDest><valores><trib><CST>000</CST><cClassTrib>000001</cClassTrib></trib></valores></IBSCBS>",
		ambiente.Producao:         "<IBSCBS><finNFSe>0</finNFSe><cIndOp>030101</cIndOp><indDest>0</indDest><valores><trib><gIBSCBS><CST>000</CST><cClassTrib>000001</cClassTrib></gIBSCBS></trib></valores></IBSCBS>",
	}
	for amb, trecho := range quer {
		cli := clientes.Cliente{CNPJ: "11222333000181", RazaoSocial: "Studio", Municipio: "3513801", Regime: dps.MEI,
			Serie: 1, Ambiente: amb}
		_, xml, err := Preparar(DPS(Entrada{Cliente: cli, Servico: sv, Nota: n, Numero: 1, Agora: agora, VersaoAplicativo: "teste"}), c)
		if err != nil {
			t.Fatalf("%v: %v", amb, err)
		}
		if !strings.Contains(string(xml), trecho) {
			t.Errorf("%v: XML sem o grupo IBSCBS esperado:\n%s", amb, xml)
		}
	}
}

// ISS retido: só com tomador empresa; a DPS assinada passa no XSD dos dois ambientes.
func TestPrepararComISSRetido(t *testing.T) {
	cad := certteste.Nova(t, certteste.Opcoes{})
	c, err := cert.Abrir(cad.PFX, certteste.Senha)
	if err != nil {
		t.Fatal(err)
	}
	p := dps.Percentual(600)
	agora := time.Now()
	sv := clientes.Servico{CodigoTributacaoNacional: "060101", CodigoNBS: "126011100", Descricao: "Corte de cabelo"}
	for _, amb := range []ambiente.Ambiente{ambiente.ProducaoRestrita, ambiente.Producao} {
		cli := clientes.Cliente{CNPJ: "11222333000181", RazaoSocial: "Studio", Municipio: "3513801", Regime: dps.MEEPP,
			Apuracao: dps.ApuracaoTudoPeloSN, PercentualTributosSN: &p, Serie: 3, Ambiente: amb, ISSRetido: true, AliquotaISS: 250}
		empresa := notas.Nota{DataServico: notas.Dia(agora), Valor: 8500, TomadorDoc: "45997418000153", TomadorNome: "Hotel X"}
		_, xml, err := Preparar(DPS(Entrada{Cliente: cli, Servico: sv, Nota: empresa, Numero: 7, Agora: agora, VersaoAplicativo: "teste"}), c)
		if err != nil {
			t.Fatalf("%v: %v", amb, err)
		}
		if !strings.Contains(string(xml), "<tpRetISSQN>2</tpRetISSQN><pAliq>2.50</pAliq>") {
			t.Fatalf("%v: tomador empresa retém:\n%s", amb, xml)
		}
		pessoa := empresa
		pessoa.TomadorDoc = "52998224725"
		_, xml, err = Preparar(DPS(Entrada{Cliente: cli, Servico: sv, Nota: pessoa, Numero: 8, Agora: agora, VersaoAplicativo: "teste"}), c)
		if err != nil || !strings.Contains(string(xml), "<tpRetISSQN>1</tpRetISSQN>") || strings.Contains(string(xml), "pAliq") {
			t.Fatalf("%v: pessoa física não retém: %v", amb, err)
		}
	}
}

// Salão-parceiro: as cotas vão na discriminação e a DPS assinada passa no XSD.
func TestPrepararSalaoParceiro(t *testing.T) {
	cad := certteste.Nova(t, certteste.Opcoes{})
	c, err := cert.Abrir(cad.PFX, certteste.Senha)
	if err != nil {
		t.Fatal(err)
	}
	cli := clientes.Cliente{CNPJ: "11222333000181", RazaoSocial: "Salão da Ana", Municipio: "3513801", Regime: dps.MEI,
		Serie: 1, Ambiente: ambiente.ProducaoRestrita, SalaoParceiro: true}
	sv := clientes.Servico{CodigoTributacaoNacional: "060101", CodigoNBS: "126011100", Descricao: "Corte de cabelo"}
	prof := &clientes.Profissional{Nome: "Ana Lima", CNPJ: "45997418000153", Cota: 6000}
	agora := time.Now()
	n := notas.Nota{DataServico: notas.Dia(agora), Valor: 8501, ProfissionalCNPJ: "45997418000153"}
	_, xml, err := Preparar(DPS(Entrada{Cliente: cli, Servico: sv, Nota: n, Numero: 1, Agora: agora, VersaoAplicativo: "t", Profissional: prof}), c)
	if err != nil {
		t.Fatal(err)
	}
	want := "Corte de cabelo | Salão-parceiro (Lei 13.352/2016): cota-parte do salão Salão da Ana, R$ 34,01; " +
		"cota-parte do profissional-parceiro Ana Lima, CNPJ 45.997.418/0001-53, R$ 51,00."
	if !strings.Contains(string(xml), want) {
		t.Fatalf("discriminação:\n%s", xml)
	}
}
