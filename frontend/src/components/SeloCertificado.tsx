import { Badge } from '@/components/ui/badge'
import type { aplicacao } from '@/lib/backend'
import { cn } from '@/lib/utils'

// A cor e o texto vêm decididos do Go; aqui só vira estilo.
const estilos: Record<string, string> = {
  verde: 'bg-emerald-500/15 text-emerald-700 dark:text-emerald-400 hover:bg-emerald-500/15',
  amarelo: 'bg-amber-500/18 text-amber-800 dark:text-amber-300 hover:bg-amber-500/18',
  vermelho: 'bg-red-500/15 text-red-700 dark:text-red-400 hover:bg-red-500/15',
}

export function SeloCertificado({ selo }: { selo: aplicacao.Selo }) {
  return (
    <Badge variant="secondary" className={cn('font-normal', estilos[selo.cor])}>
      {selo.texto}
    </Badge>
  )
}
