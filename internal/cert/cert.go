// Package cert abre e valida certificados A1 e-CNPJ da ICP-Brasil (.pfx).
//
// A validação segue o que a Sefin Nacional confere na recepção da DPS
// (Anexo I, aba RN_RECEP_DPS, e regras E0714 a E0718): versão 3, não ser
// certificado de AC, CNPJ no OtherName 2.16.76.1.3.3, validade, cadeia até
// uma raiz ICP-Brasil e uso de chave para assinatura e autenticação de cliente.
package cert

import (
	"crypto"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"encoding/asn1"
	"errors"
	"fmt"
	"strings"
	"time"

	"software.sslmate.com/src/go-pkcs12"

	"github.com/leandrodaf/nfse-emissor/internal/cert/icpbrasil"
	"github.com/leandrodaf/nfse-emissor/internal/documento"
)

// Erros de abertura do arquivo.
var (
	ErrSenhaIncorreta  = errors.New("senha do certificado incorreta")
	ErrArquivoInvalido = errors.New("o arquivo não é um certificado .pfx/.p12 válido")
	ErrSemChavePrivada = errors.New("o arquivo não contém a chave privada do certificado")
	ErrChaveNaoRSA     = errors.New("a chave privada do certificado não é RSA; o padrão NFS-e exige RSA")
	ErrChaveNaoConfere = errors.New("a chave privada não corresponde ao certificado do arquivo")
)

// oidCNPJ é o OtherName da ICP-Brasil com o CNPJ da pessoa jurídica titular.
var oidCNPJ = asn1.ObjectIdentifier{2, 16, 76, 1, 3, 3}

// oidSAN é a extensão Subject Alternative Name.
var oidSAN = asn1.ObjectIdentifier{2, 5, 29, 17}

// Certificado é um A1 aberto: certificado, chave e ACs que vieram no .pfx.
type Certificado struct {
	Folha *x509.Certificate
	Chave *rsa.PrivateKey
	// Cadeia são as ACs que vieram dentro do .pfx (pode estar vazia).
	Cadeia []*x509.Certificate
	// CNPJ do titular lido do OtherName 2.16.76.1.3.3 (vazio se não houver).
	CNPJ string
}

// Abrir lê o conteúdo de um .pfx/.p12 com a senha informada.
func Abrir(pfx []byte, senha string) (*Certificado, error) {
	chave, folha, cadeia, err := pkcs12.DecodeChain(pfx, senha)
	if err != nil {
		switch {
		case errors.Is(err, pkcs12.ErrIncorrectPassword):
			return nil, ErrSenhaIncorreta
		case strings.Contains(err.Error(), "expected exactly one key bag"),
			strings.Contains(err.Error(), "no private key"),
			strings.Contains(err.Error(), "private key missing"):
			return nil, ErrSemChavePrivada
		case strings.Contains(err.Error(), "expected exactly one certificate"),
			strings.Contains(err.Error(), "no certificate"):
			return nil, fmt.Errorf("%w: não há certificado do titular no arquivo", ErrArquivoInvalido)
		default:
			return nil, fmt.Errorf("%w (%v)", ErrArquivoInvalido, err)
		}
	}
	if chave == nil {
		return nil, ErrSemChavePrivada
	}
	rsaKey, ok := chave.(*rsa.PrivateKey)
	if !ok {
		return nil, ErrChaveNaoRSA
	}
	pub, ok := folha.PublicKey.(*rsa.PublicKey)
	if !ok || !rsaKey.PublicKey.Equal(pub) {
		return nil, ErrChaveNaoConfere
	}
	cnpj, err := extrairCNPJ(folha)
	if err != nil {
		return nil, err
	}
	return &Certificado{Folha: folha, Chave: rsaKey, Cadeia: cadeia, CNPJ: cnpj}, nil
}

// Titular é o nome (CN) do titular do certificado.
func (c *Certificado) Titular() string { return c.Folha.Subject.CommonName }

// Emissor é o nome (CN) da AC que emitiu o certificado.
func (c *Certificado) Emissor() string { return c.Folha.Issuer.CommonName }

// ValidoAte é o fim da validade do certificado.
func (c *Certificado) ValidoAte() time.Time { return c.Folha.NotAfter }

// Signer expõe a chave como crypto.Signer (para a assinatura XML).
func (c *Certificado) Signer() crypto.Signer { return c.Chave }

// TLS monta o certificado de cliente para a conexão mTLS com a Sefin.
func (c *Certificado) TLS() tls.Certificate {
	der := [][]byte{c.Folha.Raw}
	for _, ac := range c.Cadeia {
		der = append(der, ac.Raw)
	}
	return tls.Certificate{Certificate: der, PrivateKey: c.Chave, Leaf: c.Folha}
}

// Opcoes da validação. O zero vale para uso normal: ICP-Brasil embutida e hora atual.
type Opcoes struct {
	// CNPJEsperado é o CNPJ do cliente; se vazio, não compara.
	CNPJEsperado string
	// Agora é a data de referência (zero = time.Now()).
	Agora time.Time
	// ICP substitui o conjunto oficial de ACs ICP-Brasil (usado em testes).
	ICP *icpbrasil.Conjunto
}

// ErroValidacao reúne todos os itens que falharam, para a tela mostrar de uma vez.
type ErroValidacao struct {
	Itens []string
}

func (e *ErroValidacao) Error() string {
	return "certificado recusado: " + strings.Join(e.Itens, "; ")
}

// Validar confere o certificado contra as regras da NFS-e nacional.
// Devolve nil ou um *ErroValidacao com todos os problemas encontrados.
func (c *Certificado) Validar(op Opcoes) error {
	agora := op.Agora
	if agora.IsZero() {
		agora = time.Now()
	}
	var itens []string
	f := c.Folha

	if f.Version != 3 {
		itens = append(itens, fmt.Sprintf("versão X.509 %d; o padrão exige versão 3", f.Version))
	}
	if f.BasicConstraintsValid && f.IsCA {
		itens = append(itens, "é certificado de Autoridade Certificadora, não de empresa")
	}

	switch {
	case c.CNPJ == "":
		itens = append(itens, "o certificado não traz CNPJ (não é e-CNPJ da ICP-Brasil)")
	case op.CNPJEsperado != "":
		esperado := documento.Limpar(op.CNPJEsperado)
		if esperado != c.CNPJ {
			itens = append(itens, fmt.Sprintf("o CNPJ do certificado (%s) é diferente do CNPJ do cliente (%s)",
				formatarCNPJ(c.CNPJ), formatarCNPJ(esperado)))
		}
	}

	if agora.Before(f.NotBefore) {
		itens = append(itens, "o certificado ainda não está válido (começa em "+dataBR(f.NotBefore)+")")
	}
	if agora.After(f.NotAfter) {
		itens = append(itens, "o certificado venceu em "+dataBR(f.NotAfter))
	}

	if f.KeyUsage != 0 {
		if f.KeyUsage&x509.KeyUsageDigitalSignature == 0 {
			itens = append(itens, "o uso de chave não permite assinatura digital")
		}
		if f.KeyUsage&x509.KeyUsageContentCommitment == 0 {
			itens = append(itens, "o uso de chave não permite não-repúdio")
		}
	}
	if !temUsoEstendido(f, x509.ExtKeyUsageClientAuth) {
		itens = append(itens, "o certificado não permite autenticação de cliente (necessária para conectar na Sefin)")
	}

	if err := c.verificarCadeia(op, agora); err != nil {
		itens = append(itens, err.Error())
	}

	if len(itens) > 0 {
		return &ErroValidacao{Itens: itens}
	}
	return nil
}

func (c *Certificado) verificarCadeia(op Opcoes, agora time.Time) error {
	icp := op.ICP
	if icp == nil {
		icp = icpbrasil.Oficial()
	}
	// Um certificado fora da validade já aparece como "vencido"; para não
	// acusar também "cadeia inválida", a cadeia é conferida no meio da validade.
	ref := agora
	if ref.After(c.Folha.NotAfter) || ref.Before(c.Folha.NotBefore) {
		ref = c.Folha.NotBefore.Add(c.Folha.NotAfter.Sub(c.Folha.NotBefore) / 2)
	}
	err := icp.Verificar(c.Folha, c.Cadeia, ref)
	switch {
	case err == nil:
		return nil
	case errors.Is(err, icpbrasil.ErrACDesconhecida):
		return fmt.Errorf("o certificado não foi emitido por uma AC da ICP-Brasil (emissor: %s)", c.Emissor())
	default:
		return fmt.Errorf("a cadeia de certificação da ICP-Brasil não confere: %v", err)
	}
}

func temUsoEstendido(f *x509.Certificate, uso x509.ExtKeyUsage) bool {
	for _, u := range f.ExtKeyUsage {
		if u == uso || u == x509.ExtKeyUsageAny {
			return true
		}
	}
	return false
}

// extrairCNPJ procura o OtherName 2.16.76.1.3.3 no SAN. A ICP-Brasil grava o
// CNPJ como string (PrintableString, UTF8String ou OCTET STRING).
func extrairCNPJ(f *x509.Certificate) (string, error) {
	var san []byte
	for _, ext := range f.Extensions {
		if ext.Id.Equal(oidSAN) {
			san = ext.Value
		}
	}
	if san == nil {
		return "", nil
	}
	var nomes []asn1.RawValue
	if _, err := asn1.Unmarshal(san, &nomes); err != nil {
		return "", fmt.Errorf("%w: extensão SAN ilegível (%v)", ErrArquivoInvalido, err)
	}
	for _, n := range nomes {
		// GeneralName otherName = [0] IMPLICIT { type-id OID, value [0] EXPLICIT ANY }
		if n.Class != asn1.ClassContextSpecific || n.Tag != 0 {
			continue
		}
		var tipo asn1.ObjectIdentifier
		resto, err := asn1.Unmarshal(n.Bytes, &tipo)
		if err != nil || !tipo.Equal(oidCNPJ) {
			continue
		}
		var explicito, interno asn1.RawValue
		if _, err := asn1.Unmarshal(resto, &explicito); err != nil {
			continue
		}
		if _, err := asn1.Unmarshal(explicito.Bytes, &interno); err != nil {
			continue
		}
		if cnpj := documento.Limpar(string(interno.Bytes)); len(cnpj) >= 14 {
			return cnpj[:14], nil
		}
	}
	return "", nil
}

func formatarCNPJ(c string) string {
	if len(c) != 14 {
		return c
	}
	return c[:2] + "." + c[2:5] + "." + c[5:8] + "/" + c[8:12] + "-" + c[12:]
}

func dataBR(t time.Time) string { return t.Format("02/01/2006") }
