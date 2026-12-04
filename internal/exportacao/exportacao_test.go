package exportacao

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"os"
	"strings"
	"testing"
	"time"
)

func lerArquivo(t *testing.T, nome string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/" + nome)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// DPS de MEI, sem NFS-e (nota antiga do simulador): os dados vêm da DPS.
const dpsMEI = `<?xml version="1.0" encoding="UTF-8"?><DPS xmlns="http://www.sped.fazenda.gov.br/nfse" versao="1.01"><infDPS Id="DPS351380121122233300018100001000000000000007"><tpAmb>2</tpAmb><dhEmi>2026-11-15T10:30:00-03:00</dhEmi><verAplic>x</verAplic><serie>1</serie><nDPS>7</nDPS><dCompet>2026-11-14</dCompet><tpEmit>1</tpEmit><cLocEmi>3513801</cLocEmi><prest><CNPJ>11222333000181</CNPJ><regTrib><opSimpNac>2</opSimpNac><regEspTrib>0</regEspTrib></regTrib></prest><toma><CPF>52998224725</CPF><xNome>Maria da Silva</xNome></toma><serv><locPrest><cLocPrestacao>3513801</cLocPrestacao></locPrest><cServ><cTribNac>060101</cTribNac><xDescServ>Corte; escova "lisa"</xDescServ></cServ></serv><valores><vServPrest><vServ>85.00</vServ></vServPrest><trib><tribMun><tribISSQN>1</tribISSQN><tpRetISSQN>1</tpRetISSQN></tribMun><totTrib><indTotTrib>0</indTotTrib></totTrib></trib></valores></infDPS></DPS>`

func igual[T comparable](a *T, b T) bool { return a != nil && *a == b }

func TestCompletarDoXMLDaNFSe(t *testing.T) {
	n := Nota{PrestadorRazao: "Salão da Ana", XMLNFSe: lerArquivo(t, "nfse-salao-retido.xml"), TomadorDoc: "000"}
	if err := n.CompletarDoXML(); err != nil {
		t.Fatal(err)
	}
	if n.PrestadorCNPJ != "11222333000181" || n.PrestadorIM != "12345" || n.Serie != 1 || n.NumeroDPS != 42 ||
		n.IDDPS != "DPS355030821122233300018100001000000000000042" || n.NumeroNFSe != "42" ||
		n.ChaveAcesso != "35503082211222333000181000000000004226110000000017" ||
		n.EmitidaEm.Format(time.RFC3339) != "2026-11-10T14:32:05-03:00" || n.Competencia.Format("2006-01-02") != "2026-11-09" {
		t.Fatalf("identificação: %+v", n)
	}
	if n.TomadorDoc != "45723174000110" || n.TomadorNome != "José Conceição Eventos ME" || n.TomadorMunicipio != "Rio de Janeiro" || n.TomadorUF != "RJ" {
		t.Fatalf("tomador: %q %q %q %q", n.TomadorDoc, n.TomadorNome, n.TomadorMunicipio, n.TomadorUF)
	}
	if n.CodigoTributacao != "060101" || n.CodigoNBS != "126011100" || n.MunicipioPrestacao != "3550308" ||
		n.MunicipioIncidencia != "3550308" || n.MunicipioIncidenciaNome != "São Paulo" {
		t.Fatalf("códigos: %+v", n)
	}
	if n.Valor != 100000 || n.Deducoes != nil || !igual(n.BaseCalculo, 100000) || !igual(n.AliquotaISS, 250) ||
		!igual(n.ValorISS, 2500) || !igual(n.ValorLiquido, 97500) || !n.ISSRetido {
		t.Fatalf("valores: %+v", n)
	}
	x := n.IBSCBS
	if x == nil || x.CIndOp != "100301" || x.CST != "000" || x.CClassTrib != "000001" || !igual(x.BaseCalculo, 100000) ||
		!igual(x.AliquotaUF, 10) || !igual(x.AliquotaMun, 0) || !igual(x.AliquotaCBS, 90) || !igual(x.ValorIBSUF, 100) ||
		!igual(x.ValorIBSMun, 0) || !igual(x.ValorIBS, 100) || !igual(x.ValorCBS, 900) || !igual(x.ValorTotalNF, 101000) {
		t.Fatalf("IBS/CBS: %+v", x)
	}
	if n.Descricao != "Penteado e maquiagem" || n.Cotas == nil || *n.Cotas != (CotasSalao{CotaSalao: 40000,
		ProfissionalNome: "Bia Lima", ProfissionalCNPJ: "45997418000153", CotaProfissional: 60000}) {
		t.Fatalf("cotas: %q %+v", n.Descricao, n.Cotas)
	}
	if n.PrestadorRazao != "Salão da Ana" {
		t.Fatal("o que o XML não tem fica como estava")
	}
}

func TestCompletarDoXMLSoComDPS(t *testing.T) {
	n := Nota{XMLDPS: []byte(dpsMEI), ChaveAcesso: "chave-do-banco", EmitidaEm: time.Date(2026, 11, 15, 13, 31, 0, 0, time.UTC)}
	if err := n.CompletarDoXML(); err != nil {
		t.Fatal(err)
	}
	if n.NumeroDPS != 7 || n.TomadorDoc != "52998224725" || n.Valor != 8500 || n.ISSRetido || n.BaseCalculo != nil ||
		n.AliquotaISS != nil || n.IBSCBS != nil || n.Cotas != nil || n.Descricao != `Corte; escova "lisa"` ||
		n.ChaveAcesso != "chave-do-banco" || n.EmitidaEm.IsZero() || n.NumeroNFSe != "" {
		t.Fatalf("só DPS: %+v", n)
	}
	if err := (&Nota{XMLDPS: []byte("<x/>")}).CompletarDoXML(); err != ErrSemXML {
		t.Fatalf("sem XML: %v", err)
	}
}

func TestDataDoEvento(t *testing.T) {
	if d := DataDoEvento(lerArquivo(t, "evento-cancelamento.xml")); d.Format(time.RFC3339) != "2026-12-03T09:15:00-03:00" {
		t.Fatalf("data: %v", d)
	}
	if d := DataDoEvento([]byte("<evento><chNFSe>1</chNFSe></evento>")); !d.IsZero() {
		t.Fatalf("sem dhProc: %v", d)
	}
}

func TestCentesimos(t *testing.T) {
	for s, quer := range map[string]int64{"1234.50": 123450, "5": 500, "0.1": 10, "2.5": 250, "-3.00": -300, "0.00": 0} {
		if v, ok := centesimos(s); !ok || v != quer {
			t.Errorf("%q: %d %v", s, v, ok)
		}
	}
	for _, s := range []string{"", "1.234", "1,00", "a", ".5", "1.2.3"} {
		if _, ok := centesimos(s); ok {
			t.Errorf("aceitou %q", s)
		}
	}
}

func notasDeExemplo(t *testing.T) []Nota {
	t.Helper()
	cancelada := Nota{PrestadorRazao: "Salão da Ana", XMLNFSe: lerArquivo(t, "nfse-salao-retido.xml"),
		XMLCancelamento: lerArquivo(t, "evento-cancelamento.xml"), Situacao: Cancelada,
		CanceladaEm: time.Date(2026, 12, 3, 12, 15, 0, 0, time.UTC), CanceladaAposFechamento: true}
	mei := Nota{PrestadorRazao: "Salão da Ana", XMLDPS: []byte(dpsMEI), Situacao: Emitida, ChaveAcesso: "X",
		EmitidaEm: time.Date(2026, 11, 15, 13, 31, 0, 0, time.UTC)}
	anterior := cancelada
	anterior.DeMesAnterior = true
	lista := []Nota{anterior, mei, cancelada}
	for i := range lista {
		if err := lista[i].CompletarDoXML(); err != nil {
			t.Fatal(err)
		}
	}
	Ordenar(lista)
	return lista
}

func TestPlanilhaCompleta(t *testing.T) {
	notas := notasDeExemplo(t)
	if !notas[2].DeMesAnterior || notas[0].NumeroDPS != 42 || notas[1].NumeroDPS != 7 {
		t.Fatalf("ordem: %d %d %v", notas[0].NumeroDPS, notas[1].NumeroDPS, notas[2].DeMesAnterior)
	}
	var b bytes.Buffer
	if err := (PlanilhaCompleta{}).Escrever(&b, notas); err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(b.Bytes(), []byte("\xef\xbb\xbf")) || !bytes.Contains(b.Bytes(), []byte("\r\n")) {
		t.Fatal("UTF-8 com BOM e CRLF")
	}
	r := csv.NewReader(bytes.NewReader(b.Bytes()[3:]))
	r.Comma = ';'
	linhas, err := r.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(linhas) != 4 {
		t.Fatalf("%d linhas", len(linhas))
	}
	col := map[string]int{}
	for i, c := range linhas[0] {
		col[c] = i
	}
	if len(col) != len(colunasPlanilha) {
		t.Fatal("coluna repetida")
	}
	campo := func(l int, nome string) string {
		i, ok := col[nome]
		if !ok {
			t.Fatalf("sem a coluna %s", nome)
		}
		return linhas[l][i]
	}
	quer := map[string]string{
		"registro": "nota do mês", "prestador_cnpj": "11.222.333/0001-81", "prestador_razao_social": "Salão da Ana",
		"prestador_inscricao_municipal": "12345", "serie_dps": "1", "numero_dps": "42", "numero_nfse": "42",
		"chave_acesso": "35503082211222333000181000000000004226110000000017", "data_emissao": "10/11/2026 14:32",
		"data_competencia": "09/11/2026", "situacao": "cancelada", "data_cancelamento": "03/12/2026 09:15",
		"cancelada_apos_fechamento": "sim", "tomador_documento": "45.723.174/0001-10",
		"tomador_nome": "José Conceição Eventos ME", "tomador_municipio": "Rio de Janeiro", "tomador_uf": "RJ",
		"codigo_tributacao_nacional": "060101", "codigo_nbs": "126011100", "municipio_prestacao": "3550308",
		"valor_servico": "1000,00", "deducoes": "", "base_calculo_iss": "1000,00", "aliquota_iss": "2,50",
		"valor_iss": "25,00", "iss_retido": "sim", "valor_liquido": "975,00",
		"municipio_incidencia_codigo": "3550308", "municipio_incidencia": "São Paulo",
		"ibscbs_cind_op": "100301", "ibscbs_cst": "000", "ibscbs_cclasstrib": "000001", "ibscbs_base_calculo": "1000,00",
		"ibs_uf_aliquota": "0,10", "ibs_mun_aliquota": "0,00", "cbs_aliquota": "0,90", "ibs_uf_valor": "1,00",
		"ibs_mun_valor": "0,00", "ibs_valor": "1,00", "cbs_valor": "9,00", "total_nf_com_ibscbs": "1010,00",
		"salao_cota_parte": "400,00", "profissional_parceiro_nome": "Bia Lima",
		"profissional_parceiro_cnpj": "45.997.418/0001-53", "profissional_parceiro_cota_parte": "600,00",
		"descricao": "Penteado e maquiagem",
	}
	for nome, v := range quer {
		if got := campo(1, nome); got != v {
			t.Errorf("%s: %q, quer %q", nome, got, v)
		}
	}
	// MEI sem NFS-e: o que não existe fica vazio; ISS não retido.
	for nome, v := range map[string]string{"numero_dps": "7", "numero_nfse": "", "tomador_documento": "529.982.247-25",
		"situacao": "emitida", "data_cancelamento": "", "cancelada_apos_fechamento": "", "base_calculo_iss": "",
		"aliquota_iss": "", "iss_retido": "não", "ibscbs_cst": "", "salao_cota_parte": "", "valor_servico": "85,00",
		"data_emissao": "15/11/2026 10:31", "descricao": `Corte; escova "lisa"`} {
		if got := campo(2, nome); got != v {
			t.Errorf("MEI %s: %q, quer %q", nome, got, v)
		}
	}
	if campo(3, "registro") != "cancelamento de nota de mês anterior" || campo(3, "situacao") != "cancelada" {
		t.Fatalf("mês anterior: %v", linhas[3])
	}
}

func TestXMLsZIP(t *testing.T) {
	notas := notasDeExemplo(t)
	var b bytes.Buffer
	if err := (XMLsZIP{}).Escrever(&b, notas); err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(b.Bytes()), int64(b.Len()))
	if err != nil {
		t.Fatal(err)
	}
	nomes := []string{}
	for _, f := range z.File {
		nomes = append(nomes, f.Name)
	}
	quer := "Cancelamento-35503082211222333000181000000000004226110000000017.xml DPS-DPS351380121122233300018100001000000000000007.xml NFSe-35503082211222333000181000000000004226110000000017.xml"
	if strings.Join(nomes, " ") != quer {
		t.Fatalf("arquivos: %v", nomes)
	}
	// Só a nota de mês anterior: vai só o cancelamento.
	b.Reset()
	if err := (XMLsZIP{}).Escrever(&b, notas[2:]); err != nil {
		t.Fatal(err)
	}
	z, _ = zip.NewReader(bytes.NewReader(b.Bytes()), int64(b.Len()))
	if len(z.File) != 1 || !strings.HasPrefix(z.File[0].Name, "Cancelamento-") {
		t.Fatalf("mês anterior: %v", z.File)
	}
	if err := (XMLsZIP{}).Escrever(&b, nil); err != ErrNenhumXML {
		t.Fatalf("vazio: %v", err)
	}
}

func TestRegistro(t *testing.T) {
	codigos := map[string]bool{}
	for _, l := range Leiautes() {
		if l.Codigo() == "" || l.Nome() == "" || l.Descricao() == "" || !strings.HasPrefix(l.Extensao(), ".") || codigos[l.Codigo()] {
			t.Fatalf("leiaute incompleto ou repetido: %q", l.Codigo())
		}
		codigos[l.Codigo()] = true
		if achado, ok := Buscar(l.Codigo()); !ok || achado.Codigo() != l.Codigo() {
			t.Fatalf("buscar %q", l.Codigo())
		}
	}
	if _, ok := Buscar("dominio-txt"); ok {
		t.Fatal("código inexistente")
	}
}
