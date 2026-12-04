package cofre

import (
	"errors"

	"github.com/zalando/go-keyring"
)

// CofreDoSistema é a porta para o cofre de credenciais do sistema operacional
// (Chaves do macOS, Gerenciador de Credenciais do Windows, Secret Service no
// Linux). Guarda textos pequenos por serviço + conta.
//
// Adaptadores:
//   - KeyringDoSistema (padrão): github.com/zalando/go-keyring. Nos testes,
//     keyring.MockInit() deixa tudo em memória;
//   - no macOS da edição da loja (-tags loja), as Chaves pela API nativa
//     (Security.framework, via cgo): o go-keyring chama /usr/bin/security,
//     o que não funciona direito dentro do App Sandbox.
type CofreDoSistema interface {
	// Ler devolve o valor guardado; ErrNaoEncontrado se não existe.
	Ler(servico, conta string) (string, error)
	// Gravar cria ou substitui o valor.
	Gravar(servico, conta, valor string) error
	// Apagar remove o valor; ErrNaoEncontrado se não existia.
	Apagar(servico, conta string) error
}

// ErrNaoEncontrado: não há nada guardado nesse serviço + conta.
var ErrNaoEncontrado = errors.New("não encontrado no cofre do sistema")

// KeyringDoSistema é o adaptador padrão (go-keyring).
type KeyringDoSistema struct{}

// Ler implementa CofreDoSistema.
func (KeyringDoSistema) Ler(servico, conta string) (string, error) {
	s, err := keyring.Get(servico, conta)
	if errors.Is(err, keyring.ErrNotFound) {
		return "", ErrNaoEncontrado
	}
	return s, err
}

// Gravar implementa CofreDoSistema.
func (KeyringDoSistema) Gravar(servico, conta, valor string) error {
	return keyring.Set(servico, conta, valor)
}

// Apagar implementa CofreDoSistema.
func (KeyringDoSistema) Apagar(servico, conta string) error {
	err := keyring.Delete(servico, conta)
	if errors.Is(err, keyring.ErrNotFound) {
		return ErrNaoEncontrado
	}
	return err
}
