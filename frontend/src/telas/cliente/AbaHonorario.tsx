import { Info, Save, Trash2 } from 'lucide-react'
import { useCallback, useEffect, useState } from 'react'
import { toast } from 'sonner'

import { SeloCor } from '@/components/Cor'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Label } from '@/components/ui/label'
import { Skeleton } from '@/components/ui/skeleton'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { completarDinheiro, mascaraDinheiro } from '@/lib/mascaras'
import { api, type aplicacao } from '@/lib/backend'

// Aba Honorário do cadastro: plano por faixa (com vigência) e o que o cliente pagou mês a mês.
export function AbaHonorario({ clienteID }: { clienteID: number }) {
  const [tela, setTela] = useState<aplicacao.TelaHonorarioCliente | null>(null)
  const [form, setForm] = useState<aplicacao.PlanoForm | null>(null)
  const [erros, setErros] = useState<Record<string, string>>({})
  const [salvando, setSalvando] = useState(false)
  const [notas, setNotas] = useState(30)
  const [simulacao, setSimulacao] = useState<aplicacao.SimulacaoPlano | null>(null)

  const carregar = useCallback(() => {
    api
      .HonorarioDoCliente(clienteID)
      .then((t) => {
        setTela(t)
        setForm(t.form)
        setNotas(t.notasTipicas)
      })
      .catch((e) => toast.error(String(e)))
  }, [clienteID])
  useEffect(carregar, [carregar])

  // Simulação ao vivo (a conta é do backend), com uma pequena espera enquanto digita.
  useEffect(() => {
    if (!form) return
    const t = setTimeout(() => {
      api
        .SimularPlano(form, notas)
        .then(setSimulacao)
        .catch(() => {})
    }, 150)
    return () => clearTimeout(t)
  }, [form, notas])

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

  const comFaixas = form.limite !== '0' && form.limite !== ''

  return (
    <div className="grid gap-5">
      {tela.mesAtual && <p className="text-sm">{tela.mesAtual}</p>}
      {tela.aviso && (
        <p className="text-muted-foreground flex items-center gap-1.5 text-sm">
          <Info className="size-4" /> {tela.aviso}
        </p>
      )}

      <div className="grid gap-5 lg:grid-cols-[1fr_20rem]">
        <div className="grid content-start gap-4">
          <h3 className="text-sm font-medium">Como você cobra este cliente</h3>
          <Frase>
            Cobrar
            <Dinheiro valor={form.valorAte} aoMudar={(v) => mudar('valorAte', v)} invalido={!!erros.valorAte} rotulo="Valor por nota" />
            por nota emitida.
          </Frase>
          {erros.valorAte && <p className="text-destructive -mt-2 text-xs">{erros.valorAte}</p>}

          <label className="flex items-center gap-2 text-sm">
            <Checkbox
              checked={comFaixas}
              onCheckedChange={(v) => {
                if (v === true) setForm({ ...form, limite: '30', valorAcima: form.valorAcima && form.valorAcima !== '0,00' ? form.valorAcima : form.valorAte })
                else setForm({ ...form, limite: '0', valorAcima: form.valorAte })
              }}
            />
            Valor diferente quando o cliente emite muitas notas no mês
          </label>

          {comFaixas && (
            <div className="grid gap-3 rounded-md border p-3">
              <Frase>
                Até
                <input
                  aria-label="Limite da primeira faixa"
                  className="border-input w-16 rounded-md border bg-transparent px-2 py-1 text-center tabular-nums"
                  value={form.limite}
                  onChange={(e) => mudar('limite', e.target.value.replace(/\D/g, ''))}
                />
                notas no mês, o valor acima. A partir da {Number(form.limite || 0) + 1}ª nota:
                <Dinheiro valor={form.valorAcima} aoMudar={(v) => mudar('valorAcima', v)} invalido={!!erros.valorAcima} rotulo="Valor por nota acima do limite" />
                por nota.
              </Frase>
              <input
                type="range"
                min={1}
                max={200}
                value={Math.min(200, Number(form.limite) || 1)}
                onChange={(e) => mudar('limite', e.target.value)}
                aria-label="Arraste para mudar o limite"
                className="accent-sky-600"
              />
              {erros.limite && <p className="text-destructive text-xs">{erros.limite}</p>}
              <BarraFaixas limite={Number(form.limite) || 0} notas={notas} valorAte={form.valorAte} valorAcima={form.valorAcima} />
            </div>
          )}

          <details className="group rounded-md border p-3" open={!!(form.mensalidade && form.mensalidade !== '0,00') || !!(form.minimo && form.minimo !== '0,00')}>
            <summary className="cursor-pointer text-sm font-medium select-none">Mensalidade, valor mínimo e canceladas (opcional)</summary>
            <div className="mt-3 grid gap-3">
              <Frase>
                Somar uma mensalidade fixa de
                <Dinheiro valor={form.mensalidade} aoMudar={(v) => mudar('mensalidade', v)} invalido={!!erros.mensalidade} rotulo="Mensalidade fixa" />
                por mês.
              </Frase>
              <Frase>
                Nunca cobrar menos que
                <Dinheiro valor={form.minimo} aoMudar={(v) => mudar('minimo', v)} invalido={!!erros.minimo} rotulo="Valor mínimo no mês" />
                no mês.
              </Frase>
              <label className="flex items-center gap-2 text-sm">
                <Checkbox checked={form.canceladasContam} onCheckedChange={(v) => mudar('canceladasContam', v === true)} />
                Nota cancelada a pedido do cliente também é cobrada (erro do escritório nunca é)
              </label>
            </div>
          </details>

          <div className="flex flex-wrap items-end justify-between gap-3">
            <div className="grid gap-1.5">
              <Label htmlFor="vigencia">Vale a partir de</Label>
              <select id="vigencia" className="border-input h-9 rounded-md border bg-transparent px-2 text-sm" value={form.vigencia} onChange={(e) => mudar('vigencia', e.target.value)}>
                {tela.vigencias.map((o) => (
                  <option key={o.valor} value={o.valor}>
                    {o.rotulo}
                  </option>
                ))}
              </select>
              {erros.vigencia ? <p className="text-destructive text-xs">{erros.vigencia}</p> : <p className="text-muted-foreground text-xs">meses já fechados não mudam</p>}
            </div>
            <Button onClick={salvar} disabled={salvando}>
              <Save /> {salvando ? 'Salvando…' : 'Salvar plano'}
            </Button>
          </div>
        </div>

        <Simulador notas={notas} aoMudarNotas={setNotas} simulacao={simulacao} />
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

function Frase({ children }: { children: React.ReactNode }) {
  return <p className="flex flex-wrap items-center gap-x-2 gap-y-1 text-sm leading-8">{children}</p>
}

function Dinheiro({ valor, aoMudar, invalido, rotulo }: { valor: string; aoMudar: (v: string) => void; invalido: boolean; rotulo: string }) {
  return (
    <span className="relative inline-flex items-center">
      <span className="text-muted-foreground pointer-events-none absolute left-2 text-sm">R$</span>
      <input
        aria-label={rotulo}
        aria-invalid={invalido || undefined}
        className="border-input aria-invalid:border-destructive w-28 rounded-md border bg-transparent py-1 pr-2 pl-8 text-right tabular-nums"
        value={valor}
        placeholder="0,00"
        inputMode="decimal"
        onChange={(e) => aoMudar(mascaraDinheiro(e.target.value, valor))}
        onBlur={() => valor && completarDinheiro(valor) !== valor && aoMudar(completarDinheiro(valor))}
      />
    </span>
  )
}

// Barra das faixas: até o limite numa cor, depois em outra, e onde cai o mês simulado.
function BarraFaixas({ limite, notas, valorAte, valorAcima }: { limite: number; notas: number; valorAte: string; valorAcima: string }) {
  const fim = Math.max(limite * 2, notas + 5, 10)
  const corte = (limite / fim) * 100
  const marca = Math.min(100, (notas / fim) * 100)
  return (
    <div className="grid gap-1.5" aria-hidden>
      <div className="relative h-7 overflow-hidden rounded-md text-[11px] font-medium">
        <div className="absolute inset-y-0 left-0 flex items-center justify-center bg-sky-200 text-sky-900" style={{ width: `${corte}%` }}>
          {corte > 18 && `R$ ${valorAte || '0,00'} cada`}
        </div>
        <div className="absolute inset-y-0 right-0 flex items-center justify-center bg-amber-200 text-amber-900" style={{ width: `${100 - corte}%` }}>
          {100 - corte > 18 && `R$ ${valorAcima || '0,00'} cada`}
        </div>
        <div className="absolute inset-y-0 w-0.5 bg-black/70" style={{ left: `${marca}%` }} />
      </div>
      <div className="text-muted-foreground relative h-4 text-xs">
        <span className="absolute left-0">1ª nota</span>
        <span className="absolute -translate-x-1/2 whitespace-nowrap" style={{ left: `${Math.min(85, Math.max(15, corte))}%` }}>
          {limite}ª | {limite + 1}ª
        </span>
        <span className="absolute right-0">{fim}+</span>
      </div>
    </div>
  )
}

// Simulador: "se emitir N notas no mês, o honorário fica…".
function Simulador({ notas, aoMudarNotas, simulacao }: { notas: number; aoMudarNotas: (n: number) => void; simulacao: aplicacao.SimulacaoPlano | null }) {
  return (
    <div className="bg-muted/40 grid content-start gap-3 rounded-lg border p-4">
      <h3 className="text-sm font-medium">Simulação</h3>
      <label className="grid gap-2 text-sm">
        <span>
          Se o cliente emitir <strong className="tabular-nums">{notas}</strong> {notas === 1 ? 'nota' : 'notas'} no mês:
        </span>
        <input type="range" min={0} max={200} value={notas} onChange={(e) => aoMudarNotas(Number(e.target.value))} className="accent-sky-600" />
      </label>
      {simulacao?.ok ? (
        <>
          <ul className="grid gap-1 text-sm">
            {simulacao.linhas.map((l) => (
              <li key={l.descricao} className="flex justify-between gap-2">
                <span className="text-muted-foreground">{l.descricao}</span>
                <span className="tabular-nums">{l.valor}</span>
              </li>
            ))}
          </ul>
          <div className="flex items-baseline justify-between border-t pt-2">
            <span className="text-sm">Honorário do mês</span>
            <span className="text-xl font-semibold tabular-nums">{simulacao.total}</span>
          </div>
          {simulacao.porNota && <p className="text-muted-foreground text-xs">{simulacao.porNota}</p>}
          {simulacao.frase && <p className="text-xs">{simulacao.frase}</p>}
        </>
      ) : (
        <p className="text-muted-foreground text-sm">Preencha o valor por nota para ver a conta.</p>
      )}
    </div>
  )
}
