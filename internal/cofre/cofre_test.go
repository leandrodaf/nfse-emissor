package cofre

import (
	"bytes"
	"errors"
	"sync"
	"testing"

	"github.com/zalando/go-keyring"
)

func novo(t *testing.T) *Cofre {
	t.Helper()
	keyring.MockInit() // cofre do sistema em memória: nada toca no keyring real
	return NovoParaTeste("nfse-emissor-teste")
}

func TestCriarAbrirFechar(t *testing.T) {
	c := novo(t)
	if criado, err := c.Criado(); err != nil || criado {
		t.Fatalf("antes de criar: criado=%v err=%v", criado, err)
	}
	if err := c.Abrir("qualquer coisa"); !errors.Is(err, ErrNaoCriado) {
		t.Fatalf("abrir sem cofre: %v", err)
	}
	if err := c.Criar("curta"); !errors.Is(err, ErrSenhaCurta) {
		t.Fatalf("senha curta: %v", err)
	}
	if err := c.Criar("senha mestra boa"); err != nil {
		t.Fatal(err)
	}
	if !c.Aberto() {
		t.Fatal("depois de criar o cofre fica aberto")
	}
	if err := c.Criar("senha mestra boa"); !errors.Is(err, ErrJaCriado) {
		t.Fatalf("criar de novo: %v", err)
	}

	cifrado, err := c.Cifrar([]byte("conteúdo do pfx"), "cliente:1:pfx")
	if err != nil {
		t.Fatal(err)
	}
	c.Fechar()
	if _, err := c.Decifrar(cifrado, "cliente:1:pfx"); !errors.Is(err, ErrFechado) {
		t.Fatalf("decifrar fechado: %v", err)
	}
	if err := c.Abrir("senha errada!!"); !errors.Is(err, ErrSenhaErrada) {
		t.Fatalf("senha errada: %v", err)
	}
	if err := c.Abrir("senha mestra boa"); err != nil {
		t.Fatal(err)
	}
	dado, err := c.Decifrar(cifrado, "cliente:1:pfx")
	if err != nil || string(dado) != "conteúdo do pfx" {
		t.Fatalf("decifrar: %q %v", dado, err)
	}
}

// O dado de um cliente não abre como se fosse de outro, e qualquer bit trocado é recusado.
func TestContextoEAdulteracao(t *testing.T) {
	c := novo(t)
	if err := c.Criar("senha mestra boa"); err != nil {
		t.Fatal(err)
	}
	cifrado, _ := c.Cifrar([]byte("pfx do cliente 1"), "cliente:1:pfx")
	if _, err := c.Decifrar(cifrado, "cliente:2:pfx"); !errors.Is(err, ErrDadoAdulterado) {
		t.Fatalf("outro contexto deveria falhar: %v", err)
	}
	mexido := bytes.Clone(cifrado)
	mexido[len(mexido)-1] ^= 1
	if _, err := c.Decifrar(mexido, "cliente:1:pfx"); !errors.Is(err, ErrDadoAdulterado) {
		t.Fatalf("dado adulterado deveria falhar: %v", err)
	}
	if _, err := c.Decifrar([]byte{1, 2}, "cliente:1:pfx"); !errors.Is(err, ErrDadoAdulterado) {
		t.Fatalf("dado curto deveria falhar: %v", err)
	}
}

func TestTrocarSenhaMantemOsDados(t *testing.T) {
	c := novo(t)
	_ = c.Criar("senha mestra antiga")
	cifrado, _ := c.Cifrar([]byte("certificado"), "x")
	if err := c.TrocarSenha("errada errada", "senha mestra nova"); !errors.Is(err, ErrSenhaErrada) {
		t.Fatalf("trocar com senha errada: %v", err)
	}
	if err := c.TrocarSenha("senha mestra antiga", "senha mestra nova"); err != nil {
		t.Fatal(err)
	}
	c.Fechar()
	if err := c.Abrir("senha mestra antiga"); !errors.Is(err, ErrSenhaErrada) {
		t.Fatal("a senha antiga não pode mais abrir")
	}
	if err := c.Abrir("senha mestra nova"); err != nil {
		t.Fatal(err)
	}
	if d, err := c.Decifrar(cifrado, "x"); err != nil || string(d) != "certificado" {
		t.Fatalf("dados guardados antes da troca: %q %v", d, err)
	}
}

func TestCofreDoSistemaIndisponivel(t *testing.T) {
	keyring.MockInitWithError(errors.New("dbus indisponível"))
	t.Cleanup(keyring.MockInit)
	c := NovoParaTeste("nfse-emissor-teste")
	if _, err := c.Criado(); !errors.Is(err, ErrSemCofreDoSO) {
		t.Fatalf("esperava ErrSemCofreDoSO, veio %v", err)
	}
}

// Várias goroutines cifrando e decifrando enquanto outra fecha e abre (rode com -race).
func TestUsoConcorrente(t *testing.T) {
	c := novo(t)
	_ = c.Criar("senha mestra boa")
	var wg sync.WaitGroup
	for range 16 {
		wg.Go(func() {
			cif, err := c.Cifrar([]byte("x"), "y")
			if err == nil {
				_, _ = c.Decifrar(cif, "y")
			}
		})
	}
	wg.Go(func() { c.Fechar(); _ = c.Abrir("senha mestra boa") })
	wg.Wait()
}

func TestEmbrulhoParaBackup(t *testing.T) {
	keyring.MockInit()
	a := NovoParaTeste("nfse-emissor-backup-a")
	if err := a.Criar("senha mestra boa"); err != nil {
		t.Fatal(err)
	}
	cif, _ := a.Cifrar([]byte("certificado"), "ctx")
	emb, err := a.ExportarEmbrulho()
	if err != nil {
		t.Fatal(err)
	}
	if err := a.ImportarEmbrulho(emb); !errors.Is(err, ErrJaCriado) {
		t.Fatalf("não sobrescreve cofre existente: %v", err)
	}
	// "Outro computador": mesmo serviço, cofre do sistema vazio.
	_ = a.Apagar()
	b := NovoParaTeste("nfse-emissor-backup-a")
	if err := b.ConferirEmbrulho(emb, "errada errada"); !errors.Is(err, ErrSenhaErrada) {
		t.Fatalf("senha errada: %v", err)
	}
	if err := b.ConferirEmbrulho(emb, "senha mestra boa"); err != nil {
		t.Fatal(err)
	}
	if err := b.ImportarEmbrulho(emb); err != nil {
		t.Fatal(err)
	}
	if err := b.Abrir("senha mestra boa"); err != nil {
		t.Fatal(err)
	}
	if d, err := b.Decifrar(cif, "ctx"); err != nil || string(d) != "certificado" {
		t.Fatalf("certificado restaurado: %q %v", d, err)
	}
}

// A senha mestra pede pelo menos 8 caracteres (contados como letras, com acento).
func TestTamanhoMinimoDaSenhaMestra(t *testing.T) {
	if err := novo(t).Criar("ação123"); !errors.Is(err, ErrSenhaCurta) {
		t.Fatalf("7 caracteres: %v", err)
	}
	if err := novo(t).Criar("ação1234"); err != nil {
		t.Fatalf("8 caracteres: %v", err)
	}
}
