import { Pause, Play, Send } from 'lucide-react'
import { useCallback, useEffect, useState } from 'react'

import { Button } from '@/components/ui/button'
import { api, type aplicacao } from '@/lib/backend'
import { useEventosDaFila } from '@/lib/eventos'
import { cn } from '@/lib/utils'

// Situação da fila no cabeçalho, com pausar/retomar. Texto vem pronto do backend.
export function FilaStatus({ aoAbrir }: { aoAbrir: () => void }) {
  const [s, setS] = useState<aplicacao.SituacaoFila | null>(null)

  const carregar = useCallback(() => {
    api
      .SituacaoDaFila()
      .then(setS)
      .catch(() => setS(null))
  }, [])

  useEffect(() => {
    carregar()
    const t = setInterval(carregar, 10_000)
    return () => clearInterval(t)
  }, [carregar])
  useEventosDaFila(carregar)

  if (!s) return null

  async function alternar() {
    await (s?.pausada ? api.RetomarFila() : api.PausarFila())
    carregar()
  }

  return (
    <div className="flex items-center gap-1">
      <button className="hover:bg-sidebar-accent/60 flex h-7 min-w-0 flex-1 items-center gap-2 rounded-md px-2 text-left text-[12px]" onClick={aoAbrir} title="Ver envios">
        <Send className={cn('size-4 shrink-0', s.naFila > 0 && !s.pausada ? 'text-orange-500' : 'text-muted-foreground')} />
        <span className={cn('truncate', s.atencao > 0 ? 'text-destructive font-medium' : 'text-muted-foreground')}>{s.texto}</span>
      </button>
      {s.ligada && (
        <Button variant="ghost" size="icon-sm" onClick={alternar} aria-label={s.pausada ? 'Retomar fila' : 'Pausar fila'} title={s.pausada ? 'Retomar fila' : 'Pausar fila'}>
          {s.pausada ? <Play /> : <Pause />}
        </Button>
      )}
    </div>
  )
}
