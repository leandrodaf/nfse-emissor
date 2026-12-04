package distribuicao

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/beevik/etree"

	"github.com/leandrodaf/nfse-emissor/internal/documento"
	"github.com/leandrodaf/nfse-emissor/internal/dps"
	"github.com/leandrodaf/nfse-emissor/internal/formato"
)

// Papel do cliente na nota recebida.
type Papel string

const (
	Prestador     Papel = "prestador"
	Tomador       Papel = "tomador"
	Intermediario Papel = "intermediario"
	// SemPapel: o documento não cita o cliente (ou não deu para ler).
	SemPapel Papel = ""
)

// Rotulo do papel para a tela.
func (p Papel) Rotulo() string {
	switch p {
	case Prestador:
		return "Prestador"
	case Tomador:
		return "Tomador"
	case Intermediario:
		return "Intermediário"
	}
	return "—"
}

// Situacao da nota recebida (muda com os eventos).
type Situacao string

const (
	Valida      Situacao = "valida"
	Cancelada   Situacao = "cancelada"
	Substituida Situacao = "substituida"
)

// Rotulo da situação para a tela.
func (s Situacao) Rotulo() string {
	switch s {
	case Cancelada:
		return "Cancelada"
	case Substituida:
		return "Substituída"
	}
	return "Válida"
}

// SituacaoDoEvento diz o que um evento faz com a nota (ok=false: não muda).
// 101101 cancelamento; 105102 cancelamento por substituição; 105104
// cancelamento deferido por análise fiscal.
func SituacaoDoEvento(tipo string) (Situacao, bool) {
	switch strings.TrimPrefix(strings.ToLower(tipo), "e") {
	case "101101", "105104":
		return Cancelada, true
	case "105102":
		return Substituida, true
	}
	return "", false
}

// Pessoa citada na nota.
type Pessoa struct {
	Documento string // CNPJ ou CPF, só dígitos (NIF de estrangeiro fica como veio)
	Nome      string
}

// Resumo da NFS-e para a lista (o XML inteiro fica guardado à parte).
type Resumo struct {
	ChaveAcesso   string
	Numero        string // nNFSe
	DPSID         string
	Ambiente      int // tpAmb da DPS
	Emitente      Pessoa
	Prestador     Pessoa
	Tomador       Pessoa
	Intermediario Pessoa
	Valor         dps.Centavos
	Competencia   time.Time
	EmitidaEm     time.Time // dhProc da NFS-e (ou dhEmi da DPS)
	Municipio     string    // cLocEmi
	Descricao     string
}

// PapelDe diz em que posição o documento (CNPJ/CPF do cliente) aparece.
func (r Resumo) PapelDe(doc string) Papel {
	doc = documento.Limpar(doc)
	switch {
	case doc == "":
		return SemPapel
	case r.Prestador.Documento == doc:
		return Prestador
	case r.Tomador.Documento == doc:
		return Tomador
	case r.Intermediario.Documento == doc:
		return Intermediario
	case r.Emitente.Documento == doc:
		// Emitente que não é prestador nem tomador (não deveria acontecer).
		return Prestador
	}
	return SemPapel
}

// Recebido é o documento pronto para guardar: o que veio do ADN e o que se
// leu dele. Um documento ilegível também é guardado (Resumo nil), para nunca
// perder nada que o governo mandou.
type Recebido struct {
	Documento
	Papel    Papel
	Resumo   *Resumo
	Situacao Situacao
	// NotaDoEvento: a chave da NFS-e a que o evento se refere.
	NotaDoEvento string
	// Erro de leitura ("" = leu bem).
	Erro string
}

// Preparar lê o documento e decide o papel do cliente (doc = CNPJ/CPF dele).
func Preparar(d Documento, doc string) Recebido {
	r := Recebido{Documento: d, Situacao: Valida}
	switch d.Tipo {
	case DocEvento:
		chave, tipo, err := LerEvento(d.XML)
		if err != nil {
			r.Erro = err.Error()
		}
		if chave == "" {
			chave = d.ChaveAcesso
		}
		if tipo == "" {
			tipo = d.TipoEvento
		}
		r.NotaDoEvento, r.TipoEvento = chave, tipo
		if s, ok := SituacaoDoEvento(tipo); ok {
			r.Situacao = s
		}
	default:
		res, err := LerNFSe(d.XML)
		if err != nil {
			r.Erro = err.Error()
			return r
		}
		if r.ChaveAcesso == "" {
			r.ChaveAcesso = res.ChaveAcesso
		}
		r.Resumo = res
		r.Papel = res.PapelDe(doc)
	}
	return r
}

var reEvento = regexp.MustCompile(`^e[0-9]{6}$`)

// LerNFSe tira o resumo do XML da NFS-e (NFSe/infNFSe com a DPS dentro).
func LerNFSe(x []byte) (*Resumo, error) {
	doc := etree.NewDocument()
	doc.ReadSettings.Permissive = false
	if err := doc.ReadFromBytes(x); err != nil {
		return nil, fmt.Errorf("XML da NFS-e ilegível: %v", err)
	}
	infN := doc.FindElement("//infNFSe")
	if infN == nil {
		return nil, fmt.Errorf("o XML não é de uma NFS-e (sem infNFSe)")
	}
	inf := infN.FindElement("./DPS/infDPS")
	if inf == nil {
		return nil, fmt.Errorf("a NFS-e não traz a DPS")
	}
	r := &Resumo{
		ChaveAcesso: strings.TrimPrefix(infN.SelectAttrValue("Id", ""), "NFS"),
		Numero:      texto(infN, "./nNFSe"),
		DPSID:       inf.SelectAttrValue("Id", ""),
		Emitente:    pessoa(infN.FindElement("./emit")),
		Prestador:   pessoa(inf.FindElement("./prest")),
		Tomador:     pessoa(inf.FindElement("./toma")),
		Municipio:   texto(inf, "./cLocEmi"),
		Descricao:   texto(inf, "./serv/cServ/xDescServ"),
	}
	r.Intermediario = pessoa(inf.FindElement("./interm"))
	// A DPS do prestador emitente não traz o nome dele: vem do emitente da NFS-e.
	if r.Prestador.Nome == "" && r.Prestador.Documento == r.Emitente.Documento {
		r.Prestador.Nome = r.Emitente.Nome
	}
	r.Ambiente, _ = strconv.Atoi(texto(inf, "./tpAmb"))
	if c := texto(inf, "./dCompet"); c != "" {
		r.Competencia, _ = time.ParseInLocation("2006-01-02", c, dps.FusoBrasilia)
	}
	for _, campo := range []string{texto(infN, "./dhProc"), texto(inf, "./dhEmi")} {
		if t, err := time.Parse(time.RFC3339, campo); err == nil {
			r.EmitidaEm = t
			break
		}
	}
	valor := texto(inf, "./valores/vServPrest/vServ")
	if valor == "" {
		valor = texto(infN, "./valores/vLiq")
	}
	if valor != "" {
		v, err := formato.LerCentesimos(strings.Replace(valor, ".", ",", 1))
		if err != nil {
			return nil, fmt.Errorf("valor do serviço ilegível: %q", valor)
		}
		r.Valor = dps.Centavos(v)
	}
	if r.Prestador.Documento == "" && r.Emitente.Documento == "" {
		return nil, fmt.Errorf("a NFS-e não identifica o prestador")
	}
	return r, nil
}

// LerEvento tira do XML do evento a chave da NFS-e e o tipo (ex.: "101101").
func LerEvento(x []byte) (chave, tipo string, err error) {
	doc := etree.NewDocument()
	if err := doc.ReadFromBytes(x); err != nil {
		return "", "", fmt.Errorf("XML do evento ilegível: %v", err)
	}
	if e := doc.FindElement("//chNFSe"); e != nil {
		chave = strings.TrimSpace(e.Text())
	}
	if e := doc.FindElement("//tpEvento"); e != nil {
		tipo = strings.TrimSpace(e.Text())
	}
	if tipo == "" {
		if inf := doc.FindElement("//infPedReg"); inf != nil {
			for _, filho := range inf.ChildElements() {
				if reEvento.MatchString(filho.Tag) {
					tipo = strings.TrimPrefix(filho.Tag, "e")
				}
			}
		}
	}
	return chave, tipo, nil
}

func texto(e *etree.Element, caminho string) string {
	if e == nil {
		return ""
	}
	if x := e.FindElement(caminho); x != nil {
		return strings.TrimSpace(x.Text())
	}
	return ""
}

func pessoa(e *etree.Element) Pessoa {
	if e == nil {
		return Pessoa{}
	}
	p := Pessoa{Nome: texto(e, "./xNome")}
	for _, campo := range []string{"./CNPJ", "./CPF", "./NIF"} {
		if v := texto(e, campo); v != "" {
			p.Documento = documento.Limpar(v)
			break
		}
	}
	return p
}
