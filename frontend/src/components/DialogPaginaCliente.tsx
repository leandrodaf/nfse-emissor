import { Globe } from 'lucide-react'
import { useEffect, useState } from 'react'
import { toast } from 'sonner'

import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Label } from '@/components/ui/label'
import { Skeleton } from '@/components/ui/skeleton'
import { api, type aplicacao } from '@/lib/backend'

type Props = {
  clienteId: number
  fechar: () => void
}

// "Página para o cliente": escolhe o ano e salva o arquivo HTML com as notas.
// Os anos, a explicação e o arquivo vêm do backend.
export function DialogPaginaCliente({ clienteId, fechar }: Props) {
  const [tela, setTela] = useState<aplicacao.TelaPaginaCliente | null>(null)
  const [ano, setAno] = useState(0)
  const [erro, setErro] = useState('')
  const [gerando, setGerando] = useState(false)

  useEffect(() => {
    api
      .OpcoesPaginaDoCliente(clienteId)
      .then((t) => {
        setTela(t)
        setAno(t.ano)
      })
      .catch((e) => toast.error(String(e)))
  }, [clienteId])

  async function gerar() {
    setGerando(true)
    try {
      const r = await api.PaginaDoCliente(clienteId, ano)
      setErro(r.erros?.ano ?? '')
      if (r.erro) toast.error(r.erro, { duration: 10_000 })
      if (r.ok) {
        toast.success(r.mensagem)
        fechar()
      }
    } finally {
      setGerando(false)
    }
  }

  return (
    <Dialog open onOpenChange={(a) => !a && fechar()}>
      <DialogContent className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>Página para o cliente</DialogTitle>
          <DialogDescription>{tela?.explicacao}</DialogDescription>
        </DialogHeader>
        {tela === null ? (
          <Skeleton className="h-16 w-full" />
        ) : (
          <div className="grid gap-3">
            <div className="grid gap-1.5">
              <Label htmlFor="pagina-ano">Ano</Label>
              <select
                id="pagina-ano"
                className="border-input h-7 w-32 rounded-md border bg-background px-2 text-[13px] shadow-xs"
                value={String(ano)}
                onChange={(e) => {
                  setAno(Number(e.target.value))
                  setErro('')
                }}
              >
                {tela.anos.map((o) => (
                  <option key={o.valor} value={o.valor}>
                    {o.rotulo}
                  </option>
                ))}
              </select>
              {erro && <p className="text-destructive text-xs">{erro}</p>}
            </div>
            {tela.aviso && <p className="text-muted-foreground text-xs">{tela.aviso}</p>}
          </div>
        )}
        <DialogFooter>
          <Button variant="outline" onClick={fechar}>
            Voltar
          </Button>
          <Button onClick={gerar} disabled={gerando || tela === null}>
            <Globe /> {gerando ? 'Gerando…' : 'Salvar página'}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
