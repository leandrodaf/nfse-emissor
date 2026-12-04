import { Save, TriangleAlert } from 'lucide-react'
import { useCallback, useEffect, useState } from 'react'
import { toast } from 'sonner'

import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { api, type aplicacao } from '@/lib/backend'
import { consumirFoco, EVENTO_FOCO, type Foco } from '@/lib/foco'

import { AbaCertificado } from './AbaCertificado'
import { AbaDados } from './AbaDados'
import { AbaEmails } from './AbaEmails'
import { AbaHonorario } from './AbaHonorario'
import { AbaRecorrentes } from './AbaRecorrentes'
import { AbaServicos } from './AbaServicos'
import { AbaTributacao } from './AbaTributacao'

type Props = {
  id: number | null
  // Cliente novo salvo pela primeira vez: a tela passa a ser a do cliente com id.
  aoCriar: (id: number) => void
}

// Cadastro do cliente em abas. Dados e Tributação são salvos juntos;
// Certificado e Serviços só ficam disponíveis depois do primeiro salvamento.
export function CadastroCliente({ id, aoCriar }: Props) {
  const [detalhe, setDetalhe] = useState<aplicacao.ClienteDetalhe | null>(null)
  const [form, setForm] = useState<aplicacao.ClienteForm | null>(null)
  const [opcoes, setOpcoes] = useState<aplicacao.OpcoesCadastro | null>(null)
  const [erros, setErros] = useState<Record<string, string>>({})
  const [salvando, setSalvando] = useState(false)
  // O assistente de IA pode pedir uma aba (ex.: Certificado para importar o .pfx).
  const [aba, setAba] = useState(() => (id ? consumirFoco()?.aba : undefined) ?? 'dados')
  useEffect(() => {
    const ouvir = (e: Event) => {
      const f = (e as CustomEvent<Foco>).detail
      if (f.aba) setAba(f.aba)
    }
    window.addEventListener(EVENTO_FOCO, ouvir)
    return () => window.removeEventListener(EVENTO_FOCO, ouvir)
  }, [])

  const carregar = useCallback(async () => {
    setOpcoes(await api.Opcoes())
    if (id) {
      const d = await api.ObterCliente(id)
      setDetalhe(d)
      setForm(d.form)
    } else {
      setForm(await api.NovoCliente())
    }
  }, [id])

  useEffect(() => {
    carregar().catch((e) => toast.error(String(e)))
  }, [carregar])

  const mudar = (campo: keyof aplicacao.ClienteForm, valor: string) =>
    setForm((f) => (f ? ({ ...f, [campo]: valor } as aplicacao.ClienteForm) : f))
  const mudarBool = (campo: keyof aplicacao.ClienteForm, valor: boolean) =>
    setForm((f) => (f ? ({ ...f, [campo]: valor } as aplicacao.ClienteForm) : f))

  async function salvar() {
    if (!form) return
    setSalvando(true)
    try {
      const r = await api.SalvarCliente(form)
      setErros(r.erros ?? {})
      if (r.erro) toast.error(r.erro)
      if (r.ok) {
        toast.success('Cliente salvo')
        if (!id) aoCriar(r.id)
        else await carregar()
      } else if (r.erros) {
        // Leva para a aba onde está o primeiro campo com erro.
        const abaTributacao = ['regime', 'apuracao', 'percentualTributosSN', 'serie', 'proximoNumero']
        const primeiro = Object.keys(r.erros)[0]
        setAba(abaTributacao.includes(primeiro) ? 'tributacao' : 'dados')
      }
    } finally {
      setSalvando(false)
    }
  }

  if (!form || !opcoes) {
    return (
      <div className="mx-auto grid w-full max-w-4xl gap-3 p-6">
        <Skeleton className="h-8 w-64" />
        <Skeleton className="h-64 w-full" />
      </div>
    )
  }

  const salvo = Boolean(id)

  return (
    <div className="mx-auto grid w-full max-w-4xl gap-4 p-6">
      <div className="flex items-center justify-between gap-3">
        <div>
          <h1 className="text-xl font-semibold">{id ? 'Cadastro' : 'Novo cliente'}</h1>
          <p className="text-muted-foreground text-sm">Dados, tributação, certificado, serviços, honorário e e-mails do cliente.</p>
        </div>
        {/* Certificado, Serviços e Honorário têm botões próprios. */}
        {(aba === 'dados' || aba === 'tributacao') && (
          <Button onClick={salvar} disabled={salvando}>
            <Save /> {salvando ? 'Salvando…' : 'Salvar'}
          </Button>
        )}
      </div>

      {detalhe && detalhe.pendencias.length > 0 && (
        <Alert>
          <TriangleAlert />
          <AlertTitle>Ainda não está pronto para emitir</AlertTitle>
          <AlertDescription>{detalhe.pendencias.join(' · ')}</AlertDescription>
        </Alert>
      )}

      <Tabs value={aba} onValueChange={setAba}>
        <TabsList>
          <TabsTrigger value="dados">Dados</TabsTrigger>
          <TabsTrigger value="tributacao">Tributação</TabsTrigger>
          <TabsTrigger value="certificado" disabled={!salvo}>
            Certificado
          </TabsTrigger>
          <TabsTrigger value="servicos" disabled={!salvo}>
            Serviços
          </TabsTrigger>
          <TabsTrigger value="honorario" disabled={!salvo}>
            Honorário
          </TabsTrigger>
          <TabsTrigger value="emails" disabled={!salvo}>
            E-mails
          </TabsTrigger>
          <TabsTrigger value="recorrentes" disabled={!salvo}>
            Recorrentes
          </TabsTrigger>
        </TabsList>
        <div className="mt-4 rounded-lg border p-5">
          <TabsContent value="dados">
            <AbaDados form={form} erros={erros} mudar={mudar} />
          </TabsContent>
          <TabsContent value="tributacao">
            <AbaTributacao form={form} erros={erros} opcoes={opcoes} mudar={mudar} mudarBool={mudarBool} />
          </TabsContent>
          {id && (
            <>
              <TabsContent value="certificado">
                <AbaCertificado clienteID={id} certificado={detalhe?.certificado ?? null} aoMudar={carregar} />
              </TabsContent>
              <TabsContent value="servicos">
                <AbaServicos clienteID={id} servicos={detalhe?.servicos ?? []} aoMudar={carregar} />
              </TabsContent>
              <TabsContent value="honorario">
                <AbaHonorario clienteID={id} />
              </TabsContent>
              <TabsContent value="emails">
                <AbaEmails clienteID={id} />
              </TabsContent>
              <TabsContent value="recorrentes">
                <AbaRecorrentes clienteID={id} />
              </TabsContent>
            </>
          )}
        </div>
      </Tabs>
      {!salvo && <p className="text-muted-foreground text-sm">Salve os dados para importar o certificado e cadastrar serviços.</p>}
    </div>
  )
}
