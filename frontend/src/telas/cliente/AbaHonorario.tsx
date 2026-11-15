import { Info, Trash2 } from 'lucide-react'
import { useCallback, useEffect, useState } from 'react'
import { toast } from 'sonner'

import { SeloCor } from '@/components/Cor'
import { EditorPlano } from '@/components/EditorPlano'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { api, type aplicacao } from '@/lib/backend'

// Aba Honorário do cadastro: segue o plano padrão ou tem plano próprio (com vigência), e o que pagou mês a mês.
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

      <div className="grid gap-2 rounded-md border p-3 text-sm">
        <label className="flex items-start gap-2">
          <input type="radio" name={`modo-${clienteID}`} className="mt-1" checked={form.usaPadrao} onChange={() => setForm({ ...form, usaPadrao: true })} />
          <span>
            Seguir o plano padrão do escritório
            <span className="text-muted-foreground block text-xs">{tela.padraoFrase || 'O plano padrão ainda não foi definido (tela Honorários).'}</span>
          </span>
        </label>
        <label className="flex items-start gap-2">
          <input type="radio" name={`modo-${clienteID}`} className="mt-1" checked={!form.usaPadrao} onChange={() => setForm({ ...form, usaPadrao: false })} />
          <span>
            Plano próprio para este cliente
            <span className="text-muted-foreground block text-xs">Substitui o padrão só para ele.</span>
          </span>
        </label>
      </div>

      <EditorPlano
        titulo="Como você cobra este cliente"
        form={form}
        setForm={setForm}
        erros={erros}
        setErros={setErros}
        vigencias={tela.vigencias}
        notasIniciais={tela.notasTipicas}
        salvando={salvando}
        aoSalvar={salvar}
        somenteVigencia={form.usaPadrao}
      />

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
