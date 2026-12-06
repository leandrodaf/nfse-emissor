import { Info, Save } from 'lucide-react'
import { useCallback, useEffect, useState } from 'react'
import { toast } from 'sonner'

import { Campo } from '@/components/Campo'
import { DialogEmail } from '@/components/DialogEmail'
import { ListaEmails } from '@/components/ListaEmails'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Label } from '@/components/ui/label'
import { Skeleton } from '@/components/ui/skeleton'
import { api, type aplicacao } from '@/lib/backend'
import { useEventosDeEmail } from '@/lib/eventos'

// Aba E-mails do cliente: para quem e quando mandar os resumos, e o histórico dos e-mails.
export function AbaEmails({ clienteID }: { clienteID: number }) {
  const [tela, setTela] = useState<aplicacao.TelaEmailsCliente | null>(null)
  const [form, setForm] = useState<aplicacao.PreferenciasForm | null>(null)
  const [erros, setErros] = useState<Record<string, string>>({})
  const [aberto, setAberto] = useState<number | null>(null)

  const carregar = useCallback(() => {
    api
      .EmailsDoCliente(clienteID)
      .then((t) => {
        setTela(t)
        setForm((f) => f ?? t.form)
      })
      .catch((e) => toast.error(String(e)))
  }, [clienteID])
  useEffect(carregar, [carregar])
  useEventosDeEmail(carregar)

  if (!tela || !form) return <Skeleton className="h-64 w-full" />

  const mudar = (campo: keyof aplicacao.PreferenciasForm, valor: string | boolean) => {
    setForm({ ...form, [campo]: valor } as aplicacao.PreferenciasForm)
    setErros(({ [campo]: _, ...resto }) => resto)
  }

  async function salvar() {
    if (!form) return
    const r = await api.SalvarPreferenciasEmail(clienteID, form)
    setErros(r.erros ?? {})
    if (r.erro) toast.error(r.erro)
    if (r.ok) {
      toast.success('Preferências salvas')
      carregar()
    }
  }

  return (
    <div className="grid gap-5">
      {!tela.contaConfigurada && (
        <p className="text-muted-foreground flex items-center gap-1.5 text-sm">
          <Info className="size-4" /> Configure a conta de e-mail do escritório (engrenagem) para os resumos poderem sair.
        </p>
      )}
      <div className="grid gap-4 sm:grid-cols-2">
        <Campo
          id="destinos"
          rotulo="E-mails do dono da empresa"
          valor={form.destinos}
          aoMudar={(v) => mudar('destinos', v)}
          erro={erros.destinos}
          dica="um ou mais, separados por vírgula; vazio = não manda"
        />
        <div className="grid content-start gap-1.5">
          <Label htmlFor="quando">Quando enviar</Label>
          <select
            id="quando"
            className="border-input h-7 rounded-md border bg-background px-2 text-[13px] shadow-xs"
            value={form.quando}
            onChange={(e) => mudar('quando', e.target.value)}
          >
            {tela.quandos.map((o) => (
              <option key={o.valor} value={o.valor}>
                {o.rotulo}
              </option>
            ))}
          </select>
          <p className="text-muted-foreground text-xs">o e-mail do fechamento do mês vai sempre</p>
        </div>
        <Campo
          id="pix"
          rotulo="Chave Pix para o honorário"
          valor={form.pix}
          aoMudar={(v) => mudar('pix', v)}
          erro={erros.pix}
          dica="opcional; vai no e-mail do fechamento"
        />
      </div>
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex flex-wrap gap-4 text-sm">
          <label className="flex items-center gap-2">
            <Checkbox checked={form.anexos} onCheckedChange={(v) => mudar('anexos', v === true)} /> Com anexos (PDFs e planilha)
          </label>
          <label className="flex items-center gap-2">
            <Checkbox checked={form.xmls} disabled={!form.anexos} onCheckedChange={(v) => mudar('xmls', v === true)} /> Incluir os XMLs
          </label>
          <label className="flex items-center gap-2" title="Arquivo com as notas do ano, para o dono abrir no celular">
            <Checkbox checked={form.paginaCliente} disabled={!form.anexos} onCheckedChange={(v) => mudar('paginaCliente', v === true)} /> Página do
            cliente no fechamento
          </label>
          <label className="flex items-center gap-2">
            <Checkbox checked={form.automatico} onCheckedChange={(v) => mudar('automatico', v === true)} /> Enviar sem conferir a prévia
          </label>
        </div>
        <Button onClick={salvar}>
          <Save /> Salvar
        </Button>
      </div>

      <div className="grid gap-2">
        <h3 className="text-sm font-medium">E-mails deste cliente</h3>
        <ListaEmails emails={tela.emails} vazio="Nenhum e-mail ainda." aoAbrir={setAberto} />
      </div>
      {aberto !== null && <DialogEmail id={aberto} fechar={() => setAberto(null)} aoMudar={carregar} />}
    </div>
  )
}
