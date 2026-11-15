import { ArrowLeft, Lock, Settings } from 'lucide-react'
import { useCallback, useEffect, useState } from 'react'

import { AvisoConexao } from '@/components/AvisoConexao'
import { BarraCliente } from '@/components/BarraCliente'
import { FaixaAmbiente } from '@/components/FaixaAmbiente'
import { FilaStatus } from '@/components/FilaStatus'
import { ProtecaoDeErro } from '@/components/ProtecaoDeErro'
import { RodapeBackup } from '@/components/RodapeBackup'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Toaster } from '@/components/ui/sonner'
import { api, type aplicacao } from '@/lib/backend'
import { clienteDa, mesmaTela, type Tela } from '@/lib/navegacao'
import { cn } from '@/lib/utils'
import { CadastroCliente } from '@/telas/cliente/CadastroCliente'
import { Configuracoes } from '@/telas/Configuracoes'
import { Envios } from '@/telas/Envios'
import { DetalheNota } from '@/telas/historico/DetalheNota'
import { Historico } from '@/telas/historico/Historico'
import { Honorarios } from '@/telas/honorarios/Honorarios'
import { ListaClientes } from '@/telas/ListaClientes'
import { LancarNotas } from '@/telas/notas/LancarNotas'
import { ResultadoLote } from '@/telas/notas/ResultadoLote'
import { Revisao } from '@/telas/notas/Revisao'
import { PrimeirosPassos } from '@/telas/PrimeirosPassos'
import { TelaCofre } from '@/telas/TelaCofre'

import { EventsOn } from '../wailsjs/runtime/runtime'

const INICIO: Tela = { nome: 'clientes' }

// Casca do app: faixa de ambiente, cofre, menu, barra do cliente e histórico
// de navegação (o "voltar" volta para a tela anterior de verdade).
// Quem decide o que é permitido é sempre o backend.
export default function App() {
  const [estado, setEstado] = useState<aplicacao.Estado | null>(null)
  const [historico, setHistorico] = useState<Tela[]>([INICIO])
  const tela = historico[historico.length - 1]

  const atualizar = useCallback(() => {
    api.Estado().then(setEstado)
  }, [])
  useEffect(atualizar, [atualizar])
  // O guardião do backup avisa quando termina a conferência depois de uma restauração.
  useEffect(() => EventsOn('backup', atualizar), [atualizar])

  // Ir para uma tela empilha no histórico; as telas do menu (Clientes, Envios) recomeçam o caminho.
  const navegar = useCallback((nova: Tela) => {
    setHistorico((h) => {
      if (mesmaTela(h[h.length - 1], nova)) return h
      if (nova.nome === 'clientes') return [INICIO]
      if (['envios', 'historico', 'honorarios', 'configuracoes'].includes(nova.nome)) return [INICIO, nova]
      return [...h, nova].slice(-30)
    })
  }, [])

  const voltar = useCallback(() => setHistorico((h) => (h.length > 1 ? h.slice(0, -1) : h)), [])

  // Troca a tela atual sem empilhar (ex.: cliente novo que acabou de ganhar id).
  const substituir = useCallback((nova: Tela) => setHistorico((h) => [...h.slice(0, -1), nova]), [])

  async function bloquear() {
    await api.Bloquear()
    setHistorico([INICIO])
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
  } else if (estado.primeirosPassos) {
    conteudo = <PrimeirosPassos aoConcluir={atualizar} />
  } else {
    conteudo = (
      <ProtecaoDeErro key={`${tela.nome}-${'id' in tela ? tela.id : ''}-${'notaId' in tela ? tela.notaId : ''}`} aoVoltarAoInicio={() => navegar({ nome: 'clientes' })}>
        <ConteudoDaTela tela={tela} navegar={navegar} substituir={substituir} />
      </ProtecaoDeErro>
    )
  }

  const naAreaDoCliente = Boolean(estado?.cofreAberto) && 'id' in tela

  return (
    <div className="bg-background flex min-h-svh flex-col">
      <FaixaAmbiente ambiente={estado?.ambiente} />
      <header className="flex items-center justify-between gap-4 border-b px-6 py-2.5">
        <div className="flex items-center gap-6">
          <span className="font-semibold">
            Emissor NFS-e <span className="text-muted-foreground text-xs font-normal">v{estado?.versao}</span>
          </span>
          {estado?.cofreAberto && !estado.primeirosPassos && (
            <nav className="flex items-center gap-1 text-sm" aria-label="Menu">
              <ItemMenu ativo={tela.nome === 'clientes' || naAreaDoCliente} onClick={() => navegar({ nome: 'clientes' })}>
                Clientes
              </ItemMenu>
              <ItemMenu ativo={tela.nome === 'envios'} onClick={() => navegar({ nome: 'envios' })}>
                Envios
              </ItemMenu>
              <ItemMenu ativo={tela.nome === 'historico'} onClick={() => navegar({ nome: 'historico' })}>
                Histórico
              </ItemMenu>
              <ItemMenu ativo={tela.nome === 'honorarios'} onClick={() => navegar({ nome: 'honorarios' })}>
                Honorários
              </ItemMenu>
              {historico.length > 1 && (
                <Button variant="ghost" size="sm" className="text-muted-foreground ml-2" onClick={voltar}>
                  <ArrowLeft /> Voltar
                </Button>
              )}
            </nav>
          )}
        </div>
        {estado?.cofreAberto && (
          <div className="flex items-center gap-3">
            <FilaStatus aoAbrir={() => navegar({ nome: 'envios' })} />
            <Button
              variant={tela.nome === 'configuracoes' ? 'secondary' : 'ghost'}
              size="icon"
              aria-label="Configurações"
              title="Configurações"
              onClick={() => navegar({ nome: 'configuracoes' })}
            >
              <Settings />
            </Button>
            <Button variant="ghost" size="sm" onClick={bloquear}>
              <Lock /> Bloquear
            </Button>
          </div>
        )}
      </header>
      {naAreaDoCliente && (
        <ProtecaoDeErro key={`barra-${clienteDa(tela)}`} aoVoltarAoInicio={() => navegar({ nome: 'clientes' })}>
          <BarraCliente tela={tela} clienteID={clienteDa(tela)} navegar={navegar} />
        </ProtecaoDeErro>
      )}
      {estado?.cofreAberto && <AvisoConexao />}
      {estado?.aviso && (
        <div className="bg-amber-50 px-6 py-2 text-sm text-amber-900">{estado.aviso}</div>
      )}
      <main className="flex flex-1 flex-col">{conteudo}</main>
      {estado?.cofreAberto && !estado.primeirosPassos && <RodapeBackup aoAbrir={() => navegar({ nome: 'configuracoes' })} />}
      <Toaster richColors position="bottom-right" />
    </div>
  )
}

function ItemMenu({ ativo, onClick, children }: { ativo: boolean; onClick: () => void; children: React.ReactNode }) {
  return (
    <button
      onClick={onClick}
      className={cn('rounded-md px-3 py-1.5', ativo ? 'bg-muted font-medium' : 'text-muted-foreground hover:text-foreground')}
    >
      {children}
    </button>
  )
}

function ConteudoDaTela({ tela, navegar, substituir }: { tela: Tela; navegar: (t: Tela) => void; substituir: (t: Tela) => void }) {
  switch (tela.nome) {
    case 'envios':
      return <Envios navegar={navegar} />
    case 'historico':
      return <Historico navegar={navegar} />
    case 'configuracoes':
      return <Configuracoes />
    case 'honorarios':
      return <Honorarios navegar={navegar} />
    case 'notas':
      return <Historico key={tela.id} navegar={navegar} clienteFixo={tela.id} />
    case 'nota':
      return <DetalheNota key={tela.notaId} notaID={tela.notaId} />
    case 'cadastro':
      return <CadastroCliente key={tela.id ?? 'novo'} id={tela.id} aoCriar={(id) => substituir({ nome: 'cadastro', id })} />
    case 'lancar': {
      const id = tela.id
      return (
        <LancarNotas
          key={id}
          clienteID={id}
          aoRevisar={() => navegar({ nome: 'revisao', id })}
          aoAbrirCadastro={() => navegar({ nome: 'cadastro', id })}
        />
      )
    }
    case 'revisao': {
      const id = tela.id
      return (
        <Revisao
          key={id}
          clienteID={id}
          aoCorrigir={() => navegar({ nome: 'lancar', id })}
          aoEmitir={() => navegar({ nome: 'resultado', id })}
        />
      )
    }
    case 'resultado': {
      const id = tela.id
      return (
        <ResultadoLote
          key={id}
          clienteID={id}
          aoLancar={() => navegar({ nome: 'lancar', id })}
          aoAbrirNota={(notaId) => navegar({ nome: 'nota', id, notaId })}
        />
      )
    }
    default:
      return (
        <ListaClientes
          aoAbrir={(id) => navegar({ nome: 'cadastro', id })}
          aoLancar={(id) => navegar({ nome: 'lancar', id })}
          aoResultado={(id) => navegar({ nome: 'resultado', id })}
        />
      )
  }
}
