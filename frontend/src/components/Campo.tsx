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
  // Botão pequeno dentro do campo, à direita (ex.: mostrar a senha).
  acao?: ReactNode
  autoComplete?: string
}

// Rótulo + campo + mensagem de erro vinda do backend.
export function Campo({ id, rotulo, valor, aoMudar, erro, dica, tipo = 'text', placeholder, autoFocus, mascara, completar, inputMode, acao, autoComplete }: Props) {
  return (
    <div className="grid min-w-0 grid-cols-[minmax(0,1fr)] content-start gap-1.5">
      <Label htmlFor={id}>{rotulo}</Label>
      <div className="relative">
        <Input
          autoComplete={autoComplete}
          className={acao ? 'pr-9' : undefined}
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
        {acao && <div className="absolute inset-y-0 right-1 flex items-center">{acao}</div>}
      </div>
      {erro ? (
        <p className="text-destructive text-xs">{erro}</p>
      ) : dica ? (
        <p className="text-muted-foreground text-xs">{dica}</p>
      ) : null}
    </div>
  )
}
