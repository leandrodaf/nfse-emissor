import { Sparkles } from 'lucide-react'
import { useCallback, useEffect, useState } from 'react'
import { toast } from 'sonner'

import { Alert, AlertDescription } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { api, type aplicacao } from '@/lib/backend'

import { EventsOn, WindowShow, WindowUnminimise } from '../../wailsjs/runtime/runtime'

// Evento do backend quando o assistente pede (ou deixa de pedir) uma emissão (aplicacao.EventoAssistente).
const EVENTO_ASSISTENTE = 'assistente:pedido'

// Janela de confirmação dos pedidos de emissão do assistente de IA. Aparece
// por cima de qualquer tela e traz o Notefy para a frente.
export function PedidoAssistente() {
  const [pedidos, setPedidos] = useState<aplicacao.PedidoEmissao[]>([])

  const carregar = useCallback(() => {
    api.PedidosDoAssistente().then((lista) => {
      setPedidos((antes) => {
        if (lista.length > antes.length) {
          WindowUnminimise()
          WindowShow()
        }
        return lista
      })
    })
  }, [])
  useEffect(carregar, [carregar])
  useEffect(() => EventsOn(EVENTO_ASSISTENTE, carregar), [carregar])

  const p = pedidos[0]
  if (!p) return null
  return <Janela key={p.id} p={p} outros={pedidos.length - 1} aoDecidir={carregar} />
}

function Janela({ p, outros, aoDecidir }: { p: aplicacao.PedidoEmissao; outros: number; aoDecidir: () => void }) {
  const [quantidade, setQuantidade] = useState('')
  const [ocupado, setOcupado] = useState(false)

  async function decidir(aprovar: boolean) {
    setOcupado(true)
    try {
      const r = await api.DecidirPedido(p.id, aprovar, Number(quantidade) || 0)
      if (r.erro) {
        toast.error(r.erro, { duration: 10_000 })
        if (!r.erro.includes('digite')) aoDecidir()
        return
      }
      const feito = p.tipo === 'ambiente' ? (p.paraProducao ? 'Cliente em produção' : 'Cliente de volta aos testes') : `${r.enfileiradas} nota(s) enviadas para emissão`
      toast.success(aprovar ? feito : 'Pedido recusado: o assistente foi avisado')
      aoDecidir()
    } finally {
      setOcupado(false)
    }
  }

  const quantidadeOk = !p.exigeDigitar || Number(quantidade) === p.quantidade

  if (p.tipo === 'ambiente') {
    return (
      <Dialog open onOpenChange={() => undefined}>
        <DialogContent onInteractOutside={(e) => e.preventDefault()} showCloseButton={false}>
          <DialogHeader>
            <DialogTitle className="flex items-center gap-2">
              <Sparkles className="size-4 text-violet-500" /> {p.assistente} pede: {p.confirmacao}
            </DialogTitle>
            <DialogDescription className="flex flex-wrap items-center gap-2">
              <span className="text-foreground font-medium">{p.cliente}</span>
              <Badge variant={p.paraProducao ? 'destructive' : 'secondary'}>{p.paraProducao ? 'Produção' : 'Testes'}</Badge>
              <span>· vale até {p.expiraEm}</span>
            </DialogDescription>
          </DialogHeader>
          <Alert variant={p.paraProducao ? 'destructive' : 'default'}>
            <AlertDescription>{p.motivo}</AlertDescription>
          </Alert>
          <DialogFooter>
            <Button variant="outline" onClick={() => decidir(false)} disabled={ocupado}>
              Recusar
            </Button>
            <Button onClick={() => decidir(true)} disabled={ocupado} variant={p.paraProducao ? 'destructive' : 'default'}>
              {p.paraProducao ? 'Passar para produção' : 'Voltar para testes'}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    )
  }

  return (
    <Dialog open onOpenChange={() => undefined}>
      <DialogContent className="sm:max-w-2xl" onInteractOutside={(e) => e.preventDefault()} showCloseButton={false}>
        <DialogHeader>
          <DialogTitle className="flex items-center gap-2">
            <Sparkles className="size-4 text-violet-500" /> {p.assistente} quer emitir {p.quantidade} nota{p.quantidade === 1 ? '' : 's'}
          </DialogTitle>
          <DialogDescription className="flex flex-wrap items-center gap-2">
            <span className="text-foreground font-medium">{p.cliente}</span>
            <Badge variant={p.ambiente.producao ? 'destructive' : 'secondary'}>{p.ambiente.rotulo}</Badge>
            <span>· total {p.total}</span>
            <span>· vale até {p.expiraEm}</span>
          </DialogDescription>
        </DialogHeader>
        {p.motivo && (
          <Alert>
            <AlertDescription>Veio para cá porque {p.motivo}.</AlertDescription>
          </Alert>
        )}
        <div className="max-h-72 overflow-y-auto rounded-md border">
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>Data</TableHead>
                <TableHead>Tomador</TableHead>
                <TableHead>Serviço</TableHead>
                <TableHead className="text-right">Valor</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {p.notas.map((n) => (
                <TableRow key={n.id}>
                  <TableCell className="tabular-nums">{n.dataServico}</TableCell>
                  <TableCell texto>
                    <div>{n.tomadorNome || <span className="text-muted-foreground">Sem tomador</span>}</div>
                    {n.tomadorDoc && <div className="text-muted-foreground text-xs">{n.tomadorDoc}</div>}
                  </TableCell>
                  <TableCell texto>{n.servico}</TableCell>
                  <TableCell className="text-right tabular-nums">{n.valorExibicao}</TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </div>
        {p.exigeDigitar && (
          <div className="grid gap-1.5">
            <Label htmlFor="qtd-assist">Em PRODUÇÃO as notas valem de verdade. Digite a quantidade ({p.quantidade}) para confirmar:</Label>
            <Input id="qtd-assist" inputMode="numeric" value={quantidade} onChange={(e) => setQuantidade(e.target.value.replace(/\D/g, ''))} autoFocus className="w-32" />
          </div>
        )}
        {outros > 0 && <p className="text-muted-foreground text-xs">Mais {outros} pedido(s) esperando depois deste.</p>}
        <DialogFooter>
          <Button variant="outline" onClick={() => decidir(false)} disabled={ocupado}>
            Recusar
          </Button>
          <Button onClick={() => decidir(true)} disabled={ocupado || !quantidadeOk} variant={p.ambiente.producao ? 'destructive' : 'default'}>
            Emitir {p.quantidade} nota{p.quantidade === 1 ? '' : 's'}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
