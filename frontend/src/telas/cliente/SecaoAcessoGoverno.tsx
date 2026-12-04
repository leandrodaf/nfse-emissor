import { FlaskConical, Landmark } from 'lucide-react'
import { useState } from 'react'
import { toast } from 'sonner'

import { SeloCertificado } from '@/components/SeloCertificado'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { api, type aplicacao } from '@/lib/backend'

type Props = {
  clienteID: number
  tela: aplicacao.TelaAcessoGoverno
  aoMudar: () => void
}

// "Como acessar o governo": certificado do próprio cliente ou procuração para
// o escritório. As opções, os avisos e o que é permitido vêm do backend.
export function SecaoAcessoGoverno({ clienteID, tela, aoMudar }: Props) {
  const [form, setForm] = useState<aplicacao.AcessoGovernoForm>(tela.form)
  const [erros, setErros] = useState<Record<string, string>>({})
  const [salvando, setSalvando] = useState(false)
  const mudou = form.modo !== tela.form.modo || form.emitirPorProcuracao !== tela.form.emitirPorProcuracao

  async function salvar() {
    setSalvando(true)
    try {
      const r = await api.SalvarAcessoAoGoverno(clienteID, form)
      setErros(r.erros ?? {})
      if (r.erro) toast.error(r.erro)
      if (r.ok) {
        toast.success('Acesso ao governo salvo')
        aoMudar()
      }
    } finally {
      setSalvando(false)
    }
  }

  const procuracao = form.modo === 'procuracao'
  return (
    <div className="grid gap-3 rounded-lg border p-4 text-sm">
      <h3 className="flex items-center gap-2 font-medium">
        <Landmark className="size-4" /> Como acessar o governo
      </h3>
      <div className="grid gap-2">
        {tela.modos.map((m) => (
          <label key={m.valor} className="flex items-center gap-2">
            <input
              type="radio"
              name={`modo-acesso-${clienteID}`}
              checked={form.modo === m.valor}
              onChange={() => setForm({ ...form, modo: m.valor, emitirPorProcuracao: m.valor === 'procuracao' && form.emitirPorProcuracao } as aplicacao.AcessoGovernoForm)}
            />
            {m.rotulo}
          </label>
        ))}
        {erros.modo && <p className="text-destructive text-xs">{erros.modo}</p>}
      </div>
      <p className="text-muted-foreground text-xs">{tela.ajuda}</p>
      {procuracao && tela.escritorio && (
        <div className="text-muted-foreground flex flex-wrap items-center gap-2 text-xs">
          <span>
            Certificado do escritório: {tela.escritorio.titular} ({tela.escritorio.tipo} {tela.escritorio.documento})
          </span>
          <SeloCertificado selo={tela.escritorio.selo} />
        </div>
      )}
      {procuracao && (
        <label className="flex items-start gap-2">
          <input
            type="checkbox"
            className="mt-0.5"
            checked={form.emitirPorProcuracao}
            onChange={(e) => setForm({ ...form, emitirPorProcuracao: e.target.checked } as aplicacao.AcessoGovernoForm)}
          />
          <span>
            Emitir e cancelar também pela procuração
            <span className="mt-0.5 flex items-start gap-1 text-xs text-amber-700 dark:text-amber-400">
              <FlaskConical className="mt-0.5 size-3 shrink-0" /> {tela.emitir}
            </span>
            {erros.emitirPorProcuracao && <span className="text-destructive block text-xs">{erros.emitirPorProcuracao}</span>}
          </span>
        </label>
      )}
      {tela.aviso && (
        <Alert>
          <AlertDescription>{tela.aviso}</AlertDescription>
        </Alert>
      )}
      <div>
        <Button size="sm" onClick={salvar} disabled={salvando || !mudou}>
          {salvando ? 'Salvando…' : 'Salvar acesso'}
        </Button>
      </div>
    </div>
  )
}
