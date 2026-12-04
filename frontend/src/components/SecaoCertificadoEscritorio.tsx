import { Building2, FileKey2, Upload } from 'lucide-react'
import { useCallback, useEffect, useState } from 'react'
import { toast } from 'sonner'

import { Campo } from '@/components/Campo'
import { SeloCertificado } from '@/components/SeloCertificado'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { lerComoDataURL } from '@/lib/arquivo'
import { api, type aplicacao } from '@/lib/backend'

// Configurações → Certificado do escritório: o e-CNPJ ou e-CPF que representa
// os clientes por procuração eletrônica. Validação e regras ficam no backend.
export function SecaoCertificadoEscritorio() {
  const [tela, setTela] = useState<aplicacao.TelaCertificadoEscritorio | null>(null)
  const [arquivo, setArquivo] = useState<File | null>(null)
  const [senha, setSenha] = useState('')
  const [falhas, setFalhas] = useState<string[]>([])
  const [enviando, setEnviando] = useState(false)
  const [confirmarRemocao, setConfirmarRemocao] = useState(false)

  const carregar = useCallback(() => {
    api
      .CertificadoDoEscritorio()
      .then(setTela)
      .catch((e) => toast.error(String(e)))
  }, [])
  useEffect(carregar, [carregar])

  async function importar() {
    if (!arquivo) return setFalhas(['Escolha o arquivo .pfx do escritório'])
    setEnviando(true)
    try {
      const r = await api.ImportarCertificadoEscritorio(await lerComoDataURL(arquivo), senha)
      setFalhas(r.falhas ?? (r.erro ? [r.erro] : []))
      if (r.ok) {
        toast.success('Certificado do escritório guardado')
        setArquivo(null)
        setSenha('')
        carregar()
      }
    } finally {
      setEnviando(false)
    }
  }

  async function remover() {
    setConfirmarRemocao(false)
    const r = await api.RemoverCertificadoEscritorio()
    if (r.ok) {
      toast.success('Certificado do escritório removido')
      carregar()
    } else toast.error(r.erro ?? 'Não foi possível remover')
  }

  const cert = tela?.certificado
  return (
    <Card>
      <CardHeader>
        <CardTitle className="flex items-center gap-2 text-base">
          <Building2 className="size-4" /> Certificado do escritório (procuração)
        </CardTitle>
        <CardDescription>{tela?.explicacao}</CardDescription>
      </CardHeader>
      <CardContent className="grid gap-4">
        {cert ? (
          <div className="grid gap-1 rounded-lg border p-4 text-sm">
            <div className="flex items-center justify-between gap-2">
              <span className="font-medium">{cert.titular}</span>
              <SeloCertificado selo={cert.selo} />
            </div>
            <div className="text-muted-foreground grid gap-0.5">
              <span>
                {cert.tipo}: {cert.documento}
              </span>
              <span>Emitido por: {cert.emissor}</span>
              <span>Válido até: {cert.validoAte}</span>
              {tela?.clientes && <span>{tela.clientes}</span>}
            </div>
            <div className="flex flex-wrap items-center gap-2 pt-2">
              {confirmarRemocao ? (
                <>
                  <span className="text-foreground">Sem ele, a procuração para de funcionar em todos os clientes. Remover mesmo?</span>
                  <Button variant="destructive" size="sm" onClick={remover}>
                    Remover
                  </Button>
                  <Button variant="ghost" size="sm" onClick={() => setConfirmarRemocao(false)}>
                    Manter
                  </Button>
                </>
              ) : (
                <Button variant="outline" size="sm" onClick={() => setConfirmarRemocao(true)}>
                  Remover…
                </Button>
              )}
            </div>
          </div>
        ) : (
          <p className="text-muted-foreground text-sm">O escritório ainda não tem certificado guardado.</p>
        )}
        <div className="grid gap-3">
          <h3 className="text-sm font-medium">{cert ? 'Trocar certificado (renovação)' : 'Importar e-CNPJ ou e-CPF A1 do escritório'}</h3>
          <label className="border-muted-foreground/30 flex cursor-pointer items-center gap-2 rounded-lg border-2 border-dashed p-4 text-sm">
            {arquivo ? <FileKey2 className="size-5" /> : <Upload className="text-muted-foreground size-5" />}
            <span>{arquivo ? arquivo.name : 'Clique para escolher o arquivo .pfx'}</span>
            <input type="file" accept=".pfx,.p12" className="hidden" onChange={(e) => setArquivo(e.target.files?.[0] ?? null)} />
          </label>
          <Campo id="senha-pfx-escritorio" rotulo="Senha do certificado" tipo="password" valor={senha} aoMudar={setSenha} />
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
          <div>
            <Button onClick={importar} disabled={enviando}>
              {enviando ? 'Validando…' : 'Validar e guardar'}
            </Button>
          </div>
        </div>
      </CardContent>
    </Card>
  )
}
