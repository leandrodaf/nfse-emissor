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
    <footer className="border-t px-6 py-1.5 text-xs">
      <button className={cn('flex items-center gap-1.5', s.alerta ? 'text-destructive font-medium' : 'text-muted-foreground')} onClick={aoAbrir}>
        {s.alerta ? <TriangleAlert className="size-3.5" /> : <CheckCircle2 className="size-3.5" />}
        {s.texto}
      </button>
    </footer>
  )
}
