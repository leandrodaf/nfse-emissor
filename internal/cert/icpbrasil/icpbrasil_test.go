package icpbrasil

import (
	"crypto/x509"
	"slices"
	"testing"
)

func TestRaizesEmbutidas(t *testing.T) {
	c := Oficial()
	if len(c.Raizes()) < 5 {
		t.Fatalf("esperava ao menos 5 raízes ICP-Brasil, vieram %d", len(c.Raizes()))
	}
	for _, r := range c.Raizes() {
		if r.Subject.String() != r.Issuer.String() || !r.IsCA {
			t.Fatalf("%s não é uma raiz autoassinada", r.Subject)
		}
	}
	if len(c.Intermediarias()) < 100 {
		t.Fatalf("poucas ACs intermediárias: %d", len(c.Intermediarias()))
	}
}

// Garante que cada AC intermediária real fecha cadeia até uma raiz embutida
// (pega extensão crítica não suportada, codificação de nome divergente etc.
// antes de um cliente real cair nisso).
//
// Lacuna conhecida, que não afeta e-CNPJ A1 (hierarquias RSA v5/v10/v11/v12):
// as raízes v6/v7 e suas ACs usam Ed448, que o crypto/x509 do Go não suporta.
func TestIntermediariasFechamCadeia(t *testing.T) {
	c := Oficial()
	var ok, ed448 int
	for _, ac := range c.Intermediarias() {
		meio := ac.NotBefore.Add(ac.NotAfter.Sub(ac.NotBefore) / 2)
		err := c.Verificar(ac, nil, meio)
		if err == nil {
			ok++
			continue
		}
		if cadeiaUsaEd448(ac, c) {
			ed448++
			t.Logf("lacuna conhecida (Ed448): %s", ac.Subject.CommonName)
			continue
		}
		t.Errorf("%s não fecha cadeia: %v", ac.Subject.CommonName, err)
	}
	t.Logf("cadeias ok: %d, Ed448 sem suporte: %d", ok, ed448)
}

// O caso que motivou a montagem manual: o emissor da "AC SAFEWEB CD V12" está
// em PrintableString e o sujeito da "AC Safeweb v12" em UTF8String.
func TestSafewebV12CodificacaoDivergente(t *testing.T) {
	c := Oficial()
	for _, ac := range c.Intermediarias() {
		if ac.Subject.CommonName != "AC SAFEWEB CD V12" {
			continue
		}
		meio := ac.NotBefore.Add(ac.NotAfter.Sub(ac.NotBefore) / 2)
		if err := c.Verificar(ac, nil, meio); err != nil {
			t.Fatalf("AC SAFEWEB CD V12 deveria fechar cadeia: %v", err)
		}
		return
	}
	t.Skip("AC SAFEWEB CD V12 não está mais no pacote do ITI")
}

// cadeiaUsaEd448 sobe pela cadeia (por AKI/SKI ou nome) procurando Ed448,
// que o Go lê como algoritmo de assinatura desconhecido.
func cadeiaUsaEd448(ac *x509.Certificate, c *Conjunto) bool {
	todos := slices.Concat(c.Raizes(), c.Intermediarias())
	atual := ac
	for range profundidadeMaxima {
		if atual.SignatureAlgorithm == x509.UnknownSignatureAlgorithm {
			return true
		}
		var pai *x509.Certificate
		for _, x := range todos {
			if x != atual && ehEmissor(x, atual) {
				pai = x
				break
			}
		}
		if pai == nil {
			return false
		}
		atual = pai
	}
	return false
}
