import { ArchiveRestore, Check, Circle, Eye, EyeOff, Fingerprint } from 'lucide-react'
import { useCallback, useEffect, useRef, useState, type FormEvent, type ReactNode } from 'react'

import icone from '@/assets/icone.png'

import { Campo } from '@/components/Campo'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { plural } from '@/lib/utils'
import { api, type aplicacao } from '@/lib/backend'
import { lerComoDataURL } from '@/lib/arquivo'

type Props = {
  criado: boolean
  // Destravar com digital ligado (Mac com Touch ID).
  touchId?: boolean
  // Há uma equipe: cada pessoa entra com o próprio login e senha.
  equipe?: boolean
  aoAbrir: () => void
}

// Primeiro uso: cria a senha mestra. Depois: pede a senha para destravar.
export function TelaCofre({ criado, touchId, equipe, aoAbrir }: Props) {
  const [login, setLogin] = useState('')
  const [senha, setSenha] = useState('')
  const [confirmacao, setConfirmacao] = useState('')
  const [visivel, setVisivel] = useState(false)
  const [minimo, setMinimo] = useState(0)
  const [erros, setErros] = useState<Record<string, string>>({})
  const [erro, setErro] = useState('')
  const [enviando, setEnviando] = useState(false)
  const [restaurando, setRestaurando] = useState(false)

  // Touch ID: pede a digital assim que a tela abre (uma vez); o botão tenta de novo.
  const pediu = useRef(false)
  const comDigital = useCallback(async () => {
    setErro('')
    const r = await api.DestravarComTouchID()
    if (r.ok) aoAbrir()
    else if (r.erro && !r.erro.includes('não foi confirmada')) setErro(r.erro)
  }, [aoAbrir])
  useEffect(() => {
    if (criado && touchId && !pediu.current) {
      pediu.current = true
      void comDigital()
    }
  }, [criado, touchId, comDigital])

  useEffect(() => {
    if (!criado) api.TamanhoMinimoSenhaMestra().then(setMinimo).catch(() => {})
  }, [criado])

  async function enviar(e: FormEvent) {
    e.preventDefault()
    setEnviando(true)
    try {
      const r = !criado ? await api.CriarCofre(senha, confirmacao) : equipe ? await api.Entrar(login, senha) : await api.AbrirCofre(senha)
      setErros(r.erros ?? {})
      setErro(r.erro ?? '')
      if (r.ok) aoAbrir()
    } finally {
      setEnviando(false)
    }
  }

  if (restaurando) return <Restaurar aoVoltar={() => setRestaurando(false)} aoAbrir={aoAbrir} />

  const tipo = visivel ? 'text' : 'password'
  const olho = (
    <Button
      type="button"
      size="icon"
      variant="ghost"
      className="text-muted-foreground size-7"
      aria-label={visivel ? 'Ocultar a senha' : 'Mostrar a senha'}
      onClick={() => setVisivel((v) => !v)}
    >
      {visivel ? <EyeOff /> : <Eye />}
    </Button>
  )
  // Só acompanhamento enquanto digita: quem valida é o backend.
  const tamanhoOk = minimo > 0 && [...senha].length >= minimo
  const iguais = confirmacao !== '' && confirmacao === senha

  return (
    <div className="flex flex-1 items-center justify-center overflow-y-auto p-6">
      <Card className="w-full max-w-sm min-w-0 rounded-2xl py-6 shadow-[0_20px_50px_-12px_rgb(0_0_0/0.25),0_0_0_0.5px_rgb(0_0_0/0.08)]">
        <CardHeader className="items-center text-center">
          <img src={icone} alt="" className="mx-auto mb-2 size-20" draggable={false} />
          <CardTitle className="text-[17px]">{criado ? 'Notefy está bloqueado' : 'Crie a senha mestra'}</CardTitle>
          <CardDescription className="text-balance">
            {criado && equipe
              ? 'Entre com o seu login e a sua senha. A pessoa da senha mestra pode deixar o login em branco.'
              : criado
                ? 'Digite a senha mestra para abrir os clientes e certificados.'
                : 'Ela protege os certificados dos clientes neste computador. Guarde num gerenciador de senhas: sem ela, os certificados precisam ser importados de novo.'}
          </CardDescription>
        </CardHeader>
        <CardContent className="min-w-0">
          <form className="grid grid-cols-[minmax(0,1fr)] gap-4" onSubmit={enviar}>
            {criado && equipe && <Campo id="login" rotulo="Login" valor={login} aoMudar={setLogin} erro={erros.login} autoFocus autoComplete="username" />}
            <Campo
              id="senha"
              rotulo={criado && equipe ? 'Senha' : 'Senha mestra'}
              tipo={tipo}
              valor={senha}
              aoMudar={setSenha}
              erro={erros.senha}
              autoFocus={!(criado && equipe)}
              acao={olho}
              autoComplete={criado ? 'current-password' : 'new-password'}
              dica={!criado && minimo > 0 ? <Requisito ok={tamanhoOk}>Pelo menos {minimo} caracteres</Requisito> : undefined}
            />
            {!criado && (
              <Campo
                id="confirmacao"
                rotulo="Repita a senha"
                tipo={tipo}
                valor={confirmacao}
                aoMudar={setConfirmacao}
                erro={erros.confirmacao}
                autoComplete="new-password"
                dica={confirmacao !== '' ? <Requisito ok={iguais}>{iguais ? 'As senhas conferem' : 'As senhas ainda não conferem'}</Requisito> : undefined}
              />
            )}
            {erro && (
              <Alert variant="destructive">
                <AlertDescription>{erro}</AlertDescription>
              </Alert>
            )}
            <Button type="submit" disabled={enviando || senha === ''}>
              {enviando ? (criado ? 'Abrindo…' : 'Criando…') : criado ? 'Abrir' : 'Criar e abrir'}
            </Button>
            {criado && touchId && !login && (
              <Button type="button" variant="outline" className="h-auto min-h-7 py-1 whitespace-normal" onClick={comDigital}>
                <Fingerprint /> Destravar com Touch ID
              </Button>
            )}
          </form>
          {!criado && (
            <div className="mt-5 border-t pt-4 text-center">
              <p className="text-muted-foreground text-xs">Já usava o app em outro computador?</p>
              <Button type="button" variant="link" size="sm" className="h-auto whitespace-normal" onClick={() => setRestaurando(true)}>
                <ArchiveRestore /> Restaurar um backup
              </Button>
            </div>
          )}
        </CardContent>
      </Card>
    </div>
  )
}

// Linha de requisito com ✓ quando atendido.
function Requisito({ ok, children }: { ok: boolean; children: ReactNode }) {
  return (
    <span className={`inline-flex items-center gap-1 ${ok ? 'text-emerald-600 dark:text-emerald-400' : ''}`}>
      {ok ? <Check className="size-3.5" /> : <Circle className="size-3" />}
      {children}
    </span>
  )
}

// Restaurar num computador novo: arquivo de backup + senha de backup + senha mestra da época.
function Restaurar({ aoVoltar, aoAbrir }: { aoVoltar: () => void; aoAbrir: () => void }) {
  const [arquivo, setArquivo] = useState('')
  const [info, setInfo] = useState<aplicacao.InfoRestauracao | null>(null)
  const [senhaBackup, setSenhaBackup] = useState('')
  const [senhaMestra, setSenhaMestra] = useState('')
  const [erros, setErros] = useState<Record<string, string>>({})
  const [erro, setErro] = useState('')
  const [enviando, setEnviando] = useState(false)
  const [googleDisponivel, setGoogleDisponivel] = useState(false)
  const [copiasDrive, setCopiasDrive] = useState<aplicacao.CopiaLinha[] | null>(null)
  const [daNuvem, setDaNuvem] = useState('')

  useEffect(() => {
    api
      .ContaGoogle()
      .then((g) => setGoogleDisponivel(g.disponivel))
      .catch(() => {})
  }, [])

  async function buscarNoDrive() {
    setErro('')
    setEnviando(true)
    try {
      const l = await api.CopiasNoGoogle()
      setCopiasDrive(l)
      if (l.length > 0) {
        setDaNuvem(l[0].nome)
        setInfo({ ok: true, criado: l[0].quando, clientes: 0, notas: 0, app: '' } as aplicacao.InfoRestauracao)
      } else setErro('Nenhuma cópia do app no seu Google Drive.')
    } catch (e) {
      setErro(String(e))
    } finally {
      setEnviando(false)
    }
  }

  async function escolher(f: File | undefined) {
    if (!f) return
    const dados = await lerComoDataURL(f)
    setArquivo(dados)
    setInfo(await api.LerBackup(dados))
  }

  async function restaurar(e: FormEvent) {
    e.preventDefault()
    setEnviando(true)
    try {
      const r = daNuvem ? await api.RestaurarDoGoogle(daNuvem, senhaBackup, senhaMestra) : await api.RestaurarBackup(arquivo, senhaBackup, senhaMestra)
      setErros(r.erros ?? {})
      setErro(r.erro ?? '')
      if (r.ok) aoAbrir()
    } finally {
      setEnviando(false)
    }
  }

  return (
    <div className="flex flex-1 items-center justify-center p-6">
      <Card className="w-full max-w-md min-w-0">
        <CardHeader>
          <CardTitle>Restaurar um backup</CardTitle>
          <CardDescription>
            Escolha o arquivo .nfsebak (da pasta de backup ou do Google Drive). Depois de restaurar, o app confere a numeração com o governo antes de voltar a emitir.
          </CardDescription>
        </CardHeader>
        <CardContent>
          <form className="grid grid-cols-[minmax(0,1fr)] gap-4" onSubmit={restaurar}>
            {googleDisponivel && (
              <Button type="button" variant="outline" className="h-auto min-h-7 py-1 whitespace-normal" onClick={buscarNoDrive} disabled={enviando}>
                Buscar no meu Google Drive
              </Button>
            )}
            {copiasDrive && copiasDrive.length > 0 && (
              <select className="border-input h-7 w-full min-w-0 rounded-md border bg-background px-2 text-[13px] shadow-xs" value={daNuvem} onChange={(e) => setDaNuvem(e.target.value)}>
                {copiasDrive.map((c) => (
                  <option key={c.nome} value={c.nome}>
                    {c.quando} ({c.tamanho})
                  </option>
                ))}
              </select>
            )}
            {!daNuvem && <input type="file" accept=".nfsebak" className="w-full min-w-0 text-sm" onChange={(e) => escolher(e.target.files?.[0])} />}
            {info && !info.ok && <p className="text-destructive text-sm">{info.erro}</p>}
            {info?.ok && !daNuvem && (
              <p className="text-muted-foreground text-sm">
                Cópia de {info.criado}: {plural(info.clientes, 'cliente', 'clientes')}, {plural(info.notas, 'nota emitida', 'notas emitidas')}.
              </p>
            )}
            <Campo id="senha-backup" rotulo="Senha de backup" tipo="password" valor={senhaBackup} aoMudar={setSenhaBackup} erro={erros.senhaBackup} />
            <Campo
              id="senha-mestra"
              rotulo="Senha mestra"
              tipo="password"
              valor={senhaMestra}
              aoMudar={setSenhaMestra}
              erro={erros.senhaMestra}
              dica="a que valia quando a cópia foi feita"
            />
            {erro && (
              <Alert variant="destructive">
                <AlertDescription>{erro}</AlertDescription>
              </Alert>
            )}
            <Button type="submit" disabled={enviando || !info?.ok}>
              {enviando ? 'Restaurando…' : 'Restaurar e abrir'}
            </Button>
            <Button type="button" variant="ghost" onClick={aoVoltar}>
              Voltar
            </Button>
          </form>
        </CardContent>
      </Card>
    </div>
  )
}
