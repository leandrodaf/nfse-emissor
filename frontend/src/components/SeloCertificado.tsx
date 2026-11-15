import { Badge } from '@/components/ui/badge'
import type { aplicacao } from '@/lib/backend'
import { cn } from '@/lib/utils'

// A cor e o texto vêm decididos do Go; aqui só vira estilo.
const estilos: Record<string, string> = {
  verde: 'bg-emerald-100 text-emerald-800 hover:bg-emerald-100',
  amarelo: 'bg-amber-100 text-amber-900 hover:bg-amber-100',
  vermelho: 'bg-red-100 text-red-800 hover:bg-red-100',
}

export function SeloCertificado({ selo }: { selo: aplicacao.Selo }) {
  return (
    <Badge variant="secondary" className={cn('font-normal', estilos[selo.cor])}>
      {selo.texto}
    </Badge>
  )
}
