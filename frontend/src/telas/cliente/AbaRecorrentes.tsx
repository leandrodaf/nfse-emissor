import { Pause, Pencil, Play, Plus, RotateCcw, Trash2 } from 'lucide-react'
import { useCallback, useEffect, useState } from 'react'
import { toast } from 'sonner'

import { Campo } from '@/components/Campo'
import { SeloCor } from '@/components/Cor'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Dialog, DialogContent, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Label } from '@/components/ui/label'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { Skeleton } from '@/components/ui/skeleton'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { api, type aplicacao } from '@/lib/backend'
import { completarDinheiro, mascaraDinheiro, mascaraDocumento, mascaraMesAno } from '@/lib/mascaras'

// Notas recorrentes: modelos que viram rascunho todo mês. Quem decide o que
// gera, quando e se já gerou é o backend; a tela só mostra e coleta.
export function AbaRecorrentes({ clienteID }: { clienteID: number }) {
  const [tela, setTela] = useState<aplicacao.TelaRecorrentes | null>(null)
  const [editando, setEditando] = useState<aplicacao.ModeloRecorrenteForm | null>(null)

  const carregar = useCallback(() => {
    api
      .Recorrentes(clienteID)
      .then(setTela)
      .catch((e) => toast.error(String(e)))
  }, [clienteID])
  useEffect(carregar, [carregar])

  async function acao(r: Promise<aplicacao.Resultado>) {
    const x = await r
    if (x.erro) toast.error(x.erro)
    carregar()
  }

  async function gerarDeNovo(m: aplicacao.ItemRecorrente) {
    if (!tela) return
    const r = await api.GerarRecorrenteDeNovo(clienteID, m.form.id, tela.competencia)
    if (r.erro) toast.error(r.erro)
    else toast.success(r.mensagem)
    carregar()
  }

  if (!tela) return <Skeleton className="h-40 w-full" />

  return (
    <div className="grid gap-3">
      <div className="flex items-start justify-between gap-3">
        <p className="text-muted-foreground text-sm">
          Cada modelo vira um rascunho no dia do mês, em Lançar notas. Nada é emitido sem passar pela Revisão.
        </p>
        <Button size="sm" onClick={() => setEditando({ ...tela.novo })}>
          <Plus /> Novo modelo
        </Button>
      </div>

      <div className="flex items-start gap-2">
        <Checkbox id="gerarSozinho" checked={tela.gerarSozinho} onCheckedChange={(v) => acao(api.DefinirGerarSozinho(clienteID, v === true))} />
        <div className="grid gap-0.5">
          <Label htmlFor="gerarSozinho">Gerar sozinho no dia</Label>
          <p className="text-muted-foreground text-xs">Ao abrir o app no dia, os rascunhos são criados sem clicar. A emissão continua na Revisão.</p>
        </div>
      </div>

      <div className="overflow-x-auto rounded-lg border">
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>Modelo</TableHead>
              <TableHead>Tomador</TableHead>
              <TableHead className="hidden lg:table-cell">Vigência</TableHead>
              <TableHead>Este mês</TableHead>
              <TableHead />
            </TableRow>
          </TableHeader>
          <TableBody>
            {tela.modelos.length === 0 && (
              <TableRow>
                <TableCell colSpan={5} className="text-muted-foreground py-6 text-center">
                  Nenhum modelo recorrente.
                </TableCell>
              </TableRow>
            )}
            {tela.modelos.map((m) => (
              <TableRow key={m.form.id}>
                <TableCell texto className="align-top">
                  <div className="flex flex-wrap items-center gap-1.5 font-medium">
                    {m.form.nome} <SeloCor cor={m.cor}>{m.situacao}</SeloCor>
                  </div>
                  <div className="text-muted-foreground text-xs tabular-nums">{m.resumo}</div>
                  {m.descricaoMes && <div className="text-muted-foreground max-w-56 truncate text-xs" title={m.descricaoMes}>“{m.descricaoMes}”</div>}
                </TableCell>
                <TableCell className="min-w-32 align-top text-sm break-words whitespace-normal">{m.tomador}</TableCell>
                <TableCell className="hidden align-top text-sm tabular-nums lg:table-cell">{m.vigencia}</TableCell>
                <TableCell className="min-w-32 align-top text-sm break-words whitespace-normal">
                  {m.mesAtual || '—'}
                  {m.podeGerarDeNovo && (
                    <Button variant="link" size="sm" className="h-auto p-0 pl-1.5" onClick={() => gerarDeNovo(m)}>
                      <RotateCcw /> Gerar de novo
                    </Button>
                  )}
                </TableCell>
                <TableCell className="w-0 px-1 text-right align-top whitespace-nowrap">
                  <Button variant="ghost" size="icon" onClick={() => setEditando({ ...m.form })} aria-label="Editar">
                    <Pencil />
                  </Button>
                  <Button
                    variant="ghost"
                    size="icon"
                    onClick={() => acao(api.PausarModeloRecorrente(clienteID, m.form.id, !m.form.ativo))}
                    aria-label={m.form.ativo ? 'Pausar' : 'Retomar'}
                    title={m.form.ativo ? 'Pausar' : 'Retomar'}
                  >
                    {m.form.ativo ? <Pause /> : <Play />}
                  </Button>
                  <Button variant="ghost" size="icon" onClick={() => acao(api.RemoverModeloRecorrente(clienteID, m.form.id))} aria-label="Remover">
                    <Trash2 />
                  </Button>
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </div>

      {editando && (
        <DialogModelo
          clienteID={clienteID}
          tela={tela}
          inicial={editando}
          fechar={() => setEditando(null)}
          aoSalvar={() => {
            setEditando(null)
            carregar()
          }}
        />
      )}
    </div>
  )
}

function DialogModelo({
  clienteID,
  tela,
  inicial,
  fechar,
  aoSalvar,
}: {
  clienteID: number
  tela: aplicacao.TelaRecorrentes
  inicial: aplicacao.ModeloRecorrenteForm
  fechar: () => void
  aoSalvar: () => void
}) {
  const [f, setF] = useState(inicial)
  const [erros, setErros] = useState<Record<string, string>>({})
  const [erro, setErro] = useState('')
  const mudar = (campo: keyof aplicacao.ModeloRecorrenteForm, valor: string | boolean) =>
    setF((atual) => ({ ...atual, [campo]: valor }) as aplicacao.ModeloRecorrenteForm)

  async function salvar() {
    const r = await api.SalvarModeloRecorrente(clienteID, f)
    setErros(r.erros ?? {})
    setErro(r.erro ?? '')
    if (r.ok) aoSalvar()
  }

  return (
    <Dialog open onOpenChange={(a) => !a && fechar()}>
      <DialogContent className="max-h-[90vh] overflow-y-auto sm:max-w-xl">
        <DialogHeader>
          <DialogTitle>{f.id ? 'Editar modelo recorrente' : 'Novo modelo recorrente'}</DialogTitle>
        </DialogHeader>
        <div className="grid items-start gap-3 sm:grid-cols-2">
          <div className="sm:col-span-2">
            <Campo id="rec-nome" rotulo="Nome do modelo" valor={f.nome} aoMudar={(v) => mudar('nome', v)} erro={erros.nome} placeholder="Aluguel da sala 3" autoFocus />
          </div>
          <Campo id="rec-valor" rotulo="Valor" valor={f.valor} aoMudar={(v) => mudar('valor', v)} erro={erros.valor} placeholder="1.500,00" mascara={mascaraDinheiro} completar={completarDinheiro} inputMode="decimal" />
          <CampoSelect id="rec-dia" rotulo="Dia do mês" valor={f.dia} opcoes={tela.dias} aoMudar={(v) => mudar('dia', v)} erro={erros.dia} />
          <CampoSelect id="rec-servico" rotulo="Serviço" valor={f.servicoId} opcoes={tela.servicos} aoMudar={(v) => mudar('servicoId', v)} erro={erros.servicoId} />
          {tela.profissionais.length > 0 ? (
            <CampoSelect
              id="rec-profissional"
              rotulo="Profissional-parceiro"
              valor={f.profissionalCnpj || 'nenhum'}
              opcoes={[{ valor: 'nenhum', rotulo: '— nenhum —' }, ...tela.profissionais]}
              aoMudar={(v) => mudar('profissionalCnpj', v === 'nenhum' ? '' : v)}
              erro={erros.profissionalCnpj}
            />
          ) : (
            <div className="hidden sm:block" />
          )}
          <Campo id="rec-inicio" rotulo="Primeiro mês" valor={f.inicio} aoMudar={(v) => mudar('inicio', v)} erro={erros.inicio} placeholder="mm/aaaa" mascara={mascaraMesAno} inputMode="numeric" />
          <Campo id="rec-fim" rotulo="Último mês (opcional)" valor={f.fim} aoMudar={(v) => mudar('fim', v)} erro={erros.fim} placeholder="sem fim" mascara={mascaraMesAno} inputMode="numeric" />
          <Campo id="rec-doc" rotulo="CPF/CNPJ do tomador" valor={f.tomadorDoc} aoMudar={(v) => mudar('tomadorDoc', v)} erro={erros.tomadorDoc} mascara={mascaraDocumento} />
          <Campo id="rec-tomador" rotulo="Nome do tomador" valor={f.tomadorNome} aoMudar={(v) => mudar('tomadorNome', v)} erro={erros.tomadorNome} />
          <div className="sm:col-span-2">
            <Campo id="rec-email" rotulo="E-mail do tomador (opcional)" valor={f.tomadorEmail} aoMudar={(v) => mudar('tomadorEmail', v)} erro={erros.tomadorEmail} inputMode="email" />
          </div>
          <div className="sm:col-span-2">
            <Campo
              id="rec-descricao"
              rotulo="Descrição (vazio = a do serviço)"
              valor={f.descricao}
              aoMudar={(v) => mudar('descricao', v)}
              erro={erros.descricao}
              placeholder="Aluguel referente a {mes}/{ano}"
              dica={tela.marcadores}
            />
          </div>
          <div className="flex items-center gap-2 sm:col-span-2">
            <Checkbox id="rec-ativo" checked={f.ativo} onCheckedChange={(v) => mudar('ativo', v === true)} />
            <Label htmlFor="rec-ativo">Ativo (desmarque para pausar)</Label>
          </div>
        </div>
        {erro && <p className="text-destructive text-sm">{erro}</p>}
        <DialogFooter>
          <Button variant="outline" onClick={fechar}>
            Cancelar
          </Button>
          <Button onClick={salvar}>Salvar</Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

function CampoSelect({
  id,
  rotulo,
  valor,
  opcoes,
  aoMudar,
  erro,
}: {
  id: string
  rotulo: string
  valor: string
  opcoes: aplicacao.Opcao[]
  aoMudar: (v: string) => void
  erro?: string
}) {
  return (
    <div className="grid gap-1.5">
      <Label htmlFor={id}>{rotulo}</Label>
      <Select value={valor} onValueChange={aoMudar}>
        <SelectTrigger id={id} className="w-full" aria-invalid={erro ? true : undefined}>
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          {opcoes.map((o) => (
            <SelectItem key={o.valor} value={o.valor}>
              {o.rotulo}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
      {erro && <p className="text-destructive text-xs">{erro}</p>}
    </div>
  )
}
