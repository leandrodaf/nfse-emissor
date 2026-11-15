import { CheckCircle2, FolderOpen, HardDriveUpload, TriangleAlert } from 'lucide-react'
import { useCallback, useEffect, useState } from 'react'
import { toast } from 'sonner'

import { Campo } from '@/components/Campo'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Skeleton } from '@/components/ui/skeleton'
import { api, type aplicacao } from '@/lib/backend'

// Backup: senha de backup + pasta, status, cópias e "fazer agora".
export function SecaoBackup({ aoConfigurar }: { aoConfigurar?: () => void }) {
  const [tela, setTela] = useState<aplicacao.TelaBackup | null>(null)
  const [senha, setSenha] = useState('')
  const [confirmacao, setConfirmacao] = useState('')
  const [pasta, setPasta] = useState('')
  const [destino, setDestino] = useState('')
  const [erros, setErros] = useState<Record<string, string>>({})
  const [ocupado, setOcupado] = useState(false)

  const carregar = useCallback(() => {
    api
      .Backup()
      .then((t) => {
        setTela(t)
        setPasta((p) => p || t.pasta)
        setDestino((d) => d || (t.destino === 'drive' || (!t.configurado && t.driveConta) ? 'drive' : 'pasta'))
      })
      .catch((e) => toast.error(String(e)))
  }, [])
  useEffect(carregar, [carregar])

  if (!tela) return <Skeleton className="h-40 w-full" />

  async function escolher() {
    const p = await api.EscolherPastaBackup()
    if (p) {
      setPasta(p)
      setErros(({ pasta: _, ...r }) => r)
    }
  }

  async function salvar() {
    setOcupado(true)
    try {
      const r = await api.ConfigurarBackup(senha, confirmacao, destino, pasta)
      setErros(r.erros ?? {})
      if (r.erro) toast.error(r.erro, { duration: 10_000 })
      if (r.ok) {
        toast.success('Backup configurado e primeira cópia feita')
        setSenha('')
        setConfirmacao('')
        carregar()
        aoConfigurar?.()
      }
    } finally {
      setOcupado(false)
    }
  }

  async function agora() {
    setOcupado(true)
    try {
      const r = await api.FazerBackupAgora()
      if (r.erro) toast.error(r.erro, { duration: 10_000 })
      if (r.ok) toast.success('Cópia feita')
      carregar()
    } finally {
      setOcupado(false)
    }
  }

  return (
    <div className="grid gap-4">
      <p className={tela.status.alerta ? 'text-destructive flex items-center gap-2 text-sm' : 'flex items-center gap-2 text-sm text-emerald-700'}>
        {tela.status.alerta ? <TriangleAlert className="size-4" /> : <CheckCircle2 className="size-4" />}
        {tela.status.texto}
      </p>
      {tela.driveConta && (
        <div className="grid gap-2 text-sm">
          <span className="font-medium">Onde guardar</span>
          <label className="flex items-center gap-2">
            <input type="radio" name="destino" checked={destino === 'drive'} onChange={() => setDestino('drive')} /> No meu Google Drive ({tela.driveConta})
          </label>
          <label className="flex items-center gap-2">
            <input type="radio" name="destino" checked={destino === 'pasta'} onChange={() => setDestino('pasta')} /> Numa pasta deste computador
          </label>
          {erros.destino && <p className="text-destructive text-xs">{erros.destino}</p>}
        </div>
      )}
      {destino !== 'drive' && (
        <div className="grid gap-1.5">
          <Label htmlFor="pasta-backup">{tela.driveConta ? 'Pasta' : 'Onde guardar'}</Label>
          <div className="flex gap-2">
            <Input
              id="pasta-backup"
              value={pasta}
              onChange={(e) => setPasta(e.target.value)}
              placeholder="Escolha uma pasta"
              aria-invalid={erros.pasta ? true : undefined}
            />
            <Button variant="outline" onClick={escolher}>
              <FolderOpen /> Escolher
            </Button>
          </div>
          {erros.pasta ? (
            <p className="text-destructive text-xs">{erros.pasta}</p>
          ) : (
            <p className="text-muted-foreground text-xs">
              Dica: a pasta do Google Drive (ou OneDrive) no computador manda a cópia para a nuvem sozinha. O arquivo já sai criptografado.
            </p>
          )}
        </div>
      )}
      <div className="grid gap-4 sm:grid-cols-2">
        <Campo
          id="senha-backup"
          rotulo={tela.configurado ? 'Nova senha de backup (opcional)' : 'Senha de backup'}
          tipo="password"
          valor={senha}
          aoMudar={setSenha}
          erro={erros.senha}
          dica="diferente da senha mestra; pelo menos 10 caracteres"
        />
        <Campo
          id="confirmacao-backup"
          rotulo="Repita a senha de backup"
          tipo="password"
          valor={confirmacao}
          aoMudar={setConfirmacao}
          erro={erros.confirmacao}
        />
      </div>
      <Alert>
        <AlertDescription className="text-xs">{tela.aviso}</AlertDescription>
      </Alert>
      <div className="flex flex-wrap justify-end gap-2">
        {tela.configurado && (
          <Button variant="outline" onClick={agora} disabled={ocupado}>
            <HardDriveUpload /> Fazer backup agora
          </Button>
        )}
        <Button onClick={salvar} disabled={ocupado || (destino !== 'drive' && !pasta)}>
          {tela.configurado ? 'Salvar' : 'Salvar e fazer a primeira cópia'}
        </Button>
      </div>
      {(tela.teste || tela.copias.length > 0) && (
        <div className="text-muted-foreground grid gap-1 text-xs">
          {tela.teste && <span>{tela.teste}</span>}
          {tela.copias.length > 0 && (
            <span>
              {tela.copias.length} {tela.copias.length === 1 ? 'cópia guardada' : 'cópias guardadas'}; a mais recente de {tela.copias[0].quando} (
              {tela.copias[0].tamanho}). Ficam as dos últimos 30 dias e uma de cada mês.
            </span>
          )}
        </div>
      )}
    </div>
  )
}
