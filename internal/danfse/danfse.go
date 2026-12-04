// Package danfse gera o PDF do DANFSe no leiaute oficial (NT 008 SE/CGNFS-e,
// DANFSe v1.02) a partir do XML da NFS-e autorizada.
//
// O trabalho pesado é do gerador oficial da Receita Federal, copiado em rfb/
// (ver rfb/ORIGEM.md e scripts/atualizar-danfse-rfb.sh). Este pacote é a única
// porta de entrada do app: monta a cadeia uma vez, traduz a situação da nota e
// os erros para o português do app.
package danfse

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"sync"

	"github.com/leandrodaf/nfse-emissor/internal/danfse/rfb/domain/enums"
	"github.com/leandrodaf/nfse-emissor/internal/danfse/rfb/domain/localidade"
	"github.com/leandrodaf/nfse-emissor/internal/danfse/rfb/renderer"
	"github.com/leandrodaf/nfse-emissor/internal/danfse/rfb/service"
)

// Situacao da nota, que decide a marca d'água.
type Situacao int

const (
	Valida Situacao = iota
	Cancelada
	Substituida
)

// Opcoes de geração.
type Opcoes struct {
	Situacao Situacao
	// Canhoto inclui o recibo de entrega (data, assinatura e nº da nota).
	Canhoto bool
}

// ErrXMLInvalido indica que o XML não é de uma NFS-e autorizada legível
// (por exemplo, só a DPS, ou um XML corrompido).
var ErrXMLInvalido = errors.New("o XML não é de uma NFS-e autorizada")

var (
	uma      sync.Once
	gerador  service.ServicoGeracaoPdf
	catalogo *localidade.Localidades
	erroIni  error
)

// iniciar monta a cadeia do gerador oficial uma vez só: o catálogo de
// municípios e as fontes são carregados uma vez e reaproveitados.
func iniciar() (service.ServicoGeracaoPdf, error) {
	uma.Do(func() {
		cat, err := localidade.Carregar()
		if err != nil {
			erroIni = fmt.Errorf("carregar municípios do DANFSe: %w", err)
			return
		}
		r, err := renderer.NewRenderer()
		if err != nil {
			erroIni = fmt.Errorf("preparar o desenho do DANFSe: %w", err)
			return
		}
		catalogo = cat
		prep := service.NovoServicoPreparacaoDanfse(cat.BuscarMunicipio)
		gerador = service.NovoServicoGeracaoPdfDanfseDireto(prep, service.NovoServicoApresentacaoDanfse(), r)
	})
	return gerador, erroIni
}

// Gerar devolve o PDF (A4) do DANFSe da NFS-e cujo XML autorizado é nfseXML.
func Gerar(ctx context.Context, nfseXML []byte, o Opcoes) ([]byte, error) {
	g, err := iniciar()
	if err != nil {
		return nil, err
	}
	if len(nfseXML) == 0 {
		return nil, ErrXMLInvalido
	}
	pdf, err := g.Executar(ctx, paraLeiauteDoGerador(nfseXML), o.Situacao.rfb(), o.Canhoto)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("%w: %v", ErrXMLInvalido, err)
	}
	return pdf, nil
}

func (s Situacao) rfb() enums.SituacaoNotaTipo {
	switch s {
	case Cancelada:
		return enums.CANCELADA
	case Substituida:
		return enums.SUBSTITUIDA
	default:
		return enums.VALIDA
	}
}

// Municipio devolve nome e UF pelo código IBGE (catálogo oficial do gerador).
func Municipio(codigoIBGE string) (nome, uf string, ok bool) {
	if _, err := iniciar(); err != nil {
		return "", "", false
	}
	cod, err := strconv.Atoi(codigoIBGE)
	if err != nil {
		return "", "", false
	}
	m, ok := catalogo.MunicipioPorCodigo(cod)
	if !ok {
		return "", "", false
	}
	if e, ok := catalogo.EstadoPorCodigo(m.UFCodigo); ok {
		uf = e.Sigla
	}
	return m.Nome, uf, true
}

// O gerador da RF (versão 1.0.0, ainda sem a NT 009) lê o CST/cClassTrib da
// DPS em IBSCBS/valores/trib/gIBSCBS (leiaute da NT 004). Na NT 009 (item
// 2.16; produção restrita e, desde 07/12/2026, produção) eles ficam direto em
// IBSCBS/valores/trib. Só para o desenho, embrulhamos esse formato no
// gIBSCBS; o XML guardado e enviado não muda. O indDest, que a NT 009 levou
// para infDPS, o gerador não usa.
// O trib do ISSQN começa com <tribMun>; só o do IBS/CBS começa com <CST>.
var reTribNT009 = regexp.MustCompile(`(<trib>)\s*(<CST>[0-9]{3}</CST>\s*<cClassTrib>[0-9]{6}</cClassTrib>)`)

func paraLeiauteDoGerador(x []byte) []byte {
	return reTribNT009.ReplaceAll(x, []byte("$1<gIBSCBS>$2</gIBSCBS>"))
}
