import { Ban, Eye, FileCode2, FileDown, Send } from 'lucide-react'
import { useCallback, useEffect, useState } from 'react'
import { toast } from 'sonner'

import { SeloCor } from '@/components/Cor'
import { DialogEnviarTomador } from '@/components/DialogEnviarTomador'
import { VisualizadorPDF } from '@/components/VisualizadorPDF'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Label } from '@/components/ui/label'
import { Skeleton } from '@/components/ui/skeleton'
import { api, type aplicacao } from '@/lib/backend'
import { useEventosDaFila } from '@/lib/eventos'

// Uma nota emitida: dados, linha do tempo, PDF, XML e cancelamento.
export function DetalheNota({ notaID }: { notaID: number }) {
  const [d, setD] = useState<aplicacao.DetalheNota | null>(null)
  const [cancelando, setCancelando] = useState(false)
  const [vendo, setVendo] = useState(false)
  const [enviandoTomador, setEnviandoTomador] = useState(false)
  const carregarPDF = useCallback(() => api.VerPDF(notaID), [notaID])

  const carregar = useCallback(() => {
    api
      .DetalheDaNota(notaID)
      .then(setD)
      .catch((e) => toast.error(String(e)))
  }, [notaID])
  useEffect(carregar, [carregar])
  useEventosDaFila(carregar)

  async function salvar(tipo: 'pdf' | 'xml') {
    const r = tipo === 'pdf' ? await api.SalvarPDF(notaID) : await api.SalvarXML(notaID)
    if (r.erro) toast.error(r.erro)
    else if (r.ok) toast.success('Arquivo salvo')
  }

  if (!d) {
    return (
      <div className="mx-auto grid w-full max-w-4xl gap-3 p-6">
        <Skeleton className="h-8 w-72" />
        <Skeleton className="h-64 w-full" />
      </div>
    )
  }

  return (
    <div className="mx-auto grid w-full max-w-4xl gap-4 p-6">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <div className="flex items-center gap-2">
            <h1 className="text-xl font-semibold">Nota nº {d.numero}</h1>
            <SeloCor cor={d.cor}>{d.situacao}</SeloCor>
          </div>
          <p className="text-muted-foreground text-sm">
            {d.valor} · emitida em {d.emitidaEm} · {d.ambiente.rotulo}
          </p>
        </div>
        <div className="flex flex-wrap gap-2">
          <Button onClick={() => setVendo(true)}>
            <Eye /> Ver PDF
          </Button>
          <Button variant="outline" onClick={() => salvar('pdf')}>
            <FileDown /> Salvar PDF
          </Button>
          <Button variant="outline" onClick={() => salvar('xml')} disabled={!d.temXml}>
            <FileCode2 /> XML
          </Button>
          {d.podeEnviarTomador && (
            <Button variant="outline" onClick={() => setEnviandoTomador(true)}>
              <Send /> Enviar ao tomador
            </Button>
          )}
          {d.podeCancelar && (
            <Button variant="destructive" onClick={() => setCancelando(true)}>
              <Ban /> Cancelar nota
            </Button>
          )}
        </div>
      </div>

      {d.cancelamento && (
        <Alert variant={d.cancelamento.cor === 'vermelho' ? 'destructive' : 'default'}>
          <AlertTitle>{d.cancelamento.estado}</AlertTitle>
          <AlertDescription>
            <span>
              {d.cancelamento.motivo} · {d.cancelamento.origem} · “{d.cancelamento.justificativa}”
            </span>
            {d.cancelamento.mensagem && <span className="block text-xs">{d.cancelamento.mensagem}</span>}
          </AlertDescription>
        </Alert>
      )}

      <div className="grid gap-x-6 gap-y-3 rounded-lg border p-4 text-sm sm:grid-cols-2">
        <Info rotulo="Chave de acesso" valor={d.chaveAcesso} largo />
        <Info rotulo="Prestador" valor={`${d.cliente} · ${d.cnpj}`} />
        <Info rotulo="Série e número da DPS" valor={`${d.serie} / ${d.numero}`} />
        <Info rotulo="Tomador" valor={d.tomador} />
        <Info rotulo="E-mail do tomador" valor={d.tomadorEmail || '—'} />
        <Info rotulo="Data do serviço" valor={d.dataServico} />
        <Info rotulo="Serviço" valor={d.servico} />
        <Info rotulo="Descrição" valor={d.descricao} largo />
      </div>

      <div className="grid gap-2">
        <h2 className="text-sm font-medium">Linha do tempo</h2>
        <ol className="border-muted grid gap-3 border-l-2 pl-4">
          {d.linhaDoTempo.map((p, i) => (
            <li key={i} className="text-sm">
              <span className="text-muted-foreground mr-2 tabular-nums">{p.quando}</span>
              {p.texto}
              {p.detalhe && <span className="text-muted-foreground block text-xs">{p.detalhe}</span>}
            </li>
          ))}
        </ol>
      </div>

      {vendo && <VisualizadorPDF titulo={`Nota nº ${d.numero}`} carregar={carregarPDF} aoSalvar={() => salvar('pdf')} fechar={() => setVendo(false)} />}

      {enviandoTomador && (
        <DialogEnviarTomador notaId={d.notaId} numero={d.numero} emailInicial={d.tomadorEmail} fechar={() => setEnviandoTomador(false)} />
      )}
      {cancelando && (
        <DialogCancelar
          d={d}
          fechar={() => setCancelando(false)}
          aoCancelar={() => {
            setCancelando(false)
            carregar()
          }}
        />
      )}
    </div>
  )
}

function Info({ rotulo, valor, largo }: { rotulo: string; valor: string; largo?: boolean }) {
  return (
    <div className={largo ? 'sm:col-span-2' : undefined}>
      <div className="text-muted-foreground text-xs">{rotulo}</div>
      <div className="wrap-break-word">{valor}</div>
    </div>
  )
}

function DialogCancelar({ d, fechar, aoCancelar }: { d: aplicacao.DetalheNota; fechar: () => void; aoCancelar: () => void }) {
  const [motivo, setMotivo] = useState('')
  const [justificativa, setJustificativa] = useState('')
  const [origem, setOrigem] = useState('')
  const [leuAvisos, setLeuAvisos] = useState(false)
  const [erros, setErros] = useState<Record<string, string>>({})
  const [enviando, setEnviando] = useState(false)
  // O aviso de um campo some assim que ele é mexido.
  const limpar = (campo: string) => setErros(({ [campo]: _, ...resto }) => resto)

  async function cancelar() {
    setEnviando(true)
    try {
      const r = await api.CancelarNotaConfirmando(d.notaId, motivo, justificativa, origem, leuAvisos)
      setErros(r.erros ?? {})
      if (r.erro) toast.error(r.erro, { duration: 10_000 })
      if (r.ok) {
        toast.success(r.mensagem)
        aoCancelar()
      }
    } finally {
      setEnviando(false)
    }
  }

  return (
    <Dialog open onOpenChange={(a) => !a && fechar()}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>Cancelar a nota nº {d.numero}</DialogTitle>
          <DialogDescription>
            {d.valor} · {d.tomador}. O cancelamento vai para o Sistema Nacional e não pode ser desfeito. O prazo é definido pelo município.
          </DialogDescription>
        </DialogHeader>
        <div className="grid gap-3">
          {d.avisosCancelar.length > 0 && (
            <div className="grid gap-2 rounded-md border border-amber-500/40 bg-amber-500/10 p-3 text-sm">
              <ul className="grid list-disc gap-1 pl-4">
                {d.avisosCancelar.map((a) => (
                  <li key={a}>{a}</li>
                ))}
              </ul>
              <label className="flex items-center gap-2 font-medium">
                <input type="checkbox" checked={leuAvisos} onChange={(e) => (setLeuAvisos(e.target.checked), limpar('avisos'))} />
                Li os avisos e quero cancelar mesmo assim
              </label>
              {erros.avisos && <p className="text-destructive text-xs">{erros.avisos}</p>}
            </div>
          )}
          <div className="grid gap-1.5">
            <Label htmlFor="motivo">Motivo</Label>
            <select
              id="motivo"
              className="border-input h-7 rounded-md border bg-background px-2 text-[13px] shadow-xs"
              value={motivo}
              onChange={(e) => (setMotivo(e.target.value), limpar('motivo'))}
            >
              <option value="">Escolha…</option>
              {d.motivos.map((m) => (
                <option key={m.valor} value={m.valor}>
                  {m.rotulo}
                </option>
              ))}
            </select>
            {erros.motivo && <p className="text-destructive text-xs">{erros.motivo}</p>}
          </div>
          <div className="grid gap-1.5">
            <Label htmlFor="justificativa">Justificativa</Label>
            <textarea
              id="justificativa"
              className="border-input min-h-20 rounded-md border bg-transparent p-2 text-sm"
              value={justificativa}
              onChange={(e) => (setJustificativa(e.target.value), limpar('justificativa'))}
              placeholder="Ex.: valor digitado errado; a nota correta será emitida em seguida"
            />
            {erros.justificativa && <p className="text-destructive text-xs">{erros.justificativa}</p>}
          </div>
          <div className="grid gap-1.5">
            <Label>Quem originou</Label>
            {d.origens.map((o) => (
              <label key={o.valor} className="flex items-center gap-2 text-sm">
                <input type="radio" name="origem" value={o.valor} checked={origem === o.valor} onChange={() => (setOrigem(o.valor), limpar('origem'))} />
                {o.rotulo}
              </label>
            ))}
            {erros.origem && <p className="text-destructive text-xs">{erros.origem}</p>}
          </div>
        </div>
        <DialogFooter>
          <Button variant="outline" onClick={fechar}>
            Voltar
          </Button>
          <Button variant="destructive" onClick={cancelar} disabled={enviando}>
            {enviando ? 'Cancelando…' : 'Cancelar a nota'}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
