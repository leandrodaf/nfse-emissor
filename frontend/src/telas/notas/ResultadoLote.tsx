import { Download, FilePlus2, RefreshCw, RotateCcw, Send, Undo2 } from 'lucide-react'
import { useCallback, useEffect, useState } from 'react'
import { toast } from 'sonner'

import { SeloCor } from '@/components/Cor'
import { DialogEnviarTomador } from '@/components/DialogEnviarTomador'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { api, type aplicacao } from '@/lib/backend'
import { useEventosDaFila } from '@/lib/eventos'

type Props = {
  clienteID: number
  aoLancar: () => void
  aoAbrirNota: (notaId: number) => void
}

// Tela 4: resultado do lote, atualizado em tempo real pelos eventos da fila.
export function ResultadoLote({ clienteID, aoLancar, aoAbrirNota }: Props) {
  const [tela, setTela] = useState<aplicacao.TelaResultado | null>(null)
  const [enviar, setEnviar] = useState<aplicacao.ItemResultado | null>(null)

  const carregar = useCallback(() => {
    api
      .ResultadoLote(clienteID)
      .then(setTela)
      .catch((e) => toast.error(String(e)))
  }, [clienteID])

  useEffect(carregar, [carregar])
  useEventosDaFila(carregar)

  async function voltarParaFila(id: number) {
    const r = await api.VoltarParaFila(clienteID, [id])
    if (!r.ok) toast.error(r.erro ?? 'Não foi possível')
    carregar()
  }

  async function tirarDaFila(id: number) {
    const r = await api.TirarDaFila(clienteID, [id])
    if (!r.ok || r.erro) toast.error(r.erro ?? 'Não foi possível')
    carregar()
  }

  async function tentarAgora() {
    const r = await api.TentarAgora(clienteID)
    if (!r.ok) toast.error(r.erro ?? 'Não foi possível')
    else toast.success(r.antecipadas > 0 ? 'Tentando agora' : 'Nada esperando nova tentativa')
    carregar()
  }

  async function baixarTudo() {
    const r = await api.BaixarLote(clienteID)
    if (r.ok) toast.success('Arquivo salvo')
    else if (r.erro) toast.error(r.erro)
  }

  if (!tela) {
    return (
      <div className="mx-auto grid w-full max-w-6xl gap-3 p-6">
        <Skeleton className="h-8 w-72" />
        <Skeleton className="h-64 w-full" />
      </div>
    )
  }

  return (
    <div className="mx-auto grid w-full max-w-6xl gap-4 p-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-xl font-semibold">Resultado</h1>
          <p className="text-muted-foreground text-sm">{tela.resumo} (últimas 24 horas)</p>
        </div>
        <div className="flex gap-2">
          {tela.emitidas > 0 && (
            <Button variant="outline" onClick={baixarTudo}>
              <Download /> Baixar PDFs e XMLs
            </Button>
          )}
          <Button variant="outline" onClick={aoLancar}>
            <FilePlus2 /> Lançar mais notas
          </Button>
        </div>
      </div>

      <div className="rounded-lg border">
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>Data</TableHead>
              <TableHead>Tomador</TableHead>
              <TableHead className="text-right">Valor</TableHead>
              <TableHead className="text-right">Nº DPS</TableHead>
              <TableHead>Situação</TableHead>
              <TableHead>Detalhe</TableHead>
              <TableHead>Última tentativa</TableHead>
              <TableHead />
            </TableRow>
          </TableHeader>
          <TableBody>
            {tela.itens.length === 0 && (
              <TableRow>
                <TableCell colSpan={8} className="text-muted-foreground py-8 text-center">
                  Nenhuma nota enviada nas últimas 24 horas.
                </TableCell>
              </TableRow>
            )}
            {tela.itens.map((it) => (
              <TableRow
                key={it.nota.id}
                className={it.cor === 'verde' ? 'cursor-pointer' : undefined}
                onClick={() => it.cor === 'verde' && aoAbrirNota(it.nota.id)}
              >
                <TableCell className="tabular-nums">{it.nota.dataServico}</TableCell>
                <TableCell texto>{[it.nota.tomadorNome, it.nota.tomadorDoc].filter(Boolean).join(' · ') || '—'}</TableCell>
                <TableCell className="text-right tabular-nums">{it.nota.valorExibicao}</TableCell>
                <TableCell className="text-right tabular-nums">{it.numero || '—'}</TableCell>
                <TableCell>
                  <SeloCor cor={it.cor}>{it.estado}</SeloCor>
                </TableCell>
                <TableCell className="max-w-96 text-xs whitespace-normal">{it.nota.mensagem}</TableCell>
                <TableCell className="text-xs whitespace-nowrap tabular-nums">
                  {it.ultimaTentativa || '—'}
                  {it.proximaTentativa && <div className="text-muted-foreground">próxima {it.proximaTentativa}</div>}
                </TableCell>
                <TableCell className="text-right">
                  {it.podeEnviarTomador && (
                    <Button
                      size="sm"
                      variant="ghost"
                      onClick={(e) => {
                        e.stopPropagation() // a linha abre a nota; o botão só envia
                        setEnviar(it)
                      }}
                    >
                      <Send /> Enviar ao tomador
                    </Button>
                  )}
                  {it.podeTentarAgora && (
                    <Button size="sm" variant="outline" onClick={tentarAgora}>
                      <RefreshCw /> Tentar agora
                    </Button>
                  )}
                  {it.podeVoltar && (
                    <Button size="sm" variant="outline" onClick={() => voltarParaFila(it.nota.id)}>
                      <RotateCcw /> Tentar de novo
                    </Button>
                  )}
                  {it.podeTirar && (
                    <Button size="sm" variant="ghost" onClick={() => tirarDaFila(it.nota.id)}>
                      <Undo2 /> Tirar da fila
                    </Button>
                  )}
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </div>
      {enviar && (
        <DialogEnviarTomador notaId={enviar.nota.id} numero={enviar.numero} emailInicial={enviar.nota.tomadorEmail} fechar={() => setEnviar(null)} />
      )}
    </div>
  )
}
