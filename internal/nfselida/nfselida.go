// Package nfselida lê de uma NFS-e autorizada (XML do governo) o que o app
// precisa para pôr a nota no histórico: a DPS de origem, data, valor e tomador.
// Usado para trazer as notas emitidas depois de um backup restaurado.
package nfselida

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/beevik/etree"

	"github.com/leandrodaf/nfse-emissor/internal/dps"
	"github.com/leandrodaf/nfse-emissor/internal/formato"
)

// Lida: os dados da NFS-e e da DPS que a gerou.
type Lida struct {
	DPSID        string
	TipoAmbiente int // tpAmb da DPS: 1 produção, 2 homologação (produção restrita)
	CNPJ         string
	Municipio    string
	Serie        int
	Numero       int64
	DataServico  time.Time // dCompet
	Valor        dps.Centavos
	TomadorDoc   string
	TomadorNome  string
	TomadorEmail string
	Descricao    string
	CTribNac     string
	ProcessadaEm time.Time // dhProc da NFS-e
	DPSXML       []byte    // o elemento DPS, como veio dentro da NFS-e
}

// ErrNaoEhNFSe: o XML não tem NFSe/infNFSe/DPS/infDPS.
var ErrNaoEhNFSe = errors.New("o XML não é uma NFS-e com a DPS dentro")

// Ler interpreta o XML da NFS-e.
func Ler(nfse []byte) (*Lida, error) {
	doc := etree.NewDocument()
	doc.ReadSettings.Permissive = false
	if err := doc.ReadFromBytes(nfse); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrNaoEhNFSe, err)
	}
	infN := doc.FindElement("//infNFSe")
	if infN == nil {
		return nil, ErrNaoEhNFSe
	}
	dpsEl := infN.FindElement("./DPS")
	if dpsEl == nil {
		return nil, ErrNaoEhNFSe
	}
	inf := dpsEl.FindElement("./infDPS")
	if inf == nil {
		return nil, ErrNaoEhNFSe
	}
	txt := func(e *etree.Element, caminho string) string {
		if x := e.FindElement(caminho); x != nil {
			return strings.TrimSpace(x.Text())
		}
		return ""
	}
	l := &Lida{
		DPSID:        inf.SelectAttrValue("Id", ""),
		CNPJ:         txt(inf, "./prest/CNPJ"),
		Municipio:    txt(inf, "./cLocEmi"),
		TomadorNome:  txt(inf, "./toma/xNome"),
		TomadorEmail: txt(inf, "./toma/email"),
		Descricao:    txt(inf, "./serv/cServ/xDescServ"),
		CTribNac:     txt(inf, "./serv/cServ/cTribNac"),
	}
	l.TomadorDoc = txt(inf, "./toma/CNPJ")
	if l.TomadorDoc == "" {
		l.TomadorDoc = txt(inf, "./toma/CPF")
	}
	var err error
	if l.TipoAmbiente, err = strconv.Atoi(txt(inf, "./tpAmb")); err != nil {
		return nil, fmt.Errorf("tpAmb: %w", err)
	}
	if l.Serie, err = strconv.Atoi(txt(inf, "./serie")); err != nil {
		return nil, fmt.Errorf("série: %w", err)
	}
	if l.Numero, err = strconv.ParseInt(txt(inf, "./nDPS"), 10, 64); err != nil {
		return nil, fmt.Errorf("número da DPS: %w", err)
	}
	if l.DataServico, err = time.ParseInLocation("2006-01-02", txt(inf, "./dCompet"), dps.FusoBrasilia); err != nil {
		return nil, fmt.Errorf("competência: %w", err)
	}
	// Valor com ponto decimal no XML (85.00): lido em centavos, sem ponto flutuante.
	v, err := formato.LerCentesimos(strings.Replace(txt(inf, "./valores/vServPrest/vServ"), ".", ",", 1))
	if err != nil || v <= 0 {
		return nil, fmt.Errorf("valor do serviço inválido: %q", txt(inf, "./valores/vServPrest/vServ"))
	}
	l.Valor = dps.Centavos(v)
	if p := txt(infN, "./dhProc"); p != "" {
		l.ProcessadaEm, _ = time.Parse(time.RFC3339, p)
	}
	if l.DPSID == "" || l.CNPJ == "" || l.Numero < 1 {
		return nil, ErrNaoEhNFSe
	}
	saida := etree.NewDocument()
	saida.SetRoot(dpsEl.Copy())
	if l.DPSXML, err = saida.WriteToBytes(); err != nil {
		return nil, err
	}
	return l, nil
}
