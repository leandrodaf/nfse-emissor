import { createContext, useContext } from 'react'

import type { aplicacao } from '@/lib/backend'

// Quem entrou no app. A tela usa só para esconder o que a pessoa não pode
// fazer; quem decide de verdade é o backend (toda ação confere a permissão).
export const PessoaContexto = createContext<aplicacao.PessoaSessao | null>(null)

export function usePessoa() {
  return useContext(PessoaContexto)
}

// Permissões: 'ver', 'lancar', 'emitir', 'cancelar', 'clientes', 'certificados',
// 'honorarios', 'comunicacao', 'configurar', 'equipe' (ver internal/acesso).
export function usePode(permissao: string) {
  return Boolean(usePessoa()?.permissoes?.includes(permissao))
}
