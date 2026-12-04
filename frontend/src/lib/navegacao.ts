// Telas do app. As que têm id pertencem a um cliente e mostram a barra do cliente.
export type Tela =
  | { nome: 'clientes' }
  | { nome: 'envios' }
  | { nome: 'cadastro'; id: number | null }
  | { nome: 'lancar'; id: number }
  | { nome: 'revisao'; id: number }
  | { nome: 'resultado'; id: number }
  | { nome: 'historico' }
  | { nome: 'honorarios' }
  | { nome: 'configuracoes' }
  | { nome: 'notas'; id: number }
  | { nome: 'nota'; id: number; notaId: number }
  | { nome: 'recebidas'; id: number }

export type Navegar = (tela: Tela) => void

// Aba do cliente a que cada tela pertence.
export const abasDoCliente = [
  { nome: 'cadastro', rotulo: 'Cadastro' },
  { nome: 'lancar', rotulo: 'Lançar notas' },
  { nome: 'revisao', rotulo: 'Revisão' },
  { nome: 'resultado', rotulo: 'Resultado' },
  { nome: 'notas', rotulo: 'Notas emitidas' },
  { nome: 'recebidas', rotulo: 'Recebidas' },
] as const

export function clienteDa(tela: Tela): number | null {
  return 'id' in tela ? tela.id : null
}

export function mesmaTela(a: Tela, b: Tela): boolean {
  const notaA = 'notaId' in a ? a.notaId : null
  const notaB = 'notaId' in b ? b.notaId : null
  return a.nome === b.nome && clienteDa(a) === clienteDa(b) && notaA === notaB
}
