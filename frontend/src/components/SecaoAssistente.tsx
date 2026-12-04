import { Bot, Check, Copy, Eye, FilePen, MessageSquare, PlugZap, RefreshCw, Send, Settings2, ShieldCheck, Sparkles, Unplug } from 'lucide-react'
import { useCallback, useEffect, useState } from 'react'
import { toast } from 'sonner'

import { Campo } from '@/components/Campo'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Label } from '@/components/ui/label'
import { api, type aplicacao } from '@/lib/backend'
import { cn } from '@/lib/utils'

const iconesNivel: Record<string, typeof Eye> = { consultar: Eye, lancar: FilePen, emitir: Send, configurar: Settings2 }
const detalheNivel: Record<string, string> = {
  consultar: 'Responde perguntas sobre clientes, notas, histórico e fila. Não muda nada.',
  lancar: 'Também cria e corrige rascunhos a partir de conversas. Quem emite é você, pela Revisão.',
  emitir: 'Também pede a emissão, sempre com a sua confirmação. Bloqueios e perguntas da revisão continuam valendo.',
  configurar:
    'Também cadastra clientes, serviços, planos e e-mails pela conversa. Senhas e certificados você digita no Notefy; ir para produção você confirma aqui.',
}
const detalheEmissao: Record<string, string> = {
  app: 'O Notefy aparece na frente com o resumo do lote; nada sai sem o seu clique aqui.',
  chat: 'Você confirma no próprio chat (digitando a quantidade, quando o assistente permite). Lotes acima do teto voltam para a janela do Notefy.',
}

// Configurações → Assistente de IA (MCP): ligar, permissões, conectar e acompanhar.
export function SecaoAssistente() {
  const [tela, setTela] = useState<aplicacao.TelaAssistente | null>(null)
  const [f, setF] = useState<aplicacao.ConfigAssistente | null>(null)
  const [senha, setSenha] = useState('')
  const [erros, setErros] = useState<Record<string, string>>({})
  const [ocupado, setOcupado] = useState(false)

  const carregar = useCallback((tambemForm: boolean) => {
    api
      .Assistente()
      .then((t) => {
        setTela(t)
        if (tambemForm) setF(t.config)
      })
      .catch((e) => toast.error(String(e)))
  }, [])
  useEffect(() => carregar(true), [carregar])
  // Atividade ao vivo enquanto a tela está aberta.
  useEffect(() => {
    const id = window.setInterval(() => carregar(false), 4000)
    return () => window.clearInterval(id)
  }, [carregar])

  if (!tela || !f) return null

  const mudou = JSON.stringify(f) !== JSON.stringify(tela.config)
  const emite = (n: string) => n === 'emitir' || n === 'configurar'
  const pedeSenha = f.ligado && emite(f.nivel) && f.emissao === 'chat' && (tela.config.emissao !== 'chat' || !emite(tela.config.nivel))

  async function salvar(cfg: aplicacao.ConfigAssistente) {
    setOcupado(true)
    try {
      const r = await api.SalvarAssistente(cfg, senha)
      setErros(r.erros ?? {})
      if (r.erro) toast.error(r.erro)
      if (r.ok) {
        toast.success(cfg.ligado ? 'Assistente pronto' : 'Assistente desligado')
        setSenha('')
        carregar(true)
      }
    } finally {
      setOcupado(false)
    }
  }

  async function conectar(app: aplicacao.AppAssistente) {
    const r = await api.ConectarAssistente(app.chave)
    if (r.erro) toast.error(r.erro, { duration: 10_000 })
    if (r.ok) {
      toast.success(`Notefy conectado ao ${app.nome}`, { description: app.depoisDeConectar, duration: 15_000 })
      carregar(false)
    }
  }

  async function desconectarApp(app: aplicacao.AppAssistente) {
    const r = await api.DesconectarAssistente(app.chave)
    if (r.erro) toast.error(r.erro)
    if (r.ok) {
      toast.success(`Notefy removido do ${app.nome}`)
      carregar(false)
    }
  }

  async function desconectar() {
    const r = await api.DesconectarAssistentes()
    if (r.erro) toast.error(r.erro)
    if (r.ok) {
      toast.success('Todos os assistentes foram desconectados', { description: 'A chave foi trocada. Eles reconectam ao reiniciar.' })
      carregar(true)
    }
  }

  return (
    <Card className="relative overflow-hidden">
      <div className="pointer-events-none absolute inset-x-0 top-0 h-24 bg-gradient-to-b from-violet-500/10 to-transparent" />
      <CardHeader>
        <CardTitle className="flex items-center gap-2 text-base">
          <Sparkles className="size-4 text-violet-500" /> Assistente de IA
          <Badge variant={tela.rodando ? 'default' : 'secondary'} className={cn(tela.rodando && 'bg-emerald-600')}>
            {tela.rodando ? 'Ligado' : 'Desligado'}
          </Badge>
        </CardTitle>
        <CardDescription>
          Cole uma conversa do WhatsApp no Claude (ou outro assistente compatível com MCP) e ele lança as notas aqui, pergunta o que estiver em dúvida e pede a emissão
          para você confirmar. Ele também pode configurar o Notefy com você: é só pedir "me ajuda a deixar tudo pronto".
        </CardDescription>
      </CardHeader>
      <CardContent className="grid grid-cols-1 gap-5">
        {!tela.config.ligado ? (
          <div className="flex flex-wrap items-center gap-3">
            <Button onClick={() => salvar({ ...f, ligado: true })} disabled={ocupado}>
              <Bot /> Ligar o assistente
            </Button>
            <span className="text-muted-foreground flex items-center gap-1.5 text-xs">
              <ShieldCheck className="size-3.5" /> Só funciona neste computador, com chave própria e com o Notefy destravado.
            </span>
          </div>
        ) : (
          <>
            <div className="grid gap-2">
              <Label>O que o assistente pode fazer</Label>
              <div className="grid gap-2 sm:grid-cols-2">
                {tela.niveis.map((n) => {
                  const Icone = iconesNivel[n.valor] ?? Eye
                  return (
                    <Opcao key={n.valor} ativa={f.nivel === n.valor} aoEscolher={() => setF({ ...f, nivel: n.valor })} titulo={n.rotulo} icone={<Icone className="size-4" />}>
                      {detalheNivel[n.valor]}
                    </Opcao>
                  )
                })}
              </div>
              {erros.nivel && <p className="text-destructive text-xs">{erros.nivel}</p>}
            </div>

            {(f.nivel === 'emitir' || f.nivel === 'configurar') && (
              <div className="grid gap-2">
                <Label>Onde você confirma a emissão</Label>
                <div className="grid gap-2 sm:grid-cols-2">
                  {tela.emissoes.map((e) => (
                    <Opcao
                      key={e.valor}
                      ativa={f.emissao === e.valor}
                      aoEscolher={() => setF({ ...f, emissao: e.valor })}
                      titulo={e.rotulo}
                      icone={e.valor === 'app' ? <ShieldCheck className="size-4" /> : <MessageSquare className="size-4" />}
                    >
                      {detalheEmissao[e.valor]}
                    </Opcao>
                  ))}
                </div>
                {f.emissao === 'chat' && (
                  <div className="grid gap-3 sm:grid-cols-2">
                    <Campo
                      id="teto"
                      rotulo="Teto para confirmar no chat (R$)"
                      valor={f.teto}
                      aoMudar={(v) => setF({ ...f, teto: v })}
                      erro={erros.teto}
                      dica="Lotes acima disso sempre abrem a janela do Notefy. Vazio = sem teto."
                      inputMode="decimal"
                      placeholder="5.000,00"
                    />
                    {(pedeSenha || erros.senha) && (
                      <Campo id="senha-assist" rotulo="Senha mestra" tipo="password" valor={senha} aoMudar={setSenha} erro={erros.senha} dica="Confirmar no chat é menos protegido." />
                    )}
                  </div>
                )}
              </div>
            )}

            <div className="flex flex-wrap gap-2">
              <Button onClick={() => salvar(f)} disabled={!mudou || ocupado}>
                Salvar
              </Button>
              <Button variant="outline" onClick={() => salvar({ ...f, ligado: false })} disabled={ocupado}>
                Desligar
              </Button>
            </div>

            <div className="grid grid-cols-1 gap-2 rounded-lg border p-4">
              <div className="flex items-center gap-2 text-sm font-medium">
                <PlugZap className="size-4" /> Conectar um assistente
              </div>
              <p className="text-muted-foreground text-xs">
                {tela.loja
                  ? 'Escolha o assistente e siga os passos: você cola o trecho na configuração dele (nesta edição, o Notefy não mexe em outros apps). Depois é só reabrir o app dele.'
                  : 'Um clique: o Notefy escreve a configuração do assistente (guardando uma cópia da original). Depois é só reabrir o app dele.'}
              </p>
              <div className="grid gap-2 sm:grid-cols-2">
                {tela.apps.map((ap) => (
                  <CartaoApp key={ap.chave} app={ap} aoConectar={() => conectar(ap)} aoDesconectar={() => desconectarApp(ap)} />
                ))}
              </div>
              <details className="text-sm">
                <summary className="text-muted-foreground cursor-pointer text-xs">Outro assistente, ou configurar na mão</summary>
                <div className="mt-2 grid grid-cols-1 gap-2">
                  <Copiavel rotulo="Comando do Claude Code" texto={tela.comandoClaudeCode} />
                  <Copiavel rotulo="Configuração MCP (Windsurf e outros)" texto={tela.configJson} bloco />
                </div>
              </details>
            </div>

            <div className="grid grid-cols-1 gap-2 rounded-lg border border-violet-500/30 bg-violet-500/5 p-4">
              <div className="flex items-center gap-2 text-sm font-medium">
                <MessageSquare className="size-4 text-violet-500" /> Primeiro uso: abra o assistente e mande
              </div>
              {tela.exemplos.map((e, i) => (
                <Copiavel key={i} texto={e} bloco />
              ))}
              <p className="text-muted-foreground text-xs">
                Use o assistente no mesmo computador do Notefy (o app dele, não o site). Para conversas do WhatsApp, abra o WhatsApp no computador e copie de lá.
              </p>
            </div>

            <div className="grid gap-2">
              <div className="flex items-center justify-between">
                <Label>Atividade recente</Label>
                <div className="flex gap-1">
                  <Button variant="ghost" size="sm" onClick={() => carregar(false)} title="Atualizar">
                    <RefreshCw />
                  </Button>
                  <Button variant="ghost" size="sm" onClick={desconectar} className="text-destructive">
                    <Unplug /> Desconectar todos
                  </Button>
                </div>
              </div>
              {tela.conectados.length > 0 && (
                <div className="flex flex-wrap gap-2">
                  {tela.conectados.map((c, i) => (
                    <Badge key={i} variant="outline" className="gap-1.5">
                      <span className="size-1.5 rounded-full bg-emerald-500" />
                      {c.nome} · {c.ferramentas} ações · {c.ultimoUso}
                    </Badge>
                  ))}
                </div>
              )}
              {tela.atividade.length === 0 ? (
                <p className="text-muted-foreground text-xs">Nada ainda. Quando o assistente consultar ou lançar algo, aparece aqui (e no registro de uso de cada nota).</p>
              ) : (
                <ul className="max-h-64 divide-y overflow-y-auto rounded-md border text-xs">
                  {tela.atividade.map((x, i) => (
                    <li key={i} className="flex gap-3 px-3 py-1.5">
                      <span className="text-muted-foreground shrink-0 tabular-nums">{x.quando}</span>
                      <span className={cn('shrink-0 font-medium', !x.ok && 'text-destructive')}>{x.acao}</span>
                      <span className="text-muted-foreground truncate" title={x.detalhe}>
                        {x.detalhe}
                      </span>
                    </li>
                  ))}
                </ul>
              )}
            </div>
          </>
        )}
      </CardContent>
    </Card>
  )
}

function CartaoApp({ app, aoConectar, aoDesconectar }: { app: aplicacao.AppAssistente; aoConectar: () => void; aoDesconectar: () => void }) {
  const [ocupado, setOcupado] = useState(false)
  if (app.manual) return <CartaoAppManual app={app} manual={app.manual} />
  const rodar = async (fn: () => void | Promise<void>) => {
    setOcupado(true)
    try {
      await fn()
    } finally {
      setOcupado(false)
    }
  }
  return (
    <div className={cn('grid content-start gap-2 rounded-lg border p-3', !app.instalado && !app.conectado && 'opacity-60')}>
      <div className="flex items-center justify-between gap-2">
        <span className="text-[13px] font-medium">{app.nome}</span>
        {app.conectado && !app.desatualizado && app.testado && (
          <Badge className="gap-1 bg-emerald-600">
            <Check className="size-3" /> Funcionando
          </Badge>
        )}
        {app.conectado && !app.desatualizado && !app.testado && <Badge variant="secondary">Conectado</Badge>}
        {app.desatualizado && <Badge variant="destructive">Reconectar</Badge>}
        {!app.conectado && !app.instalado && <Badge variant="outline">Não encontrado</Badge>}
      </div>
      <p className="text-muted-foreground text-xs">
        {app.testado ? `Falou com o Notefy ${app.testado}.` : app.conectado && !app.desatualizado ? `Falta usar uma vez. ${app.depoisDeConectar}` : app.descricao}
      </p>
      <div className="flex gap-2">
        {(!app.conectado || app.desatualizado) && (
          <Button size="sm" onClick={() => rodar(aoConectar)} disabled={ocupado} variant={app.instalado ? 'default' : 'outline'}>
            <PlugZap /> {app.desatualizado ? 'Reconectar' : 'Conectar'}
          </Button>
        )}
        {app.conectado && (
          <Button size="sm" variant="ghost" onClick={() => rodar(aoDesconectar)} disabled={ocupado} className="text-muted-foreground">
            Desconectar
          </Button>
        )}
      </div>
    </div>
  )
}

// Edição da loja: o Notefy não escreve na configuração do assistente; mostra o
// trecho exato, o arquivo e os passos para a pessoa colar.
function CartaoAppManual({ app, manual }: { app: aplicacao.AppAssistente; manual: aplicacao.ConexaoManual }) {
  const [aberto, setAberto] = useState(false)
  return (
    <div className={cn('grid content-start gap-2 rounded-lg border p-3', aberto && 'sm:col-span-2')}>
      <div className="flex items-center justify-between gap-2">
        <span className="text-[13px] font-medium">{app.nome}</span>
        {app.testado && (
          <Badge className="gap-1 bg-emerald-600">
            <Check className="size-3" /> Funcionando
          </Badge>
        )}
      </div>
      <p className="text-muted-foreground text-xs">{app.testado ? `Falou com o Notefy ${app.testado}.` : app.descricao}</p>
      {!aberto ? (
        <div className="flex gap-2">
          <Button size="sm" variant={app.testado ? 'outline' : 'default'} onClick={() => setAberto(true)}>
            <PlugZap /> Como conectar
          </Button>
        </div>
      ) : (
        <div className="grid grid-cols-1 gap-2">
          <ol className="list-decimal space-y-1 pl-5 text-xs">
            {manual.passos.map((p, i) => (
              <li key={i}>{p}</li>
            ))}
          </ol>
          {manual.arquivo && <Copiavel rotulo="Arquivo" texto={manual.arquivo} />}
          <Copiavel rotulo={manual.formato === 'comando' ? 'Comando' : 'Trecho para colar'} texto={manual.trecho} bloco />
          <p className="text-muted-foreground text-xs">{manual.remover}</p>
          <div>
            <Button size="sm" variant="ghost" className="text-muted-foreground" onClick={() => setAberto(false)}>
              Fechar
            </Button>
          </div>
        </div>
      )}
    </div>
  )
}

function Opcao({ ativa, aoEscolher, titulo, icone, children }: { ativa: boolean; aoEscolher: () => void; titulo: string; icone: React.ReactNode; children: React.ReactNode }) {
  return (
    <button
      type="button"
      onClick={aoEscolher}
      aria-pressed={ativa}
      className={cn(
        'grid content-start gap-1 rounded-lg border p-3 text-left transition-colors',
        ativa ? 'border-primary bg-primary/5 ring-primary/30 ring-2' : 'hover:bg-muted/50',
      )}
    >
      <span className="flex items-center gap-2 text-[13px] font-medium">
        {icone}
        {titulo}
      </span>
      <span className="text-muted-foreground text-xs">{children}</span>
    </button>
  )
}

function Copiavel({ rotulo, texto, bloco }: { rotulo?: string; texto: string; bloco?: boolean }) {
  const [copiado, setCopiado] = useState(false)
  async function copiar() {
    await navigator.clipboard.writeText(texto)
    setCopiado(true)
    window.setTimeout(() => setCopiado(false), 1500)
  }
  return (
    <div className="grid min-w-0 grid-cols-1 gap-1">
      {rotulo && <span className="text-muted-foreground text-xs">{rotulo}</span>}
      <div className="bg-muted/60 flex items-start gap-2 rounded-md p-2">
        <code className={cn('min-w-0 flex-1 font-mono text-[11px]', bloco ? 'whitespace-pre-wrap' : 'truncate')} title={texto}>
          {texto}
        </code>
        <Button variant="ghost" size="sm" className="h-6 px-2" onClick={copiar} title="Copiar">
          {copiado ? <Check /> : <Copy />}
        </Button>
      </div>
    </div>
  )
}
