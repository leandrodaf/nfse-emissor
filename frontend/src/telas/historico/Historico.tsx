import { Calculator, FileArchive, FileOutput, FileSpreadsheet, Globe, Search } from 'lucide-react'
import { useCallback, useEffect, useState } from 'react'
import { toast } from 'sonner'

import { SeloCor } from '@/components/Cor'
import { DialogExportarContabilidade } from '@/components/DialogExportarContabilidade'
import { DialogPaginaCliente } from '@/components/DialogPaginaCliente'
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
  // Estimativa do DAS guardada com o filtro (cliente e mês) a que pertence.
  const [das, setDas] = useState<{ chave: string; dados: aplicacao.DASEstimado | null } | null>(null)
  const chaveDAS = filtro.clienteId && filtro.mes ? `${filtro.clienteId}:${filtro.mes}` : ''
  const dasVisivel = das && das.chave === chaveDAS ? das.dados : null
  const [exportandoContabil, setExportandoContabil] = useState(false)
  const [paginaCliente, setPaginaCliente] = useState(false)

  const carregar = useCallback(() => {
    api
      .Historico(filtro)
      .then(setTela)
      .catch((e) => toast.error(String(e)))
    // Estimativa do DAS: só com um cliente e um mês escolhidos.
    if (filtro.clienteId && filtro.mes) {
      const chave = `${filtro.clienteId}:${filtro.mes}`
      api
        .EstimativaDAS(filtro.clienteId, filtro.mes)
        .then((dados) => setDas({ chave, dados }))
        .catch(() => setDas({ chave, dados: null }))
    }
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
        <div className="flex flex-wrap gap-2">
          {filtro.clienteId !== 0 && (
            <Button variant="outline" onClick={() => setPaginaCliente(true)} title="Arquivo com as notas do ano para mandar ao dono da empresa">
              <Globe /> Página para o cliente
            </Button>
          )}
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
      {paginaCliente && filtro.clienteId !== 0 && <DialogPaginaCliente clienteId={filtro.clienteId} fechar={() => setPaginaCliente(false)} />}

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

      {dasVisivel && <CartaoDAS das={dasVisivel} />}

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

// Cartão discreto com a estimativa do DAS do mês e o "como foi calculado".
function CartaoDAS({ das }: { das: aplicacao.DASEstimado }) {
  return (
    <div className="bg-muted/30 grid gap-1 rounded-lg border px-4 py-3 text-sm">
      <div className="flex flex-wrap items-baseline gap-x-2 gap-y-1">
        <Calculator className="text-muted-foreground size-4 self-center" />
        <span className="font-medium">
          {das.titulo}: {das.estimado ? <span className="tabular-nums">{das.valor}</span> : 'não estimado'}
        </span>
        {das.aliquotaEfetiva && <span className="text-muted-foreground text-xs">alíquota efetiva {das.aliquotaEfetiva}</span>}
        <span className="text-muted-foreground text-xs">· estimativa, confira no portal do Simples</span>
      </div>
      <details className="group">
        <summary className="text-muted-foreground cursor-pointer text-xs select-none">Como foi calculado</summary>
        <div className="mt-2 grid gap-2 text-xs">
          {das.regime !== 'MEI' && (
            <dl className="grid grid-cols-[auto_1fr] gap-x-4 gap-y-0.5">
              <dt className="text-muted-foreground">Receita do mês</dt>
              <dd className="tabular-nums">{das.receitaMes}</dd>
              <dt className="text-muted-foreground">RBT12</dt>
              <dd className="tabular-nums">{das.rbt12}</dd>
              <dt className="text-muted-foreground">Anexo</dt>
              <dd>{das.anexo}</dd>
              {das.faixa && (
                <>
                  <dt className="text-muted-foreground">Faixa</dt>
                  <dd>{das.faixa}</dd>
                </>
              )}
            </dl>
          )}
          <ul className="text-muted-foreground list-disc space-y-0.5 pl-4">
            {das.observacoes.map((o, i) => (
              <li key={i}>{o}</li>
            ))}
          </ul>
          <p className="text-amber-700 dark:text-amber-400">{das.aviso}</p>
        </div>
      </details>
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
