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
    <div className="flex items-center gap-1 text-xs">
      <button className="hover:bg-muted flex items-center gap-1 rounded-md px-2 py-1" onClick={aoAbrir} title="Ver envios">
        <Send className={cn('size-3.5', s.naFila > 0 && !s.pausada ? 'text-orange-500' : 'text-muted-foreground')} />
        <span className={cn(s.atencao > 0 ? 'text-destructive' : 'text-muted-foreground')}>{s.texto}</span>
      </button>
      {s.ligada && (
        <Button variant="ghost" size="icon" className="size-7" onClick={alternar} aria-label={s.pausada ? 'Retomar fila' : 'Pausar fila'}>
          {s.pausada ? <Play /> : <Pause />}
        </Button>
      )}
    </div>
  )
}
