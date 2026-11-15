package xmlsig_test

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/leandrodaf/nfse-emissor/internal/ambiente"
	"github.com/leandrodaf/nfse-emissor/internal/cert/certteste"
	"github.com/leandrodaf/nfse-emissor/internal/xmlsig"
	"github.com/leandrodaf/nfse-emissor/internal/xsd"
)

func referencia(t *testing.T, nome string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "dps", "testdata", nome))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func assinarReferencia(t *testing.T, c *certteste.Cadeia, nome string) []byte {
	t.Helper()
	assinado, err := xmlsig.Assinar(referencia(t, nome), "infDPS", c.Chave, c.Folha)
	if err != nil {
		t.Fatalf("Assinar: %v", err)
	}
	return assinado
}

func TestAssinarEVerificar(t *testing.T) {
	c := certteste.Nova(t, certteste.Opcoes{})
	assinado := assinarReferencia(t, c, "dps_mei.xml")

	got, err := xmlsig.Verificar(assinado)
	if err != nil {
		t.Fatalf("Verificar: %v", err)
	}
	if !got.Equal(c.Folha) {
		t.Fatal("Verificar devolveu outro certificado")
	}

	x := string(assinado)
	for _, trecho := range []string{
		`</infDPS><Signature xmlns="http://www.w3.org/2000/09/xmldsig#">`,
		`<Reference URI="#DPS351380121122233300018100001000000000000042">`,
		`<CanonicalizationMethod Algorithm="http://www.w3.org/TR/2001/REC-xml-c14n-20010315"/>`,
		`<SignatureMethod Algorithm="http://www.w3.org/2001/04/xmldsig-more#rsa-sha256"/>`,
		`</Signature></DPS>`,
	} {
		if !strings.Contains(x, trecho) {
			t.Errorf("XML assinado não contém %s", trecho)
		}
	}
	// E1228: nada de prefixo de namespace.
	if strings.Contains(x, "ds:") || strings.Contains(x, "xmlns:") {
		t.Error("XML assinado não pode ter prefixo de namespace")
	}
}

// O XML assinado tem de continuar válido no XSD (a Signature é parte do TCDPS).
func TestAssinadoValidoNoXSD(t *testing.T) {
	c := certteste.Nova(t, certteste.Opcoes{})
	for nome, amb := range map[string]ambiente.Ambiente{
		"dps_mei.xml":          ambiente.ProducaoRestrita,
		"dps_meepp.xml":        ambiente.ProducaoRestrita,
		"dps_mei_producao.xml": ambiente.Producao,
	} {
		t.Run(nome, func(t *testing.T) {
			if err := xsd.ValidarDPS(amb, assinarReferencia(t, c, nome)); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestAlteracaoDepoisDeAssinar(t *testing.T) {
	c := certteste.Nova(t, certteste.Opcoes{})
	assinado := string(assinarReferencia(t, c, "dps_mei.xml"))

	t.Run("valor alterado", func(t *testing.T) {
		mexido := strings.Replace(assinado, "<vServ>85.00</vServ>", "<vServ>8500.00</vServ>", 1)
		if _, err := xmlsig.Verificar([]byte(mexido)); !errors.Is(err, xmlsig.ErrDigestDiferente) {
			t.Fatalf("esperava digest diferente, veio %v", err)
		}
	})
	t.Run("SignedInfo alterado", func(t *testing.T) {
		mexido := strings.Replace(assinado, `<Reference URI="#`, `<Reference Type="x" URI="#`, 1)
		if _, err := xmlsig.Verificar([]byte(mexido)); !errors.Is(err, xmlsig.ErrAssinatura) {
			t.Fatalf("esperava assinatura inválida, veio %v", err)
		}
	})
	t.Run("sem assinatura", func(t *testing.T) {
		if _, err := xmlsig.Verificar(referencia(t, "dps_mei.xml")); !errors.Is(err, xmlsig.ErrSemAssinatura) {
			t.Fatalf("esperava sem assinatura, veio %v", err)
		}
	})
	t.Run("Id duplicado", func(t *testing.T) {
		mexido := strings.Replace(assinado, "<serv>", `<serv><x Id="`+idDe(assinado)+`"/>`, 1)
		if _, err := xmlsig.Verificar([]byte(mexido)); err == nil || !strings.Contains(err.Error(), "exatamente um elemento") {
			t.Fatalf("esperava recusa por Id duplicado, veio %v", err)
		}
	})
	t.Run("algoritmo trocado", func(t *testing.T) {
		mexido := strings.Replace(assinado, "xmldsig-more#rsa-sha256", "xmldsig#rsa-sha1", 1)
		if _, err := xmlsig.Verificar([]byte(mexido)); err == nil || !strings.Contains(err.Error(), "não aceito") {
			t.Fatalf("esperava recusa do algoritmo, veio %v", err)
		}
	})
}

func TestAssinarDuasVezes(t *testing.T) {
	c := certteste.Nova(t, certteste.Opcoes{})
	assinado := assinarReferencia(t, c, "dps_mei.xml")
	if _, err := xmlsig.Assinar(assinado, "infDPS", c.Chave, c.Folha); err == nil {
		t.Fatal("assinar documento já assinado deveria falhar")
	}
}

// Conferência independente com o xmlsec1 (libxmlsec + OpenSSL), quando instalado:
// garante que a canonicalização e a assinatura batem com outra implementação.
func TestConferenciaComXmlsec1(t *testing.T) {
	bin, err := exec.LookPath("xmlsec1")
	if err != nil {
		t.Skip("xmlsec1 não instalado (apt install xmlsec1)")
	}
	c := certteste.Nova(t, certteste.Opcoes{})
	arquivo := filepath.Join(t.TempDir(), "dps.xml")
	if err := os.WriteFile(arquivo, assinarReferencia(t, c, "dps_mei.xml"), 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(bin, "--verify", "--insecure",
		"--id-attr:Id", "http://www.sped.fazenda.gov.br/nfse:infDPS", arquivo).CombinedOutput()
	if err != nil || !strings.Contains(string(out), "OK") {
		t.Fatalf("xmlsec1 recusou a assinatura: %v\n%s", err, out)
	}
}

func idDe(xml string) string {
	i := strings.Index(xml, `Id="`) + 4
	return xml[i : i+45]
}
