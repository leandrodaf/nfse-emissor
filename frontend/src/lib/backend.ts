// Ponte única com o backend em Go (bindings gerados pelo Wails).
// A tela só chama estas funções e mostra o resultado: nenhuma regra aqui.
export * as api from '../../wailsjs/go/aplicacao/App'
export type { aplicacao } from '../../wailsjs/go/models'
