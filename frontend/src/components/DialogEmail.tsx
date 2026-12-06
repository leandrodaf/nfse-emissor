import { Paperclip, Send, Trash2 } from 'lucide-react'
import { useEffect, useState } from 'react'
import { toast } from 'sonner'

import { SeloCor } from '@/components/Cor'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Skeleton } from '@/components/ui/skeleton'
import { api, type aplicacao } from '@/lib/backend'

// Prévia de um e-mail ao dono da empresa, com as ações que o backend permite.
export function DialogEmail({ id, fechar, aoMudar }: { id: number; fechar: () => void; aoMudar: () => void }) {
  const [d, setD] = useState<aplicacao.DetalheEmail | null>(null)
  const [ocupado, setOcupado] = useState(false)

  useEffect(() => {
    api
      .VerEmail(id)
      .then(setD)
      .catch((e) => toast.error(String(e)))
  }, [id])

  async function agir(acao: () => Promise<aplicacao.Resultado>, sucesso: string) {
    setOcupado(true)
    try {
      const r = await acao()
      if (r.erro) toast.error(r.erro)
      if (r.ok) {
        toast.success(sucesso)
        aoMudar()
        fechar()
      }
    } finally {
      setOcupado(false)
    }
  }

  return (
    <Dialog open onOpenChange={(a) => !a && fechar()}>
      <DialogContent className="sm:max-w-2xl">
        {!d ? (
          <Skeleton className="h-64 w-full" />
        ) : (
          <>
            <DialogHeader>
              <DialogTitle className="pr-6 leading-snug">{d.assunto}</DialogTitle>
              <DialogDescription className="flex flex-wrap items-center gap-2">
                <SeloCor cor={d.cor}>{d.estadoTexto}</SeloCor>
                <span>
                  {d.tipo} · para {d.para} · {d.quando}
                </span>
              </DialogDescription>
            </DialogHeader>
            {d.mensagem && (
              <Alert variant={d.estado === 'falhou' ? 'destructive' : 'default'}>
                <AlertDescription>{d.mensagem}</AlertDescription>
              </Alert>
            )}
            {d.corpoHtml ? (
              // A prévia como o cliente vai ver. sandbox sem permissões: só mostra.
              <iframe title="Prévia do e-mail" sandbox="" srcDoc={d.corpoHtml} className="h-96 w-full rounded-md border bg-white" />
            ) : (
              <pre className="bg-muted/40 max-h-80 overflow-auto rounded-md border p-3 font-mono text-xs leading-relaxed whitespace-pre-wrap">{d.corpo}</pre>
            )}
            {d.anexos.length > 0 && (
              <div className="text-muted-foreground flex flex-wrap gap-3 text-xs">
                {d.anexos.map((a) => (
                  <span key={a} className="flex items-center gap-1">
                    <Paperclip className="size-3" /> {a}
                  </span>
                ))}
              </div>
            )}
            {d.pergunta && <p className="text-sm font-medium">{d.pergunta}</p>}
            <DialogFooter>
              {d.podeDescartar && (
                <Button variant="ghost" disabled={ocupado} onClick={() => agir(() => api.DescartarEmail(id), 'E-mail descartado')}>
                  <Trash2 /> Descartar
                </Button>
              )}
              {d.podeEnviar && (
                <Button disabled={ocupado} onClick={() => agir(() => api.EnviarEmail(id), 'E-mail na fila de envio')}>
                  <Send /> Enviar
                </Button>
              )}
              {d.podeReenviar && (
                <Button disabled={ocupado} onClick={() => agir(() => api.ReenviarEmail(id, true), 'E-mail na fila de novo')}>
                  <Send /> {d.pergunta ? 'Reenviar mesmo assim' : 'Reenviar'}
                </Button>
              )}
            </DialogFooter>
          </>
        )}
      </DialogContent>
    </Dialog>
  )
}
