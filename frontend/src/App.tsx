import { Lock } from 'lucide-react'
import { useCallback, useEffect, useState } from 'react'

import { FaixaAmbiente } from '@/components/FaixaAmbiente'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Toaster } from '@/components/ui/sonner'
import { api, type aplicacao } from '@/lib/backend'
import { CadastroCliente } from '@/telas/cliente/CadastroCliente'
import { ListaClientes } from '@/telas/ListaClientes'
import { TelaCofre } from '@/telas/TelaCofre'

type Tela = { nome: 'lista' } | { nome: 'cliente'; id: number | null }

// Casca do app: faixa de ambiente, cofre e navegação entre telas.
// Quem decide o que é permitido é sempre o backend.
export default function App() {
  const [estado, setEstado] = useState<aplicacao.Estado | null>(null)
  const [tela, setTela] = useState<Tela>({ nome: 'lista' })

  const atualizar = useCallback(() => {
    api.Estado().then(setEstado)
  }, [])

  useEffect(atualizar, [atualizar])

  async function bloquear() {
    await api.Bloquear()
    setTela({ nome: 'lista' })
    atualizar()
  }

  let conteudo
  if (!estado) {
    conteudo = null
  } else if (estado.erro) {
    conteudo = (
      <div className="flex flex-1 items-center justify-center p-6">
        <Alert variant="destructive" className="max-w-lg">
          <AlertTitle>O app não pode abrir</AlertTitle>
          <AlertDescription>{estado.erro}</AlertDescription>
        </Alert>
      </div>
    )
  } else if (!estado.cofreAberto) {
    conteudo = <TelaCofre criado={estado.cofreCriado} aoAbrir={atualizar} />
  } else if (tela.nome === 'cliente') {
    conteudo = <CadastroCliente key={tela.id ?? 'novo'} id={tela.id} aoVoltar={() => setTela({ nome: 'lista' })} />
  } else {
    conteudo = <ListaClientes aoAbrir={(id) => setTela({ nome: 'cliente', id })} />
  }

  return (
    <div className="bg-background flex min-h-svh flex-col">
      <FaixaAmbiente ambiente={estado?.ambiente} />
      <header className="flex items-center justify-between border-b px-6 py-3">
        <button className="text-left" onClick={() => setTela({ nome: 'lista' })}>
          <span className="font-semibold">Emissor NFS-e</span>
          <span className="text-muted-foreground ml-2 text-xs">v{estado?.versao}</span>
        </button>
        {estado?.cofreAberto && (
          <Button variant="ghost" size="sm" onClick={bloquear}>
            <Lock /> Bloquear
          </Button>
        )}
      </header>
      <main className="flex flex-1 flex-col">{conteudo}</main>
      <Toaster richColors position="bottom-right" />
    </div>
  )
}
