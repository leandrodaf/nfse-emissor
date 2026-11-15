// Package evento monta, assina e confere pedidos de registro de evento da
// NFS-e (leiaute pedRegEvento v1.01). Por enquanto: cancelamento (e101101).
package evento

import (
	"encoding/xml"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/leandrodaf/nfse-emissor/internal/ambiente"
	"github.com/leandrodaf/nfse-emissor/internal/cert"
	"github.com/leandrodaf/nfse-emissor/internal/dps"
	"github.com/leandrodaf/nfse-emissor/internal/emissao"
	"github.com/leandrodaf/nfse-emissor/internal/xmlsig"
	"github.com/leandrodaf/nfse-emissor/internal/xsd"
)

// TipoCancelamento é o código do evento de cancelamento de NFS-e.
const TipoCancelamento = "101101"

// Motivo do cancelamento (cMotivo).
type Motivo string

const (
	ErroNaEmissao      Motivo = "1"
	ServicoNaoPrestado Motivo = "2"
	Outros             Motivo = "9"
)

// Texto do motivo para a tela.
func (m Motivo) Texto() string {
	switch m {
	case ErroNaEmissao:
		return "Erro na emissão"
	case ServicoNaoPrestado:
		return "Serviço não prestado"
	case Outros:
		return "Outros"
	default:
		return "Motivo desconhecido"
	}
}

// Valido diz se é um dos motivos aceitos.
func (m Motivo) Valido() bool { return m == ErroNaEmissao || m == ServicoNaoPrestado || m == Outros }

// Tamanho da justificativa (xMotivo: TSMotivo).
const (
	JustificativaMinima = 15
	JustificativaMaxima = 255
)

var reChave = regexp.MustCompile(`^[0-9]{6}[0-9A-Z]{14}[0-9]{30}$`)

// Cancelamento a pedir.
type Cancelamento struct {
	Ambiente      ambiente.Ambiente
	CNPJAutor     string
	ChaveAcesso   string
	Motivo        Motivo
	Justificativa string
	Agora         time.Time
	VersaoAplic   string
}

// IDPedido é o Id do infPedReg: "PRE" + chave de acesso + tipo do evento.
func IDPedido(chave, tipo string) string { return "PRE" + chave + tipo }

// ErroValidacao lista os problemas do pedido.
type ErroValidacao struct{ Itens []string }

func (e *ErroValidacao) Error() string {
	return "pedido de cancelamento inválido: " + strings.Join(e.Itens, "; ")
}

// Validar confere os dados antes de montar.
func (c *Cancelamento) Validar() error {
	var itens []string
	c.Justificativa = strings.Join(strings.Fields(c.Justificativa), " ")
	if !c.Ambiente.Valido() {
		itens = append(itens, "ambiente não informado")
	}
	if !c.Motivo.Valido() {
		itens = append(itens, "escolha o motivo do cancelamento")
	}
	if n := utf8.RuneCountInString(c.Justificativa); n < JustificativaMinima || n > JustificativaMaxima {
		itens = append(itens, fmt.Sprintf("a justificativa precisa ter de %d a %d caracteres", JustificativaMinima, JustificativaMaxima))
	}
	if !reChave.MatchString(c.ChaveAcesso) {
		itens = append(itens, "chave de acesso da NFS-e inválida")
	}
	if len(c.CNPJAutor) != 14 {
		itens = append(itens, "CNPJ do autor inválido")
	}
	if len(itens) > 0 {
		return &ErroValidacao{Itens: itens}
	}
	return nil
}

type pedidoXML struct {
	XMLName xml.Name     `xml:"http://www.sped.fazenda.gov.br/nfse pedRegEvento"`
	Versao  string       `xml:"versao,attr"`
	Inf     infPedRegXML `xml:"infPedReg"`
}

type infPedRegXML struct {
	ID        string     `xml:"Id,attr"`
	TpAmb     string     `xml:"tpAmb"`
	VerAplic  string     `xml:"verAplic"`
	DhEvento  string     `xml:"dhEvento"`
	CNPJAutor string     `xml:"CNPJAutor"`
	ChNFSe    string     `xml:"chNFSe"`
	E101101   e101101XML `xml:"e101101"`
}

type e101101XML struct {
	XDesc   string `xml:"xDesc"`
	CMotivo string `xml:"cMotivo"`
	XMotivo string `xml:"xMotivo"`
}

// Montado é o pedido assinado e conferido.
type Montado struct {
	ID  string
	XML []byte
}

// PrepararCancelamento valida, monta, assina com o certificado do prestador e
// confere (assinatura e XSD em paralelo, pelo mesmo caminho da DPS).
func PrepararCancelamento(c Cancelamento, certificado *cert.Certificado) (*Montado, error) {
	if err := c.Validar(); err != nil {
		return nil, err
	}
	id := IDPedido(c.ChaveAcesso, TipoCancelamento)
	doc := pedidoXML{Versao: dps.VersaoLeiaute, Inf: infPedRegXML{
		ID: id, TpAmb: c.Ambiente.TpAmb(), VerAplic: c.VersaoAplic,
		DhEvento:  c.Agora.Add(-emissao.MargemRelogio).In(dps.FusoBrasilia).Format("2006-01-02T15:04:05-07:00"),
		CNPJAutor: c.CNPJAutor, ChNFSe: c.ChaveAcesso,
		E101101: e101101XML{XDesc: "Cancelamento de NFS-e", CMotivo: string(c.Motivo), XMotivo: c.Justificativa},
	}}
	corpo, err := xml.Marshal(doc)
	if err != nil {
		return nil, err
	}
	sem := append([]byte(`<?xml version="1.0" encoding="UTF-8"?>`), corpo...)
	assinado, err := xmlsig.Assinar(sem, "infPedReg", certificado.Signer(), certificado.Folha)
	if err != nil {
		return nil, err
	}
	usado, err := xmlsig.Verificar(assinado)
	if err != nil {
		return nil, err
	}
	if !usado.Equal(certificado.Folha) {
		return nil, errors.New("o pedido foi assinado com outro certificado")
	}
	if err := xsd.ValidarPedidoEvento(c.Ambiente, assinado); err != nil {
		return nil, err
	}
	return &Montado{ID: id, XML: assinado}, nil
}
