import { KeyRound } from 'lucide-react'
import { useState, type FormEvent } from 'react'

import { Campo } from '@/components/Campo'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { api } from '@/lib/backend'

// Primeiro acesso (ou senha redefinida por um administrador): a pessoa cria a
// própria senha antes de usar o app. O backend recusa qualquer ação até isso.
export function TrocarSenha({ nome, aoTrocar, aoSair }: { nome: string; aoTrocar: () => void; aoSair: () => void }) {
  const [f, setF] = useState({ atual: '', nova: '', confirmacao: '' })
  const [erros, setErros] = useState<Record<string, string>>({})
  const [erro, setErro] = useState('')
  const [enviando, setEnviando] = useState(false)

  async function enviar(e: FormEvent) {
    e.preventDefault()
    setEnviando(true)
    try {
      const r = await api.TrocarMinhaSenha(f.atual, f.nova, f.confirmacao)
      setErros(r.erros ?? {})
      setErro(r.erro ?? '')
      if (r.ok) aoTrocar()
    } finally {
      setEnviando(false)
    }
  }

  const mudar = (campo: keyof typeof f) => (v: string) => {
    setF({ ...f, [campo]: v })
    setErros(({ [campo]: _, ...resto }) => resto)
  }

  return (
    <div className="flex flex-1 items-center justify-center overflow-y-auto p-6">
      <Card className="w-full max-w-sm min-w-0">
        <CardHeader>
          <CardTitle className="flex items-center gap-2 text-[17px]">
            <KeyRound className="size-4" /> Crie a sua senha
          </CardTitle>
          <CardDescription>Olá, {nome}. A senha que você usou foi definida por um administrador; crie uma só sua para continuar.</CardDescription>
        </CardHeader>
        <CardContent>
          <form className="grid grid-cols-[minmax(0,1fr)] gap-4" onSubmit={enviar}>
            <Campo
              id="atual"
              rotulo="Senha que você recebeu"
              tipo="password"
              valor={f.atual}
              aoMudar={mudar('atual')}
              erro={erros.atual}
              autoFocus
              autoComplete="current-password"
            />
            <Campo
              id="nova"
              rotulo="Nova senha"
              tipo="password"
              valor={f.nova}
              aoMudar={mudar('nova')}
              erro={erros.nova}
              autoComplete="new-password"
            />
            <Campo
              id="confirmacao"
              rotulo="Repita a nova"
              tipo="password"
              valor={f.confirmacao}
              aoMudar={mudar('confirmacao')}
              erro={erros.confirmacao}
              autoComplete="new-password"
            />
            {erro && (
              <Alert variant="destructive">
                <AlertDescription>{erro}</AlertDescription>
              </Alert>
            )}
            <Button type="submit" disabled={enviando || !f.atual || !f.nova}>
              {enviando ? 'Salvando…' : 'Salvar e continuar'}
            </Button>
            <Button type="button" variant="ghost" onClick={aoSair}>
              Sair
            </Button>
          </form>
        </CardContent>
      </Card>
    </div>
  )
}
