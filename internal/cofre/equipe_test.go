package cofre

import (
	"errors"
	"testing"

	"github.com/zalando/go-keyring"
)

func TestCredencialDaEquipe(t *testing.T) {
	c := novo(t)
	if _, err := c.CriarCredencial("senha-da-bia"); !errors.Is(err, ErrFechado) {
		t.Fatalf("cofre fechado: %v", err)
	}
	if err := c.Criar("senha-mestra-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.CriarCredencial("curta"); !errors.Is(err, ErrSenhaCurta) {
		t.Fatalf("senha curta: %v", err)
	}
	cred, err := c.CriarCredencial("senha-da-bia")
	if err != nil {
		t.Fatal(err)
	}
	cifrado, err := c.Cifrar([]byte("pfx"), "cliente:1:pfx")
	if err != nil {
		t.Fatal(err)
	}
	c.Fechar()

	if err := c.AbrirComCredencial(cred, "senha-errada"); !errors.Is(err, ErrSenhaErrada) {
		t.Fatalf("senha errada: %v", err)
	}
	if err := c.ConferirCredencial(cred, "senha-da-bia"); err != nil || c.Aberto() {
		t.Fatalf("conferir não abre: %v %v", err, c.Aberto())
	}
	if err := c.AbrirComCredencial(cred, "senha-da-bia"); err != nil {
		t.Fatal(err)
	}
	// A senha da pessoa abre a MESMA chave da senha mestra.
	if d, err := c.Decifrar(cifrado, "cliente:1:pfx"); err != nil || string(d) != "pfx" {
		t.Fatalf("decifrar = %q %v", d, err)
	}
	// Trocar a senha mestra não invalida a credencial de ninguém.
	if err := c.TrocarSenha("senha-mestra-1", "senha-mestra-2"); err != nil {
		t.Fatal(err)
	}
	c.Fechar()
	if err := c.AbrirComCredencial(cred, "senha-da-bia"); err != nil {
		t.Fatalf("depois da troca da mestra: %v", err)
	}
}

func TestCredencialSemOSegredoNaoAbre(t *testing.T) {
	keyring.MockInit()
	a := NovoParaTeste("nfse-emissor-equipe-a")
	if err := a.Criar("senha-mestra-1"); err != nil {
		t.Fatal(err)
	}
	cred, err := a.CriarCredencial("senha-da-bia")
	if err != nil {
		t.Fatal(err)
	}
	segredo, err := a.ExportarSegredoEquipe()
	if err != nil || len(segredo) != 32 {
		t.Fatalf("segredo = %d %v", len(segredo), err)
	}
	emb, _ := a.ExportarEmbrulho()
	// Outro computador (cofre do sistema vazio) com só o banco: não abre.
	keyring.MockInit()
	b := NovoParaTeste("nfse-emissor-equipe-a")
	if err := b.AbrirComCredencial(cred, "senha-da-bia"); !errors.Is(err, ErrCredencialInvalida) {
		t.Fatalf("sem segredo: %v", err)
	}
	if s, err := b.ExportarSegredoEquipe(); err != nil || s != nil {
		t.Fatalf("sem equipe ainda: %v %v", s, err)
	}
	// Com o segredo vindo do backup e a mesma chave de dados, abre.
	if err := b.ImportarEmbrulho(emb); err != nil {
		t.Fatal(err)
	}
	if err := b.ImportarSegredoEquipe(segredo); err != nil {
		t.Fatal(err)
	}
	if err := b.AbrirComCredencial(cred, "senha-da-bia"); err != nil {
		t.Fatalf("com o segredo: %v", err)
	}
	if err := b.ImportarSegredoEquipe([]byte("curto")); !errors.Is(err, ErrDadoAdulterado) {
		t.Fatalf("segredo inválido: %v", err)
	}
}
