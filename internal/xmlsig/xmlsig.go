// Package xmlsig assina e confere documentos da NFS-e nacional no padrão
// XMLDSig enveloped: RSA-SHA256, digest SHA-256, canonicalização C14N 1.0
// inclusiva, referência ao atributo Id do elemento assinado (infDPS).
//
// O elemento Signature entra como último filho da raiz (irmão do infDPS),
// conforme o XSD TCDPS, e sem prefixo de namespace: a Sefin recusa prefixos
// na área de dados (regra E1228).
//
// O Anexo I não fixa o algoritmo de canonicalização; usamos a C14N inclusiva
// (a mesma da NF-e). Se a Sefin recusar com E0714, o ponto a rever é este.
package xmlsig

import (
	"bytes"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"github.com/beevik/etree"
	dsig "github.com/russellhaering/goxmldsig"
)

// Algoritmos aceitos. Qualquer outro é recusado na verificação.
const (
	NamespaceDSig     = "http://www.w3.org/2000/09/xmldsig#"
	AlgC14N           = "http://www.w3.org/TR/2001/REC-xml-c14n-20010315"
	AlgEnveloped      = "http://www.w3.org/2000/09/xmldsig#enveloped-signature"
	AlgRSASHA256      = "http://www.w3.org/2001/04/xmldsig-more#rsa-sha256"
	AlgSHA256         = "http://www.w3.org/2001/04/xmlenc#sha256"
	atributoID        = "Id"
	elementoSignature = "Signature"
)

// Erros da verificação.
var (
	ErrSemAssinatura   = errors.New("o XML não tem assinatura")
	ErrDigestDiferente = errors.New("o conteúdo assinado foi alterado depois da assinatura")
	ErrAssinatura      = errors.New("a assinatura não confere com o certificado")
)

var c14n = dsig.MakeC14N10RecCanonicalizer()

// Assinar assina o elemento filho da raiz chamado tag (ex.: "infDPS") e
// devolve o documento com a Signature. O documento não pode estar assinado.
func Assinar(xml []byte, tag string, chave crypto.Signer, certificado *x509.Certificate) ([]byte, error) {
	if _, ok := chave.Public().(*rsa.PublicKey); !ok {
		return nil, errors.New("a chave do certificado precisa ser RSA")
	}
	doc := etree.NewDocument()
	if err := doc.ReadFromBytes(xml); err != nil {
		return nil, fmt.Errorf("XML mal formado: %w", err)
	}
	raiz := doc.Root()
	if raiz == nil {
		return nil, errors.New("XML sem elemento raiz")
	}
	if assinaturaDe(raiz) != nil {
		return nil, errors.New("o XML já está assinado")
	}
	alvo := raiz.SelectElement(tag)
	if alvo == nil {
		return nil, fmt.Errorf("elemento %s não encontrado na raiz %s", tag, raiz.Tag)
	}
	id := alvo.SelectAttrValue(atributoID, "")
	if id == "" {
		return nil, fmt.Errorf("elemento %s sem atributo Id", tag)
	}

	digest, err := digestDe(alvo)
	if err != nil {
		return nil, err
	}

	sig := raiz.CreateElement(elementoSignature)
	sig.CreateAttr("xmlns", NamespaceDSig)
	info := sig.CreateElement("SignedInfo")
	info.CreateElement("CanonicalizationMethod").CreateAttr("Algorithm", AlgC14N)
	info.CreateElement("SignatureMethod").CreateAttr("Algorithm", AlgRSASHA256)
	ref := info.CreateElement("Reference")
	ref.CreateAttr("URI", "#"+id)
	transforms := ref.CreateElement("Transforms")
	transforms.CreateElement("Transform").CreateAttr("Algorithm", AlgEnveloped)
	transforms.CreateElement("Transform").CreateAttr("Algorithm", AlgC14N)
	ref.CreateElement("DigestMethod").CreateAttr("Algorithm", AlgSHA256)
	ref.CreateElement("DigestValue").SetText(base64.StdEncoding.EncodeToString(digest))

	infoC14N, err := c14n.Canonicalize(info)
	if err != nil {
		return nil, fmt.Errorf("canonicalizar SignedInfo: %w", err)
	}
	h := sha256.Sum256(infoC14N)
	valor, err := chave.Sign(rand.Reader, h[:], crypto.SHA256)
	if err != nil {
		return nil, fmt.Errorf("assinar: %w", err)
	}
	sig.CreateElement("SignatureValue").SetText(base64.StdEncoding.EncodeToString(valor))
	sig.CreateElement("KeyInfo").CreateElement("X509Data").CreateElement("X509Certificate").
		SetText(base64.StdEncoding.EncodeToString(certificado.Raw))

	doc.WriteSettings.CanonicalEndTags = false
	return doc.WriteToBytes()
}

// Verificar confere a assinatura do documento e devolve o certificado usado.
// Não valida a cadeia do certificado (isso é com o pacote cert).
func Verificar(xml []byte) (*x509.Certificate, error) {
	doc := etree.NewDocument()
	if err := doc.ReadFromBytes(xml); err != nil {
		return nil, fmt.Errorf("XML mal formado: %w", err)
	}
	raiz := doc.Root()
	if raiz == nil {
		return nil, errors.New("XML sem elemento raiz")
	}
	sig := assinaturaDe(raiz)
	if sig == nil {
		return nil, ErrSemAssinatura
	}
	info := sig.SelectElement("SignedInfo")
	if info == nil {
		return nil, errors.New("assinatura sem SignedInfo")
	}
	if err := conferirAlgoritmos(info); err != nil {
		return nil, err
	}
	ref := info.SelectElement("Reference")
	uri := ref.SelectAttrValue("URI", "")
	if !strings.HasPrefix(uri, "#") || len(uri) < 2 {
		return nil, fmt.Errorf("referência da assinatura inválida: %q", uri)
	}
	alvo, err := unicoComID(raiz, uri[1:])
	if err != nil {
		return nil, err
	}

	certificado, err := certificadoDe(sig)
	if err != nil {
		return nil, err
	}
	pub, ok := certificado.PublicKey.(*rsa.PublicKey)
	if !ok {
		return nil, errors.New("o certificado da assinatura não é RSA")
	}

	// Transformação enveloped: o conteúdo assinado é o documento sem a Signature.
	pai := sig.Parent()
	pai.RemoveChild(sig)
	digest, err := digestDe(alvo)
	pai.AddChild(sig)
	if err != nil {
		return nil, err
	}
	esperado, err := base64.StdEncoding.DecodeString(strings.TrimSpace(textoDe(ref, "DigestValue")))
	if err != nil {
		return nil, fmt.Errorf("DigestValue ilegível: %w", err)
	}
	if !bytes.Equal(digest, esperado) {
		return nil, ErrDigestDiferente
	}

	infoC14N, err := c14n.Canonicalize(info)
	if err != nil {
		return nil, fmt.Errorf("canonicalizar SignedInfo: %w", err)
	}
	valor, err := base64.StdEncoding.DecodeString(strings.Join(strings.Fields(textoDe(sig, "SignatureValue")), ""))
	if err != nil {
		return nil, fmt.Errorf("SignatureValue ilegível: %w", err)
	}
	h := sha256.Sum256(infoC14N)
	if err := rsa.VerifyPKCS1v15(pub, crypto.SHA256, h[:], valor); err != nil {
		return nil, ErrAssinatura
	}
	return certificado, nil
}

func digestDe(el *etree.Element) ([]byte, error) {
	canon, err := c14n.Canonicalize(el)
	if err != nil {
		return nil, fmt.Errorf("canonicalizar %s: %w", el.Tag, err)
	}
	h := sha256.Sum256(canon)
	return h[:], nil
}

func assinaturaDe(raiz *etree.Element) *etree.Element {
	for _, filho := range raiz.ChildElements() {
		if filho.Tag == elementoSignature && filho.NamespaceURI() == NamespaceDSig {
			return filho
		}
	}
	return nil
}

func conferirAlgoritmos(info *etree.Element) error {
	conferir := func(caminho, esperado string) error {
		el := info.FindElement(caminho)
		if el == nil {
			return fmt.Errorf("assinatura sem %s", caminho)
		}
		if alg := el.SelectAttrValue("Algorithm", ""); alg != esperado {
			return fmt.Errorf("algoritmo não aceito em %s: %s", caminho, alg)
		}
		return nil
	}
	if refs := info.SelectElements("Reference"); len(refs) != 1 {
		return fmt.Errorf("a assinatura deve ter exatamente uma referência, tem %d", len(refs))
	}
	for caminho, alg := range map[string]string{
		"CanonicalizationMethod": AlgC14N,
		"SignatureMethod":        AlgRSASHA256,
		"Reference/DigestMethod": AlgSHA256,
	} {
		if err := conferir(caminho, alg); err != nil {
			return err
		}
	}
	transforms := info.FindElements("Reference/Transforms/Transform")
	if len(transforms) == 0 || len(transforms) > 2 {
		return errors.New("transformações da assinatura não aceitas")
	}
	for _, t := range transforms {
		switch t.SelectAttrValue("Algorithm", "") {
		case AlgEnveloped, AlgC14N:
		default:
			return fmt.Errorf("transformação não aceita: %s", t.SelectAttrValue("Algorithm", ""))
		}
	}
	return nil
}

// unicoComID exige exatamente um elemento com o Id, filho direto da raiz:
// evita ataques de "embrulho" (outro elemento com o mesmo Id em outro lugar).
func unicoComID(raiz *etree.Element, id string) (*etree.Element, error) {
	var achados []*etree.Element
	for _, el := range raiz.FindElements("//*") {
		if el.SelectAttrValue(atributoID, "") == id {
			achados = append(achados, el)
		}
	}
	if len(achados) != 1 {
		return nil, fmt.Errorf("a referência #%s deve apontar para exatamente um elemento (achados: %d)", id, len(achados))
	}
	if achados[0].Parent() != raiz {
		return nil, errors.New("o elemento assinado deve ser filho direto da raiz")
	}
	return achados[0], nil
}

func certificadoDe(sig *etree.Element) (*x509.Certificate, error) {
	el := sig.FindElement("KeyInfo/X509Data/X509Certificate")
	if el == nil {
		return nil, errors.New("assinatura sem certificado (KeyInfo/X509Data/X509Certificate)")
	}
	der, err := base64.StdEncoding.DecodeString(strings.Join(strings.Fields(el.Text()), ""))
	if err != nil {
		return nil, fmt.Errorf("certificado da assinatura ilegível: %w", err)
	}
	return x509.ParseCertificate(der)
}

func textoDe(el *etree.Element, caminho string) string {
	if f := el.FindElement(caminho); f != nil {
		return f.Text()
	}
	return ""
}
