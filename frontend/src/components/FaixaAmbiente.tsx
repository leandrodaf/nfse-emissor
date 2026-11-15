import type { aplicacao } from '@/lib/backend'
import { cn } from '@/lib/utils'

// Faixa sempre visível: laranja em testes, vermelha em produção.
export function FaixaAmbiente({ ambiente }: { ambiente?: aplicacao.InfoAmbiente }) {
  return (
    <div
      className={cn(
        'arrastavel h-5 shrink-0 text-center text-[11px] leading-5 font-semibold tracking-wide text-white',
        ambiente?.producao ? 'bg-red-600' : 'bg-orange-500',
      )}
    >
      {ambiente?.rotulo ?? '…'}
    </div>
  )
}
