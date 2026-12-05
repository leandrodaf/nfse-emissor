import { CalendarCheck, Eye, FileDown, Info, SlidersHorizontal } from 'lucide-react'
import { useCallback, useEffect, useState } from 'react'
import { toast } from 'sonner'

import { SeloCor } from '@/components/Cor'
import { EditorPlano } from '@/components/EditorPlano'
import { VisualizadorPDF } from '@/components/VisualizadorPDF'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Skeleton } from '@/components/ui/skeleton'
import { Table, TableBody, TableCell, TableFooter, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { api, type aplicacao } from '@/lib/backend'
import { useEventosDaFila } from '@/lib/eventos'
import type { Navegar } from '@/lib/navegacao'

// Tela 6: honorário de cada cliente no mês, fechamento e cobrança.
export function Honorarios({ navegar }: { navegar: Navegar }) {
  const [mes, setMes] = useState('')
  const [tela, setTela] = useState<aplicacao.TelaHonorarios | null>(null)
  const [confirmando, setConfirmando] = useState(false)
  const [fechando, setFechando] = useState(false)
  const [vendo, setVendo] = useState<aplicacao.LinhaHonorario | null>(null)
  const [editandoPadrao, setEditandoPadrao] = useState(false)
  const carregarDemonstrativo = useCallback(() => api.VerDemonstrativo(vendo?.clienteId ?? 0, tela?.mes ?? ''), [vendo, tela?.mes])

  const carregar = useCallback(() => {
    api
      .Honorarios(mes)
      .then(setTela)
      .catch((e) => toast.error(String(e)))
  }, [mes])
  useEffect(carregar, [carregar])
  useEventosDaFila(carregar)

  async function fechar() {
    if (!tela) return
    setFechando(true)
    try {
      const r = await api.FecharMes(tela.mes)
      if (r.erro) toast.error(r.erro)
      if (r.ok) toast.success(r.mensagem)
      for (const a of r.avisos ?? []) toast.warning(a, { duration: 15_000 })
      setConfirmando(false)
      carregar()
    } finally {
      setFechando(false)
    }
  }

  async function status(l: aplicacao.LinhaHonorario, valor: string) {
    if (!tela) return
    const r = await api.MudarStatusHonorario(l.clienteId, tela.mes, valor)
    if (r.erro) toast.error(r.erro)
    carregar()
  }

  async function demonstrativo(l: aplicacao.LinhaHonorario) {
    if (!tela) return
    const r = await api.SalvarDemonstrativo(l.clienteId, tela.mes)
    if (r.erro) toast.error(r.erro)
    else if (r.ok) toast.success('Demonstrativo salvo')
  }

  if (!tela) {
    return (
      <div className="mx-auto grid w-full max-w-7xl gap-3 p-6">
        <Skeleton className="h-8 w-72" />
        <Skeleton className="h-64 w-full" />
      </div>
    )
  }

  return (
    <div className="mx-auto grid w-full max-w-7xl gap-4 p-6">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <h1 className="text-xl font-semibold">Honorários</h1>
          <p className="text-muted-foreground text-sm">Contagem das notas de cada cliente no mês e o honorário pela tabela do cliente.</p>
        </div>
        <div className="flex items-center gap-2">
          <select
            className="border-input h-7 rounded-md border bg-background px-2 text-[13px] shadow-xs"
            value={tela.mes}
            onChange={(e) => setMes(e.target.value)}
            aria-label="Mês"
          >
            {tela.meses.map((o) => (
              <option key={o.valor} value={o.valor}>
                {o.rotulo}
              </option>
            ))}
          </select>
          <Button onClick={() => setConfirmando(true)} disabled={!tela.podeFechar} title={tela.porQueNaoFecha || undefined}>
            <CalendarCheck /> Fechar mês
          </Button>
        </div>
      </div>

      <div className="flex flex-wrap items-center justify-between gap-2 rounded-md border px-3 py-2 text-sm">
        <span>
          <span className="font-medium">Plano padrão do escritório: </span>
          <span className="text-muted-foreground">{tela.padraoFrase || 'ainda não definido — sem ele, só os clientes com plano próprio têm honorário.'}</span>
        </span>
        <Button size="sm" variant="outline" onClick={() => setEditandoPadrao(true)}>
          <SlidersHorizontal /> {tela.padraoFrase ? 'Editar plano padrão' : 'Definir plano padrão'}
        </Button>
      </div>

      {tela.regra && <p className="text-muted-foreground -mt-2 text-xs">{tela.regra}</p>}

      {tela.lembrete && (
        <Alert>
          <Info />
          <AlertDescription className="flex flex-wrap items-center gap-2">
            {tela.lembrete}
            {tela.mes !== tela.meses[1]?.valor && (
              <Button size="sm" variant="link" className="h-auto p-0" onClick={() => setMes(tela.meses[1].valor)}>
                Ver {tela.meses[1].rotulo}
              </Button>
            )}
          </AlertDescription>
        </Alert>
      )}
      {!tela.podeFechar && tela.porQueNaoFecha && <p className="text-muted-foreground text-sm">{tela.porQueNaoFecha}</p>}

      <div className="rounded-lg border">
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>Cliente</TableHead>
              <TableHead className="text-right">Notas</TableHead>
              <TableHead className="text-right">Faixa 1</TableHead>
              <TableHead className="text-right">Faixa 2</TableHead>
              <TableHead className="text-right">Honorário</TableHead>
              <TableHead>Status</TableHead>
              <TableHead />
            </TableRow>
          </TableHeader>
          <TableBody>
            {tela.linhas.length === 0 && (
              <TableRow>
                <TableCell colSpan={7} className="text-muted-foreground py-10 text-center">
                  Nenhum cliente cadastrado.
                </TableCell>
              </TableRow>
            )}
            {tela.linhas.map((l) => (
              <TableRow key={l.clienteId}>
                <TableCell texto>
                  <button className="text-left hover:underline" onClick={() => navegar({ nome: 'cadastro', id: l.clienteId })}>
                    {l.cliente}
                  </button>
                  {l.detalhe && <span className="text-muted-foreground block text-xs">{l.detalhe}</span>}
                </TableCell>
                <TableCell className="text-right tabular-nums">{l.notas}</TableCell>
                <TableCell className="text-right tabular-nums">{l.semPlano ? '—' : l.faixa1}</TableCell>
                <TableCell className="text-right tabular-nums">{l.semPlano ? '—' : l.faixa2}</TableCell>
                <TableCell className="text-right font-medium tabular-nums">{l.honorario}</TableCell>
                <TableCell>
                  {l.fechado ? (
                    <select
                      className="border-input h-7 rounded-md border bg-background px-2 text-[13px] shadow-xs"
                      value={l.status}
                      onChange={(e) => status(l, e.target.value)}
                      aria-label={`Status de ${l.cliente}`}
                    >
                      {tela.status.map((o) => (
                        <option key={o.valor} value={o.valor}>
                          {o.rotulo}
                        </option>
                      ))}
                    </select>
                  ) : (
                    l.statusTexto && <SeloCor cor={l.cor}>{l.statusTexto}</SeloCor>
                  )}
                </TableCell>
                <TableCell className="text-right">
                  {!l.semPlano && (
                    <div className="flex justify-end gap-1">
                      <Button size="sm" variant="ghost" onClick={() => setVendo(l)}>
                        <Eye /> {l.fechado ? 'Demonstrativo' : 'Prévia'}
                      </Button>
                      <Button size="icon" variant="ghost" aria-label={`Salvar PDF de ${l.cliente}`} onClick={() => demonstrativo(l)}>
                        <FileDown />
                      </Button>
                    </div>
                  )}
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
          {tela.linhas.length > 0 && (
            <TableFooter>
              <TableRow>
                <TableCell colSpan={7} className="text-right text-sm">
                  Total {tela.total} · recebido {tela.recebido} · a receber {tela.aReceber}
                </TableCell>
              </TableRow>
            </TableFooter>
          )}
        </Table>
      </div>

      {vendo && (
        <VisualizadorPDF
          titulo={`Honorário de ${vendo.cliente} — ${tela.mesRotulo}`}
          carregar={carregarDemonstrativo}
          aoSalvar={() => demonstrativo(vendo)}
          fechar={() => setVendo(null)}
        />
      )}

      {editandoPadrao && (
        <DialogPlanoPadrao
          fechar={() => setEditandoPadrao(false)}
          aoSalvar={() => {
            setEditandoPadrao(false)
            carregar()
          }}
        />
      )}

      {confirmando && (
        <Dialog open onOpenChange={(a) => !a && setConfirmando(false)}>
          <DialogContent>
            <DialogHeader>
              <DialogTitle>Fechar {tela.mesRotulo}?</DialogTitle>
              <DialogDescription>
                Os números de cada cliente com plano ficam congelados e o demonstrativo fica pronto. Cancelamento feito depois entra como ajuste no mês
                seguinte.
              </DialogDescription>
            </DialogHeader>
            <DialogFooter>
              <Button variant="outline" onClick={() => setConfirmando(false)}>
                Voltar
              </Button>
              <Button onClick={fechar} disabled={fechando}>
                {fechando ? 'Fechando…' : 'Fechar o mês'}
              </Button>
            </DialogFooter>
          </DialogContent>
        </Dialog>
      )}
    </div>
  )
}

// Editor do plano padrão do escritório (vale para quem não tem plano próprio).
function DialogPlanoPadrao({ fechar, aoSalvar }: { fechar: () => void; aoSalvar: () => void }) {
  const [tela, setTela] = useState<aplicacao.TelaPlanoPadrao | null>(null)
  const [form, setForm] = useState<aplicacao.PlanoForm | null>(null)
  const [erros, setErros] = useState<Record<string, string>>({})
  const [salvando, setSalvando] = useState(false)

  useEffect(() => {
    api
      .PlanoPadrao()
      .then((t) => {
        setTela(t)
        setForm(t.form)
      })
      .catch((e) => toast.error(String(e)))
  }, [])

  async function salvar() {
    if (!form) return
    setSalvando(true)
    try {
      const r = await api.SalvarPlanoPadrao(form)
      setErros(r.erros ?? {})
      if (r.erro) toast.error(r.erro)
      if (r.ok) {
        toast.success('Plano padrão salvo')
        aoSalvar()
      }
    } finally {
      setSalvando(false)
    }
  }

  return (
    <Dialog open onOpenChange={(a) => !a && fechar()}>
      <DialogContent className="max-h-[92vh] overflow-auto sm:max-w-4xl">
        <DialogHeader>
          <DialogTitle>Plano padrão do escritório</DialogTitle>
          <DialogDescription>
            Vale para todo cliente sem plano próprio
            {tela ? ` (hoje: ${tela.clientes} ${tela.clientes === 1 ? 'cliente' : 'clientes'})` : ''}. Para um cliente específico, use a aba Honorário dele.
          </DialogDescription>
        </DialogHeader>
        {!tela || !form ? (
          <Skeleton className="h-64 w-full" />
        ) : (
          <EditorPlano
            titulo="Como o escritório cobra"
            form={form}
            setForm={setForm}
            erros={erros}
            setErros={setErros}
            vigencias={tela.vigencias}
            notasIniciais={tela.notasTipicas}
            salvando={salvando}
            aoSalvar={salvar}
          />
        )}
      </DialogContent>
    </Dialog>
  )
}
