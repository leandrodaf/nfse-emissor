package email_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/leandrodaf/nfse-emissor/internal/email"
)

// Conta configurada: SMTP precisa de servidor e remetente; Gmail API, só do remetente.
func TestContaConfigurada(t *testing.T) {
	casos := map[string]struct {
		c  email.Conta
		ok bool
	}{
		"smtp completa":     {email.Conta{Servidor: "smtp.gmail.com", Remetente: "a@b.com"}, true},
		"smtp sem servidor": {email.Conta{Remetente: "a@b.com"}, false},
		"sem remetente":     {email.Conta{Servidor: "smtp.gmail.com"}, false},
		"google":            {email.Conta{Via: email.ViaGoogle, Remetente: "a@b.com"}, true},
		"google vazia":      {email.Conta{Via: email.ViaGoogle}, false},
	}
	for nome, c := range casos {
		if c.c.Configurada() != c.ok {
			t.Errorf("%s: %v", nome, c.c.Configurada())
		}
	}
}

// Caixa de saída simulada: grava o .eml na pasta, com a chave no nome (sem
// caracteres estranhos) e o assunto no conteúdo.
func TestGravarEmPasta(t *testing.T) {
	pasta := filepath.Join(t.TempDir(), "emails-simulados")
	enviar := email.GravarEmPasta(pasta)
	m := mensagem()
	m.Chave = "Lote:12/2026 Ana"
	if err := enviar(context.Background(), conta(25, email.Nenhuma), m); err != nil {
		t.Fatal(err)
	}
	m.Chave = ""
	if err := enviar(context.Background(), conta(25, email.Nenhuma), m); err != nil {
		t.Fatal(err)
	}
	arqs, _ := filepath.Glob(filepath.Join(pasta, "*.eml"))
	if len(arqs) != 2 {
		t.Fatalf("dois .eml: %v", arqs)
	}
	var comChave, avulso bool
	for _, a := range arqs {
		nome := filepath.Base(a)
		comChave = comChave || strings.HasSuffix(nome, "-lote-12-2026-ana.eml")
		avulso = avulso || strings.HasSuffix(nome, "-avulso.eml")
		b, _ := os.ReadFile(a)
		if !strings.Contains(string(b), "Subject:") {
			t.Errorf("%s sem assunto", nome)
		}
	}
	if !comChave || !avulso {
		t.Fatalf("nomes: %v", arqs)
	}
	if err := enviar(context.Background(), conta(25, email.Nenhuma), email.Mensagem{}); err == nil {
		t.Fatal("mensagem vazia não é gravada")
	}
}
