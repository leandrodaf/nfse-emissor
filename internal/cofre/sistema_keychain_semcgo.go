//go:build darwin && loja && !cgo

package cofre

import "errors"

// Sem cgo não há como chamar o Security.framework. O app de verdade sempre
// compila com cgo (libxml2, Touch ID); este arquivo só existe para dar para
// conferir o pacote (GOOS=darwin go vet -tags loja) a partir de outro sistema.
func cofreDoSistemaPadrao() CofreDoSistema { return keychainIndisponivel{} }

var errKeychainSemCgo = errors.New("a edição da loja no macOS precisa ser compilada com cgo (CGO_ENABLED=1) para usar as Chaves")

type keychainIndisponivel struct{}

func (keychainIndisponivel) Ler(string, string) (string, error)  { return "", errKeychainSemCgo }
func (keychainIndisponivel) Gravar(string, string, string) error { return errKeychainSemCgo }
func (keychainIndisponivel) Apagar(string, string) error         { return errKeychainSemCgo }
