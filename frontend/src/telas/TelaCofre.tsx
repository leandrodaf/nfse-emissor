import { ArchiveRestore, LockKeyhole, ShieldCheck } from 'lucide-react'
import { useEffect, useState, type FormEvent } from 'react'

import { Campo } from '@/components/Campo'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { api, type aplicacao } from '@/lib/backend'
import { lerComoDataURL } from '@/lib/arquivo'

type Props = {
  criado: boolean
  aoAbrir: () => void
}

// Primeiro uso: cria a senha mestra. Depois: pede a senha para destravar.
export function TelaCofre({ criado, aoAbrir }: Props) {
  const [senha, setSenha] = useState('')
  const [confirmacao, setConfirmacao] = useState('')
  const [erros, setErros] = useState<Record<string, string>>({})
  const [erro, setErro] = useState('')
  const [enviando, setEnviando] = useState(false)
  const [restaurando, setRestaurando] = useState(false)

  async function enviar(e: FormEvent) {
    e.preventDefault()
    setEnviando(true)
    try {
      const r = criado ? await api.AbrirCofre(senha) : await api.CriarCofre(senha, confirmacao)
      setErros(r.erros ?? {})
      setErro(r.erro ?? '')
      if (r.ok) aoAbrir()
    } finally {
      setEnviando(false)
    }
  }

  if (restaurando) return <Restaurar aoVoltar={() => setRestaurando(false)} aoAbrir={aoAbrir} />

  return (
    <div className="flex flex-1 items-center justify-center p-6">
      <Card className="w-full max-w-sm rounded-2xl py-6 shadow-[0_20px_50px_-12px_rgb(0_0_0/0.25),0_0_0_0.5px_rgb(0_0_0/0.08)]">
        <CardHeader className="items-center text-center">
          {/* Ícone do app no estilo dos ícones do macOS. */}
          <div className="mx-auto mb-3 flex size-16 items-center justify-center rounded-[18px] bg-gradient-to-b from-[#3b9bff] to-[#0062e6] text-white shadow-[0_6px_16px_-4px_rgb(0_98_230/0.55),inset_0_1px_0_rgb(255_255_255/0.35)]">
            {criado ? <LockKeyhole className="size-8" strokeWidth={1.8} /> : <ShieldCheck className="size-8" strokeWidth={1.8} />}
          </div>
          <CardTitle className="text-[17px]">{criado ? 'Emissor NFS-e bloqueado' : 'Crie a senha mestra'}</CardTitle>
          <CardDescription>
            {criado
              ? 'Digite a senha mestra para abrir os clientes e certificados.'
              : 'Ela protege os certificados dos clientes neste computador. Guarde num gerenciador de senhas: sem ela, os certificados precisam ser importados de novo.'}
          </CardDescription>
        </CardHeader>
        <CardContent>
          <form className="grid gap-4" onSubmit={enviar}>
            <Campo id="senha" rotulo="Senha mestra" tipo="password" valor={senha} aoMudar={setSenha} erro={erros.senha} autoFocus />
            {!criado && (
              <Campo
                id="confirmacao"
                rotulo="Repita a senha"
                tipo="password"
                valor={confirmacao}
                aoMudar={setConfirmacao}
                erro={erros.confirmacao}
              />
            )}
            {erro && (
              <Alert variant="destructive">
                <AlertDescription>{erro}</AlertDescription>
              </Alert>
            )}
            <Button type="submit" disabled={enviando}>
              {criado ? 'Abrir' : 'Criar e abrir'}
            </Button>
            {!criado && (
              <Button type="button" variant="ghost" onClick={() => setRestaurando(true)}>
                <ArchiveRestore /> Já usava em outro computador? Restaurar um backup
              </Button>
            )}
          </form>
        </CardContent>
      </Card>
    </div>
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
      <Card className="w-full max-w-md">
        <CardHeader>
          <CardTitle>Restaurar um backup</CardTitle>
          <CardDescription>
            Escolha o arquivo .nfsebak (da pasta de backup ou do Google Drive). Depois de restaurar, o app confere a numeração com o governo antes de voltar a emitir.
          </CardDescription>
        </CardHeader>
        <CardContent>
          <form className="grid gap-4" onSubmit={restaurar}>
            {googleDisponivel && (
              <Button type="button" variant="outline" onClick={buscarNoDrive} disabled={enviando}>
                Buscar no meu Google Drive
              </Button>
            )}
            {copiasDrive && copiasDrive.length > 0 && (
              <select className="border-input h-7 rounded-md border bg-background px-2 text-[13px] shadow-xs" value={daNuvem} onChange={(e) => setDaNuvem(e.target.value)}>
                {copiasDrive.map((c) => (
                  <option key={c.nome} value={c.nome}>
                    {c.quando} ({c.tamanho})
                  </option>
                ))}
              </select>
            )}
            {!daNuvem && <input type="file" accept=".nfsebak" className="text-sm" onChange={(e) => escolher(e.target.files?.[0])} />}
            {info && !info.ok && <p className="text-destructive text-sm">{info.erro}</p>}
            {info?.ok && !daNuvem && (
              <p className="text-muted-foreground text-sm">
                Cópia de {info.criado}: {info.clientes} clientes, {info.notas} notas emitidas.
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
