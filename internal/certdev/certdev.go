// Package certdev cria, só para desenvolvimento, uma AC de teste e
// certificados e-CNPJ falsos assinados por ela.
//
// O app só confia nessa AC no perfil "dev" (NFSE_EMISSOR_PERFIL=dev). No uso
// real, um certificado daqui é recusado como "fora da ICP-Brasil", e o
// governo de verdade também o recusaria.
package certdev

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"time"

	"software.sslmate.com/src/go-pkcs12"
)

const (
	arquivoCert  = "ac-teste-dev.crt.pem"
	arquivoChave = "ac-teste-dev.key.pem"
)

// AC de teste.
type AC struct {
	Cert  *x509.Certificate
	chave *rsa.PrivateKey
}

// CarregarOuCriar lê a AC de teste da pasta (ou cria, na primeira vez).
func CarregarOuCriar(pasta string) (*AC, error) {
	if err := os.MkdirAll(pasta, 0o700); err != nil {
		return nil, err
	}
	certPEM, err1 := os.ReadFile(filepath.Join(pasta, arquivoCert))
	chavePEM, err2 := os.ReadFile(filepath.Join(pasta, arquivoChave))
	if err1 == nil && err2 == nil {
		return ler(certPEM, chavePEM)
	}
	chave, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, err
	}
	modelo := &x509.Certificate{
		SerialNumber:          big.NewInt(time.Now().UnixNano()),
		Subject:               pkix.Name{Country: []string{"BR"}, Organization: []string{"TESTE - NAO E ICP-BRASIL"}, CommonName: "AC de Teste do nfse-emissor (dev)"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().AddDate(10, 0, 0),
		IsCA:                  true,
		BasicConstraintsValid: true,
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
	}
	der, err := x509.CreateCertificate(rand.Reader, modelo, modelo, &chave.PublicKey, chave)
	if err != nil {
		return nil, err
	}
	certPEM = pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	chavePEM = pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(chave)})
	if err := os.WriteFile(filepath.Join(pasta, arquivoCert), certPEM, 0o600); err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(pasta, arquivoChave), chavePEM, 0o600); err != nil {
		return nil, err
	}
	return ler(certPEM, chavePEM)
}

func ler(certPEM, chavePEM []byte) (*AC, error) {
	bc, _ := pem.Decode(certPEM)
	bk, _ := pem.Decode(chavePEM)
	if bc == nil || bk == nil {
		return nil, errors.New("AC de teste ilegível")
	}
	c, err := x509.ParseCertificate(bc.Bytes)
	if err != nil {
		return nil, err
	}
	k, err := x509.ParsePKCS1PrivateKey(bk.Bytes)
	if err != nil {
		return nil, err
	}
	return &AC{Cert: c, chave: k}, nil
}

// EmitirPFX cria um e-CNPJ A1 falso (válido por 1 ano) para o CNPJ e a razão social.
func (ac *AC) EmitirPFX(cnpj, razaoSocial, senha string) ([]byte, error) {
	chave, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, err
	}
	san, err := extensaoCNPJ(cnpj)
	if err != nil {
		return nil, err
	}
	modelo := &x509.Certificate{
		SerialNumber:          big.NewInt(time.Now().UnixNano()),
		Subject:               pkix.Name{Country: []string{"BR"}, Organization: []string{"TESTE - NAO E ICP-BRASIL"}, CommonName: razaoSocial + ":" + cnpj},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().AddDate(1, 0, 0),
		BasicConstraintsValid: true,
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageContentCommitment | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth, x509.ExtKeyUsageEmailProtection},
		ExtraExtensions:       []pkix.Extension{san},
	}
	der, err := x509.CreateCertificate(rand.Reader, modelo, ac.Cert, &chave.PublicKey, ac.chave)
	if err != nil {
		return nil, err
	}
	folha, err := x509.ParseCertificate(der)
	if err != nil {
		return nil, err
	}
	return pkcs12.Modern.Encode(chave, folha, []*x509.Certificate{ac.Cert}, senha)
}

// extensaoCNPJ monta o SAN com otherName 2.16.76.1.3.3 = CNPJ (padrão ICP-Brasil).
func extensaoCNPJ(cnpj string) (pkix.Extension, error) {
	oid, err := asn1.Marshal(asn1.ObjectIdentifier{2, 16, 76, 1, 3, 3})
	if err != nil {
		return pkix.Extension{}, err
	}
	valor, err := asn1.MarshalWithParams(cnpj, "printable")
	if err != nil {
		return pkix.Extension{}, fmt.Errorf("CNPJ inválido para o certificado: %w", err)
	}
	explicito, _ := asn1.Marshal(asn1.RawValue{Class: asn1.ClassContextSpecific, Tag: 0, IsCompound: true, Bytes: valor})
	outro, _ := asn1.Marshal(asn1.RawValue{Class: asn1.ClassContextSpecific, Tag: 0, IsCompound: true, Bytes: append(oid, explicito...)})
	san, err := asn1.Marshal(asn1.RawValue{Class: asn1.ClassUniversal, Tag: asn1.TagSequence, IsCompound: true, Bytes: outro})
	if err != nil {
		return pkix.Extension{}, err
	}
	return pkix.Extension{Id: asn1.ObjectIdentifier{2, 5, 29, 17}, Value: san}, nil
}
