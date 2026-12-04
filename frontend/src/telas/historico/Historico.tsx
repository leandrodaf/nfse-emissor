import { FileArchive, FileOutput, FileSpreadsheet, Search } from 'lucide-react'
import { useCallback, useEffect, useState } from 'react'
import { toast } from 'sonner'

import { SeloCor } from '@/components/Cor'
import { DialogExportarContabilidade } from '@/components/DialogExportarContabilidade'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Skeleton } from '@/components/ui/skeleton'
import { Table, TableBody, TableCell, TableFooter, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { plural } from '@/lib/utils'
import { api, type aplicacao } from '@/lib/backend'
import { useEventosDaFila } from '@/lib/eventos'
import type { Navegar } from '@/lib/navegacao'

type Props = {
  navegar: Navegar
  // Dentro da área de um cliente, o filtro de cliente fica fixo.
  clienteFixo?: number
}

// Tela 5: histórico das notas emitidas, com filtros, totais e exportações.
export function Historico({ navegar, clienteFixo }: Props) {
  const [filtro, setFiltro] = useState({
    clienteId: clienteFixo ?? 0,
    mes: '',
    situacao: '',
    tomador: '',
  } as aplicacao.FiltroHistorico)
  const [tela, setTela] = useState<aplicacao.TelaHistorico | null>(null)
  const [exportandoContabil, setExportandoContabil] = useState(false)

  const carregar = useCallback(() => {
    api
      .Historico(filtro)
      .then(setTela)
      .catch((e) => toast.error(String(e)))
  }, [filtro])
  useEffect(carregar, [carregar])
  useEventosDaFila(carregar)

  const mudar = (campo: keyof aplicacao.FiltroHistorico, valor: string | number) =>
    setFiltro((f) => ({ ...f, [campo]: valor }) as aplicacao.FiltroHistorico)

  async function exportar(tipo: 'planilha' | 'xmls') {
    const r = tipo === 'planilha' ? await api.ExportarPlanilha(filtro.clienteId, filtro.mes) : await api.ExportarXMLs(filtro.clienteId, filtro.mes)
    if (r.erro) toast.error(r.erro)
    else if (r.ok) toast.success('Arquivo salvo')
  }

  return (
    <div className="mx-auto grid w-full max-w-7xl gap-4 p-6">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <h1 className="text-xl font-semibold">{clienteFixo ? 'Notas emitidas' : 'Histórico'}</h1>
          <p className="text-muted-foreground text-sm">Todas as notas emitidas. Clique numa nota para ver, baixar o PDF, substituir ou cancelar.</p>
        </div>
        <div className="flex gap-2">
          <Button variant="outline" onClick={() => exportar('planilha')}>
            <FileSpreadsheet /> Planilha
          </Button>
          <Button variant="outline" onClick={() => exportar('xmls')}>
            <FileArchive /> XMLs (zip)
          </Button>
          <Button onClick={() => setExportandoContabil(true)}>
            <FileOutput /> Exportar para a contabilidade
          </Button>
        </div>
      </div>
      {exportandoContabil && <DialogExportarContabilidade clienteFixo={clienteFixo} mesInicial={filtro.mes} fechar={() => setExportandoContabil(false)} />}

      <div className="flex flex-wrap items-center gap-2">
        {!clienteFixo && (
          <Filtro valor={String(filtro.clienteId)} opcoes={tela?.clientes ?? []} aoMudar={(v) => mudar('clienteId', Number(v))} />
        )}
        <Filtro valor={filtro.mes} opcoes={tela?.meses ?? []} aoMudar={(v) => mudar('mes', v)} />
        <Filtro valor={filtro.situacao} opcoes={tela?.situacoes ?? []} aoMudar={(v) => mudar('situacao', v)} />
        <div className="relative">
          <Search className="text-muted-foreground absolute top-2.5 left-2.5 size-4" />
          <Input className="w-64 pl-8" placeholder="Tomador (nome ou CPF/CNPJ)" value={filtro.tomador} onChange={(e) => mudar('tomador', e.target.value)} />
        </div>
      </div>

      <div className="rounded-lg border">
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>Emitida em</TableHead>
              {!clienteFixo && <TableHead>Cliente</TableHead>}
              <TableHead>Serviço em</TableHead>
              <TableHead className="text-right">Nº</TableHead>
              <TableHead>Tomador</TableHead>
              <TableHead className="text-right">Valor</TableHead>
              <TableHead>Situação</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {tela === null && (
              <TableRow>
                <TableCell colSpan={7}>
                  <Skeleton className="h-5 w-full" />
                </TableCell>
              </TableRow>
            )}
            {tela?.itens.length === 0 && (
              <TableRow>
                <TableCell colSpan={7} className="text-muted-foreground py-10 text-center">
                  Nenhuma nota neste filtro.
                </TableCell>
              </TableRow>
            )}
            {tela?.itens.map((it) => (
              <TableRow key={it.notaId} className="cursor-pointer" onClick={() => navegar({ nome: 'nota', id: it.clienteId, notaId: it.notaId })}>
                <TableCell className="tabular-nums">{it.emitidaEm}</TableCell>
                {!clienteFixo && <TableCell texto>{it.cliente}</TableCell>}
                <TableCell className="tabular-nums">{it.dataServico}</TableCell>
                <TableCell className="text-right tabular-nums">{it.numero}</TableCell>
                <TableCell texto>{it.tomador}</TableCell>
                <TableCell className="text-right tabular-nums">{it.valor}</TableCell>
                <TableCell>
                  <SeloCor cor={it.cor}>{it.situacao}</SeloCor>
                  {it.observacao && <span className="text-muted-foreground block text-[11px]">{it.observacao}</span>}
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
          {tela && tela.quantidade > 0 && (
            <TableFooter>
              <TableRow>
                <TableCell colSpan={clienteFixo ? 6 : 7} className="text-right text-sm">
                  {plural(tela.quantidade, 'nota', 'notas')} · emitido {tela.totalEmitido}
                  {tela.canceladas > 0 && ` · ${plural(tela.canceladas, 'cancelada ou substituída', 'canceladas ou substituídas')} (${tela.totalCancelado})`}
                </TableCell>
              </TableRow>
            </TableFooter>
          )}
        </Table>
      </div>
    </div>
  )
}

function Filtro({ valor, opcoes, aoMudar }: { valor: string; opcoes: aplicacao.Opcao[]; aoMudar: (v: string) => void }) {
  return (
    <select className="border-input h-7 rounded-md border bg-background px-2 text-[13px] shadow-xs" value={valor} onChange={(e) => aoMudar(e.target.value)}>
      {opcoes.map((o) => (
        <option key={o.valor} value={o.valor}>
          {o.rotulo}
        </option>
      ))}
    </select>
  )
}
