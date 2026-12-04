// Package certteste gera, em tempo de teste, uma cadeia falsa no formato
// da ICP-Brasil (raiz → AC → e-CNPJ) e o .pfx correspondente.
//
// Nada aqui vai para o repositório como arquivo: tudo é criado na memória
// a cada execução dos testes.
package certteste

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"math/big"
	"testing"
	"time"

	"software.sslmate.com/src/go-pkcs12"

	"github.com/leandrodaf/nfse-emissor/internal/cert/icpbrasil"
)

// Senha usada nos .pfx gerados.
const Senha = "senha-de-teste"

// Cadeia é uma raiz, uma AC intermediária e o certificado da empresa.
type Cadeia struct {
	Raiz    *x509.Certificate
	AC      *x509.Certificate
	Folha   *x509.Certificate
	ChaveAC *rsa.PrivateKey
	Chave   *rsa.PrivateKey
	PFX     []byte
	// ICP é um conjunto de ACs que confia só na raiz de teste.
	ICP       *icpbrasil.Conjunto
	CNPJ      string
	ValidoDe  time.Time
	ValidoAte time.Time
}

// Opcoes ajustam o certificado da empresa.
type Opcoes struct {
	CNPJ      string        // padrão 11222333000181
	ValidoDe  time.Time     // padrão: ontem
	Duracao   time.Duration // padrão: 1 ano
	SemCNPJ   bool          // não grava o OtherName de CNPJ
	CPF       string        // e-CPF: grava o OtherName de CPF (e não o de CNPJ)
	Nome      string        // nome do titular (padrão "EMPRESA DE TESTE LTDA")
	SemClient bool          // não permite autenticação de cliente
	SemAC     bool          // não inclui a AC intermediária dentro do .pfx
	Bits      int           // padrão 2048
}

var (
	oidSAN  = asn1.ObjectIdentifier{2, 5, 29, 17}
	oidCNPJ = asn1.ObjectIdentifier{2, 16, 76, 1, 3, 3}
	oidCPF  = asn1.ObjectIdentifier{2, 16, 76, 1, 3, 1}
)

// Nova cria a cadeia e o .pfx. Falha o teste em caso de erro.
func Nova(t testing.TB, op Opcoes) *Cadeia {
	t.Helper()
	if op.CPF != "" {
		op.SemCNPJ = true
	}
	if op.Nome == "" {
		op.Nome = "EMPRESA DE TESTE LTDA"
	}
	if op.CNPJ == "" && !op.SemCNPJ {
		op.CNPJ = "11222333000181"
	}
	if op.ValidoDe.IsZero() {
		op.ValidoDe = time.Now().Add(-24 * time.Hour)
	}
	if op.Duracao == 0 {
		op.Duracao = 365 * 24 * time.Hour
	}
	if op.Bits == 0 {
		op.Bits = 2048
	}

	chaveRaiz := gerarChave(t, op.Bits)
	raiz := assinar(t, &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{Country: []string{"BR"}, Organization: []string{"ICP-Brasil"}, CommonName: "Autoridade Certificadora Raiz de Teste"},
		NotBefore:             time.Now().Add(-10 * 365 * 24 * time.Hour),
		NotAfter:              time.Now().Add(10 * 365 * 24 * time.Hour),
		IsCA:                  true,
		BasicConstraintsValid: true,
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
	}, nil, chaveRaiz, chaveRaiz)

	chaveAC := gerarChave(t, op.Bits)
	ac := assinar(t, &x509.Certificate{
		SerialNumber:          big.NewInt(2),
		Subject:               pkix.Name{Country: []string{"BR"}, Organization: []string{"ICP-Brasil"}, CommonName: "AC de Teste RFB"},
		NotBefore:             time.Now().Add(-5 * 365 * 24 * time.Hour),
		NotAfter:              time.Now().Add(5 * 365 * 24 * time.Hour),
		IsCA:                  true,
		BasicConstraintsValid: true,
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
	}, raiz, chaveAC, chaveRaiz)

	chave := gerarChave(t, op.Bits)
	modelo := &x509.Certificate{
		SerialNumber:          big.NewInt(3),
		Subject:               pkix.Name{Country: []string{"BR"}, Organization: []string{"ICP-Brasil"}, CommonName: op.Nome + ":" + op.CNPJ + op.CPF},
		NotBefore:             op.ValidoDe,
		NotAfter:              op.ValidoDe.Add(op.Duracao),
		BasicConstraintsValid: true,
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageContentCommitment | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth, x509.ExtKeyUsageEmailProtection},
	}
	if op.SemClient {
		modelo.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageEmailProtection}
	}
	switch {
	case op.CPF != "":
		// Data de nascimento (DDMMAAAA) + CPF + NIS + RG + órgão (só os dois primeiros importam aqui).
		modelo.ExtraExtensions = []pkix.Extension{extensaoOtherName(t, oidCPF, "01011980"+op.CPF+"00000000000")}
	case !op.SemCNPJ:
		modelo.ExtraExtensions = []pkix.Extension{extensaoCNPJ(t, op.CNPJ)}
	}
	folha := assinar(t, modelo, ac, chave, chaveAC)

	var cadeiaPFX []*x509.Certificate
	if !op.SemAC {
		cadeiaPFX = []*x509.Certificate{ac}
	}
	pfx, err := pkcs12.Modern.Encode(chave, folha, cadeiaPFX, Senha)
	if err != nil {
		t.Fatalf("certteste: gerar pfx: %v", err)
	}

	return &Cadeia{
		Raiz: raiz, AC: ac, Folha: folha, ChaveAC: chaveAC, Chave: chave,
		PFX: pfx, ICP: icpbrasil.NovoConjunto([]*x509.Certificate{raiz}, nil), CNPJ: op.CNPJ,
		ValidoDe: modelo.NotBefore, ValidoAte: modelo.NotAfter,
	}
}

// SemChave devolve um .pfx só com certificados (sem chave privada).
func (c *Cadeia) SemChave(t testing.TB) []byte {
	t.Helper()
	pfx, err := pkcs12.Modern.EncodeTrustStore([]*x509.Certificate{c.Folha}, Senha)
	if err != nil {
		t.Fatalf("certteste: gerar pfx sem chave: %v", err)
	}
	return pfx
}

func gerarChave(t testing.TB, bits int) *rsa.PrivateKey {
	t.Helper()
	k, err := rsa.GenerateKey(rand.Reader, bits)
	if err != nil {
		t.Fatalf("certteste: gerar chave: %v", err)
	}
	return k
}

func assinar(t testing.TB, modelo, pai *x509.Certificate, chave, chavePai *rsa.PrivateKey) *x509.Certificate {
	t.Helper()
	if pai == nil {
		pai = modelo
	}
	der, err := x509.CreateCertificate(rand.Reader, modelo, pai, &chave.PublicKey, chavePai)
	if err != nil {
		t.Fatalf("certteste: criar certificado: %v", err)
	}
	c, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatalf("certteste: ler certificado: %v", err)
	}
	return c
}

// extensaoCNPJ monta o SAN com otherName 2.16.76.1.3.3 = CNPJ, como nas ACs ICP-Brasil.
func extensaoCNPJ(t testing.TB, cnpj string) pkix.Extension {
	t.Helper()
	return extensaoOtherName(t, oidCNPJ, cnpj)
}

// extensaoOtherName monta o SAN com um otherName da ICP-Brasil.
func extensaoOtherName(t testing.TB, oidNome asn1.ObjectIdentifier, texto string) pkix.Extension {
	t.Helper()
	oid, err := asn1.Marshal(oidNome)
	if err != nil {
		t.Fatal(err)
	}
	valor, err := asn1.MarshalWithParams(texto, "printable")
	if err != nil {
		t.Fatal(err)
	}
	explicito, err := asn1.Marshal(asn1.RawValue{Class: asn1.ClassContextSpecific, Tag: 0, IsCompound: true, Bytes: valor})
	if err != nil {
		t.Fatal(err)
	}
	outro, err := asn1.Marshal(asn1.RawValue{Class: asn1.ClassContextSpecific, Tag: 0, IsCompound: true, Bytes: append(oid, explicito...)})
	if err != nil {
		t.Fatal(err)
	}
	san, err := asn1.Marshal(asn1.RawValue{Class: asn1.ClassUniversal, Tag: asn1.TagSequence, IsCompound: true, Bytes: outro})
	if err != nil {
		t.Fatal(err)
	}
	return pkix.Extension{Id: oidSAN, Value: san}
}
