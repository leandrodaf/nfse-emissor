import { CheckCircle2, Circle } from 'lucide-react'
import { useCallback, useEffect, useState } from 'react'
import { toast } from 'sonner'

import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { EntrarComGoogle } from '@/components/EntrarComGoogle'
import { SecaoBackup } from '@/components/SecaoBackup'
import { Skeleton } from '@/components/ui/skeleton'
import { api, type aplicacao } from '@/lib/backend'
import { cn } from '@/lib/utils'
import { AssistenteEmail } from '@/telas/Configuracoes'

// Guia logo depois de criar a senha mestra: deixa e-mail (e backup) prontos
// antes do uso do dia a dia. Tudo pode ser feito depois pela engrenagem.
export function PrimeirosPassos({ aoConcluir }: { aoConcluir: () => void }) {
  const [tela, setTela] = useState<aplicacao.TelaPrimeirosPassos | null>(null)
  const [atual, setAtual] = useState(-1)

  const carregar = useCallback(() => {
    api
      .PrimeirosPassos()
      .then((t) => {
        setTela(t)
        // Abre no primeiro passo que ainda falta (só na primeira carga).
        // Abre no primeiro passo que falta; quando o passo atual fica pronto
        // (ex.: entrou com o Google), avança sozinho para o próximo pendente.
        setAtual((i) => {
          const pendente = t.passos.findIndex((p) => !p.feito)
          if (i === -1) return Math.max(0, pendente)
          if (t.passos[i]?.feito && pendente >= 0) return pendente
          return i
        })
      })
      .catch((e) => toast.error(String(e)))
  }, [])
  useEffect(carregar, [carregar])

  async function concluir() {
    const r = await api.ConcluirPrimeirosPassos()
    if (r.erro) toast.error(r.erro)
    else aoConcluir()
  }

  if (!tela) return <Skeleton className="mx-auto mt-10 h-64 w-full max-w-2xl" />

  const passo = tela.passos[Math.max(atual, 0)]
  const ultimo = atual >= tela.passos.length - 1

  return (
    <div className="mx-auto grid w-full max-w-2xl gap-5 p-6">
      <div>
        <h1 className="text-xl font-semibold">Primeiros passos</h1>
        <p className="text-muted-foreground text-sm">Um minuto para deixar e-mail e backup prontos. Dá para pular e fazer depois pela engrenagem.</p>
      </div>
      <ol className="flex flex-wrap gap-4 text-sm">
        {tela.passos.map((p, i) => (
          <li key={p.chave} className={cn('flex items-center gap-1.5', i === Math.max(atual, 0) ? 'font-medium' : 'text-muted-foreground')}>
            {p.feito ? <CheckCircle2 className="size-4 text-emerald-600" /> : <Circle className="size-4" />}
            {i + 1}. {p.titulo}
          </li>
        ))}
      </ol>
      {passo && (
        <Card>
          <CardHeader>
            <CardTitle className="text-base">{passo.titulo}</CardTitle>
            <CardDescription>{passo.descricao}</CardDescription>
          </CardHeader>
          <CardContent className="grid gap-4">
            {passo.feito ? (
              <p className="flex items-center gap-2 text-sm text-emerald-700 dark:text-emerald-400">
                <CheckCircle2 className="size-4" /> Pronto.
              </p>
            ) : (
              <>
                {passo.chave === 'google' && <EntrarComGoogle aoConectar={carregar} />}
                {passo.chave === 'email' && <AssistenteEmail nomeAtual="" aoConfigurar={carregar} />}
                {passo.chave === 'backup' && <SecaoBackup aoConfigurar={carregar} />}
              </>
            )}
          </CardContent>
        </Card>
      )}
      <div className="flex justify-between gap-2">
        <Button variant="ghost" onClick={concluir}>
          Fazer tudo depois
        </Button>
        {ultimo ? (
          <Button onClick={concluir}>Começar a usar</Button>
        ) : (
          <Button onClick={() => setAtual(Math.max(atual, 0) + 1)}>{passo?.feito ? 'Próximo' : 'Pular este'}</Button>
        )}
      </div>
    </div>
  )
}
