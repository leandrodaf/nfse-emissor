package cofre

import (
	"errors"
	"sync"
	"testing"
)

// cofreFalso guarda em memória e conta as chamadas (porta CofreDoSistema).
type cofreFalso struct {
	mu      sync.Mutex
	itens   map[string]string
	gravou  int
	apagou  int
	falhaSO error
}

func (f *cofreFalso) Ler(servico, conta string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.falhaSO != nil {
		return "", f.falhaSO
	}
	v, ok := f.itens[servico+"|"+conta]
	if !ok {
		return "", ErrNaoEncontrado
	}
	return v, nil
}

func (f *cofreFalso) Gravar(servico, conta, valor string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.falhaSO != nil {
		return f.falhaSO
	}
	if f.itens == nil {
		f.itens = map[string]string{}
	}
	f.itens[servico+"|"+conta] = valor
	f.gravou++
	return nil
}

func (f *cofreFalso) Apagar(servico, conta string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.itens[servico+"|"+conta]; !ok {
		return ErrNaoEncontrado
	}
	delete(f.itens, servico+"|"+conta)
	f.apagou++
	return nil
}

// O cofre só fala com o sistema pela porta: um adaptador qualquer (como as
// Chaves nativas da edição da loja) serve, sem tocar no go-keyring.
func TestCofreUsaAPortaDoSistema(t *testing.T) {
	so := &cofreFalso{}
	c := NovoParaTesteCom("nfse-emissor-porta", so)
	if criado, err := c.Criado(); err != nil || criado {
		t.Fatalf("antes de criar: %v %v", criado, err)
	}
	if err := c.Criar("senha mestra boa"); err != nil {
		t.Fatal(err)
	}
	if _, ok := so.itens["nfse-emissor-porta|"+contaChave]; !ok {
		t.Fatalf("a chave embrulhada não foi para o cofre do sistema: %v", so.itens)
	}
	cred, err := c.CriarCredencial("senha da ana")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := so.itens["nfse-emissor-porta|"+contaSegredoEquipe]; !ok {
		t.Fatal("o segredo da equipe não foi para o cofre do sistema")
	}
	if err := c.GuardarSenhaBiometria("senha mestra boa"); err != nil || c.SenhaBiometria() != "senha mestra boa" {
		t.Fatalf("senha do Touch ID: %v", err)
	}
	c.Fechar()
	if err := c.AbrirComCredencial(cred, "senha da ana"); err != nil {
		t.Fatal(err)
	}
	c.ApagarSenhaBiometria()
	if c.SenhaBiometria() != "" {
		t.Fatal("apagar a senha do Touch ID")
	}
	if err := c.Apagar(); err != nil {
		t.Fatal(err)
	}
	if len(so.itens) != 0 {
		t.Fatalf("Apagar deixou itens: %v", so.itens)
	}
	if err := c.Apagar(); err != nil {
		t.Fatalf("apagar de novo (nada guardado) não é erro: %v", err)
	}

	so.falhaSO = errors.New("Chaves trancadas")
	if _, err := c.Criado(); !errors.Is(err, ErrSemCofreDoSO) {
		t.Fatalf("falha do sistema vira ErrSemCofreDoSO: %v", err)
	}
}
