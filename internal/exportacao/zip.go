package exportacao

import (
	"errors"
	"io"

	"github.com/leandrodaf/nfse-emissor/internal/documentos"
)

// XMLsZIP: os XMLs como o governo autorizou, num ZIP (mesmos nomes da
// exportação de XMLs do Histórico). Cada nota vai como NFSe-<chave>.xml (ou
// DPS-<Id>.xml, se o governo não devolveu a NFS-e) e, se foi cancelada, o
// evento vai junto como Cancelamento-<chave>.xml. Da nota de mês anterior
// cancelada neste mês vai só o cancelamento (a nota já foi no mês dela).
type XMLsZIP struct{}

// Codigo do leiaute.
func (XMLsZIP) Codigo() string { return "xml-zip" }

// Nome na tela.
func (XMLsZIP) Nome() string { return "XML das NFS-e (ZIP)" }

// Extensao do arquivo.
func (XMLsZIP) Extensao() string { return ".zip" }

// Descricao na tela.
func (XMLsZIP) Descricao() string {
	return "Os XMLs oficiais do padrão nacional, com o XML do cancelamento junto da nota cancelada. " +
		"É o que Domínio e Alterdata importam direto."
}

// ErrNenhumXML: nenhuma nota da lista tem XML.
var ErrNenhumXML = errors.New("nenhum XML nas notas escolhidas")

// Escrever o ZIP.
func (XMLsZIP) Escrever(w io.Writer, notas []Nota) error {
	arquivos := map[string][]byte{}
	for _, n := range notas {
		if !n.DeMesAnterior {
			switch {
			case len(n.XMLNFSe) > 0:
				arquivos["NFSe-"+n.ChaveAcesso+".xml"] = n.XMLNFSe
			case len(n.XMLDPS) > 0:
				arquivos["DPS-"+n.IDDPS+".xml"] = n.XMLDPS
			}
		}
		if n.Situacao == Cancelada && len(n.XMLCancelamento) > 0 {
			arquivos["Cancelamento-"+n.ChaveAcesso+".xml"] = n.XMLCancelamento
		}
	}
	if len(arquivos) == 0 {
		return ErrNenhumXML
	}
	z, err := documentos.ZIP(arquivos)
	if err != nil {
		return err
	}
	_, err = w.Write(z)
	return err
}
