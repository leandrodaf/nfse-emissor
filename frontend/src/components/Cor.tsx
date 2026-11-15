import { Badge } from '@/components/ui/badge'
import { cn } from '@/lib/utils'

// Cores decididas no backend (verde, amarelo, vermelho, azul, cinza) viram estilo aqui.
export const fundoPorCor: Record<string, string> = {
  verde: 'bg-emerald-50',
  amarelo: 'bg-amber-50',
  vermelho: 'bg-red-50',
  azul: 'bg-sky-50',
  cinza: 'bg-muted/40',
}

const selo: Record<string, string> = {
  verde: 'bg-emerald-100 text-emerald-800 hover:bg-emerald-100',
  amarelo: 'bg-amber-100 text-amber-900 hover:bg-amber-100',
  vermelho: 'bg-red-100 text-red-800 hover:bg-red-100',
  azul: 'bg-sky-100 text-sky-800 hover:bg-sky-100',
  cinza: 'bg-muted text-muted-foreground',
}

export function SeloCor({ cor, children }: { cor: string; children: React.ReactNode }) {
  return (
    <Badge variant="secondary" className={cn('font-normal', selo[cor])}>
      {children}
    </Badge>
  )
}
