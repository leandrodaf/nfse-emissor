// Foco pedido pelo assistente de IA ("abrir_no_notefy"): a aba do cadastro do
// cliente ou a seção das Configurações onde a contadora deve agir.
// A tela que abre consome o foco; se já estava aberta, ouve o evento.

export type Foco = { aba?: string; secao?: string }

export const EVENTO_FOCO = 'notefy:foco'

let pendente: Foco | null = null

export function pedirFoco(f: Foco) {
  pendente = f
  window.dispatchEvent(new CustomEvent<Foco>(EVENTO_FOCO, { detail: f }))
}

export function consumirFoco(): Foco | null {
  const f = pendente
  pendente = null
  return f
}
