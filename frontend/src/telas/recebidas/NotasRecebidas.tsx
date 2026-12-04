import { FileArchive, FileCode2, FileText, RefreshCw, TriangleAlert } from 'lucide-react'
import { useCallback, useEffect, useState } from 'react'
import { toast } from 'sonner'

import { fundoPorCor, SeloCor } from '@/components/Cor'
import { VisualizadorPDF } from '@/components/VisualizadorPDF'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { Table, TableBody, TableCell, TableFooter, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { api, type aplicacao } from '@/lib/backend'
import { useEventosDeRecebidas } from '@/lib/eventos'
import { cn, plural } from '@/lib/utils'

// Notas recebidas: as NFS-e em que o cliente aparece (tomador, prestador ou
// intermediário), trazidas do Ambiente de Dados Nacional. Tudo vem pronto do backend.
export function NotasRecebidas({ clienteID }: { clienteID: number }) {
  const [filtro, setFiltro] = useState<aplicacao.FiltroRecebidas>(() => ({ clienteId: clienteID, mes: '', papel: '' }) as aplicacao.FiltroRecebidas)
  const [tela, setTela] = useState<aplicacao.TelaRecebidas | null>(null)
  const [buscando, setBuscando] = useState(false)
  const [vendo, setVendo] = useState<aplicacao.ItemRecebida | null>(null)

  const carregar = useCallback(() => {
    api
      .NotasRecebidas(filtro)
      .then(setTela)
      .catch((e) => toast.error(String(e)))
  }, [filtro])
  useEffect(carregar, [carregar])
  useEventosDeRecebidas(carregar)

  const mudar = (campo: 'mes' | 'papel', valor: string) => setFiltro((f) => ({ ...f, [campo]: valor }) as aplicacao.FiltroRecebidas)

  async function buscarAgora() {
    setBuscando(true)
    try {
      const r = await api.BuscarNotasRecebidas(clienteID)
      if (r.ok) toast.success(r.mensagem)
      else toast.error(r.erro ?? 'Não foi possível buscar')
      carregar()
    } finally {
      setBuscando(false)
    }
  }

  async function exportar() {
    const r = await api.ExportarRecebidas(filtro)
    if (r.erro) toast.error(r.erro)
    else if (r.ok) toast.success('Arquivo salvo')
  }

  async function salvarXML(id: number) {
    const r = await api.SalvarXMLRecebida(clienteID, id)
    if (r.erro) toast.error(r.erro)
    else if (r.ok) toast.success('XML salvo')
  }

  async function salvarPDF(id: number) {
    const r = await api.SalvarPDFRecebida(clienteID, id)
    if (r.erro) toast.error(r.erro)
    else if (r.ok) toast.success('PDF salvo')
  }

  return (
    <div className="mx-auto grid w-full max-w-7xl gap-4 p-6">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <h1 className="text-xl font-semibold">Notas recebidas</h1>
          <p className="text-muted-foreground text-sm">
            Notas do Sistema Nacional em que o cliente aparece: as que ele recebeu como tomador e as emitidas em nome dele.
          </p>
        </div>
        <div className="flex gap-2">
          <Button variant="outline" onClick={exportar} disabled={!tela || tela.quantidade === 0}>
            <FileArchive /> Exportar (XMLs + planilha)
          </Button>
          <Button onClick={buscarAgora} disabled={buscando || !tela?.captura.podeBuscar}>
            <RefreshCw className={cn(buscando && 'animate-spin')} /> {buscando ? 'Buscando…' : 'Buscar agora'}
          </Button>
        </div>
      </div>

      {tela && (
        <div className={cn('flex items-center gap-2 rounded-lg px-3 py-2 text-[13px]', fundoPorCor[tela.captura.cor])}>
          <SeloCor cor={tela.captura.cor}>Busca automática</SeloCor>
          <span>{tela.captura.texto}</span>
        </div>
      )}

      {tela?.avisoFora && (
        <Alert>
          <TriangleAlert />
          <AlertDescription>{tela.avisoFora}</AlertDescription>
        </Alert>
      )}

      <div className="flex flex-wrap items-center gap-2">
        <Filtro valor={filtro.mes} opcoes={tela?.meses ?? []} aoMudar={(v) => mudar('mes', v)} />
        <Filtro valor={filtro.papel} opcoes={tela?.papeis ?? []} aoMudar={(v) => mudar('papel', v)} />
      </div>

      <div className="rounded-lg border">
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>Competência</TableHead>
              <TableHead className="text-right">Nº</TableHead>
              <TableHead>Papel do cliente</TableHead>
              <TableHead>Outra parte</TableHead>
              <TableHead>Serviço</TableHead>
              <TableHead className="text-right">Valor</TableHead>
              <TableHead>Situação</TableHead>
              <TableHead className="text-right">Arquivos</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {tela === null && (
              <TableRow>
                <TableCell colSpan={8}>
                  <Skeleton className="h-5 w-full" />
                </TableCell>
              </TableRow>
            )}
            {tela?.itens.length === 0 && (
              <TableRow>
                <TableCell colSpan={8} className="text-muted-foreground py-10 text-center">
                  Nenhuma nota recebida neste filtro.
                </TableCell>
              </TableRow>
            )}
            {tela?.itens.map((it) => (
              <TableRow key={it.id}>
                <TableCell className="tabular-nums">{it.competencia}</TableCell>
                <TableCell className="text-right tabular-nums">{it.numero}</TableCell>
                <TableCell>{it.papel}</TableCell>
                <TableCell texto>{it.outraParte}</TableCell>
                <TableCell texto className="max-w-64 truncate" title={it.descricao}>
                  {it.descricao}
                </TableCell>
                <TableCell className="text-right tabular-nums">{it.valor}</TableCell>
                <TableCell>
                  <div className="flex flex-wrap items-center gap-1">
                    <SeloCor cor={it.cor}>{it.situacao}</SeloCor>
                    {it.aviso && <SeloCor cor="amarelo">{it.aviso}</SeloCor>}
                  </div>
                </TableCell>
                <TableCell className="text-right">
                  <div className="flex justify-end gap-1">
                    <Button variant="ghost" size="sm" onClick={() => setVendo(it)} title="Ver o DANFSe (PDF)">
                      <FileText /> PDF
                    </Button>
                    <Button variant="ghost" size="sm" onClick={() => salvarXML(it.id)} title="Salvar o XML como o governo mandou">
                      <FileCode2 /> XML
                    </Button>
                  </div>
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
          {tela && tela.quantidade > 0 && (
            <TableFooter>
              <TableRow>
                <TableCell colSpan={8} className="text-right text-sm">
                  {plural(tela.quantidade, 'nota', 'notas')}
                  {tela.totais.length > 0 && ` · ${tela.totais.join(' · ')}`}
                </TableCell>
              </TableRow>
            </TableFooter>
          )}
        </Table>
      </div>

      {vendo && (
        <VisualizadorPDF
          titulo={`Nota recebida nº ${vendo.numero}`}
          carregar={() => api.VerPDFRecebida(clienteID, vendo.id)}
          aoSalvar={() => salvarPDF(vendo.id)}
          fechar={() => setVendo(null)}
        />
      )}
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
