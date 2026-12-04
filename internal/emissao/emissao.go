// Package emissao transforma uma nota lançada numa DPS assinada e conferida:
// monta o XML pelo leiaute do ambiente, assina com o certificado do cliente,
// confere a assinatura e valida no XSD (as duas conferências em paralelo).
//
// É o único caminho para gerar a DPS: a fila e o provadps usam este pacote.
package emissao

import (
	"errors"
	"fmt"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/leandrodaf/nfse-emissor/internal/ambiente"
	"github.com/leandrodaf/nfse-emissor/internal/cert"
	"github.com/leandrodaf/nfse-emissor/internal/clientes"
	"github.com/leandrodaf/nfse-emissor/internal/documento"
	"github.com/leandrodaf/nfse-emissor/internal/dps"
	"github.com/leandrodaf/nfse-emissor/internal/formato"
	"github.com/leandrodaf/nfse-emissor/internal/notas"
	"github.com/leandrodaf/nfse-emissor/internal/xmlsig"
	"github.com/leandrodaf/nfse-emissor/internal/xsd"
)

// MargemRelogio: o dhEmi vai um pouco no passado, porque a Sefin recusa
// emissão posterior ao processamento (E0008) e o relógio do PC pode adiantar.
const MargemRelogio = 30 * time.Second

// Entrada de uma emissão.
type Entrada struct {
	Cliente          clientes.Cliente
	Servico          clientes.Servico
	Nota             notas.Nota
	Numero           int64
	Agora            time.Time
	VersaoAplicativo string
	// Profissional: salão-parceiro, o profissional da nota (nil = nenhum). As
	// cotas vão na discriminação do serviço (regra da capital, IN SF/SUREM 11/2025).
	Profissional *clientes.Profissional
	// Substituicao: a nota substitui uma NFS-e já emitida (grupo subst da DPS;
	// precisa da chave de acesso da anterior). nil = nota comum.
	Substituicao *dps.Substituicao
}

// DPS monta a estrutura da DPS (sem gerar XML).
func DPS(e Entrada) dps.DPS {
	descricao := e.Nota.Descricao
	if descricao == "" {
		descricao = e.Servico.Descricao
	}
	if p := e.Profissional; p != nil {
		descricao += DiscriminacaoCotas(e.Cliente.RazaoSocial, *p, e.Nota.Valor)
	}
	d := dps.DPS{
		Ambiente:         e.Cliente.Ambiente,
		Emissao:          e.Agora.Add(-MargemRelogio),
		VersaoAplicativo: e.VersaoAplicativo,
		Serie:            e.Cliente.Serie,
		Numero:           e.Numero,
		Competencia:      e.Nota.DataServico,
		MunicipioEmissor: e.Cliente.Municipio,
		Prestador: dps.Prestador{
			CNPJ: e.Cliente.CNPJ, IM: e.Cliente.InscricaoMunicipal, Regime: e.Cliente.Regime,
			Apuracao: e.Cliente.Apuracao, PercentualTributosSN: e.Cliente.PercentualTributosSN,
		},
		Servico: dps.Servico{
			CodigoTributacaoNacional: e.Servico.CodigoTributacaoNacional,
			CodigoNBS:                e.Servico.CodigoNBS,
			Descricao:                descricao,
			MunicipioPrestacao:       e.Cliente.Municipio,
		},
		Valor: e.Nota.Valor,
	}
	if sb := e.Substituicao; sb != nil {
		copia := *sb
		d.Substituicao = &copia
	}
	if s := e.Servico; s.TemIBSCBS() {
		d.IBSCBS = &dps.IBSCBS{CIndOp: s.CIndOp, CST: s.CST, CClassTrib: s.CClassTrib}
	}
	if e.Nota.TomadorDoc != "" {
		d.Tomador = &dps.Tomador{Documento: e.Nota.TomadorDoc, Nome: e.Nota.TomadorNome, Email: e.Nota.TomadorEmail}
	}
	// Retenção só quando o tomador é empresa (CNPJ); pessoa física não retém.
	if e.Cliente.ISSRetido && TomadorRetem(e.Nota.TomadorDoc) {
		d.ISSRetido = &dps.RetencaoISS{Aliquota: e.Cliente.AliquotaISS}
	}
	return d
}

// Preparar monta, assina e confere. Devolve o Id e o XML assinado.
func Preparar(d dps.DPS, c *cert.Certificado) (id string, xmlAssinado []byte, err error) {
	m, err := dps.Montar(d)
	if err != nil {
		return "", nil, err
	}
	assinado, err := xmlsig.Assinar(m.XML, "infDPS", c.Signer(), c.Folha)
	if err != nil {
		return "", nil, err
	}
	if err := Conferir(assinado, d.Ambiente, c); err != nil {
		return "", nil, err
	}
	return m.ID, assinado, nil
}

// Conferir verifica a assinatura e valida no XSD ao mesmo tempo (goroutines).
func Conferir(xml []byte, a ambiente.Ambiente, c *cert.Certificado) error {
	var g errgroup.Group
	g.Go(func() error {
		usado, err := xmlsig.Verificar(xml)
		if err != nil {
			return err
		}
		if !usado.Equal(c.Folha) {
			return errors.New("a DPS foi assinada com outro certificado")
		}
		return nil
	})
	g.Go(func() error { return xsd.ValidarDPS(a, xml) })
	return g.Wait()
}

// TomadorRetem: só tomador empresa (CNPJ, 14 posições) retém o ISS.
func TomadorRetem(doc string) bool { return len(documento.Limpar(doc)) == 14 }

// DiscriminacaoCotas: o texto das cotas do salão-parceiro na descrição do
// serviço (Lei 13.352/2016). A sobra de centavo fica com o salão.
func DiscriminacaoCotas(salao string, p clientes.Profissional, valor dps.Centavos) string {
	prof, sal := clientes.DividirCotas(valor, p.Cota)
	return fmt.Sprintf(" | Salão-parceiro (Lei 13.352/2016): cota-parte do salão %s, R$ %s; cota-parte do profissional-parceiro %s, CNPJ %s, R$ %s.",
		salao, formato.Decimal(int64(sal)), p.Nome, formato.CNPJ(p.CNPJ), formato.Decimal(int64(prof)))
}
