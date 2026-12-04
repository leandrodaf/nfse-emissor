import { Send } from 'lucide-react'
import { useState } from 'react'
import { toast } from 'sonner'

import { Campo } from '@/components/Campo'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { api } from '@/lib/backend'

// Manda o PDF (e o XML) da nota ao tomador pela conta de e-mail do escritório.
// Quem valida o e-mail e decide se pode enviar é o backend.
export function DialogEnviarTomador({ notaId, numero, emailInicial, fechar }: { notaId: number; numero: string; emailInicial: string; fechar: () => void }) {
  const [para, setPara] = useState(emailInicial)
  const [erro, setErro] = useState<string | undefined>()
  const [enviando, setEnviando] = useState(false)

  async function enviar() {
    setEnviando(true)
    try {
      const r = await api.EnviarPDFAoTomador(notaId, para)
      setErro(r.erros?.para)
      if (r.erro) toast.error(r.erro, { duration: 10_000 })
      if (r.ok) {
        toast.success(`PDF da nota nº ${numero} enviado para ${para}`)
        fechar()
      }
    } finally {
      setEnviando(false)
    }
  }

  return (
    <Dialog open onOpenChange={(a) => !a && fechar()}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>Enviar a nota nº {numero} ao tomador</DialogTitle>
          <DialogDescription>Vai o PDF e o XML, pela conta de e-mail configurada nas Configurações.</DialogDescription>
        </DialogHeader>
        <Campo
          id="para-tomador"
          tipo="email"
          rotulo="E-mail do tomador"
          valor={para}
          aoMudar={(v) => (setPara(v), setErro(undefined))}
          erro={erro}
          placeholder="cliente@exemplo.com"
          autoFocus
        />
        <DialogFooter>
          <Button variant="outline" onClick={fechar}>
            Voltar
          </Button>
          <Button onClick={enviar} disabled={enviando || !para.trim()}>
            <Send /> {enviando ? 'Enviando…' : 'Enviar'}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
