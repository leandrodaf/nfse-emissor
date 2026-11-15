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
    <div className="bg-muted/30 border-b">
      <div className="mx-auto flex max-w-7xl flex-wrap items-end justify-between gap-x-6 gap-y-2 px-6 pt-3">
        <nav className="flex items-center gap-1 pb-2 text-sm" aria-label="Caminho">
          <button className="text-muted-foreground hover:text-foreground" onClick={() => navegar({ nome: 'clientes' })}>
            Clientes
          </button>
          <ChevronRight className="text-muted-foreground size-4" />
          <span className="font-medium">{clienteID ? (cab?.razaoSocial ?? '…') : 'Novo cliente'}</span>
          {cab && <span className="text-muted-foreground ml-2 text-xs">{cab.cnpj}</span>}
          {cab && !cab.pronto && <span className="ml-2 rounded bg-amber-100 px-1.5 py-0.5 text-xs text-amber-900">cadastro incompleto</span>}
        </nav>
        {clienteID && (
          <div className="flex gap-1" role="tablist">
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
                    '-mb-px flex items-center gap-1.5 border-b-2 px-3 pb-2 text-sm',
                    ativa ? 'border-foreground font-medium' : 'text-muted-foreground hover:text-foreground border-transparent',
                  )}
                >
                  {aba.rotulo}
                  {n > 0 && (
                    <span
                      className={cn(
                        'rounded-full px-1.5 text-xs tabular-nums',
                        aba.nome === 'resultado' && (cab?.atencao ?? 0) > 0 ? 'bg-red-100 text-red-800' : 'bg-muted text-foreground',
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
    </div>
  )
}
