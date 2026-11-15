import { ChevronRight } from 'lucide-react'
import { useCallback, useEffect, useState } from 'react'

import { api, type aplicacao } from '@/lib/backend'
import { useEventosDaFila } from '@/lib/eventos'
import { abasDoCliente, type Navegar, type Tela } from '@/lib/navegacao'
import { cn } from '@/lib/utils'

type Props = {
  tela: Tela
  clienteID: number | null
  navegar: Navegar
}

// Caminho "Clientes › Cliente" e abas do cliente, com os contadores que vêm do backend.
export function BarraCliente({ tela, clienteID, navegar }: Props) {
  const [cab, setCab] = useState<aplicacao.CabecalhoCliente | null>(null)

  const carregar = useCallback(() => {
    if (!clienteID) return setCab(null)
    api
      .Cabecalho(clienteID)
      .then(setCab)
      .catch(() => setCab(null))
  }, [clienteID])

  useEffect(carregar, [carregar, tela])
  useEventosDaFila(carregar)

  const contador: Record<string, number> = {
    revisao: cab?.rascunhos ?? 0,
    resultado: (cab?.naFila ?? 0) + (cab?.atencao ?? 0),
  }

  return (
    <div className="flex min-w-0 flex-1 items-center justify-between gap-4">
      <nav className="flex min-w-0 items-center gap-1 text-[13px]" aria-label="Caminho">
        <button className="text-muted-foreground hover:text-foreground shrink-0" onClick={() => navegar({ nome: 'clientes' })}>
          Clientes
        </button>
        <ChevronRight className="text-muted-foreground size-3.5 shrink-0" />
        <span className="truncate font-semibold">{clienteID ? (cab?.razaoSocial ?? '…') : 'Novo cliente'}</span>
        {cab && !cab.pronto && <span className="ml-1 shrink-0 rounded-full bg-amber-500/15 px-2 py-0.5 text-[11px] text-amber-700 dark:text-amber-400">incompleto</span>}
      </nav>
      {clienteID && (
        <div className="bg-secondary flex shrink-0 gap-0.5 rounded-[7px] p-0.5" role="tablist">
          {abasDoCliente.map((aba) => {
            const ativa = tela.nome === aba.nome || (tela.nome === 'nota' && aba.nome === 'notas')
            const n = contador[aba.nome] ?? 0
            return (
              <button
                key={aba.nome}
                role="tab"
                aria-selected={ativa}
                onClick={() => navegar({ nome: aba.nome, id: clienteID })}
                className={cn(
                  'flex h-[22px] items-center gap-1.5 rounded-[5px] px-2.5 text-[12px] transition-[background-color,box-shadow] duration-150',
                  ativa ? 'bg-background font-medium shadow-xs dark:bg-white/15' : 'text-foreground/75 hover:text-foreground',
                )}
              >
                {aba.rotulo}
                {n > 0 && (
                  <span
                    className={cn(
                      'min-w-4 rounded-full px-1 text-center text-[10px] leading-4 font-semibold tabular-nums',
                      aba.nome === 'resultado' && (cab?.atencao ?? 0) > 0 ? 'bg-destructive text-white' : 'bg-foreground/10',
                    )}
                  >
                    {n}
                  </span>
                )}
              </button>
            )
          })}
        </div>
      )}
    </div>
  )
}
