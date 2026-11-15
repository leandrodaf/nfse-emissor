// Package icpbrasil embute os certificados públicos das Autoridades
// Certificadoras da ICP-Brasil, baixados do ITI (acraiz.icpbrasil.gov.br),
// e verifica cadeias de certificação até uma raiz ICP-Brasil.
//
// Para atualizar os certificados: scripts/atualizar-acs-icpbrasil.sh
package icpbrasil

import (
	"bytes"
	"crypto/x509"
	_ "embed"
	"encoding/pem"
	"errors"
	"fmt"
	"sync"
	"time"
)

//go:embed raizes.pem
var raizesPEM []byte

//go:embed intermediarias.pem
var intermediariasPEM []byte

// ErrACDesconhecida indica que não há caminho até uma raiz do conjunto.
var ErrACDesconhecida = errors.New("certificado não emitido por uma AC da ICP-Brasil")

// Conjunto é um grupo de raízes confiáveis e ACs intermediárias conhecidas.
type Conjunto struct {
	raizes []*x509.Certificate
	inter  []*x509.Certificate
}

var (
	oficialUma sync.Once
	oficial    *Conjunto
)

// Oficial devolve o conjunto embutido com as ACs reais da ICP-Brasil.
func Oficial() *Conjunto {
	oficialUma.Do(func() {
		oficial = &Conjunto{raizes: lerPEM(raizesPEM), inter: lerPEM(intermediariasPEM)}
		if len(oficial.raizes) == 0 {
			panic("icpbrasil: nenhuma raiz embutida pôde ser lida")
		}
	})
	return oficial
}

// NovoConjunto cria um conjunto próprio (usado em testes com ACs falsas).
func NovoConjunto(raizes, intermediarias []*x509.Certificate) *Conjunto {
	return &Conjunto{raizes: raizes, inter: intermediarias}
}

// Raizes devolve as raízes do conjunto.
func (c *Conjunto) Raizes() []*x509.Certificate { return c.raizes }

// Intermediarias devolve as ACs intermediárias do conjunto.
func (c *Conjunto) Intermediarias() []*x509.Certificate { return c.inter }

// Verificar confere se há cadeia válida de folha até uma raiz do conjunto
// na data ref. extras são ACs que vieram junto (por exemplo, no .pfx).
//
// Primeiro usa o verificador do Go. Se ele não achar a AC emissora, monta a
// cadeia pelo identificador de chave ou pelo nome normalizado: algumas ACs
// da ICP-Brasil gravam o mesmo nome com codificações diferentes
// (UTF8String no certificado da AC, PrintableString no campo emissor do
// filho; caso real: "AC SAFEWEB CD V12"), e o Go compara os bytes.
func (c *Conjunto) Verificar(folha *x509.Certificate, extras []*x509.Certificate, ref time.Time) error {
	raizes := x509.NewCertPool()
	for _, r := range c.raizes {
		raizes.AddCert(r)
	}
	inter := x509.NewCertPool()
	for _, i := range c.inter {
		inter.AddCert(i)
	}
	for _, e := range extras {
		inter.AddCert(e)
	}
	_, err := folha.Verify(x509.VerifyOptions{
		Roots: raizes, Intermediates: inter, CurrentTime: ref,
		KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageAny},
	})
	if err == nil {
		return nil
	}
	if _, ok := errors.AsType[x509.UnknownAuthorityError](err); !ok {
		return err
	}
	if c.cadeiaManual(folha, extras, ref) {
		return nil
	}
	return ErrACDesconhecida
}

const profundidadeMaxima = 8

func (c *Conjunto) cadeiaManual(folha *x509.Certificate, extras []*x509.Certificate, ref time.Time) bool {
	candidatos := make([]*x509.Certificate, 0, len(c.inter)+len(extras))
	candidatos = append(candidatos, extras...)
	candidatos = append(candidatos, c.inter...)

	atual := folha
	for range profundidadeMaxima {
		for _, r := range c.raizes {
			if ehEmissor(r, atual) && atual.CheckSignatureFrom(r) == nil && dentroDaValidade(r, ref) {
				return true
			}
		}
		var proximo *x509.Certificate
		for _, ac := range candidatos {
			if ac == atual || !ehEmissor(ac, atual) || !dentroDaValidade(ac, ref) {
				continue
			}
			if atual.CheckSignatureFrom(ac) == nil {
				proximo = ac
				break
			}
		}
		if proximo == nil {
			return false
		}
		atual = proximo
	}
	return false
}

// ehEmissor compara pelo identificador de chave (AKI/SKI) e, sem ele, pelo
// nome normalizado (o mesmo texto, qualquer que seja a codificação ASN.1).
func ehEmissor(ac, filho *x509.Certificate) bool {
	if !ac.IsCA {
		return false
	}
	if len(filho.AuthorityKeyId) > 0 && len(ac.SubjectKeyId) > 0 {
		return bytes.Equal(filho.AuthorityKeyId, ac.SubjectKeyId)
	}
	return ac.Subject.String() == filho.Issuer.String()
}

func dentroDaValidade(c *x509.Certificate, ref time.Time) bool {
	return !ref.Before(c.NotBefore) && !ref.After(c.NotAfter)
}

func lerPEM(dados []byte) []*x509.Certificate {
	var lista []*x509.Certificate
	for {
		var bloco *pem.Block
		bloco, dados = pem.Decode(dados)
		if bloco == nil {
			return lista
		}
		c, err := x509.ParseCertificate(bloco.Bytes)
		if err != nil {
			panic(fmt.Sprintf("icpbrasil: certificado embutido ilegível: %v", err))
		}
		lista = append(lista, c)
	}
}
