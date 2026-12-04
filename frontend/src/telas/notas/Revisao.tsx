import { CircleAlert, CircleCheck, FilePlus2, Info, Send } from 'lucide-react'
import { useCallback, useEffect, useState } from 'react'
import { toast } from 'sonner'

import { fundoPorCor, SeloCor } from '@/components/Cor'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Skeleton } from '@/components/ui/skeleton'
import { api, type aplicacao } from '@/lib/backend'
import { cn, plural } from '@/lib/utils'

import { DialogCorrigirNota } from './DialogCorrigirNota'

type Props = {
  clienteID: number
  aoCorrigir: () => void
  aoEmitir: () => void
}

const rotuloSituacao: Record<string, string> = { pronta: 'Pronta', pendente: 'Responder', bloqueada: 'Bloqueada' }

// Tela 3: revisão do lote. Só notas verdes saem; perguntas são respondidas uma a uma.
export function Revisao({ clienteID, aoCorrigir, aoEmitir }: Props) {
  const [rev, setRev] = useState<aplicacao.TelaRevisao | null>(null)
  const [confirmando, setConfirmando] = useState(false)
  const [corrigindo, setCorrigindo] = useState<aplicacao.NotaLinha | null>(null)

  const carregar = useCallback(async () => setRev(await api.Revisao(clienteID)), [clienteID])
  useEffect(() => {
    carregar().catch((e) => toast.error(String(e)))
  }, [carregar])

  async function responder(notaID: number, chave: string) {
    const r = await api.ResponderPergunta(clienteID, notaID, chave)
    if (!r.ok) toast.error(r.erro ?? 'Não foi possível registrar')
    carregar()
  }

  if (!rev) {
    return (
      <div className="mx-auto grid w-full max-w-5xl gap-3 p-6">
        <Skeleton className="h-8 w-72" />
        <Skeleton className="h-64 w-full" />
      </div>
    )
  }

  return (
    <div className="mx-auto grid w-full max-w-5xl gap-4 p-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-xl font-semibold">Revisão</h1>
          <p className="text-muted-foreground text-sm">
            {plural(rev.quantidade, 'nota', 'notas')} · {rev.total} · {plural(rev.prontas, 'pronta', 'prontas')} · {rev.pendentes} para responder ·{' '}
            {plural(rev.bloqueadas, 'bloqueada', 'bloqueadas')}
          </p>
          {rev.competencia && <p className="text-muted-foreground text-xs">{rev.competencia}</p>}
          {rev.acumuladoAno && <p className="text-muted-foreground text-xs">{rev.acumuladoAno}</p>}
        </div>
        <Button onClick={() => setConfirmando(true)} disabled={rev.prontas === 0}>
          <Send /> Emitir {plural(rev.prontas, 'nota', 'notas')}
        </Button>
      </div>

      {rev.itens.length === 0 && (
        <div className="text-muted-foreground grid justify-items-center gap-3 rounded-lg border py-10 text-sm">
          Nenhuma nota em rascunho para revisar.
          <Button variant="outline" size="sm" onClick={aoCorrigir}>
            <FilePlus2 /> Lançar notas
          </Button>
        </div>
      )}

      <div className="grid gap-2">
        {rev.itens.map((it) => (
          <div key={it.nota.id} className={cn('grid gap-2 rounded-lg border p-3 text-sm', fundoPorCor[it.cor])}>
            <div
              className="-m-1 flex cursor-pointer flex-wrap items-center justify-between gap-2 rounded-md p-1 hover:bg-black/5 dark:hover:bg-white/5"
              title="Ver como vai sair e corrigir"
              onClick={() => setCorrigindo(it.nota)}
            >
              <div className="flex flex-wrap items-center gap-x-4 gap-y-1">
                <span className="tabular-nums">{it.nota.dataServico}</span>
                <span className="font-medium tabular-nums">{it.nota.valorExibicao}</span>
                <span>{it.nota.servico}</span>
                {it.nota.cotas && <span className="text-muted-foreground text-xs">{it.nota.cotas}</span>}
                {it.nota.recorrente && <span className="rounded-full bg-sky-500/15 px-2 py-0.5 text-[11px] text-sky-700 dark:text-sky-300">{it.nota.recorrente}</span>}
                <span className="text-muted-foreground">
                  {[it.nota.tomadorNome, it.nota.tomadorDoc].filter(Boolean).join(' · ') || 'sem tomador'}
                </span>
              </div>
              <SeloCor cor={it.cor}>{rotuloSituacao[it.situacao]}</SeloCor>
            </div>
            {it.bloqueios.map((b) => (
              <p key={b} className="text-destructive flex items-start gap-1.5">
                <CircleAlert className="mt-0.5 size-4 shrink-0" /> {b}
              </p>
            ))}
            {it.perguntas.map((p) => (
              <div key={p.chave} className="flex flex-wrap items-center justify-between gap-2">
                <p className="flex items-start gap-1.5">
                  {p.respondida ? <CircleCheck className="mt-0.5 size-4 shrink-0 text-emerald-600" /> : <CircleAlert className="mt-0.5 size-4 shrink-0 text-amber-600" />}
                  {p.texto}
                </p>
                {!p.respondida && (
                  <div className="flex gap-2">
                    <Button size="sm" variant="outline" onClick={() => setCorrigindo(it.nota)}>
                      Corrigir
                    </Button>
                    <Button size="sm" onClick={() => responder(it.nota.id, p.chave)}>
                      Sim, está certo
                    </Button>
                  </div>
                )}
              </div>
            ))}
            {it.avisos.map((a) => (
              <p key={a} className="text-muted-foreground flex items-start gap-1.5 text-xs">
                <Info className="mt-0.5 size-3.5 shrink-0" /> {a}
              </p>
            ))}
          </div>
        ))}
      </div>

      {corrigindo && (
        <DialogCorrigirNota
          clienteID={clienteID}
          nota={corrigindo}
          fechar={() => setCorrigindo(null)}
          aoSalvar={() => {
            setCorrigindo(null)
            carregar()
          }}
        />
      )}

      {confirmando && (
        <DialogConfirmar
          rev={rev}
          clienteID={clienteID}
          fechar={() => setConfirmando(false)}
          aoEmitir={() => {
            setConfirmando(false)
            aoEmitir()
          }}
        />
      )}
    </div>
  )
}

function DialogConfirmar({
  rev,
  clienteID,
  fechar,
  aoEmitir,
}: {
  rev: aplicacao.TelaRevisao
  clienteID: number
  fechar: () => void
  aoEmitir: () => void
}) {
  const [digitado, setDigitado] = useState('')
  const [enviando, setEnviando] = useState(false)

  async function emitir() {
    setEnviando(true) // o botão desativa no clique: nada de clique duplo
    try {
      const r = await api.Emitir(clienteID, Number(digitado) || 0)
      if (!r.ok) return toast.error(r.erro ?? 'Não foi possível emitir')
      toast.success(`${plural(r.enfileiradas, 'nota', 'notas')} na fila de envio`)
      aoEmitir()
    } finally {
      setEnviando(false)
    }
  }

  return (
    <Dialog open onOpenChange={(a) => !a && fechar()}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>Confirmar emissão</DialogTitle>
          <DialogDescription className="text-foreground text-base">{rev.confirmacao}</DialogDescription>
        </DialogHeader>
        {rev.exigeDigitar && (
          <div className="grid gap-1.5">
            <p className="text-sm">Isto vale em PRODUÇÃO. Digite a quantidade de notas para confirmar:</p>
            <Input value={digitado} onChange={(e) => setDigitado(e.target.value)} inputMode="numeric" autoFocus />
          </div>
        )}
        <DialogFooter>
          <Button variant="outline" onClick={fechar}>
            Cancelar
          </Button>
          <Button onClick={emitir} disabled={enviando}>
            {enviando ? 'Enviando…' : `Emitir ${plural(rev.prontas, 'nota', 'notas')}`}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
