import { Check, Pencil, Plus, Sparkles, Star, Trash2 } from 'lucide-react'
import { useState } from 'react'

import { Campo } from '@/components/Campo'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Dialog, DialogContent, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Label } from '@/components/ui/label'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { completarDinheiro, mascaraDinheiro, soNumeros } from '@/lib/mascaras'
import { api, type aplicacao } from '@/lib/backend'

type Props = {
  clienteID: number
  servicos: aplicacao.ServicoForm[]
  aoMudar: () => void
}

const vazio = {
  id: 0,
  apelido: '',
  codigoTributacaoNacional: '060101',
  codigoNBS: '',
  descricao: '',
  valorPadrao: '',
  valorExibicao: '',
  padrao: false,
  cIndOp: '',
  cst: '',
  cClassTrib: '',
} as aplicacao.ServicoForm

export function AbaServicos({ clienteID, servicos, aoMudar }: Props) {
  const [editando, setEditando] = useState<aplicacao.ServicoForm | null>(null)

  async function remover(s: aplicacao.ServicoForm) {
    const r = await api.RemoverServico(clienteID, s.id)
    if (r.ok) aoMudar()
  }

  return (
    <div className="grid gap-3">
      <div className="flex items-center justify-between">
        <p className="text-muted-foreground text-sm">O CSV pode citar o serviço pelo apelido; vazio usa o padrão.</p>
        <Button size="sm" onClick={() => setEditando({ ...vazio })}>
          <Plus /> Novo serviço
        </Button>
      </div>
      <div className="rounded-lg border">
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>Apelido</TableHead>
              <TableHead>Cód. nacional</TableHead>
              <TableHead>NBS</TableHead>
              <TableHead>IBS/CBS</TableHead>
              <TableHead className="hidden lg:table-cell">Descrição padrão</TableHead>
              <TableHead className="text-right">Valor padrão</TableHead>
              <TableHead />
            </TableRow>
          </TableHeader>
          <TableBody>
            {servicos.length === 0 && (
              <TableRow>
                <TableCell colSpan={7} className="text-muted-foreground py-6 text-center">
                  Nenhum serviço cadastrado.
                </TableCell>
              </TableRow>
            )}
            {servicos.map((s) => (
              <TableRow key={s.id}>
                <TableCell texto className="font-medium">
                  {s.apelido}{' '}
                  {s.padrao && (
                    <Badge variant="secondary" className="ml-1">
                      <Star /> padrão
                    </Badge>
                  )}
                </TableCell>
                <TableCell>{s.codigoTributacaoNacional}</TableCell>
                <TableCell>{s.codigoNBS || '—'}</TableCell>
                <TableCell className="tabular-nums" title={s.cIndOp ? `cIndOp ${s.cIndOp} · CST ${s.cst} · cClassTrib ${s.cClassTrib}` : 'Sem grupo IBS/CBS na nota'}>
                  {s.cIndOp ? `${s.cIndOp} · ${s.cClassTrib}` : '—'}
                </TableCell>
                <TableCell className="hidden max-w-48 truncate lg:table-cell xl:max-w-64" title={s.descricao}>{s.descricao}</TableCell>
                <TableCell className="text-right tabular-nums">{s.valorExibicao}</TableCell>
                <TableCell className="text-right">
                  <Button variant="ghost" size="icon" onClick={() => setEditando({ ...s })} aria-label="Editar">
                    <Pencil />
                  </Button>
                  <Button variant="ghost" size="icon" onClick={() => remover(s)} aria-label="Remover">
                    <Trash2 />
                  </Button>
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </div>
      {editando && (
        <DialogServico
          clienteID={clienteID}
          inicial={editando}
          fechar={() => setEditando(null)}
          aoSalvar={() => {
            setEditando(null)
            aoMudar()
          }}
        />
      )}
    </div>
  )
}

function DialogServico({
  clienteID,
  inicial,
  fechar,
  aoSalvar,
}: {
  clienteID: number
  inicial: aplicacao.ServicoForm
  fechar: () => void
  aoSalvar: () => void
}) {
  const [s, setS] = useState(inicial)
  const [erros, setErros] = useState<Record<string, string>>({})
  const [erro, setErro] = useState('')
  const mudar = (campo: keyof aplicacao.ServicoForm, valor: string | boolean) =>
    setS((atual) => ({ ...atual, [campo]: valor }) as aplicacao.ServicoForm)

  async function salvar() {
    const r = await api.SalvarServico(clienteID, s)
    setErros(r.erros ?? {})
    setErro(r.erro ?? '')
    if (r.ok) aoSalvar()
  }

  return (
    <Dialog open onOpenChange={(a) => !a && fechar()}>
      <DialogContent className="max-h-[90vh] overflow-y-auto sm:max-w-xl">
        <DialogHeader>
          <DialogTitle>{s.id ? 'Editar serviço' : 'Novo serviço'}</DialogTitle>
        </DialogHeader>
        <div className="grid items-start gap-3 sm:grid-cols-2">
          <Campo id="apelido" rotulo="Apelido" valor={s.apelido} aoMudar={(v) => mudar('apelido', v)} erro={erros.apelido} placeholder="Corte" autoFocus />
          <Campo id="valorPadrao" rotulo="Valor padrão (opcional)" valor={s.valorPadrao} aoMudar={(v) => mudar('valorPadrao', v)} erro={erros.valorPadrao} placeholder="85,00" mascara={mascaraDinheiro} completar={completarDinheiro} inputMode="decimal" />
          <Campo
            id="codigoTributacaoNacional"
            mascara={soNumeros(6)}
            inputMode="numeric"
            rotulo="Código de tributação nacional"
            valor={s.codigoTributacaoNacional}
            aoMudar={(v) => mudar('codigoTributacaoNacional', v)}
            erro={erros.codigoTributacaoNacional}
            dica="Cabeleireiro: 060101"
          />
          <Campo id="codigoNBS" rotulo="Código NBS" valor={s.codigoNBS} aoMudar={(v) => mudar('codigoNBS', v)} erro={erros.codigoNBS} placeholder="9 dígitos" mascara={soNumeros(9)} inputMode="numeric" />
          <div className="sm:col-span-2">
            <Campo id="descricao" rotulo="Descrição padrão" valor={s.descricao} aoMudar={(v) => mudar('descricao', v)} erro={erros.descricao} placeholder="Corte e escova" />
          </div>
          <div className="flex items-center gap-2 sm:col-span-2">
            <Checkbox id="padrao" checked={s.padrao} onCheckedChange={(v) => mudar('padrao', v === true)} />
            <Label htmlFor="padrao">Serviço padrão deste cliente</Label>
          </div>
          <SecaoIBSCBS s={s} erros={erros} mudar={mudar} />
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

// IBS/CBS da Reforma Tributária: opcional. As opções vêm das tabelas oficiais
// (o backend decide o que vale); a tela só mostra e preenche os três campos.
function SecaoIBSCBS({
  s,
  erros,
  mudar,
}: {
  s: aplicacao.ServicoForm
  erros: Record<string, string>
  mudar: (campo: keyof aplicacao.ServicoForm, valor: string) => void
}) {
  const [sugestao, setSugestao] = useState<aplicacao.SugestaoIBSCBS | null>(null)
  const [buscando, setBuscando] = useState(false)

  async function sugerir() {
    setBuscando(true)
    try {
      setSugestao(await api.SugerirIBSCBS(s.codigoTributacaoNacional, s.codigoNBS))
    } finally {
      setBuscando(false)
    }
  }

  function escolher(o: aplicacao.OpcaoIBSCBS) {
    mudar('cIndOp', o.cIndOp)
    mudar('cst', o.cst)
    mudar('cClassTrib', o.cClassTrib)
  }

  const preenchido = Boolean(s.cIndOp || s.cst || s.cClassTrib)

  return (
    <div className="grid gap-3 rounded-lg border p-3 sm:col-span-2">
      <div className="flex items-start justify-between gap-3">
        <div className="grid gap-0.5">
          <p className="text-sm font-medium">IBS/CBS (Reforma Tributária)</p>
          <p className="text-muted-foreground text-xs">Opcional. Com os três códigos, a nota leva o grupo IBS/CBS.</p>
        </div>
        <Button type="button" size="sm" variant="outline" onClick={sugerir} disabled={buscando}>
          <Sparkles /> Sugerir pela tabela oficial
        </Button>
      </div>

      {sugestao && (
        <div className="grid gap-2">
          {sugestao.descricaoNBS && <p className="text-muted-foreground text-xs">NBS: {sugestao.descricaoNBS}</p>}
          {sugestao.aviso && <p className="text-sm text-amber-700 dark:text-amber-400">{sugestao.aviso}</p>}
          {sugestao.opcoes.map((o) => {
            const escolhida = o.cIndOp === s.cIndOp && o.cst === s.cst && o.cClassTrib === s.cClassTrib
            return (
              <button
                key={`${o.cIndOp}-${o.cClassTrib}`}
                type="button"
                onClick={() => escolher(o)}
                aria-pressed={escolhida}
                className={`hover:bg-accent grid gap-0.5 rounded-md border p-2 text-left text-sm transition-colors ${escolhida ? 'border-primary bg-accent' : ''}`}
              >
                <span className="flex items-center gap-1.5 font-medium">
                  {escolhida && <Check className="size-4" />}
                  {o.titulo} <span className="text-muted-foreground font-normal tabular-nums">(cIndOp {o.cIndOp})</span>
                </span>
                <span className="text-muted-foreground text-xs">{o.detalhe}</span>
                {o.valeAte && <span className="text-xs text-amber-700 dark:text-amber-400">Vale só até {o.valeAte} pela tabela oficial.</span>}
              </button>
            )
          })}
          <p className="text-muted-foreground text-xs">{sugestao.fonte}</p>
        </div>
      )}

      <div className="grid items-start gap-3 sm:grid-cols-3">
        <Campo id="cIndOp" rotulo="Ind. de operação" valor={s.cIndOp} aoMudar={(v) => mudar('cIndOp', v)} erro={erros.cIndOp} placeholder="6 dígitos" mascara={soNumeros(6)} inputMode="numeric" />
        <Campo id="cst" rotulo="CST" valor={s.cst} aoMudar={(v) => mudar('cst', v)} erro={erros.cst} placeholder="3 dígitos" mascara={soNumeros(3)} inputMode="numeric" />
        <Campo id="cClassTrib" rotulo="Classificação" valor={s.cClassTrib} aoMudar={(v) => mudar('cClassTrib', v)} erro={erros.cClassTrib} placeholder="6 dígitos" mascara={soNumeros(6)} inputMode="numeric" />
      </div>
      {preenchido && (
        <Button
          type="button"
          size="sm"
          variant="ghost"
          className="justify-self-start"
          onClick={() => {
            mudar('cIndOp', '')
            mudar('cst', '')
            mudar('cClassTrib', '')
          }}
        >
          Não declarar IBS/CBS
        </Button>
      )}
    </div>
  )
}
