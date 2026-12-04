import { ChevronLeft, Sparkles } from 'lucide-react'
import { useCallback, useEffect, useState } from 'react'
import { toast } from 'sonner'

import { AvisoConexao } from '@/components/AvisoConexao'
import { BarraCliente } from '@/components/BarraCliente'
import { BarraLateral } from '@/components/BarraLateral'
import { FaixaAmbiente } from '@/components/FaixaAmbiente'
import { PedidoAssistente } from '@/components/PedidoAssistente'
import { ProtecaoDeErro } from '@/components/ProtecaoDeErro'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Toaster } from '@/components/ui/sonner'
import { api, type aplicacao } from '@/lib/backend'
import { pedirFoco } from '@/lib/foco'
import { abrirLink, ouvir, trazerJanela } from '@/lib/plataforma'
import { PessoaContexto } from '@/lib/pessoa'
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
import { NotasRecebidas } from '@/telas/recebidas/NotasRecebidas'
import { TelaCofre } from '@/telas/TelaCofre'
import { TrocarSenha } from '@/telas/TrocarSenha'

// Evento do backend quando o assistente pede para abrir uma tela (aplicacao.EventoAbrir).
const EVENTO_ABRIR = 'assistente:abrir'
type AberturaTela = { tela: string; clienteId: number; aba: string; secao: string; motivo: string }

const INICIO: Tela = { nome: 'clientes' }

// Casca do app: faixa de ambiente, cofre, menu, barra do cliente e histórico
// de navegação (o "voltar" volta para a tela anterior de verdade).
// Quem decide o que é permitido é sempre o backend.
export default function App() {
  const [estado, setEstado] = useState<aplicacao.Estado | null>(null)
  const [historico, setHistorico] = useState<Tela[]>([INICIO])
  const tela = historico[historico.length - 1]

  const atualizar = useCallback(() => {
    api.Estado().then((e) => {
      document.documentElement.dataset.plataforma = e.plataforma
      setEstado(e)
    })
  }, [])
  useEffect(atualizar, [atualizar])
  // O guardião do backup avisa quando termina a conferência depois de uma restauração.
  useEffect(() => ouvir('backup', atualizar), [atualizar])
  // Relógio do computador fora do horário do governo (ou de volta ao normal).
  useEffect(() => ouvir('relogio', atualizar), [atualizar])
  // Outro computador passou a emitir (ou este voltou a ser o ativo).
  useEffect(() => ouvir('computador', atualizar), [atualizar])

  // Faixa de ambiente: dentro de um cliente, o ambiente dele; fora, o resumo
  // de todos (o backend decide; nunca "TESTES" com nota de verdade saindo).
  const [faixa, setFaixa] = useState<aplicacao.InfoAmbiente | undefined>()
  const clienteDaFaixa = (estado?.cofreAberto && clienteDa(tela)) || 0
  const atualizarFaixa = useCallback(() => {
    api.FaixaAmbiente(clienteDaFaixa).then(setFaixa)
  }, [clienteDaFaixa])
  useEffect(atualizarFaixa, [atualizarFaixa, estado?.cofreAberto])
  useEffect(() => ouvir('ambiente', atualizarFaixa), [atualizarFaixa])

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

  // Avisos do dia (certificados perto de vencer ou vencidos): ao abrir e de
  // hora em hora; o backend só devolve uma vez por dia.
  const appAberto = Boolean(estado?.cofreAberto && !estado.primeirosPassos)
  useEffect(() => {
    if (!appAberto) return
    const buscar = () =>
      api
        .AvisosDoDia()
        .then((l) =>
          l.forEach((a) =>
            (a.grave ? toast.error : toast.warning)(a.texto, {
              duration: 20_000,
              action:
                a.tela === 'atualizacao'
                  ? { label: 'Baixar', onClick: () => a.url && abrirLink(a.url) }
                  : a.tela === 'honorarios'
                    ? { label: 'Abrir Honorários', onClick: () => navegar({ nome: 'honorarios' }) }
                    : a.tela === 'lancar'
                      ? { label: 'Lançar notas', onClick: () => navegar({ nome: 'lancar', id: a.clienteId }) }
                      : a.tela === 'configuracoes'
                        ? { label: 'Abrir Configurações', onClick: () => navegar({ nome: 'configuracoes' }) }
                        : { label: 'Abrir cliente', onClick: () => navegar({ nome: 'cadastro', id: a.clienteId }) },
            }),
          ),
        )
        .catch(() => {})
    buscar()
    const id = setInterval(buscar, 60 * 60 * 1000)
    return () => clearInterval(id)
  }, [appAberto, navegar])

  // Troca a tela atual sem empilhar (ex.: cliente novo que acabou de ganhar id).
  const substituir = useCallback((nova: Tela) => setHistorico((h) => [...h.slice(0, -1), nova]), [])

  async function bloquear() {
    await api.Bloquear()
    setHistorico([INICIO])
    atualizar()
  }

  // Atalhos: menus nativos do Mac (evento "menu:ir") e Ctrl/⌘ + 1–4, vírgula e L.
  const cofreAberto = Boolean(estado?.cofreAberto && !estado.primeirosPassos)
  useEffect(() => {
    if (!cofreAberto) return
    const ir = (destino: string) => {
      if (destino === 'bloquear') void bloquear()
      else navegar({ nome: destino } as Tela)
    }
    const desligar = ouvir('menu:ir', ir)
    const mapa: Record<string, string> = { '1': 'clientes', '2': 'envios', '3': 'historico', '4': 'honorarios', ',': 'configuracoes', l: 'bloquear' }
    const tecla = (e: KeyboardEvent) => {
      if (!(e.ctrlKey || e.metaKey) || e.altKey || e.shiftKey) return
      const destino = mapa[e.key.toLowerCase()]
      if (destino) {
        e.preventDefault()
        ir(destino)
      }
    }
    window.addEventListener('keydown', tecla)
    return () => {
      desligar()
      window.removeEventListener('keydown', tecla)
    }
    // bloquear é recriada a cada render; a referência mais recente basta.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [cofreAberto, navegar])

  // O assistente de IA pediu para abrir uma tela (ex.: importar o certificado):
  // o Notefy vem para a frente já no lugar certo, com o aviso do que fazer.
  useEffect(() => {
    if (!cofreAberto) return
    return ouvir<AberturaTela>(EVENTO_ABRIR, (a) => {
      trazerJanela()
      pedirFoco({ aba: a.aba || undefined, secao: a.secao || undefined })
      const id = a.clienteId
      if (a.tela === 'cadastro' || a.tela === 'lancar' || a.tela === 'revisao' || a.tela === 'resultado') {
        if (id) navegar({ nome: a.tela, id } as Tela)
      } else {
        navegar({ nome: a.tela } as Tela)
      }
      if (a.motivo) toast(a.motivo, { icon: <Sparkles className="size-4 text-violet-500" />, duration: 20_000, description: 'Pedido do assistente de IA' })
    })
  }, [cofreAberto, navegar])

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
    conteudo = <TelaCofre criado={estado.cofreCriado} touchId={estado.touchId} equipe={estado.equipe} aoAbrir={atualizar} />
  } else if (estado.pessoa?.trocarSenha) {
    conteudo = <TrocarSenha nome={estado.pessoa.nome} aoTrocar={atualizar} aoSair={bloquear} />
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
  const comMenu = Boolean(estado?.cofreAberto && !estado.primeirosPassos && !estado.pessoa?.trocarSenha)
  const mac = estado?.plataforma === 'darwin'

  return (
    <PessoaContexto.Provider value={estado?.pessoa ?? null}>
    <div className="flex h-svh overflow-hidden">
      {comMenu && <BarraLateral tela={tela} navegar={navegar} bloquear={bloquear} mac={mac} />}
      <div className={cn('flex min-w-0 flex-1 flex-col', comMenu ? 'bg-background' : 'bg-[var(--janela)]')}>
        <FaixaAmbiente ambiente={faixa ?? estado?.ambiente} />
        {/* Barra de ferramentas: arrasta a janela, voltar, caminho e abas do cliente. */}
        <header className={cn('arrastavel flex h-[46px] shrink-0 items-center gap-3 border-b px-4', !comMenu && mac && 'pl-[84px]')}>
          {comMenu ? (
            <>
              <Button
                variant="ghost"
                size="icon"
                onClick={voltar}
                disabled={historico.length <= 1}
                aria-label="Voltar"
                title="Voltar"
                className="text-foreground/70"
              >
                <ChevronLeft className="size-5" />
              </Button>
              {naAreaDoCliente ? (
                <ProtecaoDeErro key={`barra-${clienteDa(tela)}`} aoVoltarAoInicio={() => navegar({ nome: 'clientes' })}>
                  <BarraCliente tela={tela} clienteID={clienteDa(tela)} navegar={navegar} />
                </ProtecaoDeErro>
              ) : (
                <span className="text-[13px] font-semibold">{tituloDa(tela)}</span>
              )}
            </>
          ) : (
            <span className="text-[13px] font-semibold">Notefy</span>
          )}
        </header>
        {estado?.cofreAberto && <AvisoConexao />}
        {estado?.aviso && (
          <div className="flex flex-wrap items-center gap-3 bg-amber-500/10 px-6 py-2 text-[13px] text-amber-800 dark:text-amber-300">
            <span className="flex-1">{estado.aviso}</span>
            {estado.outroComputador && (
              <Button
                size="sm"
                variant="outline"
                onClick={async () => {
                  const r = await api.UsarEsteComputador()
                  if (r.ok) toast.success('Este computador voltou a emitir')
                  else toast.error(r.erro ?? 'Não foi possível')
                  atualizar()
                }}
              >
                Usar este computador
              </Button>
            )}
          </div>
        )}
        <main className="flex min-h-0 flex-1 flex-col overflow-y-auto">
          <div key={`${tela.nome}-${'id' in tela ? tela.id : ''}-${'notaId' in tela ? tela.notaId : ''}-${estado?.cofreAberto}`} className="animate-entrar flex flex-1 flex-col">
            {conteudo}
          </div>
        </main>
      </div>
      {/* Pedidos de emissão do assistente de IA: aparecem por cima de qualquer tela. */}
      {comMenu && <PedidoAssistente />}
      <Toaster position="top-right" offset={56} />
    </div>
    </PessoaContexto.Provider>
  )
}

const titulos: Record<string, string> = {
  clientes: 'Clientes',
  envios: 'Envios',
  historico: 'Histórico',
  honorarios: 'Honorários',
  configuracoes: 'Configurações',
}

function tituloDa(tela: Tela): string {
  return titulos[tela.nome] ?? ''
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
      return <DetalheNota key={tela.notaId} notaID={tela.notaId} navegar={navegar} />
    case 'recebidas':
      return <NotasRecebidas key={tela.id} clienteID={tela.id} />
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
