package dps

import (
	"bytes"
	"errors"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/ambiente"
)

var atualizar = flag.Bool("atualizar", false, "regrava os XMLs de referência em testdata/")

// Dados fictícios: CNPJ e CPF válidos de exemplo, sem relação com clientes reais.
func dpsMEI() DPS {
	return DPS{
		Ambiente:         ambiente.ProducaoRestrita,
		Emissao:          time.Date(2026, 11, 15, 10, 30, 0, 0, FusoBrasilia),
		VersaoAplicativo: "nfse-emissor 0.1.0",
		Serie:            1,
		Numero:           42,
		Competencia:      time.Date(2026, 11, 14, 0, 0, 0, 0, FusoBrasilia),
		MunicipioEmissor: "3513801",
		Prestador:        Prestador{CNPJ: "11.222.333/0001-81", Regime: MEI},
		Tomador:          &Tomador{Documento: "529.982.247-25", Nome: "Maria da Silva", Email: "maria@example.com"},
		Servico: Servico{
			CodigoTributacaoNacional: "060101",
			CodigoNBS:                "126011100",
			Descricao:                "Corte e escova",
			MunicipioPrestacao:       "3513801",
		},
		Valor: 8500,
	}
}

func dpsMEEPP() DPS {
	d := dpsMEI()
	p := Percentual(600)
	d.Prestador = Prestador{
		CNPJ: "12.ABC.345/01DE-35", IM: "12345", Regime: MEEPP,
		Apuracao: ApuracaoTudoPeloSN, PercentualTributosSN: &p,
	}
	d.Tomador = nil
	d.Valor = 123456
	return d
}

func TestID(t *testing.T) {
	got := ID("3513801", "11222333000181", 1, 42)
	want := "DPS" + "3513801" + "2" + "11222333000181" + "00001" + "000000000000042"
	if got != want {
		t.Fatalf("ID = %s, esperado %s", got, want)
	}
	if len(got) != 45 {
		t.Fatalf("ID deve ter 45 posições, tem %d", len(got))
	}
}

func TestCentavosEPercentual(t *testing.T) {
	casos := map[Centavos]string{0: "0.00", 5: "0.05", 8500: "85.00", 123456: "1234.56", -150: "-1.50"}
	for c, want := range casos {
		if got := c.Decimal(); got != want {
			t.Errorf("Centavos(%d) = %s, esperado %s", c, got, want)
		}
	}
	if got := Percentual(600).Decimal(); got != "6.00" {
		t.Errorf("Percentual(600) = %s", got)
	}
	if got := Percentual(1550).Decimal(); got != "15.50" {
		t.Errorf("Percentual(1550) = %s", got)
	}
}

// Compara com os XMLs de referência; rode `go test ./internal/dps -atualizar` para regravar.
// Cabeleireiro no estabelecimento do prestador, tributado integralmente
// (combinação do Anexo VIII; ver pacote rtc).
func ibscbsCabeleireiro() *IBSCBS {
	return &IBSCBS{CIndOp: "030101", CST: "000", CClassTrib: "000001"}
}

// Produção depois da entrada da NT 009 (07/12/2026): MEI com IBS/CBS.
func meiProducaoNT009() DPS {
	d := dpsMEI()
	d.Ambiente = ambiente.Producao
	d.Emissao = time.Date(2026, 12, 7, 10, 30, 0, 0, FusoBrasilia)
	d.Competencia = time.Date(2026, 12, 7, 0, 0, 0, 0, FusoBrasilia)
	d.IBSCBS = ibscbsCabeleireiro()
	return d
}

// ME/EPP do Simples em produção, competência de 2027 (IBS/CBS obrigatório
// para o Simples pelo Ato Conjunto RFB/CGIBS nº 7/2026), com tomador.
func meeppSimples2027() DPS {
	d := dpsMEEPP()
	d.Ambiente = ambiente.Producao
	d.Emissao = time.Date(2027, 1, 5, 9, 0, 0, 0, FusoBrasilia)
	d.Competencia = time.Date(2027, 1, 4, 0, 0, 0, 0, FusoBrasilia)
	d.Tomador = &Tomador{Documento: "529.982.247-25", Nome: "Maria da Silva"}
	d.IBSCBS = ibscbsCabeleireiro()
	return d
}

// chaveSubstituida é uma chave de acesso fictícia no formato do leiaute.
const chaveSubstituida = "351380" + "11222333000181" + "000000000000004100000000000001"

func substituicaoTeste() *Substituicao {
	return &Substituicao{Chave: chaveSubstituida, Motivo: SubstRejeicaoTomador,
		Justificativa: "  O cliente pediu   para corrigir o valor  "}
}

func TestMontarReferencia(t *testing.T) {
	meiProducao := dpsMEI()
	meiProducao.Ambiente = ambiente.Producao
	meeppIBSCBS := dpsMEEPP()
	meeppIBSCBS.IBSCBS = ibscbsCabeleireiro()
	meiIBSCBSProducao := meiProducao
	meiIBSCBSProducao.IBSCBS = ibscbsCabeleireiro()
	casos := map[string]DPS{
		"dps_mei.xml":                        dpsMEI(),
		"dps_meepp.xml":                      dpsMEEPP(),
		"dps_mei_producao.xml":               meiProducao,
		"dps_meepp_ibscbs.xml":               meeppIBSCBS,
		"dps_mei_ibscbs_producao.xml":        meiIBSCBSProducao,
		"dps_mei_ibscbs_producao_nt009.xml":  meiProducaoNT009(),
		"dps_meepp_ibscbs_producao_2027.xml": meeppSimples2027(),
		"dps_mei_substituicao.xml":           comSubstituicao(dpsMEI()),
		"dps_mei_substituicao_producao.xml":  comSubstituicao(meiProducao),
	}
	for arquivo, d := range casos {
		t.Run(arquivo, func(t *testing.T) {
			m, err := Montar(d)
			if err != nil {
				t.Fatalf("Montar: %v", err)
			}
			caminho := filepath.Join("testdata", arquivo)
			if *atualizar {
				if err := os.WriteFile(caminho, m.XML, 0o644); err != nil {
					t.Fatal(err)
				}
			}
			esperado, err := os.ReadFile(caminho)
			if err != nil {
				t.Fatalf("referência ausente (rode com -atualizar): %v", err)
			}
			if !bytes.Equal(m.XML, esperado) {
				t.Fatalf("XML diferente da referência %s\n--- gerado:\n%s\n--- referência:\n%s", arquivo, m.XML, esperado)
			}
		})
	}
}

func TestMontarMEI(t *testing.T) {
	m, err := Montar(dpsMEI())
	if err != nil {
		t.Fatal(err)
	}
	x := string(m.XML)
	deve := []string{
		`<?xml version="1.0" encoding="UTF-8"?><DPS xmlns="http://www.sped.fazenda.gov.br/nfse" versao="1.01">`,
		`Id="` + m.ID + `"`,
		`<tpAmb>2</tpAmb>`,
		`<dhEmi>2026-11-15T10:30:00-03:00</dhEmi>`,
		`<serie>1</serie><nDPS>42</nDPS><dCompet>2026-11-14</dCompet><tpEmit>1</tpEmit><finNFSe>0</finNFSe><cLocEmi>3513801</cLocEmi>`,
		`<prest><CNPJ>11222333000181</CNPJ><regTrib><opSimpNac>2</opSimpNac><regEspTrib>0</regEspTrib></regTrib></prest>`,
		`<toma><CPF>52998224725</CPF><xNome>Maria da Silva</xNome><email>maria@example.com</email></toma>`,
		`<vServ>85.00</vServ>`,
		`<tribMun><tribISSQN>1</tribISSQN><tpRetISSQN>1</tpRetISSQN></tribMun><totTrib><indTotTrib>0</indTotTrib></totTrib>`,
	}
	for _, trecho := range deve {
		if !strings.Contains(x, trecho) {
			t.Errorf("XML não contém %s\n%s", trecho, x)
		}
	}
	for _, proibido := range []string{"regApTribSN", "pTotTribSN", "pAliq", "xNome>EMPRESA", "\n", "ns0:", "ds:"} {
		if strings.Contains(x, proibido) {
			t.Errorf("XML de MEI não pode conter %q", proibido)
		}
	}
}

func TestMontarMEEPP(t *testing.T) {
	m, err := Montar(dpsMEEPP())
	if err != nil {
		t.Fatal(err)
	}
	x := string(m.XML)
	for _, trecho := range []string{
		`<CNPJ>12ABC34501DE35</CNPJ><IM>12345</IM>`,
		`<opSimpNac>3</opSimpNac><regApTribSN>1</regApTribSN><regEspTrib>0</regEspTrib>`,
		`<totTrib><pTotTribSN>6.00</pTotTribSN></totTrib>`,
		`<vServ>1234.56</vServ>`,
	} {
		if !strings.Contains(x, trecho) {
			t.Errorf("XML não contém %s", trecho)
		}
	}
	if strings.Contains(x, "indTotTrib") || strings.Contains(x, "<toma>") {
		t.Errorf("ME/EPP sem tomador não pode ter indTotTrib nem toma:\n%s", x)
	}
	if m.ID != "DPS3513801212ABC34501DE3500001000000000000042" {
		t.Errorf("ID com CNPJ alfanumérico = %s", m.ID)
	}
}

func TestMontarErros(t *testing.T) {
	casos := []struct {
		nome   string
		mudar  func(*DPS)
		espera string
	}{
		{"MEI com apuração", func(d *DPS) { d.Prestador.Apuracao = ApuracaoTudoPeloSN }, "E0162"},
		{"MEI com pTotTribSN", func(d *DPS) { p := Percentual(100); d.Prestador.PercentualTributosSN = &p }, "E0710"},
		{"ME/EPP sem apuração", func(d *DPS) {
			p := Percentual(600)
			d.Prestador.Regime, d.Prestador.PercentualTributosSN = MEEPP, &p
		}, "E0166"},
		{"ME/EPP sem pTotTribSN", func(d *DPS) { d.Prestador.Regime, d.Prestador.Apuracao = MEEPP, ApuracaoTudoPeloSN }, "pTotTribSN"},
		{"competência futura", func(d *DPS) { d.Competencia = d.Emissao.Add(24 * time.Hour) }, "não pode ser posterior"},
		{"valor zero", func(d *DPS) { d.Valor = 0 }, "maior que zero"},
		{"série fora da faixa", func(d *DPS) { d.Serie = 70000 }, "fora da faixa"},
		{"número zero", func(d *DPS) { d.Numero = 0 }, "número da DPS"},
		{"CPF do tomador inválido", func(d *DPS) { d.Tomador.Documento = "529.982.247-26" }, "tomador: CPF"},
		{"tomador sem nome", func(d *DPS) { d.Tomador.Nome = " " }, "E0233"},
		{"CNPJ do prestador inválido", func(d *DPS) { d.Prestador.CNPJ = "11222333000180" }, "prestador: CNPJ"},
		{"cTribNac curto", func(d *DPS) { d.Servico.CodigoTributacaoNacional = "0601" }, "cTribNac"},
		{"sem descrição", func(d *DPS) { d.Servico.Descricao = "" }, "descrição"},
		{"sem ambiente", func(d *DPS) { d.Ambiente = 0 }, "ambiente"},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			d := dpsMEI()
			c.mudar(&d)
			_, err := Montar(d)
			var ev *ErroValidacao
			if !errors.As(err, &ev) {
				t.Fatalf("esperava *ErroValidacao, veio %v", err)
			}
			if !strings.Contains(err.Error(), c.espera) {
				t.Fatalf("mensagem %q não contém %q", err, c.espera)
			}
		})
	}
}

func TestCompetenciaNoMesmoDiaEmFusoDiferente(t *testing.T) {
	d := dpsMEI()
	// 23:30 em Brasília é 02:30 UTC do dia seguinte: continua sendo o mesmo dia.
	d.Emissao = time.Date(2026, 11, 15, 23, 30, 0, 0, FusoBrasilia).UTC()
	d.Competencia = time.Date(2026, 11, 15, 0, 0, 0, 0, FusoBrasilia)
	m, err := Montar(d)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(m.XML), "<dhEmi>2026-11-15T23:30:00-03:00</dhEmi>") {
		t.Fatalf("dhEmi deve sair em -03:00:\n%s", m.XML)
	}
}

func TestFinNFSeSoNaProducaoRestrita(t *testing.T) {
	d := dpsMEI()
	d.Ambiente = ambiente.Producao
	m, err := Montar(d)
	if err != nil {
		t.Fatal(err)
	}
	x := string(m.XML)
	if strings.Contains(x, "finNFSe") {
		t.Fatalf("o leiaute de produção (v1.01-20260209) não tem finNFSe em infDPS:\n%s", x)
	}
	if !strings.Contains(x, "<tpAmb>1</tpAmb>") {
		t.Fatalf("tpAmb de produção deve ser 1:\n%s", x)
	}
}

// A posição do cNBS muda entre os leiautes (NT 009 x NT 004).
func TestPosicaoDoNBSPorLeiaute(t *testing.T) {
	restrita, err := Montar(dpsMEI())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(restrita.XML), "<cTribNac>060101</cTribNac><cNBS>126011100</cNBS><xDescServ>") {
		t.Fatalf("produção restrita: cNBS antes de xDescServ:\n%s", restrita.XML)
	}
	d := dpsMEI()
	d.Ambiente = ambiente.Producao
	producao, err := Montar(d)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(producao.XML), "</xDescServ><cNBS>126011100</cNBS></cServ>") {
		t.Fatalf("produção: cNBS depois de xDescServ:\n%s", producao.XML)
	}
}

// O grupo IBSCBS muda de forma entre os leiautes (NT 009 x NT 004).
func TestIBSCBSPorLeiaute(t *testing.T) {
	d := dpsMEI()
	d.IBSCBS = ibscbsCabeleireiro()
	restrita, err := Montar(d)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(restrita.XML), "<IBSCBS><cIndOp>030101</cIndOp><valores><trib><CST>000</CST><cClassTrib>000001</cClassTrib></trib></valores></IBSCBS></infDPS>") {
		t.Fatalf("produção restrita:\n%s", restrita.XML)
	}
	d.Ambiente = ambiente.Producao
	producao, err := Montar(d)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(producao.XML), "<IBSCBS><finNFSe>0</finNFSe><cIndOp>030101</cIndOp><indDest>0</indDest><valores><trib><gIBSCBS><CST>000</CST><cClassTrib>000001</cClassTrib></gIBSCBS></trib></valores></IBSCBS></infDPS>") {
		t.Fatalf("produção:\n%s", producao.XML)
	}
	// Sem o grupo, nada muda em relação às notas anteriores.
	if sem, _ := Montar(dpsMEI()); strings.Contains(string(sem.XML), "IBSCBS") {
		t.Fatal("IBSCBS sem ser pedido")
	}
}

// NT 009: indDest sai do grupo IBSCBS e fica obrigatório em infDPS, logo
// depois do tomador (ou do prestador, sem tomador), com ou sem IBS/CBS.
func TestIndDestEmInfDPSNaNT009(t *testing.T) {
	casos := map[string]struct {
		d      DPS
		trecho string
	}{
		"com tomador": {dpsMEI(), "</toma><indDest>0</indDest><serv>"},
		"sem tomador": {dpsMEEPP(), "</prest><indDest>0</indDest><serv>"},
	}
	for nome, c := range casos {
		m, err := Montar(c.d)
		if err != nil {
			t.Fatal(err)
		}
		if x := string(m.XML); !strings.Contains(x, c.trecho) || strings.Count(x, "indDest") != 2 {
			t.Errorf("%s:\n%s", nome, x)
		}
	}
	d := dpsMEI()
	d.Ambiente = ambiente.Producao // NT 004 (emissão em 15/11/2026): indDest só dentro do IBSCBS
	m, _ := Montar(d)
	if strings.Contains(string(m.XML), "indDest") {
		t.Fatalf("NT 004 sem IBSCBS não tem indDest:\n%s", m.XML)
	}
}

// A produção troca para a NT 009 pela hora da emissão (07/12/2026, em Brasília).
func TestProducaoTrocaDeLeiauteNaDataOficial(t *testing.T) {
	d := meiProducaoNT009()
	d.Emissao = time.Date(2026, 12, 6, 23, 59, 0, 0, FusoBrasilia)
	d.Competencia = d.Emissao
	antes, err := Montar(d)
	if err != nil {
		t.Fatal(err)
	}
	if x := string(antes.XML); strings.Contains(x, "<finNFSe>0</finNFSe><cLocEmi>") || !strings.Contains(x, "<gIBSCBS>") {
		t.Fatalf("06/12: ainda a NT 004:\n%s", x)
	}
	d.Emissao = time.Date(2026, 12, 7, 0, 0, 0, 0, FusoBrasilia)
	depois, err := Montar(d)
	if err != nil {
		t.Fatal(err)
	}
	x := string(depois.XML)
	for _, trecho := range []string{"<tpAmb>1</tpAmb>", "<tpEmit>1</tpEmit><finNFSe>0</finNFSe><cLocEmi>",
		"</toma><indDest>0</indDest><serv>", "<cTribNac>060101</cTribNac><cNBS>126011100</cNBS><xDescServ>",
		"<IBSCBS><cIndOp>030101</cIndOp><valores><trib><CST>000</CST>"} {
		if !strings.Contains(x, trecho) {
			t.Errorf("07/12: NT 009 sem %s\n%s", trecho, x)
		}
	}
	if strings.Contains(x, "gIBSCBS") {
		t.Errorf("07/12: gIBSCBS é da NT 004:\n%s", x)
	}
}

func TestIBSCBSErros(t *testing.T) {
	d := dpsMEI()
	d.Servico.CodigoNBS = ""
	d.IBSCBS = &IBSCBS{CIndOp: "3010", CST: "0", CClassTrib: "abc"}
	_, err := Montar(d)
	var ev *ErroValidacao
	if !errors.As(err, &ev) {
		t.Fatalf("esperava ErroValidacao, veio %v", err)
	}
	texto := strings.Join(ev.Itens, "\n")
	for _, trecho := range []string{"cIndOp", "CST", "cClassTrib", "NBS"} {
		if !strings.Contains(texto, trecho) {
			t.Errorf("faltou erro de %s em:\n%s", trecho, texto)
		}
	}
}

// ISS retido pelo tomador empresa: tpRetISSQN = 2 e a alíquota da ME/EPP.
func TestISSRetido(t *testing.T) {
	d := dpsMEEPP()
	d.Tomador = &Tomador{Documento: "11222333000181", Nome: "Empresa Tomadora"}
	d.ISSRetido = &RetencaoISS{Aliquota: 300}
	m, err := Montar(d)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(m.XML), "<tribMun><tribISSQN>1</tribISSQN><tpRetISSQN>2</tpRetISSQN><pAliq>3.00</pAliq></tribMun>") {
		t.Fatalf("XML:\n%s", m.XML)
	}
	// Sem retenção: não retido e sem alíquota (E0625).
	d.ISSRetido = nil
	m, _ = Montar(d)
	if !strings.Contains(string(m.XML), "<tpRetISSQN>1</tpRetISSQN></tribMun>") {
		t.Fatalf("sem retenção:\n%s", m.XML)
	}
	casos := map[string]func(*DPS){
		"MEI": func(x *DPS) {
			*x = dpsMEI()
			x.Tomador = &Tomador{Documento: "11222333000181", Nome: "E"}
			x.ISSRetido = &RetencaoISS{Aliquota: 300}
		},
		"alíquota baixa": func(x *DPS) { x.ISSRetido = &RetencaoISS{Aliquota: 150} },
		"alíquota alta":  func(x *DPS) { x.ISSRetido = &RetencaoISS{Aliquota: 501} },
		"tomador PF": func(x *DPS) {
			x.Tomador = &Tomador{Documento: "52998224725", Nome: "Maria"}
			x.ISSRetido = &RetencaoISS{Aliquota: 300}
		},
		"sem tomador": func(x *DPS) { x.Tomador = nil; x.ISSRetido = &RetencaoISS{Aliquota: 300} },
	}
	for nome, ajuste := range casos {
		x := dpsMEEPP()
		x.Tomador = &Tomador{Documento: "11222333000181", Nome: "Empresa"}
		ajuste(&x)
		if _, err := Montar(x); err == nil {
			t.Errorf("%s: deveria recusar", nome)
		}
	}
}

func comSubstituicao(d DPS) DPS {
	d.Substituicao = substituicaoTeste()
	return d
}

// O grupo subst vem logo depois de cLocEmi e antes de prest, nos dois leiautes.
func TestSubstituicaoNoXML(t *testing.T) {
	esperado := "<cLocEmi>3513801</cLocEmi><subst><chSubstda>" + chaveSubstituida +
		"</chSubstda><cMotivo>05</cMotivo><xMotivo>O cliente pediu para corrigir o valor</xMotivo></subst><prest>"
	for _, amb := range []ambiente.Ambiente{ambiente.ProducaoRestrita, ambiente.Producao} {
		d := comSubstituicao(dpsMEI())
		d.Ambiente = amb
		m, err := Montar(d)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(m.XML), esperado) {
			t.Errorf("%v:\n%s", amb, m.XML)
		}
	}
	// xMotivo é opcional no XSD: sem justificativa, o elemento não vai.
	d := comSubstituicao(dpsMEI())
	d.Substituicao.Justificativa = "   "
	m, err := Montar(d)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(m.XML), "xMotivo") || !strings.Contains(string(m.XML), "<cMotivo>05</cMotivo></subst>") {
		t.Fatalf("sem justificativa:\n%s", m.XML)
	}
	if sem, _ := Montar(dpsMEI()); strings.Contains(string(sem.XML), "subst") {
		t.Fatal("subst sem ser pedido")
	}
}

func TestSubstituicaoErros(t *testing.T) {
	casos := map[string]func(*Substituicao){
		"chave curta":         func(s *Substituicao) { s.Chave = "123" },
		"chave com minúscula": func(s *Substituicao) { s.Chave = "351380" + "11222333abc181" + strings.Repeat("0", 30) },
		"motivo inválido":     func(s *Substituicao) { s.Motivo = "06" },
		"motivo vazio":        func(s *Substituicao) { s.Motivo = "" },
		"justificativa curta": func(s *Substituicao) { s.Justificativa = "  curta   demais " },
		"justificativa longa": func(s *Substituicao) { s.Justificativa = strings.Repeat("a", JustificativaSubstMaxima+1) },
	}
	for nome, ajuste := range casos {
		d := comSubstituicao(dpsMEI())
		ajuste(d.Substituicao)
		_, err := Montar(d)
		var ev *ErroValidacao
		if !errors.As(err, &ev) || !strings.Contains(strings.Join(ev.Itens, ";"), "substituição") {
			t.Errorf("%s: esperava erro de substituição, veio %v", nome, err)
		}
	}
	d := comSubstituicao(dpsMEI())
	d.Substituicao.Justificativa = strings.Repeat("ã", JustificativaSubstMaxima)
	if _, err := Montar(d); err != nil {
		t.Fatalf("255 caracteres acentuados cabem: %v", err)
	}
}

func TestMotivosSubstituicao(t *testing.T) {
	for _, m := range MotivosSubstituicao {
		if !m.Valido() || m.Texto() == "Motivo desconhecido" {
			t.Errorf("motivo %s", m)
		}
	}
	if MotivoSubstituicao("1").Valido() || MotivoSubstituicao("07").Texto() != "Motivo desconhecido" {
		t.Fatal("motivo fora do leiaute")
	}
}
