package cert_test

import (
	"crypto/x509"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/cert"
	"github.com/leandrodaf/nfse-emissor/internal/cert/certteste"
	"github.com/leandrodaf/nfse-emissor/internal/cert/icpbrasil"
)

func TestAbrirEValidarCertificadoBom(t *testing.T) {
	c := certteste.Nova(t, certteste.Opcoes{})
	a, err := cert.Abrir(c.PFX, certteste.Senha)
	if err != nil {
		t.Fatalf("Abrir: %v", err)
	}
	if a.CNPJ != c.CNPJ {
		t.Fatalf("CNPJ = %q, esperado %q", a.CNPJ, c.CNPJ)
	}
	if err := a.Validar(cert.Opcoes{CNPJEsperado: "11.222.333/0001-81", ICP: c.ICP}); err != nil {
		t.Fatalf("Validar: %v", err)
	}
	if got := a.TLS(); len(got.Certificate) != 2 || got.Leaf != a.Folha {
		t.Fatalf("TLS deve levar folha + AC; veio %d certificados", len(got.Certificate))
	}
}

func TestAbrirSenhaErrada(t *testing.T) {
	c := certteste.Nova(t, certteste.Opcoes{})
	_, err := cert.Abrir(c.PFX, "errada")
	if !errors.Is(err, cert.ErrSenhaIncorreta) {
		t.Fatalf("erro = %v, esperado senha incorreta", err)
	}
}

func TestAbrirArquivoQualquer(t *testing.T) {
	_, err := cert.Abrir([]byte("isto não é um pfx"), "x")
	if !errors.Is(err, cert.ErrArquivoInvalido) {
		t.Fatalf("erro = %v, esperado arquivo inválido", err)
	}
}

func TestAbrirSemChavePrivada(t *testing.T) {
	c := certteste.Nova(t, certteste.Opcoes{})
	_, err := cert.Abrir(c.SemChave(t), certteste.Senha)
	if !errors.Is(err, cert.ErrSemChavePrivada) {
		t.Fatalf("erro = %v, esperado sem chave privada", err)
	}
}

func TestValidarFalhas(t *testing.T) {
	casos := []struct {
		nome   string
		op     certteste.Opcoes
		val    func(*certteste.Cadeia) cert.Opcoes
		espera string
	}{
		{
			nome: "CNPJ de outro cliente",
			val: func(c *certteste.Cadeia) cert.Opcoes {
				return cert.Opcoes{CNPJEsperado: "12ABC34501DE35", ICP: c.ICP}
			},
			espera: "é diferente do CNPJ do cliente",
		},
		{
			nome:   "vencido",
			op:     certteste.Opcoes{ValidoDe: time.Now().Add(-400 * 24 * time.Hour)},
			val:    func(c *certteste.Cadeia) cert.Opcoes { return cert.Opcoes{ICP: c.ICP} },
			espera: "o certificado venceu em",
		},
		{
			nome:   "ainda não válido",
			op:     certteste.Opcoes{ValidoDe: time.Now().Add(48 * time.Hour)},
			val:    func(c *certteste.Cadeia) cert.Opcoes { return cert.Opcoes{ICP: c.ICP} },
			espera: "ainda não está válido",
		},
		{
			nome:   "sem CNPJ",
			op:     certteste.Opcoes{SemCNPJ: true},
			val:    func(c *certteste.Cadeia) cert.Opcoes { return cert.Opcoes{ICP: c.ICP} },
			espera: "não traz CNPJ",
		},
		{
			nome:   "sem autenticação de cliente",
			op:     certteste.Opcoes{SemClient: true},
			val:    func(c *certteste.Cadeia) cert.Opcoes { return cert.Opcoes{ICP: c.ICP} },
			espera: "autenticação de cliente",
		},
		{
			// Com as raízes reais embutidas, uma AC de teste não é ICP-Brasil.
			nome:   "AC fora da ICP-Brasil",
			val:    func(*certteste.Cadeia) cert.Opcoes { return cert.Opcoes{} },
			espera: "não foi emitido por uma AC da ICP-Brasil",
		},
	}
	for _, caso := range casos {
		t.Run(caso.nome, func(t *testing.T) {
			c := certteste.Nova(t, caso.op)
			a, err := cert.Abrir(c.PFX, certteste.Senha)
			if err != nil {
				t.Fatalf("Abrir: %v", err)
			}
			err = a.Validar(caso.val(c))
			var ev *cert.ErroValidacao
			if !errors.As(err, &ev) {
				t.Fatalf("esperava *ErroValidacao, veio %v", err)
			}
			if !strings.Contains(err.Error(), caso.espera) {
				t.Fatalf("mensagem %q não contém %q", err.Error(), caso.espera)
			}
		})
	}
}

func TestVencidoNaoAcusaCadeia(t *testing.T) {
	c := certteste.Nova(t, certteste.Opcoes{ValidoDe: time.Now().Add(-400 * 24 * time.Hour)})
	a, err := cert.Abrir(c.PFX, certteste.Senha)
	if err != nil {
		t.Fatal(err)
	}
	var ev *cert.ErroValidacao
	if !errors.As(a.Validar(cert.Opcoes{ICP: c.ICP}), &ev) {
		t.Fatal("esperava erro de validação")
	}
	if len(ev.Itens) != 1 {
		t.Fatalf("esperava só o item de vencimento, veio %v", ev.Itens)
	}
}

func TestCadeiaComIntermediariaForaDoPFX(t *testing.T) {
	c := certteste.Nova(t, certteste.Opcoes{SemAC: true})
	a, err := cert.Abrir(c.PFX, certteste.Senha)
	if err != nil {
		t.Fatal(err)
	}
	// Sem a AC no .pfx e sem ela no conjunto de intermediárias: falha.
	if err := a.Validar(cert.Opcoes{ICP: c.ICP}); err == nil {
		t.Fatal("esperava falha de cadeia sem a AC intermediária")
	}
	// Com a AC entre as intermediárias conhecidas (como as embutidas da ICP-Brasil): passa.
	icp := icpbrasil.NovoConjunto([]*x509.Certificate{c.Raiz}, []*x509.Certificate{c.AC})
	if err := a.Validar(cert.Opcoes{ICP: icp}); err != nil {
		t.Fatalf("Validar: %v", err)
	}
}

func TestECPFSoComAceitarECPF(t *testing.T) {
	c := certteste.Nova(t, certteste.Opcoes{CPF: "52998224725", Nome: "MARIA CONTADORA"})
	a, err := cert.Abrir(c.PFX, certteste.Senha)
	if err != nil {
		t.Fatal(err)
	}
	if a.CPF != "52998224725" || a.CNPJ != "" || a.Documento() != "52998224725" {
		t.Fatalf("CPF = %q, CNPJ = %q", a.CPF, a.CNPJ)
	}
	// Para emitir pelo próprio cliente continua exigindo e-CNPJ.
	if err := a.Validar(cert.Opcoes{ICP: c.ICP}); err == nil || !strings.Contains(err.Error(), "não traz CNPJ") {
		t.Fatalf("e-CPF sem AceitarECPF: %v", err)
	}
	if err := a.Validar(cert.Opcoes{ICP: c.ICP, AceitarECPF: true}); err != nil {
		t.Fatalf("e-CPF do escritório: %v", err)
	}
	sem := certteste.Nova(t, certteste.Opcoes{SemCNPJ: true})
	b, err := cert.Abrir(sem.PFX, certteste.Senha)
	if err != nil {
		t.Fatal(err)
	}
	if err := b.Validar(cert.Opcoes{ICP: sem.ICP, AceitarECPF: true}); err == nil || !strings.Contains(err.Error(), "nem CPF") {
		t.Fatalf("sem CNPJ e sem CPF: %v", err)
	}
}
