import { CheckCircle2, LogOut } from 'lucide-react'
import { useCallback, useEffect, useState } from 'react'
import { toast } from 'sonner'

import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { api, type aplicacao } from '@/lib/backend'

// "Entrar com Google": um clique para e-mail (sem senha de app) e backup no Drive.
// Some quando o build não tem o login do Google; aí valem a senha de app e a pasta.
export function EntrarComGoogle({ aoConectar }: { aoConectar?: () => void }) {
  const [info, setInfo] = useState<aplicacao.InfoGoogle | null>(null)
  const [ocupado, setOcupado] = useState(false)
  const [resultado, setResultado] = useState<aplicacao.ResultadoConexao | null>(null)

  const carregar = useCallback(() => {
    api
      .ContaGoogle()
      .then(setInfo)
      .catch(() => {})
  }, [])
  useEffect(carregar, [carregar])

  if (!info?.disponivel) return null

  async function entrar() {
    setOcupado(true)
    setResultado(null)
    try {
      const r = await api.EntrarComGoogle()
      setResultado(r)
      carregar()
      if (r.ok) aoConectar?.()
    } finally {
      setOcupado(false)
    }
  }

  async function sair() {
    const r = await api.DesconectarGoogle()
    if (r.erro) toast.error(r.erro)
    carregar()
    aoConectar?.()
  }

  return (
    <div className="grid gap-3 rounded-md border p-4">
      {info.conectado ? (
        <div className="flex flex-wrap items-center justify-between gap-2">
          <p className="flex items-center gap-2 text-sm text-emerald-700 dark:text-emerald-400">
            <CheckCircle2 className="size-4" /> Conectado como <strong>{info.email}</strong>
            {info.usaEmail && ' · e-mails pela conta Google'}
            {info.usaDrive && ' · backup no Google Drive'}
          </p>
          <Button variant="ghost" size="sm" onClick={sair}>
            <LogOut /> Desconectar
          </Button>
        </div>
      ) : (
        <>
          <p className="text-sm">
            Um clique: os e-mails saem pela sua conta Google (sem senha de app) e o backup vai para o seu Google Drive. O app só enxerga os arquivos que ele mesmo
            cria.
          </p>
          <div>
            <Button onClick={entrar} disabled={ocupado}>
              <LogoGoogle /> {ocupado ? 'Esperando o Google no navegador…' : 'Entrar com Google'}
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

function LogoGoogle() {
  return (
    <svg viewBox="0 0 48 48" className="size-4" aria-hidden>
      <path fill="#FFC107" d="M43.6 20.5H42V20H24v8h11.3C33.7 32.7 29.2 36 24 36c-6.6 0-12-5.4-12-12s5.4-12 12-12c3 0 5.8 1.1 7.9 3l5.7-5.7C34 6.1 29.3 4 24 4 12.9 4 4 12.9 4 24s8.9 20 20 20 20-8.9 20-20c0-1.3-.1-2.4-.4-3.5z" />
      <path fill="#FF3D00" d="m6.3 14.7 6.6 4.8C14.7 15.1 19 12 24 12c3 0 5.8 1.1 7.9 3l5.7-5.7C34 6.1 29.3 4 24 4 16.3 4 9.7 8.3 6.3 14.7z" />
      <path fill="#4CAF50" d="M24 44c5.2 0 9.9-2 13.4-5.2l-6.2-5.2C29.2 35.1 26.7 36 24 36c-5.2 0-9.6-3.3-11.3-8l-6.5 5C9.5 39.6 16.2 44 24 44z" />
      <path fill="#1976D2" d="M43.6 20.5H42V20H24v8h11.3c-.8 2.2-2.2 4.2-4.1 5.6l6.2 5.2C37 39.2 44 34 44 24c0-1.3-.1-2.4-.4-3.5z" />
    </svg>
  )
}
