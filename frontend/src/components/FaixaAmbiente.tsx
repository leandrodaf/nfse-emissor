import type { aplicacao } from '@/lib/backend'
import { cn } from '@/lib/utils'

// Faixa sempre visível: laranja em testes, vermelha em produção.
export function FaixaAmbiente({ ambiente }: { ambiente?: aplicacao.InfoAmbiente }) {
  return (
    <div
      className={cn(
        'py-1 text-center text-xs font-semibold tracking-wide text-white',
        ambiente?.producao ? 'bg-red-600' : 'bg-orange-500',
      )}
    >
      {ambiente?.rotulo ?? '…'}
    </div>
  )
}
