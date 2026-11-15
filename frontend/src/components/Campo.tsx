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
  // Máscara de digitação (só formata; quem valida é o backend).
  mascara?: (valor: string, anterior: string) => string
  // Ao sair do campo (ex.: completar "85" → "85,00").
  completar?: (valor: string) => string
  inputMode?: 'text' | 'numeric' | 'decimal' | 'tel' | 'email'
}

// Rótulo + campo + mensagem de erro vinda do backend.
export function Campo({ id, rotulo, valor, aoMudar, erro, dica, tipo = 'text', placeholder, autoFocus, mascara, completar, inputMode }: Props) {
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
        inputMode={inputMode}
        onChange={(e) => aoMudar(mascara ? mascara(e.target.value, valor) : e.target.value)}
        onBlur={completar ? () => valor && completar(valor) !== valor && aoMudar(completar(valor)) : undefined}
      />
      {erro ? (
        <p className="text-destructive text-xs">{erro}</p>
      ) : dica ? (
        <p className="text-muted-foreground text-xs">{dica}</p>
      ) : null}
    </div>
  )
}
