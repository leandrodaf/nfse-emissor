import { CheckCircle2, TriangleAlert } from 'lucide-react'
import { useCallback, useEffect, useState } from 'react'

import { api, type aplicacao } from '@/lib/backend'
import { cn } from '@/lib/utils'

import { EventsOn } from '../../wailsjs/runtime/runtime'

// Rodapé: "Último backup: hoje 18:02" (vermelho se passar de 2 dias).
export function RodapeBackup({ aoAbrir }: { aoAbrir: () => void }) {
  const [s, setS] = useState<aplicacao.InfoBackup | null>(null)
  const carregar = useCallback(() => {
    api
      .StatusBackup()
      .then(setS)
      .catch(() => {})
  }, [])
  useEffect(() => {
    carregar()
    const t = setInterval(carregar, 60_000)
    const desligar = EventsOn('backup', carregar)
    return () => {
      clearInterval(t)
      desligar()
    }
  }, [carregar])
  if (!s) return null
  return (
    <button
      className={cn('flex h-7 items-center gap-2 rounded-md px-2 text-left text-[12px] hover:bg-sidebar-accent/60', s.alerta ? 'text-destructive font-medium' : 'text-muted-foreground')}
      onClick={aoAbrir}
      title={s.texto}
    >
      {s.alerta ? <TriangleAlert className="size-4 shrink-0" /> : <CheckCircle2 className="size-4 shrink-0" />}
      <span className="truncate">{s.texto}</span>
    </button>
  )
}
