import { Info, Save, Trash2 } from 'lucide-react'
import { useCallback, useEffect, useState } from 'react'
import { toast } from 'sonner'

import { Campo } from '@/components/Campo'
import { SeloCor } from '@/components/Cor'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Label } from '@/components/ui/label'
import { Skeleton } from '@/components/ui/skeleton'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { api, type aplicacao } from '@/lib/backend'

// Aba Honorário do cadastro: plano por faixa (com vigência) e o que o cliente pagou mês a mês.
export function AbaHonorario({ clienteID }: { clienteID: number }) {
  const [tela, setTela] = useState<aplicacao.TelaHonorarioCliente | null>(null)
  const [form, setForm] = useState<aplicacao.PlanoForm | null>(null)
  const [erros, setErros] = useState<Record<string, string>>({})
  const [salvando, setSalvando] = useState(false)

  const carregar = useCallback(() => {
    api
      .HonorarioDoCliente(clienteID)
      .then((t) => {
        setTela(t)
        setForm(t.form)
      })
      .catch((e) => toast.error(String(e)))
  }, [clienteID])
  useEffect(carregar, [carregar])

  if (!tela || !form) return <Skeleton className="h-64 w-full" />

  const mudar = (campo: keyof aplicacao.PlanoForm, valor: string | boolean) => {
    setForm({ ...form, [campo]: valor } as aplicacao.PlanoForm)
    setErros(({ [campo]: _, ...resto }) => resto)
  }

  async function salvar() {
    if (!form) return
    setSalvando(true)
    try {
      const r = await api.SalvarPlano(clienteID, form)
      setErros(r.erros ?? {})
      if (r.erro) toast.error(r.erro)
      if (r.ok) {
        toast.success('Plano salvo')
        carregar()
      }
    } finally {
      setSalvando(false)
    }
  }

  async function remover(vigencia: string) {
    const r = await api.RemoverPlano(clienteID, vigencia)
    if (r.erro) toast.error(r.erro)
    else carregar()
  }

  return (
    <div className="grid gap-5">
      {tela.mesAtual && <p className="text-sm">{tela.mesAtual}</p>}
      {tela.aviso && (
        <p className="text-muted-foreground flex items-center gap-1.5 text-sm">
          <Info className="size-4" /> {tela.aviso}
        </p>
      )}

      <div className="grid gap-4 sm:grid-cols-3">
        <Campo id="valorAte" rotulo="Valor por nota até o limite (X)" valor={form.valorAte} aoMudar={(v) => mudar('valorAte', v)} erro={erros.valorAte} placeholder="5,00" />
        <Campo id="limite" rotulo="Limite da primeira faixa (Y)" valor={form.limite} aoMudar={(v) => mudar('limite', v)} erro={erros.limite} dica="notas no mês" />
        <Campo id="valorAcima" rotulo="Valor por nota acima do limite (Z)" valor={form.valorAcima} aoMudar={(v) => mudar('valorAcima', v)} erro={erros.valorAcima} placeholder="3,00" />
        <Campo id="mensalidade" rotulo="Mensalidade fixa" valor={form.mensalidade} aoMudar={(v) => mudar('mensalidade', v)} erro={erros.mensalidade} dica="opcional, somada ao cálculo" />
        <Campo id="minimo" rotulo="Valor mínimo no mês" valor={form.minimo} aoMudar={(v) => mudar('minimo', v)} erro={erros.minimo} dica="opcional, para mês com poucas notas" />
        <div className="grid content-start gap-1.5">
          <Label htmlFor="vigencia">Vale a partir de</Label>
          <select id="vigencia" className="border-input h-9 rounded-md border bg-transparent px-2 text-sm" value={form.vigencia} onChange={(e) => mudar('vigencia', e.target.value)}>
            {tela.vigencias.map((o) => (
              <option key={o.valor} value={o.valor}>
                {o.rotulo}
              </option>
            ))}
          </select>
          {erros.vigencia ? <p className="text-destructive text-xs">{erros.vigencia}</p> : <p className="text-muted-foreground text-xs">reajuste não altera meses fechados</p>}
        </div>
      </div>
      <div className="flex flex-wrap items-center justify-between gap-3">
        <label className="flex items-center gap-2 text-sm">
          <Checkbox checked={form.canceladasContam} onCheckedChange={(v) => mudar('canceladasContam', v === true)} />
          Notas canceladas a pedido do cliente contam (erro do escritório nunca conta)
        </label>
        <Button onClick={salvar} disabled={salvando}>
          <Save /> {salvando ? 'Salvando…' : 'Salvar plano'}
        </Button>
      </div>

      {tela.planos.length > 0 && (
        <div className="grid gap-2">
          <h3 className="text-sm font-medium">Planos</h3>
          <ul className="grid gap-1.5 text-sm">
            {tela.planos.map((p) => (
              <li key={p.vigencia} className="flex items-center gap-2">
                <span className="w-44 shrink-0 tabular-nums">{p.rotulo}</span>
                <span className="text-muted-foreground flex-1">{p.descricao}</span>
                {p.vigente && <Badge variant="secondary">vigente</Badge>}
                {p.podeRemover && (
                  <Button size="icon" variant="ghost" aria-label={`Remover plano ${p.rotulo}`} onClick={() => remover(p.vigencia)}>
                    <Trash2 />
                  </Button>
                )}
              </li>
            ))}
          </ul>
        </div>
      )}

      <div className="grid gap-2">
        <h3 className="text-sm font-medium">Meses fechados</h3>
        <div className="rounded-lg border">
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>Mês</TableHead>
                <TableHead className="text-right">Notas</TableHead>
                <TableHead className="text-right">Honorário</TableHead>
                <TableHead>Status</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {tela.historico.length === 0 && (
                <TableRow>
                  <TableCell colSpan={4} className="text-muted-foreground py-6 text-center">
                    Nenhum mês fechado ainda.
                  </TableCell>
                </TableRow>
              )}
              {tela.historico.map((m) => (
                <TableRow key={m.mes}>
                  <TableCell>{m.rotulo}</TableCell>
                  <TableCell className="text-right tabular-nums">{m.notas}</TableCell>
                  <TableCell className="text-right tabular-nums">{m.total}</TableCell>
                  <TableCell>
                    <SeloCor cor={m.cor}>{m.statusTexto}</SeloCor>
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </div>
      </div>
    </div>
  )
}
