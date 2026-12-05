import { CheckCircle2, DatabaseBackup, ExternalLink, Fingerprint, KeyRound, ListOrdered, Mail, OctagonAlert, Send, Users, Wand2 } from 'lucide-react'
import { useCallback, useEffect, useState } from 'react'
import { toast } from 'sonner'

import icone from '@/assets/icone.png'
import { Campo } from '@/components/Campo'
import { EntrarComGoogle } from '@/components/EntrarComGoogle'
import { SecaoAssistente } from '@/components/SecaoAssistente'
import { SecaoBackup } from '@/components/SecaoBackup'
import { SecaoCertificadoEscritorio } from '@/components/SecaoCertificadoEscritorio'
import { SecaoEquipe } from '@/components/SecaoEquipe'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Label } from '@/components/ui/label'
import { Skeleton } from '@/components/ui/skeleton'
import { consumirFoco, EVENTO_FOCO, type Foco } from '@/lib/foco'
import { soNumeros } from '@/lib/mascaras'
import { api, type aplicacao } from '@/lib/backend'
import { usePessoa, usePode } from '@/lib/pessoa'
import { abrirLink } from '@/lib/plataforma'


// Configurações: uma tela só, aberta pela engrenagem.
export function Configuracoes() {
  const [tela, setTela] = useState<aplicacao.TelaConfiguracoes | null>(null)
  const configurar = usePode('configurar')
  const certificados = usePode('certificados')
  const equipe = usePode('equipe')

  const carregar = useCallback(() => {
    api
      .Configuracoes()
      .then(setTela)
      .catch((e) => toast.error(String(e)))
  }, [])
  useEffect(carregar, [carregar])

  // O assistente de IA pediu para abrir uma seção: rola até ela e destaca.
  const [secao, setSecao] = useState<string | undefined>(() => consumirFoco()?.secao)
  useEffect(() => {
    const ouvir = (e: Event) => setSecao((e as CustomEvent<Foco>).detail.secao)
    window.addEventListener(EVENTO_FOCO, ouvir)
    return () => window.removeEventListener(EVENTO_FOCO, ouvir)
  }, [])
  useEffect(() => {
    if (!tela || !secao) return
    const el = document.getElementById(`secao-${secao}`)
    el?.scrollIntoView({ behavior: 'smooth', block: 'start' })
    el?.classList.add('ring-2', 'ring-violet-500/70')
    const id = window.setTimeout(() => el?.classList.remove('ring-2', 'ring-violet-500/70'), 4000)
    return () => window.clearTimeout(id)
  }, [tela, secao])

  if (!tela) {
    return (
      <div className="mx-auto grid w-full max-w-4xl gap-3 p-6">
        <Skeleton className="h-8 w-64" />
        <Skeleton className="h-64 w-full" />
      </div>
    )
  }

  return (
    <div className="mx-auto grid w-full max-w-4xl gap-5 p-6">
      <div>
        <h1 className="text-xl font-semibold">Configurações</h1>
        <p className="text-muted-foreground text-sm">Ambiente de cada cliente, assistente de IA, e-mail, backup e senha mestra.</p>
      </div>
      {tela.simulador && (
        <Alert>
          <AlertDescription>{tela.simulador}</AlertDescription>
        </Alert>
      )}
      {!configurar && (
        <Alert>
          <AlertDescription>As configurações do escritório ficam com os administradores. Aqui você troca a sua senha.</AlertDescription>
        </Alert>
      )}
      {equipe && (
        <div id="secao-equipe" className="scroll-mt-4 rounded-xl">
          <SecaoEquipe />
        </div>
      )}
      {configurar && (
        <div id="secao-google" className="scroll-mt-4 rounded-xl">
          <EntrarComGoogle aoConectar={carregar} />
        </div>
      )}
      {configurar && (
        <div id="secao-assistente" className="scroll-mt-4 rounded-xl">
          <SecaoAssistente />
        </div>
      )}
      {certificados && (
        <div id="secao-ambiente" className="scroll-mt-4 rounded-xl">
          <SecaoAmbiente clientes={tela.clientes} aoMudar={carregar} />
        </div>
      )}
      {certificados && (
        <div id="secao-certificado-escritorio" className="scroll-mt-4 rounded-xl">
          <SecaoCertificadoEscritorio />
        </div>
      )}
      {/* Recria o formulário quando o backend devolve a conta salva. */}
      {configurar && (
        <div id="secao-email" className="scroll-mt-4 rounded-xl">
          <SecaoEmail key={JSON.stringify(tela.email)} tela={tela} aoMudar={carregar} />
        </div>
      )}
      {configurar && (
        <Card id="secao-backup" className="scroll-mt-4">
          <CardHeader>
            <CardTitle className="flex items-center gap-2 text-base">
              <DatabaseBackup className="size-4" /> Backup
            </CardTitle>
            <CardDescription>Cópia criptografada do banco, das notas e dos certificados, todo dia e depois de cada lote em produção.</CardDescription>
          </CardHeader>
          <CardContent>
            <SecaoBackup key={tela.email.via} />
          </CardContent>
        </Card>
      )}
      <div id="secao-senha" className="scroll-mt-4 rounded-xl">
        <SecaoSenha />
      </div>
      {configurar && (
        <Card id="secao-fila" className="scroll-mt-4">
          <CardHeader>
            <CardTitle className="flex items-center gap-2 text-base">
              <ListOrdered className="size-4" /> Fila de emissão
            </CardTitle>
            <CardDescription>
              Quantos clientes enviam ao mesmo tempo (as notas de um mesmo cliente saem sempre uma por vez, na ordem). Comece com 2; aumente só se a
              fila ficar lenta e o governo estiver respondendo bem.
            </CardDescription>
          </CardHeader>
          <CardContent className="flex items-center gap-2">
            {[1, 2, 3, 4].map((n) => (
              <Button
                key={n}
                size="sm"
                variant={tela.enviosSimultaneos === n ? 'default' : 'outline'}
                onClick={async () => {
                  const r = await api.DefinirEnviosSimultaneos(n)
                  if (r.ok) carregar()
                  else toast.error(r.erro ?? r.erros?.enviosSimultaneos ?? 'Não foi possível')
                }}
              >
                {n}
              </Button>
            ))}
            <span className="text-muted-foreground text-sm">ao mesmo tempo</span>
          </CardContent>
        </Card>
      )}
      {configurar && tela.rejeicoes.length > 0 && (
        <Card id="secao-rejeicoes" className="scroll-mt-4">
          <CardHeader>
            <CardTitle className="flex items-center gap-2 text-base">
              <OctagonAlert className="size-4" /> Rejeições do governo
            </CardTitle>
            <CardDescription>
              Os códigos que o governo já devolveu. Os marcados como "nova" o app ainda não explica: avise o suporte para virarem uma regra que
              pega o erro antes de enviar.
            </CardDescription>
          </CardHeader>
          <CardContent className="grid gap-1.5 text-sm">
            {tela.rejeicoes.map((r) => (
              <div key={r.codigo} className="flex items-start gap-2">
                <span className="w-14 shrink-0 font-mono tabular-nums">{r.codigo}</span>
                <span className="flex-1">{r.descricao}</span>
                <span className="text-muted-foreground shrink-0 text-xs tabular-nums">
                  {r.vezes}× · {r.ultima}
                </span>
                {!r.temExplicacao && <Badge variant="secondary">nova</Badge>}
              </div>
            ))}
          </CardContent>
        </Card>
      )}
      <Card>
        <CardContent className="flex items-center gap-4">
          <img src={icone} alt="" className="size-14" draggable={false} />
          <div className="grid gap-0.5">
            <span className="text-[15px] font-semibold">
              {tela.nome} <span className="text-muted-foreground text-[12px] font-normal">versão {tela.versao}</span>
              {tela.edicao && (
                <Badge variant="secondary" className="ml-2 align-middle">
                  {tela.edicao}
                </Badge>
              )}
            </span>
            <span className="text-[13px]">
              Criado por <strong>{tela.autor}</strong> ·{' '}
              <button className="text-primary hover:underline" onClick={() => abrirLink(tela.autorUrl)}>
                {tela.autorUrl.replace('https://', '')}
              </button>
            </span>
            {tela.edicao ? (
              <span className="text-muted-foreground text-[12px]">As atualizações chegam pela loja.</span>
            ) : tela.atualizacao.nova ? (
              <span className="text-[13px]">
                <Badge variant="secondary" className="mr-1">
                  Versão {tela.atualizacao.nova} disponível
                </Badge>
                <button className="text-primary hover:underline" onClick={() => tela.atualizacao.url && abrirLink(tela.atualizacao.url)}>
                  Baixar
                </button>{' '}
                <span className="text-muted-foreground">(instale por cima: seus dados continuam)</span>
              </span>
            ) : (
              <span className="text-muted-foreground text-[12px]">Você está na versão mais recente.</span>
            )}
            <span className="text-muted-foreground text-[11px] break-all">Dados em {tela.pastaDados}</span>
          </div>
        </CardContent>
      </Card>
    </div>
  )
}

function SecaoAmbiente({ clientes, aoMudar }: { clientes: aplicacao.AmbienteCliente[]; aoMudar: () => void }) {
  const [confirmar, setConfirmar] = useState<aplicacao.AmbienteCliente | null>(null)
  const [mudando, setMudando] = useState(false)

  async function mudar(c: aplicacao.AmbienteCliente) {
    setMudando(true)
    try {
      const r = await api.MudarAmbiente(c.clienteId, !c.producao)
      if (r.erro) toast.error(r.erro, { duration: 10_000 })
      if (r.ok) toast.success(c.producao ? 'Cliente de volta aos testes' : 'Cliente em produção')
      setConfirmar(null)
      aoMudar()
    } finally {
      setMudando(false)
    }
  }

  return (
    <Card>
      <CardHeader>
        <CardTitle className="flex items-center gap-2 text-base">
          <Users className="size-4" /> Ambiente por cliente
        </CardTitle>
        <CardDescription>Testes (produção restrita) é o padrão. Passar para produção exige uma nota de teste emitida com sucesso (ou, com a produção restrita do município fora do ar, um teste de conexão OK em produção).</CardDescription>
      </CardHeader>
      <CardContent className="grid gap-3">
        {clientes.length === 0 && <p className="text-muted-foreground text-sm">Nenhum cliente cadastrado.</p>}
        {clientes.map((c) => (
          <div key={c.clienteId} className="flex flex-wrap items-center gap-3 rounded-md border p-3">
            <div className="min-w-56 flex-1">
              <div className="flex items-center gap-2 font-medium">
                {c.cliente}
                <Badge variant={c.producao ? 'destructive' : 'secondary'}>{c.ambiente}</Badge>
              </div>
              <div className="text-muted-foreground text-xs">
                {c.cnpj} · {c.notas}
              </div>
              <div className="text-muted-foreground mt-1 text-xs">{c.motivo}</div>
            </div>
            <Button variant={c.producao ? 'outline' : 'default'} size="sm" disabled={!c.podeMudar} onClick={() => setConfirmar(c)}>
              {c.acao}
            </Button>
          </div>
        ))}
      </CardContent>
      {confirmar && (
        <Dialog open onOpenChange={(a) => !a && setConfirmar(null)}>
          <DialogContent>
            <DialogHeader>
              <DialogTitle>
                {confirmar.acao}: {confirmar.cliente}
              </DialogTitle>
              <DialogDescription>{confirmar.motivo}</DialogDescription>
            </DialogHeader>
            <DialogFooter>
              <Button variant="outline" onClick={() => setConfirmar(null)}>
                Voltar
              </Button>
              <Button variant={confirmar.producao ? 'default' : 'destructive'} onClick={() => mudar(confirmar)} disabled={mudando}>
                {confirmar.acao}
              </Button>
            </DialogFooter>
          </DialogContent>
        </Dialog>
      )}
    </Card>
  )
}

function SecaoEmail({ tela, aoMudar }: { tela: aplicacao.TelaConfiguracoes; aoMudar: () => void }) {
  const [f, setF] = useState(tela.email)
  const [erros, setErros] = useState<Record<string, string>>({})
  const [ocupado, setOcupado] = useState(false)
  const [teste, setTeste] = useState<aplicacao.ResultadoConexao | null>(null)

  const mudar = (campo: keyof aplicacao.EmailForm, valor: string) => {
    setF({ ...f, [campo]: valor } as aplicacao.EmailForm)
    setErros(({ [campo]: _, ...resto }) => resto)
  }

  async function salvar() {
    setOcupado(true)
    try {
      const r = await api.SalvarEmail(f)
      setErros(r.erros ?? {})
      if (r.erro) toast.error(r.erro)
      if (r.ok) {
        toast.success('Conta de e-mail salva')
        setF({ ...f, senha: '' })
        aoMudar()
      }
    } finally {
      setOcupado(false)
    }
  }

  async function testar() {
    setOcupado(true)
    setTeste(null)
    try {
      setTeste(await api.TestarEmail())
    } finally {
      setOcupado(false)
    }
  }

  return (
    <Card>
      <CardHeader>
        <CardTitle className="flex items-center gap-2 text-base">
          <Mail className="size-4" /> E-mail
        </CardTitle>
        <CardDescription>Os resumos saem pela sua conta, no seu nome. No Gmail, use uma senha de app.</CardDescription>
      </CardHeader>
      <CardContent className="grid gap-4">
        {tela.emailConfigurado && (
          <p className="flex items-center gap-2 text-sm text-emerald-700 dark:text-emerald-400">
            <CheckCircle2 className="size-4" /> Pronto: os e-mails saem por {tela.email.remetente} ({tela.email.via === 'google' ? 'conta Google' : tela.email.servidor}).
          </p>
        )}
        <AssistenteEmail nomeAtual={f.nome} aoConfigurar={aoMudar} />
        <details className="group">
          <summary className="text-muted-foreground cursor-pointer text-sm select-none">Configuração manual (servidor, porta e senha)</summary>
          <div className="mt-4 grid gap-4">
            <div className="grid gap-4 sm:grid-cols-3">
              <Campo
                id="servidor"
                rotulo="Servidor SMTP"
                valor={f.servidor}
                aoMudar={(v) => mudar('servidor', v)}
                erro={erros.servidor}
                placeholder="smtp.gmail.com"
              />
              <Campo id="porta" rotulo="Porta" valor={f.porta} aoMudar={(v) => mudar('porta', v)} erro={erros.porta} mascara={soNumeros(5)} inputMode="numeric" />
              <div className="grid content-start gap-1.5">
                <Label htmlFor="seguranca">Segurança</Label>
                <select
                  id="seguranca"
                  className="border-input h-7 rounded-md border bg-background px-2 text-[13px] shadow-xs"
                  value={f.seguranca}
                  onChange={(e) => mudar('seguranca', e.target.value)}
                >
                  {tela.segurancas.map((o) => (
                    <option key={o.valor} value={o.valor}>
                      {o.rotulo}
                    </option>
                  ))}
                </select>
                {erros.seguranca && <p className="text-destructive text-xs">{erros.seguranca}</p>}
              </div>
              <Campo id="usuario" rotulo="Usuário" valor={f.usuario} aoMudar={(v) => mudar('usuario', v)} erro={erros.usuario} placeholder="voce@gmail.com" />
              <Campo
                id="senha"
                rotulo="Senha"
                tipo="password"
                valor={f.senha}
                aoMudar={(v) => mudar('senha', v)}
                erro={erros.senha}
                dica={f.temSenha ? 'guardada no cofre; deixe em branco para manter' : undefined}
              />
              <div />
              <Campo id="remetente" rotulo="E-mail do remetente" valor={f.remetente} aoMudar={(v) => mudar('remetente', v)} erro={erros.remetente} />
              <Campo id="nome" rotulo="Nome do remetente" valor={f.nome} aoMudar={(v) => mudar('nome', v)} erro={erros.nome} placeholder="Escritório da Ana" />
            </div>
            {teste && (
              <Alert variant={teste.ok ? 'default' : 'destructive'}>
                <AlertDescription>
                  <span className="font-medium">{teste.titulo}</span>
                  {teste.detalhes.map((d) => (
                    <span key={d} className="block text-xs">
                      {d}
                    </span>
                  ))}
                </AlertDescription>
              </Alert>
            )}
            <div className="flex justify-end gap-2">
              <Button variant="outline" onClick={testar} disabled={ocupado || !tela.emailConfigurado}>
                <Send /> Enviar e-mail de teste
              </Button>
              <Button onClick={salvar} disabled={ocupado}>
                Salvar
              </Button>
            </div>
          </div>
        </details>
      </CardContent>
    </Card>
  )
}

function SecaoTouchID() {
  const [estado, setEstado] = useState<aplicacao.Estado | null>(null)
  const [senha, setSenha] = useState('')
  const [erro, setErro] = useState('')
  const carregar = useCallback(() => {
    api
      .Estado()
      .then(setEstado)
      .catch(() => {})
  }, [])
  useEffect(carregar, [carregar])
  if (!estado?.touchIdDisponivel) return null

  async function ligar() {
    const r = await api.AtivarTouchID(senha)
    setErro(r.erros?.senha ?? r.erro ?? '')
    if (r.ok) {
      toast.success('Touch ID ligado')
      setSenha('')
      carregar()
    }
  }
  async function desligar() {
    await api.DesativarTouchID()
    toast.success('Touch ID desligado')
    carregar()
  }

  return (
    <div className="grid gap-3 border-t pt-4">
      <div className="flex items-center gap-2 text-[13px] font-medium">
        <Fingerprint className="size-4" /> Destravar com Touch ID
      </div>
      {estado.touchId ? (
        <div className="flex items-center justify-between gap-3">
          <p className="text-muted-foreground text-[13px]">Ligado: o Notefy abre com a sua digital (a senha mestra continua valendo).</p>
          <Button variant="outline" onClick={desligar}>
            Desligar
          </Button>
        </div>
      ) : (
        <div className="flex flex-wrap items-end gap-2">
          <div className="min-w-56 flex-1">
            <Campo id="senha-touchid" rotulo="Senha mestra" tipo="password" valor={senha} aoMudar={setSenha} erro={erro} dica="digite uma vez para ligar" />
          </div>
          <Button onClick={ligar} disabled={!senha}>
            <Fingerprint /> Ligar Touch ID
          </Button>
        </div>
      )}
    </div>
  )
}

function SecaoSenha() {
  const dono = Boolean(usePessoa()?.dono)
  const [f, setF] = useState({ atual: '', nova: '', confirmacao: '' })
  const [erros, setErros] = useState<Record<string, string>>({})
  const [ocupado, setOcupado] = useState(false)

  const mudar = (campo: keyof typeof f, valor: string) => {
    setF({ ...f, [campo]: valor })
    setErros(({ [campo]: _, ...resto }) => resto)
  }

  async function trocar() {
    setOcupado(true)
    try {
      const r = await api.TrocarMinhaSenha(f.atual, f.nova, f.confirmacao)
      setErros(r.erros ?? {})
      if (r.erro) toast.error(r.erro)
      if (r.ok) {
        toast.success(dono ? 'Senha mestra trocada' : 'Senha trocada')
        setF({ atual: '', nova: '', confirmacao: '' })
      }
    } finally {
      setOcupado(false)
    }
  }

  return (
    <Card>
      <CardHeader>
        <CardTitle className="flex items-center gap-2 text-base">
          <KeyRound className="size-4" /> {dono ? 'Senha mestra' : 'Minha senha'}
        </CardTitle>
        <CardDescription>
          {dono
            ? 'Abre o app e protege os certificados. Se for perdida, os certificados guardados precisam ser importados de novo.'
            : 'A sua senha para entrar no Notefy. Se esquecer, um administrador redefine em Configurações → Equipe.'}
        </CardDescription>
      </CardHeader>
      <CardContent className="grid gap-4">
        <div className="grid gap-4 sm:grid-cols-3">
          <Campo id="atual" rotulo="Senha atual" tipo="password" valor={f.atual} aoMudar={(v) => mudar('atual', v)} erro={erros.atual} />
          <Campo id="nova" rotulo="Nova senha" tipo="password" valor={f.nova} aoMudar={(v) => mudar('nova', v)} erro={erros.nova} />
          <Campo
            id="confirmacao"
            rotulo="Repita a nova"
            tipo="password"
            valor={f.confirmacao}
            aoMudar={(v) => mudar('confirmacao', v)}
            erro={erros.confirmacao}
          />
        </div>
        <div className="flex justify-end">
          <Button onClick={trocar} disabled={ocupado || !f.atual || !f.nova}>
            Trocar senha
          </Button>
        </div>
        {dono && <SecaoTouchID />}
      </CardContent>
    </Card>
  )
}

// Jeito rápido: só o e-mail e a senha de app; o app descobre o resto.
export function AssistenteEmail({ nomeAtual, aoConfigurar }: { nomeAtual: string; aoConfigurar: () => void }) {
  const [endereco, setEndereco] = useState('')
  const [senha, setSenha] = useState('')
  const [nome, setNome] = useState(nomeAtual)
  const [info, setInfo] = useState<aplicacao.AssistenteEmail | null>(null)
  const [resultado, setResultado] = useState<aplicacao.ResultadoConexao | null>(null)
  const [ocupado, setOcupado] = useState(false)

  async function reconhecer() {
    setResultado(null)
    setInfo(await api.AssistenteDeEmail(endereco))
  }

  async function configurar() {
    setOcupado(true)
    setResultado(null)
    try {
      const r = await api.ConfigurarEmailRapido(endereco, senha, nome)
      setResultado(r)
      if (r.ok) {
        toast.success('E-mail configurado')
        setSenha('')
        aoConfigurar()
      }
    } finally {
      setOcupado(false)
    }
  }

  return (
    <div className="grid gap-3 rounded-md border border-dashed p-4">
      <div className="flex items-center gap-2 text-sm font-medium">
        <Wand2 className="size-4" /> Jeito rápido (Gmail, Outlook, Yahoo, iCloud)
      </div>
      <div className="flex flex-wrap items-end gap-2">
        <div className="min-w-64 flex-1">
          <Campo id="endereco-rapido" rotulo="Seu e-mail" valor={endereco} aoMudar={setEndereco} placeholder="voce@gmail.com" />
        </div>
        <Button variant="outline" onClick={reconhecer} disabled={!endereco.includes('@')}>
          Continuar
        </Button>
      </div>
      {info && !info.reconhecido && <p className="text-muted-foreground text-sm">{info.aviso}</p>}
      {info?.reconhecido && (
        <>
          <p className="text-sm">
            Conta <strong>{info.provedor}</strong>. Por segurança o Google e os outros provedores pedem uma <strong>senha de app</strong>, só para este programa
            (a senha normal do e-mail não é usada):
          </p>
          <ol className="grid list-decimal gap-2 pl-5 text-sm">
            {info.passos.map((p) => (
              <li key={p.texto}>
                {p.texto}
                {p.link && (
                  <Button variant="link" size="sm" className="ml-1 h-auto p-0" onClick={() => abrirLink(p.link!)}>
                    <ExternalLink /> {p.rotuloLink}
                  </Button>
                )}
              </li>
            ))}
          </ol>
          <div className="grid gap-3 sm:grid-cols-2">
            <Campo id="senha-app" rotulo="Senha de app" tipo="password" valor={senha} aoMudar={setSenha} placeholder="abcd efgh ijkl mnop" />
            <Campo id="nome-rapido" rotulo="Nome que aparece no e-mail" valor={nome} aoMudar={setNome} placeholder="Escritório da Ana" />
          </div>
          <div className="flex justify-end">
            <Button onClick={configurar} disabled={ocupado || !senha}>
              <Send /> {ocupado ? 'Testando…' : 'Salvar e mandar um teste'}
            </Button>
          </div>
        </>
      )}
      {resultado && (
        <Alert variant={resultado.ok ? 'default' : 'destructive'}>
          <AlertDescription>
            <span className="font-medium">{resultado.titulo}</span>
            {resultado.detalhes.map((d) => (
              <span key={d} className="block text-xs">
                {d}
              </span>
            ))}
          </AlertDescription>
        </Alert>
      )}
    </div>
  )
}
