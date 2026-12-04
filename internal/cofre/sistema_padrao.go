//go:build !(darwin && loja)

package cofre

// cofreDoSistemaPadrao: fora do macOS da edição da loja, o go-keyring.
func cofreDoSistemaPadrao() CofreDoSistema { return KeyringDoSistema{} }
