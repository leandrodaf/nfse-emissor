import { FileKey2, PlugZap, Upload } from 'lucide-react'
import { useCallback, useEffect, useState, type DragEvent } from 'react'

import { Campo } from '@/components/Campo'
import { SeloCertificado } from '@/components/SeloCertificado'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { lerComoDataURL } from '@/lib/arquivo'
import { api, type aplicacao } from '@/lib/backend'
import { cn } from '@/lib/utils'

import { SecaoAcessoGoverno } from './SecaoAcessoGoverno'

type Props = {
  clienteID: number
  certificado: aplicacao.CertificadoResumo | null
  aoMudar: () => void
}

export function AbaCertificado({ clienteID, certificado, aoMudar }: Props) {
  const [arquivo, setArquivo] = useState<File | null>(null)
  const [senha, setSenha] = useState('')
  const [falhas, setFalhas] = useState<string[]>([])
  const [erro, setErro] = useState('')
  const [enviando, setEnviando] = useState(false)
  const [arrastando, setArrastando] = useState(false)
  const [conexao, setConexao] = useState<aplicacao.ResultadoConexao | null>(null)
  const [testando, setTestando] = useState(false)
  const [acesso, setAcesso] = useState<aplicacao.TelaAcessoGoverno | null>(null)

  const carregarAcesso = useCallback(() => {
    api
      .AcessoAoGoverno(clienteID)
      .then(setAcesso)
      .catch(() => setAcesso(null))
  }, [clienteID])
  useEffect(carregarAcesso, [carregarAcesso, certificado])

  function soltar(e: DragEvent) {
    e.preventDefault()
    setArrastando(false)
    const f = e.dataTransfer.files?.[0]
    if (f) setArquivo(f)
  }

  async function importar() {
    if (!arquivo) return setErro('Escolha ou arraste o arquivo .pfx')
    setEnviando(true)
    try {
      const r = await api.ImportarCertificado(clienteID, await lerComoDataURL(arquivo), senha)
      setFalhas(r.falhas ?? [])
      setErro(r.erro ?? '')
      if (r.ok) {
        setArquivo(null)
        setSenha('')
        aoMudar()
      }
    } finally {
      setEnviando(false)
    }
  }

  async function testar() {
    setTestando(true)
    setConexao(null)
    try {
      setConexao(await api.TestarConexao(clienteID))
    } finally {
      setTestando(false)
    }
  }

  return (
    <div className="grid gap-6">
      {acesso && (
        <SecaoAcessoGoverno
          key={JSON.stringify(acesso.form)}
          clienteID={clienteID}
          tela={acesso}
          aoMudar={() => {
            carregarAcesso()
            aoMudar()
          }}
        />
      )}
      {certificado ? (
        <div className="grid gap-2 rounded-lg border p-4 text-sm">
          <div className="flex items-center justify-between">
            <span className="font-medium">{certificado.titular}</span>
            <SeloCertificado selo={certificado.selo} />
          </div>
          <div className="text-muted-foreground grid gap-0.5">
            <span>CNPJ: {certificado.cnpj}</span>
            <span>Emitido por: {certificado.emissor}</span>
            <span>Válido até: {certificado.validoAte}</span>
          </div>
        </div>
      ) : (
        <p className="text-muted-foreground text-sm">Este cliente ainda não tem certificado.</p>
      )}

      {acesso?.podeTestar && (
        <div className="grid gap-2">
          <div>
            <Button variant="outline" size="sm" onClick={testar} disabled={testando}>
              <PlugZap /> {testando ? 'Testando…' : 'Testar conexão'}
            </Button>
          </div>
          {conexao && (
            <Alert variant={conexao.ok ? 'default' : 'destructive'}>
              <AlertTitle>{conexao.titulo}</AlertTitle>
              {conexao.detalhes?.length > 0 && (
                <AlertDescription>
                  <ul className="list-disc pl-4">
                    {conexao.detalhes.map((d) => (
                      <li key={d}>{d}</li>
                    ))}
                  </ul>
                </AlertDescription>
              )}
            </Alert>
          )}
        </div>
      )}

      <div className="grid gap-3">
        <h3 className="text-sm font-medium">{certificado ? 'Trocar certificado (renovação)' : 'Importar certificado A1'}</h3>
        <label
          onDragOver={(e) => (e.preventDefault(), setArrastando(true))}
          onDragLeave={() => setArrastando(false)}
          onDrop={soltar}
          className={cn(
            'flex cursor-pointer flex-col items-center gap-2 rounded-lg border-2 border-dashed p-6 text-center text-sm',
            arrastando ? 'border-primary bg-muted' : 'border-muted-foreground/30',
          )}
        >
          {arquivo ? <FileKey2 className="size-6" /> : <Upload className="text-muted-foreground size-6" />}
          <span>{arquivo ? arquivo.name : 'Arraste o arquivo .pfx aqui ou clique para escolher'}</span>
          <input type="file" accept=".pfx,.p12" className="hidden" onChange={(e) => setArquivo(e.target.files?.[0] ?? null)} />
        </label>
        <Campo id="senha-pfx" rotulo="Senha do certificado" tipo="password" valor={senha} aoMudar={setSenha} />
        {falhas.length > 0 && (
          <Alert variant="destructive">
            <AlertTitle>O certificado não foi guardado</AlertTitle>
            <AlertDescription>
              <ul className="list-disc pl-4">
                {falhas.map((f) => (
                  <li key={f}>{f}</li>
                ))}
              </ul>
            </AlertDescription>
          </Alert>
        )}
        {erro && <p className="text-destructive text-sm">{erro}</p>}
        <div>
          <Button onClick={importar} disabled={enviando}>
            {enviando ? 'Validando…' : 'Validar e guardar'}
          </Button>
        </div>
        <p className="text-muted-foreground text-xs">
          O app confere a senha, a chave privada, o CNPJ, a validade e a cadeia ICP-Brasil. O arquivo fica cifrado no cofre e não
          pode ser baixado de volta.
        </p>
      </div>
    </div>
  )
}
