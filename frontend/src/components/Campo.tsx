import type { ReactNode } from 'react'

import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'

type Props = {
  id: string
  rotulo: string
  valor: string
  aoMudar: (valor: string) => void
  erro?: string
  dica?: ReactNode
  tipo?: string
  placeholder?: string
  autoFocus?: boolean
}

// Rótulo + campo + mensagem de erro vinda do backend.
export function Campo({ id, rotulo, valor, aoMudar, erro, dica, tipo = 'text', placeholder, autoFocus }: Props) {
  return (
    <div className="grid content-start gap-1.5">
      <Label htmlFor={id}>{rotulo}</Label>
      <Input
        id={id}
        type={tipo}
        value={valor}
        placeholder={placeholder}
        autoFocus={autoFocus}
        aria-invalid={erro ? true : undefined}
        onChange={(e) => aoMudar(e.target.value)}
      />
      {erro ? (
        <p className="text-destructive text-xs">{erro}</p>
      ) : dica ? (
        <p className="text-muted-foreground text-xs">{dica}</p>
      ) : null}
    </div>
  )
}
