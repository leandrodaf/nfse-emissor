package exportacao

import (
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/beevik/etree"

	"github.com/leandrodaf/nfse-emissor/internal/danfse"
	"github.com/leandrodaf/nfse-emissor/internal/documento"
	"github.com/leandrodaf/nfse-emissor/internal/dps"
	"github.com/leandrodaf/nfse-emissor/internal/formato"
)

// ErrSemXML: a nota não tem XML legível (nem da NFS-e, nem da DPS).
var ErrSemXML = errors.New("a nota não tem XML legível")

// CompletarDoXML preenche os campos fiscais a partir do XML da NFS-e
// autorizada (n.XMLNFSe) ou, sem ele, da DPS enviada (n.XMLDPS). O XML é o
// documento fiscal: vale sobre o que o banco diz. Campos que o XML não traz
// ficam como estavam. Leiaute: NFS-e/DPS v1.01 (Sistema Nacional).
func (n *Nota) CompletarDoXML() error {
	var infN, inf *etree.Element
	if len(n.XMLNFSe) > 0 {
		if doc, err := ler(n.XMLNFSe); err == nil {
			if infN = doc.FindElement("//infNFSe"); infN != nil {
				inf = infN.FindElement("./DPS/infDPS")
			}
		}
	}
	if inf == nil && len(n.XMLDPS) > 0 {
		if doc, err := ler(n.XMLDPS); err == nil {
			inf = doc.FindElement("//infDPS")
		}
	}
	if inf == nil {
		return ErrSemXML
	}

	// DPS: o que o emitente declarou.
	n.IDDPS = atributo(inf, "Id", n.IDDPS)
	if v, err := strconv.Atoi(texto(inf, "./serie")); err == nil {
		n.Serie = v
	}
	if v, err := strconv.ParseInt(texto(inf, "./nDPS"), 10, 64); err == nil {
		n.NumeroDPS = v
	}
	if t, err := time.ParseInLocation("2006-01-02", texto(inf, "./dCompet"), dps.FusoBrasilia); err == nil {
		n.Competencia = t
	}
	trocar(&n.PrestadorCNPJ, texto(inf, "./prest/CNPJ"))
	trocar(&n.PrestadorIM, texto(inf, "./prest/IM"))
	if toma := inf.FindElement("./toma"); toma != nil {
		for _, tag := range []string{"CNPJ", "CPF", "NIF"} {
			if d := texto(toma, "./"+tag); d != "" {
				n.TomadorDoc = documento.Limpar(d)
				break
			}
		}
		trocar(&n.TomadorNome, texto(toma, "./xNome"))
		if cMun := texto(toma, "./end/endNac/cMun"); cMun != "" {
			n.TomadorMunicipio, n.TomadorUF = municipio(cMun)
		}
	}
	trocar(&n.CodigoTributacao, texto(inf, "./serv/cServ/cTribNac"))
	trocar(&n.CodigoNBS, texto(inf, "./serv/cServ/cNBS"))
	trocar(&n.MunicipioPrestacao, texto(inf, "./serv/locPrest/cLocPrestacao"))
	if d := texto(inf, "./serv/cServ/xDescServ"); d != "" {
		n.Descricao, n.Cotas = separarCotas(d)
	}
	if v := centavos(texto(inf, "./valores/vServPrest/vServ")); v != nil {
		n.Valor = *v
	}
	n.Deducoes = centavos(texto(inf, "./valores/vDedRed/vDR"))
	n.AliquotaISS = percentual(texto(inf, "./valores/trib/tribMun/pAliq"))
	switch texto(inf, "./valores/trib/tribMun/tpRetISSQN") {
	case "2", "3":
		n.ISSRetido = true
	default:
		n.ISSRetido = false
	}
	if g := inf.FindElement("./IBSCBS"); g != nil {
		n.IBSCBS = &IBSCBS{CIndOp: texto(g, "./cIndOp"), CST: texto(g, ".//CST"), CClassTrib: texto(g, ".//cClassTrib")}
	}

	if infN == nil {
		return nil
	}
	// NFS-e: o que a Sefin calculou e registrou.
	if id := atributo(infN, "Id", ""); strings.HasPrefix(id, "NFS") {
		n.ChaveAcesso = strings.TrimPrefix(id, "NFS")
	}
	trocar(&n.NumeroNFSe, texto(infN, "./nNFSe"))
	if t, err := time.Parse(time.RFC3339, texto(infN, "./dhProc")); err == nil {
		n.EmitidaEm = t
	}
	trocar(&n.MunicipioIncidencia, texto(infN, "./cLocIncid"))
	trocar(&n.MunicipioIncidenciaNome, texto(infN, "./xLocIncid"))
	if v := centavos(texto(infN, "./valores/vCalcDR")); v != nil {
		n.Deducoes = v
	}
	n.BaseCalculo = centavos(texto(infN, "./valores/vBC"))
	if p := percentual(texto(infN, "./valores/pAliqAplic")); p != nil {
		n.AliquotaISS = p
	}
	n.ValorISS = centavos(texto(infN, "./valores/vISSQN"))
	n.ValorLiquido = centavos(texto(infN, "./valores/vLiq"))
	if g := infN.FindElement("./IBSCBS"); g != nil {
		if n.IBSCBS == nil {
			n.IBSCBS = &IBSCBS{}
		}
		x := n.IBSCBS
		x.BaseCalculo = centavos(texto(g, "./valores/vBC"))
		x.AliquotaUF = percentual(texto(g, "./valores/uf/pAliqEfetUF"))
		x.AliquotaMun = percentual(texto(g, "./valores/mun/pAliqEfetMun"))
		x.AliquotaCBS = percentual(texto(g, "./valores/fed/pAliqEfetCBS"))
		x.ValorIBSUF = centavos(texto(g, "./totCIBS/gIBS/gIBSUFTot/vIBSUF"))
		x.ValorIBSMun = centavos(texto(g, "./totCIBS/gIBS/gIBSMunTot/vIBSMun"))
		x.ValorIBS = centavos(texto(g, "./totCIBS/gIBS/vIBSTot"))
		x.ValorCBS = centavos(texto(g, "./totCIBS/gCBS/vCBS"))
		x.ValorTotalNF = centavos(texto(g, "./totCIBS/vTotNF"))
	}
	return nil
}

// DataDoEvento: a hora em que o governo registrou o evento (dhProc do
// infEvento). Zero se o XML não a tiver.
func DataDoEvento(xml []byte) time.Time {
	doc, err := ler(xml)
	if err != nil {
		return time.Time{}
	}
	for _, caminho := range []string{"//infEvento/dhProc", "//dhProc"} {
		if e := doc.FindElement(caminho); e != nil {
			if t, err := time.Parse(time.RFC3339, strings.TrimSpace(e.Text())); err == nil {
				return t
			}
		}
	}
	return time.Time{}
}

func ler(x []byte) (*etree.Document, error) {
	doc := etree.NewDocument()
	doc.ReadSettings.Permissive = false
	return doc, doc.ReadFromBytes(x)
}

func texto(e *etree.Element, caminho string) string {
	if x := e.FindElement(caminho); x != nil {
		return strings.TrimSpace(x.Text())
	}
	return ""
}

func atributo(e *etree.Element, nome, padrao string) string {
	if v := e.SelectAttrValue(nome, ""); v != "" {
		return v
	}
	return padrao
}

// trocar só quando o XML traz o valor.
func trocar(campo *string, valor string) {
	if valor != "" {
		*campo = valor
	}
}

func municipio(cMun string) (nome, uf string) {
	if nome, uf, ok := danfse.Municipio(cMun); ok {
		return nome, uf
	}
	return cMun, ""
}

// centesimos lê um decimal do XML ("1234.50", "5", "0.1") em centésimos,
// sem ponto flutuante. Vazio ou inválido: nil.
func centesimos(s string) (int64, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false
	}
	negativo := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	inteiro, frac, _ := strings.Cut(s, ".")
	if inteiro == "" || len(frac) > 2 || !soDigitos(inteiro) || !soDigitos(frac) {
		return 0, false
	}
	frac += strings.Repeat("0", 2-len(frac))
	i, err := strconv.ParseInt(inteiro, 10, 64)
	if err != nil {
		return 0, false
	}
	f, _ := strconv.ParseInt(frac, 10, 64)
	v := i*100 + f
	if negativo {
		v = -v
	}
	return v, true
}

func soDigitos(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func centavos(s string) *dps.Centavos {
	v, ok := centesimos(s)
	if !ok {
		return nil
	}
	c := dps.Centavos(v)
	return &c
}

func percentual(s string) *dps.Percentual {
	v, ok := centesimos(s)
	if !ok {
		return nil
	}
	p := dps.Percentual(v)
	return &p
}

// reCotas reconhece o trecho que o app põe na discriminação do serviço do
// salão-parceiro (emissao.DiscriminacaoCotas).
var reCotas = regexp.MustCompile(`^(.*?) \| Salão-parceiro \(Lei 13\.352/2016\): cota-parte do salão .*?, R\$ ([0-9.]*[0-9],[0-9]{2}); ` +
	`cota-parte do profissional-parceiro (.+), CNPJ ([0-9A-Za-z./-]+), R\$ ([0-9.]*[0-9],[0-9]{2})\.$`)

// separarCotas tira da descrição o trecho das cotas do salão-parceiro.
func separarCotas(d string) (string, *CotasSalao) {
	m := reCotas.FindStringSubmatch(d)
	if m == nil {
		return d, nil
	}
	salao, err1 := formato.LerCentesimos(m[2])
	prof, err2 := formato.LerCentesimos(m[5])
	if err1 != nil || err2 != nil {
		return d, nil
	}
	return m[1], &CotasSalao{CotaSalao: dps.Centavos(salao), ProfissionalNome: m[3],
		ProfissionalCNPJ: documento.Limpar(m[4]), CotaProfissional: dps.Centavos(prof)}
}
