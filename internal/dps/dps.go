// Package dps monta o XML da Declaração de Prestação de Serviço (DPS),
// leiaute 1.01 do Sistema Nacional NFS-e.
//
// O formato segue o leiaute que a Sefin do ambiente aceita na hora da emissão
// (ambiente.Leiaute): NT 004 na produção até a entrada da NT 009; NT 009 na
// produção restrita e, depois dessa data, na produção.
//
// Escopo desta etapa: serviço prestado no país por prestador do Simples
// Nacional (MEI ou ME/EPP), emitido pelo próprio prestador, sem retenção de
// ISSQN e sem tributos federais destacados. As regras citadas (E0xxx) estão
// no Anexo I "LeiautesRN_DPS_NFSe" v1.01, aba "RN DPS_NFS-e 1.01".
package dps

import (
	"encoding/xml"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/leandrodaf/nfse-emissor/internal/ambiente"
	"github.com/leandrodaf/nfse-emissor/internal/documento"
)

// Namespace do Sistema Nacional NFS-e.
const Namespace = "http://www.sped.fazenda.gov.br/nfse"

// VersaoLeiaute é o atributo versao da DPS.
const VersaoLeiaute = "1.01"

// FusoBrasilia é o fuso usado em dhEmi e na data de competência (-03:00).
// O Brasil não tem horário de verão desde 2019, então o fuso é fixo.
var FusoBrasilia = time.FixedZone("BRT", -3*60*60)

// Faixa de séries reservada para "emissão com aplicativo próprio" (regra E0010).
const (
	SerieMinima  = 1
	SerieMaxima  = 49999
	NumeroMaximo = 999_999_999_999_999
)

// Regime do prestador perante o Simples Nacional (campo opSimpNac).
type Regime int

const (
	// MEI é o Microempreendedor Individual (opSimpNac = 2).
	MEI Regime = 2
	// MEEPP é a Microempresa ou Empresa de Pequeno Porte optante (opSimpNac = 3).
	MEEPP Regime = 3
)

// RegimeApuracao do Simples para ME/EPP (campo regApTribSN).
type RegimeApuracao int

const (
	// ApuracaoTudoPeloSN: tributos federais e municipal pelo Simples.
	ApuracaoTudoPeloSN RegimeApuracao = 1
	// ApuracaoISSForaDoSN: federais pelo Simples, ISSQN por fora.
	ApuracaoISSForaDoSN RegimeApuracao = 2
	// ApuracaoTudoForaDoSN: federais e municipal por fora do Simples.
	ApuracaoTudoForaDoSN RegimeApuracao = 3
)

// Centavos guarda dinheiro sempre como inteiro, para nunca haver erro de arredondamento.
type Centavos int64

// Decimal formata no padrão do leiaute: ponto decimal e duas casas ("1234.50").
func (c Centavos) Decimal() string {
	sinal := ""
	v := int64(c)
	if v < 0 {
		sinal, v = "-", -v
	}
	return fmt.Sprintf("%s%d.%02d", sinal, v/100, v%100)
}

// Percentual guarda percentuais em centésimos (6,00% = 600).
type Percentual int

// Decimal formata no padrão do leiaute ("6.00").
func (p Percentual) Decimal() string {
	return fmt.Sprintf("%d.%02d", int(p)/100, int(p)%100)
}

// Prestador é o emitente da DPS.
type Prestador struct {
	CNPJ string
	// IM é obrigatória quando o prestador tem cadastro complementar (CNC) no município.
	IM     string
	Regime Regime
	// Apuracao só existe para ME/EPP (E0162 proíbe para MEI; E0166 exige para ME/EPP).
	Apuracao RegimeApuracao
	// PercentualTributosSN é o % aproximado de tributos do Simples (pTotTribSN).
	// Obrigatório para ME/EPP nesta etapa; proibido para MEI (E0710).
	PercentualTributosSN *Percentual
}

// Tomador é quem recebeu o serviço. Pode faltar (consumidor não identificado).
type Tomador struct {
	// Documento é CPF ou CNPJ, com ou sem pontuação.
	Documento string
	Nome      string
	Email     string
}

// IBSCBS é o grupo de IBS/CBS que o emitente declara na DPS (Reforma
// Tributária do Consumo): a Sefin calcula os valores a partir destes códigos.
// Os códigos vêm das tabelas oficiais (pacote rtc).
type IBSCBS struct {
	// CIndOp é o indicador de operação (local de incidência), 6 dígitos.
	CIndOp string
	// CST do IBS/CBS (3 dígitos) e cClassTrib (6 dígitos).
	CST        string
	CClassTrib string
}

// Servico prestado.
type Servico struct {
	// CodigoTributacaoNacional é o cTribNac (6 dígitos; cabeleireiro = 060101).
	CodigoTributacaoNacional string
	// CodigoNBS é o cNBS (9 dígitos), opcional no esquema.
	CodigoNBS string
	Descricao string
	// MunicipioPrestacao é o código IBGE de onde o serviço foi prestado.
	MunicipioPrestacao string
}

// DPS com tudo o que é preciso para montar o XML.
type DPS struct {
	Ambiente         ambiente.Ambiente
	Emissao          time.Time
	VersaoAplicativo string
	Serie            int
	Numero           int64
	// Competencia é a data do serviço; só o dia importa.
	Competencia time.Time
	// MunicipioEmissor é o código IBGE (cLocEmi). Diadema/SP = 3513801.
	MunicipioEmissor string
	Prestador        Prestador
	Tomador          *Tomador
	Servico          Servico
	Valor            Centavos
	// IBSCBS é opcional: sem ele a DPS sai sem o grupo (como até a etapa 14).
	IBSCBS *IBSCBS
	// ISSRetido: o tomador (empresa) retém o ISS (tpRetISSQN = 2). Só ME/EPP;
	// com retenção a ME/EPP do Simples informa a alíquota (sem retenção, não
	// informa: E0625; MEI nunca informa: E0600). nil = não retido.
	ISSRetido *RetencaoISS
	// Substituicao: esta DPS substitui uma NFS-e já emitida (grupo subst).
	// Quando a nova nota é autorizada, o governo cancela a anterior
	// (evento 105102). nil = nota comum.
	Substituicao *Substituicao
}

// Substituicao é o grupo subst (TCSubstituicao): a NFS-e substituída, o
// código do motivo e a descrição do motivo.
type Substituicao struct {
	// Chave é a chave de acesso (50 posições) da NFS-e substituída.
	Chave string
	// Motivo é o cMotivo (TSCodJustSubst).
	Motivo MotivoSubstituicao
	// Justificativa é o xMotivo (TSMotivo, 15 a 255 caracteres). No XSD é
	// opcional: vazia, o elemento não vai.
	Justificativa string
}

// MotivoSubstituicao é o código de justificativa da substituição (cMotivo).
type MotivoSubstituicao string

// Códigos de TSCodJustSubst.
const (
	SubstDesenquadramentoSimples MotivoSubstituicao = "01"
	SubstEnquadramentoSimples    MotivoSubstituicao = "02"
	SubstInclusaoImunidade       MotivoSubstituicao = "03"
	SubstExclusaoImunidade       MotivoSubstituicao = "04"
	SubstRejeicaoTomador         MotivoSubstituicao = "05"
	SubstOutros                  MotivoSubstituicao = "99"
)

// MotivosSubstituicao na ordem do leiaute.
var MotivosSubstituicao = []MotivoSubstituicao{
	SubstDesenquadramentoSimples, SubstEnquadramentoSimples, SubstInclusaoImunidade,
	SubstExclusaoImunidade, SubstRejeicaoTomador, SubstOutros,
}

// Valido diz se o código existe no leiaute.
func (m MotivoSubstituicao) Valido() bool {
	for _, v := range MotivosSubstituicao {
		if m == v {
			return true
		}
	}
	return false
}

// Texto explica o motivo em português claro.
func (m MotivoSubstituicao) Texto() string {
	switch m {
	case SubstDesenquadramentoSimples:
		return "A empresa saiu do Simples Nacional"
	case SubstEnquadramentoSimples:
		return "A empresa entrou no Simples Nacional"
	case SubstInclusaoImunidade:
		return "Passou a ter imunidade ou isenção (com data retroativa)"
	case SubstExclusaoImunidade:
		return "Perdeu a imunidade ou isenção (com data retroativa)"
	case SubstRejeicaoTomador:
		return "O cliente recusou a nota"
	case SubstOutros:
		return "Outro motivo"
	default:
		return "Motivo desconhecido"
	}
}

// Tamanho da descrição do motivo da substituição (xMotivo: TSMotivo).
const (
	JustificativaSubstMinima = 15
	JustificativaSubstMaxima = 255
)

// reChaveNFSe é o padrão da chave de acesso da NFS-e (TSChaveNFSe).
var reChaveNFSe = regexp.MustCompile(`^[0-9]{6}[0-9A-Z]{14}[0-9]{30}$`)

// ChaveNFSeValida diz se a chave de acesso tem o formato do leiaute.
func ChaveNFSeValida(chave string) bool { return reChaveNFSe.MatchString(chave) }

// NormalizarJustificativa junta espaços repetidos e tira os das pontas.
func NormalizarJustificativa(s string) string { return strings.Join(strings.Fields(s), " ") }

// RetencaoISS: o ISS retido pelo tomador e a alíquota do prestador.
type RetencaoISS struct {
	Aliquota Percentual // em centésimos: 2,00% = 200
}

// Limites da alíquota do ISS (LC 116: mínimo de 2%, máximo de 5%).
const (
	AliquotaISSMinima Percentual = 200
	AliquotaISSMaxima Percentual = 500
)

// ID monta o identificador de 45 posições da DPS:
// "DPS" + município (7) + tipo de inscrição (1; 2 = CNPJ) + CNPJ (14) +
// série (5) + número (15). É a chave de idempotência: nunca muda depois de
// atribuído a uma nota.
func ID(municipio, cnpj string, serie int, numero int64) string {
	return fmt.Sprintf("DPS%s2%s%05d%015d", municipio, cnpj, serie, numero)
}

// ErroValidacao lista todos os problemas encontrados na DPS.
type ErroValidacao struct {
	Itens []string
}

func (e *ErroValidacao) Error() string {
	return "DPS inválida: " + strings.Join(e.Itens, "; ")
}

// Montada é o resultado da montagem: o identificador e o XML ainda sem assinatura.
type Montada struct {
	ID  string
	XML []byte
}

// Montar valida a DPS e gera o XML (sem assinatura, sem quebras de linha).
func Montar(d DPS) (*Montada, error) {
	n, err := d.normalizar()
	if err != nil {
		return nil, err
	}
	id := ID(n.MunicipioEmissor, n.Prestador.CNPJ, n.Serie, n.Numero)
	doc := n.paraXML(id)
	corpo, err := xml.Marshal(doc)
	if err != nil {
		return nil, fmt.Errorf("gerar XML da DPS: %w", err)
	}
	saida := make([]byte, 0, len(cabecalhoXML)+len(corpo))
	saida = append(saida, cabecalhoXML...)
	saida = append(saida, corpo...)
	return &Montada{ID: id, XML: saida}, nil
}

const cabecalhoXML = `<?xml version="1.0" encoding="UTF-8"?>`

// normalizar devolve uma cópia com documentos limpos, ou todos os erros.
func (d DPS) normalizar() (DPS, error) {
	var itens []string
	add := func(format string, a ...any) { itens = append(itens, fmt.Sprintf(format, a...)) }

	if !d.Ambiente.Valido() {
		add("ambiente não informado")
	}
	if d.Emissao.IsZero() {
		add("data e hora de emissão não informada")
	}
	if n := utf8.RuneCountInString(d.VersaoAplicativo); n < 1 || n > 20 {
		add("versão do aplicativo deve ter de 1 a 20 caracteres")
	}
	if d.Serie < SerieMinima || d.Serie > SerieMaxima {
		add("série %d fora da faixa de aplicativo próprio (%d a %d)", d.Serie, SerieMinima, SerieMaxima)
	}
	if d.Numero < 1 || d.Numero > NumeroMaximo {
		add("número da DPS deve ir de 1 a %d", int64(NumeroMaximo))
	}
	if !soDigitos(d.MunicipioEmissor, 7) {
		add("código IBGE do município emissor deve ter 7 dígitos")
	}

	// Competência não pode ser posterior à emissão (E0015), comparando os dias em -03:00.
	if !d.Competencia.IsZero() && !d.Emissao.IsZero() {
		comp := dia(d.Competencia)
		emis := dia(d.Emissao)
		if comp.After(emis) {
			add("a data de competência (%s) não pode ser posterior à emissão (%s)",
				comp.Format("02/01/2006"), emis.Format("02/01/2006"))
		}
	} else if d.Competencia.IsZero() {
		add("data de competência não informada")
	}

	if cnpj, err := documento.NormalizarCNPJ(d.Prestador.CNPJ); err != nil {
		add("prestador: %v", err)
	} else {
		d.Prestador.CNPJ = cnpj
	}
	if d.Prestador.IM != "" && utf8.RuneCountInString(d.Prestador.IM) > 15 {
		add("inscrição municipal do prestador deve ter até 15 caracteres")
	}

	switch d.Prestador.Regime {
	case MEI:
		if d.Prestador.Apuracao != 0 {
			add("MEI não informa regime de apuração do Simples (regra E0162)")
		}
		if d.Prestador.PercentualTributosSN != nil {
			add("MEI não informa percentual aproximado de tributos do Simples (regra E0710)")
		}
	case MEEPP:
		switch d.Prestador.Apuracao {
		case ApuracaoTudoPeloSN, ApuracaoISSForaDoSN, ApuracaoTudoForaDoSN:
		default:
			add("ME/EPP precisa do regime de apuração do Simples (regra E0166)")
		}
		if p := d.Prestador.PercentualTributosSN; p == nil {
			add("ME/EPP precisa do percentual aproximado de tributos do Simples (pTotTribSN)")
		} else if *p < 0 || *p > 9999 {
			add("percentual aproximado de tributos do Simples deve ir de 0,00%% a 99,99%%")
		}
	default:
		add("regime do prestador deve ser MEI ou ME/EPP")
	}
	if r := d.ISSRetido; r != nil {
		if d.Prestador.Regime != MEEPP {
			add("MEI não tem ISS retido nem informa alíquota (regra E0600)")
		}
		if r.Aliquota < AliquotaISSMinima || r.Aliquota > AliquotaISSMaxima {
			add("alíquota do ISS retido deve ir de 2,00%% a 5,00%%")
		}
		if d.Tomador == nil || len(documento.Limpar(d.Tomador.Documento)) != 14 {
			add("ISS retido pelo tomador exige tomador empresa (CNPJ)")
		}
	}

	if t := d.Tomador; t != nil {
		copia := *t
		doc := documento.Limpar(t.Documento)
		switch len(doc) {
		case 11:
			if v, err := documento.NormalizarCPF(doc); err != nil {
				add("tomador: %v", err)
			} else {
				copia.Documento = v
			}
		case 14:
			if v, err := documento.NormalizarCNPJ(doc); err != nil {
				add("tomador: %v", err)
			} else {
				copia.Documento = v
			}
		default:
			add("tomador: informe CPF (11 dígitos) ou CNPJ (14 caracteres)")
		}
		copia.Nome = strings.TrimSpace(t.Nome)
		if n := utf8.RuneCountInString(copia.Nome); n < 1 || n > 300 {
			add("tomador: nome é obrigatório quando há documento (regra E0233), até 300 caracteres")
		}
		copia.Email = strings.TrimSpace(t.Email)
		if copia.Email != "" && (!strings.Contains(copia.Email, "@") || utf8.RuneCountInString(copia.Email) > 80) {
			add("tomador: e-mail inválido")
		}
		d.Tomador = &copia
	}

	s := d.Servico
	if !soDigitos(s.CodigoTributacaoNacional, 6) {
		add("código de tributação nacional (cTribNac) deve ter 6 dígitos, ex.: 060101")
	}
	if s.CodigoNBS != "" && !soDigitos(s.CodigoNBS, 9) {
		add("código NBS deve ter 9 dígitos")
	}
	d.Servico.Descricao = strings.TrimSpace(s.Descricao)
	if n := utf8.RuneCountInString(d.Servico.Descricao); n < 1 || n > 2000 {
		add("descrição do serviço é obrigatória, até 2000 caracteres")
	}
	if !soDigitos(s.MunicipioPrestacao, 7) {
		add("código IBGE do local da prestação deve ter 7 dígitos")
	}

	if d.Valor <= 0 {
		add("valor do serviço deve ser maior que zero")
	}

	if g := d.IBSCBS; g != nil {
		if !soDigitos(g.CIndOp, 6) {
			add("IBS/CBS: indicador de operação (cIndOp) deve ter 6 dígitos")
		}
		if !soDigitos(g.CST, 3) {
			add("IBS/CBS: CST deve ter 3 dígitos")
		}
		if !soDigitos(g.CClassTrib, 6) {
			add("IBS/CBS: classificação tributária (cClassTrib) deve ter 6 dígitos")
		}
		if s.CodigoNBS == "" {
			add("IBS/CBS: informe o código NBS do serviço (o indicador de operação depende dela)")
		}
	}

	if sb := d.Substituicao; sb != nil {
		copia := *sb
		copia.Chave = strings.TrimSpace(sb.Chave)
		if !ChaveNFSeValida(copia.Chave) {
			add("substituição: a chave de acesso da nota substituída deve ter 50 posições")
		}
		if !copia.Motivo.Valido() {
			add("substituição: motivo inválido")
		}
		copia.Justificativa = NormalizarJustificativa(sb.Justificativa)
		if n := utf8.RuneCountInString(copia.Justificativa); n != 0 && (n < JustificativaSubstMinima || n > JustificativaSubstMaxima) {
			add("substituição: a justificativa precisa ter de %d a %d caracteres", JustificativaSubstMinima, JustificativaSubstMaxima)
		}
		d.Substituicao = &copia
	}

	if len(itens) > 0 {
		return DPS{}, &ErroValidacao{Itens: itens}
	}
	return d, nil
}

func dia(t time.Time) time.Time {
	l := t.In(FusoBrasilia)
	return time.Date(l.Year(), l.Month(), l.Day(), 0, 0, 0, 0, FusoBrasilia)
}

func soDigitos(s string, tamanho int) bool {
	if len(s) != tamanho {
		return false
	}
	for i := range len(s) {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// leiaute guarda o que muda entre os leiautes aceitos pela Sefin (ver
// ambiente.Leiaute: a produção restrita roda a NT 009; a produção, a NT 004
// até a data oficial de entrada da NT 009).
type leiaute struct {
	// finNFSe = 0 (NFS-e regular) é obrigatório em infDPS na NT 009 (item
	// 2.2) e não existe em infDPS na NT 004 (lá fica dentro do grupo IBSCBS).
	finNFSe string
	// nbsAntesDaDescricao: na NT 009 o cNBS vem antes do xDescServ em
	// TCCServ; na NT 004, depois.
	nbsAntesDaDescricao bool
	// ibscbsNT009: na NT 009 o CST/cClassTrib ficam direto em
	// IBSCBS/valores/trib (item 2.16) e o grupo IBSCBS não tem finNFSe nem
	// indDest; na NT 004 o grupo traz finNFSe e indDest, e os códigos vão em
	// valores/trib/gIBSCBS.
	ibscbsNT009 bool
	// indDestEmInfDPS: na NT 009 o indDest é obrigatório em infDPS, logo
	// depois do tomador, haja ou não o grupo IBSCBS (item 2.11).
	indDestEmInfDPS bool
}

// leiautePara escolhe o leiaute pelo ambiente e pela hora da emissão (dhEmi).
func leiautePara(amb ambiente.Ambiente, emissao time.Time) leiaute {
	if amb.Leiaute(emissao) == ambiente.LeiauteNT009 {
		return leiaute{finNFSe: "0", nbsAntesDaDescricao: true, ibscbsNT009: true, indDestEmInfDPS: true}
	}
	return leiaute{}
}

// --- Estrutura XML (ordem dos elementos = ordem do XSD TCInfDPS) ---

type dpsXML struct {
	XMLName xml.Name `xml:"http://www.sped.fazenda.gov.br/nfse DPS"`
	Versao  string   `xml:"versao,attr"`
	InfDPS  infDPSXML
}

type infDPSXML struct {
	XMLName  xml.Name   `xml:"infDPS"`
	ID       string     `xml:"Id,attr"`
	TpAmb    string     `xml:"tpAmb"`
	DhEmi    string     `xml:"dhEmi"`
	VerAplic string     `xml:"verAplic"`
	Serie    string     `xml:"serie"`
	NDPS     string     `xml:"nDPS"`
	DCompet  string     `xml:"dCompet"`
	TpEmit   string     `xml:"tpEmit"`
	FinNFSe  string     `xml:"finNFSe,omitempty"`
	CLocEmi  string     `xml:"cLocEmi"`
	Subst    *substXML  `xml:"subst,omitempty"`
	Prest    prestXML   `xml:"prest"`
	Toma     *tomaXML   `xml:"toma,omitempty"`
	IndDest  string     `xml:"indDest,omitempty"`
	Serv     servXML    `xml:"serv"`
	Valores  valoresXML `xml:"valores"`
	IBSCBS   *ibscbsXML `xml:"IBSCBS,omitempty"`
}

// ibscbsXML: ordem = TCRTCInfoIBSCBS. Os campos que só existem num dos
// leiautes são omitempty (ver leiaute.ibscbsNT009).
type ibscbsXML struct {
	FinNFSe string           `xml:"finNFSe,omitempty"`
	CIndOp  string           `xml:"cIndOp"`
	IndDest string           `xml:"indDest,omitempty"`
	Valores ibscbsValoresXML `xml:"valores"`
}

type ibscbsValoresXML struct {
	Trib ibscbsTribXML `xml:"trib"`
}

// ibscbsTribXML: a NT 009 usa CST e cClassTrib direto; a NT 004, o gIBSCBS.
type ibscbsTribXML struct {
	CST        string            `xml:"CST,omitempty"`
	CClassTrib string            `xml:"cClassTrib,omitempty"`
	GIBSCBS    *ibscbsSitClasXML `xml:"gIBSCBS,omitempty"`
}

type ibscbsSitClasXML struct {
	CST        string `xml:"CST"`
	CClassTrib string `xml:"cClassTrib"`
}

// substXML: ordem = TCSubstituicao (igual nos dois leiautes).
type substXML struct {
	ChSubstda string `xml:"chSubstda"`
	CMotivo   string `xml:"cMotivo"`
	XMotivo   string `xml:"xMotivo,omitempty"`
}

type prestXML struct {
	CNPJ    string     `xml:"CNPJ"`
	IM      string     `xml:"IM,omitempty"`
	RegTrib regTribXML `xml:"regTrib"`
}

type regTribXML struct {
	OpSimpNac   string `xml:"opSimpNac"`
	RegApTribSN string `xml:"regApTribSN,omitempty"`
	RegEspTrib  string `xml:"regEspTrib"`
}

type tomaXML struct {
	CNPJ  string `xml:"CNPJ,omitempty"`
	CPF   string `xml:"CPF,omitempty"`
	XNome string `xml:"xNome"`
	Email string `xml:"email,omitempty"`
}

type servXML struct {
	LocPrest locPrestXML `xml:"locPrest"`
	CServ    cServXML    `xml:"cServ"`
}

type locPrestXML struct {
	CLocPrestacao string `xml:"cLocPrestacao"`
}

// cServXML: a posição do cNBS muda conforme o leiaute (antes ou depois do
// xDescServ). O encoding/xml não aceita dois campos com o mesmo nome, então
// cada posição é um elemento opcional cujo nome vem do valor (XMLName).
type cServXML struct {
	CTribNac  string `xml:"cTribNac"`
	NBSAntes  *elemento
	XDescServ string `xml:"xDescServ"`
	NBSDepois *elemento
}

type elemento struct {
	XMLName xml.Name
	Valor   string `xml:",chardata"`
}

type valoresXML struct {
	VServPrest vServPrestXML `xml:"vServPrest"`
	Trib       tribXML       `xml:"trib"`
}

type vServPrestXML struct {
	VServ string `xml:"vServ"`
}

type tribXML struct {
	TribMun tribMunXML `xml:"tribMun"`
	TotTrib totTribXML `xml:"totTrib"`
}

type tribMunXML struct {
	// 1 = operação tributável.
	TribISSQN string `xml:"tribISSQN"`
	// 1 = não retido; 2 = retido pelo tomador. Sem retenção, ME/EPP no Simples
	// não informa alíquota (E0625); com retenção, informa a dela.
	TpRetISSQN string `xml:"tpRetISSQN"`
	PAliq      string `xml:"pAliq,omitempty"`
}

type totTribXML struct {
	// MEI: indTotTrib = 0 (não informar valores). Proibido para ME/EPP (E0712).
	IndTotTrib string `xml:"indTotTrib,omitempty"`
	// ME/EPP: % aproximado do Simples. Proibido para MEI (E0710).
	PTotTribSN string `xml:"pTotTribSN,omitempty"`
}

func (d DPS) paraXML(id string) dpsXML {
	l := leiautePara(d.Ambiente, d.Emissao)
	inf := infDPSXML{
		ID:       id,
		TpAmb:    d.Ambiente.TpAmb(),
		DhEmi:    d.Emissao.In(FusoBrasilia).Format("2006-01-02T15:04:05-07:00"),
		VerAplic: d.VersaoAplicativo,
		Serie:    fmt.Sprintf("%d", d.Serie),
		NDPS:     fmt.Sprintf("%d", d.Numero),
		DCompet:  dia(d.Competencia).Format("2006-01-02"),
		TpEmit:   "1", // o próprio prestador emite; por isso xNome do prestador não vai (E0121)
		FinNFSe:  l.finNFSe,
		CLocEmi:  d.MunicipioEmissor,
		Prest: prestXML{
			CNPJ: d.Prestador.CNPJ,
			IM:   d.Prestador.IM,
			RegTrib: regTribXML{
				OpSimpNac:  fmt.Sprintf("%d", int(d.Prestador.Regime)),
				RegEspTrib: "0",
			},
		},
		Serv: servXML{
			LocPrest: locPrestXML{CLocPrestacao: d.Servico.MunicipioPrestacao},
			CServ: cServXML{
				CTribNac:  d.Servico.CodigoTributacaoNacional,
				XDescServ: d.Servico.Descricao,
			},
		},
		Valores: valoresXML{
			VServPrest: vServPrestXML{VServ: d.Valor.Decimal()},
			Trib: tribXML{
				TribMun: tribMunXML{TribISSQN: "1", TpRetISSQN: "1"},
			},
		},
	}
	if sb := d.Substituicao; sb != nil {
		inf.Subst = &substXML{ChSubstda: sb.Chave, CMotivo: string(sb.Motivo), XMotivo: sb.Justificativa}
	}
	if r := d.ISSRetido; r != nil {
		inf.Valores.Trib.TribMun.TpRetISSQN = "2"
		inf.Valores.Trib.TribMun.PAliq = r.Aliquota.Decimal()
	}
	if nbs := d.Servico.CodigoNBS; nbs != "" {
		e := &elemento{XMLName: xml.Name{Local: "cNBS"}, Valor: nbs}
		if l.nbsAntesDaDescricao {
			inf.Serv.CServ.NBSAntes = e
		} else {
			inf.Serv.CServ.NBSDepois = e
		}
	}
	if d.Prestador.Regime == MEEPP {
		inf.Prest.RegTrib.RegApTribSN = fmt.Sprintf("%d", int(d.Prestador.Apuracao))
		inf.Valores.Trib.TotTrib.PTotTribSN = d.Prestador.PercentualTributosSN.Decimal()
	} else {
		inf.Valores.Trib.TotTrib.IndTotTrib = "0"
	}
	// indDest = 0: o destinatário é o próprio tomador (o app não tem
	// destinatário diferente do tomador).
	if l.indDestEmInfDPS {
		inf.IndDest = "0"
	}
	if g := d.IBSCBS; g != nil {
		x := &ibscbsXML{CIndOp: g.CIndOp}
		if l.ibscbsNT009 {
			x.Valores.Trib.CST, x.Valores.Trib.CClassTrib = g.CST, g.CClassTrib
		} else {
			x.FinNFSe = "0" // NFS-e regular
			x.IndDest = "0"
			x.Valores.Trib.GIBSCBS = &ibscbsSitClasXML{CST: g.CST, CClassTrib: g.CClassTrib}
		}
		inf.IBSCBS = x
	}
	if t := d.Tomador; t != nil {
		inf.Toma = &tomaXML{XNome: t.Nome, Email: t.Email}
		if len(t.Documento) == 11 {
			inf.Toma.CPF = t.Documento
		} else {
			inf.Toma.CNPJ = t.Documento
		}
	}
	return dpsXML{Versao: VersaoLeiaute, InfDPS: inf}
}
