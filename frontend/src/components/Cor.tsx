import { Badge } from '@/components/ui/badge'
import { cn } from '@/lib/utils'

// Cores decididas no backend (verde, amarelo, vermelho, azul, cinza) viram
// estilo aqui. Tons translúcidos, como os selos do macOS: funcionam no claro e no escuro.
export const fundoPorCor: Record<string, string> = {
  verde: 'bg-emerald-500/8',
  amarelo: 'bg-amber-500/10',
  vermelho: 'bg-red-500/8',
  azul: 'bg-sky-500/8',
  cinza: 'bg-foreground/[0.03]',
}

const selo: Record<string, string> = {
  verde: 'bg-emerald-500/15 text-emerald-700 dark:text-emerald-400',
  amarelo: 'bg-amber-500/18 text-amber-800 dark:text-amber-300',
  vermelho: 'bg-red-500/15 text-red-700 dark:text-red-400',
  azul: 'bg-sky-500/15 text-sky-700 dark:text-sky-300',
  cinza: 'bg-foreground/8 text-muted-foreground',
}

export function SeloCor({ cor, children }: { cor: string; children: React.ReactNode }) {
  return (
    <Badge variant="secondary" className={cn('h-[18px] rounded-full border-0 px-2 text-[11px] font-medium', selo[cor])}>
      {children}
    </Badge>
  )
}
