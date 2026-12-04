import { FileOutput } from 'lucide-react'
import { useEffect, useState } from 'react'
import { toast } from 'sonner'

import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Label } from '@/components/ui/label'
import { Skeleton } from '@/components/ui/skeleton'
import { api, type aplicacao } from '@/lib/backend'

type Props = {
  // Dentro da área de um cliente, o cliente vem fixo.
  clienteFixo?: number
  // Mês do filtro do Histórico (vazio = o que o backend sugere).
  mesInicial?: string
  fechar: () => void
}

// "Exportar para a contabilidade": mês, cliente e formato do arquivo. As
// opções, a validação e o arquivo vêm do backend.
export function DialogExportarContabilidade({ clienteFixo, mesInicial, fechar }: Props) {
  const [tela, setTela] = useState<aplicacao.TelaExportacaoContabil | null>(null)
  const [pedido, setPedido] = useState({ clienteId: clienteFixo ?? 0, mes: '', leiaute: '' } as aplicacao.PedidoExportacaoContabil)
  const [erros, setErros] = useState<Record<string, string>>({})
  const [exportando, setExportando] = useState(false)

  useEffect(() => {
    api
      .ExportacaoContabil()
      .then((t) => {
        setTela(t)
        setPedido((p) => ({ ...p, mes: mesInicial || t.mes, leiaute: t.leiaute }) as aplicacao.PedidoExportacaoContabil)
      })
      .catch((e) => toast.error(String(e)))
  }, [mesInicial])

  const mudar = (campo: keyof aplicacao.PedidoExportacaoContabil, valor: string | number) => {
    setPedido((p) => ({ ...p, [campo]: valor }) as aplicacao.PedidoExportacaoContabil)
    setErros(({ [campo === 'clienteId' ? 'cliente' : campo]: _, ...resto }) => resto)
  }

  async function exportar() {
    setExportando(true)
    try {
      const r = await api.ExportarParaContabilidade(pedido)
      setErros(r.erros ?? {})
      if (r.erro) toast.error(r.erro, { duration: 10_000 })
      if (r.ok) {
        toast.success(r.mensagem)
        fechar()
      }
    } finally {
      setExportando(false)
    }
  }

  return (
    <Dialog open onOpenChange={(a) => !a && fechar()}>
      <DialogContent className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>Exportar para a contabilidade</DialogTitle>
          <DialogDescription>
            As notas da competência escolhida, com as canceladas (e a data do cancelamento) e os cancelamentos, feitos no mês, de notas de meses anteriores.
          </DialogDescription>
        </DialogHeader>
        {tela === null ? (
          <Skeleton className="h-40 w-full" />
        ) : (
          <div className="grid gap-3">
            <div className="grid grid-cols-2 gap-3">
              <div className="grid gap-1.5">
                <Label htmlFor="exportar-mes">Competência</Label>
                <Lista id="exportar-mes" valor={pedido.mes} opcoes={tela.meses} aoMudar={(v) => mudar('mes', v)} />
                {erros.mes && <p className="text-destructive text-xs">{erros.mes}</p>}
              </div>
              {!clienteFixo && (
                <div className="grid gap-1.5">
                  <Label htmlFor="exportar-cliente">Cliente</Label>
                  <Lista id="exportar-cliente" valor={String(pedido.clienteId)} opcoes={tela.clientes} aoMudar={(v) => mudar('clienteId', Number(v))} />
                  {erros.cliente && <p className="text-destructive text-xs">{erros.cliente}</p>}
                </div>
              )}
            </div>
            <div className="grid gap-1.5">
              <Label>Formato</Label>
              {tela.leiautes.map((l) => (
                <label key={l.valor} className="has-[:checked]:border-primary flex cursor-pointer gap-2 rounded-md border p-2.5 text-sm">
                  <input type="radio" name="leiaute" className="mt-0.5" value={l.valor} checked={pedido.leiaute === l.valor} onChange={() => mudar('leiaute', l.valor)} />
                  <span className="grid gap-0.5">
                    <span className="font-medium">{l.rotulo}</span>
                    <span className="text-muted-foreground text-xs">{l.descricao}</span>
                  </span>
                </label>
              ))}
              {erros.leiaute && <p className="text-destructive text-xs">{erros.leiaute}</p>}
            </div>
            <p className="text-muted-foreground text-xs">{tela.ajuda}</p>
          </div>
        )}
        <DialogFooter>
          <Button variant="outline" onClick={fechar}>
            Voltar
          </Button>
          <Button onClick={exportar} disabled={exportando || tela === null}>
            <FileOutput /> {exportando ? 'Gerando…' : 'Salvar arquivo'}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

function Lista({ id, valor, opcoes, aoMudar }: { id: string; valor: string; opcoes: aplicacao.Opcao[]; aoMudar: (v: string) => void }) {
  return (
    <select id={id} className="border-input h-7 rounded-md border bg-background px-2 text-[13px] shadow-xs" value={valor} onChange={(e) => aoMudar(e.target.value)}>
      {opcoes.map((o) => (
        <option key={o.valor} value={o.valor}>
          {o.rotulo}
        </option>
      ))}
    </select>
  )
}
