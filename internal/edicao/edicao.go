// Package edicao diz de qual edição é este build.
//
//   - Edição de fora da loja (padrão): .dmg, instalador do Windows e .deb do
//     GitHub. Avisa quando sai versão nova e o "Conectar" do assistente de IA
//     escreve a configuração dos outros apps.
//   - Edição da loja (build com -tags loja): Mac App Store e Microsoft Store.
//     A loja é quem atualiza (nada de consultar o GitHub nem link para
//     baixar) e o app não escreve na configuração de outros apps (regra 2.5.2
//     da Apple e virtualização do MSIX): o "Conectar" mostra o trecho para
//     copiar. No macOS, as senhas vão para as Chaves pela API nativa
//     (Security.framework), que funciona dentro do App Sandbox.
//
// Ver docs/lojas.md.
package edicao

// NomeLoja é como a edição da loja aparece em Configurações → Sobre.
const NomeLoja = "Edição da loja"

// Nome da edição para a tela ("" = a de fora da loja, que não ganha rótulo).
func Nome() string {
	if Loja {
		return NomeLoja
	}
	return ""
}
