import { Pencil, Plus, Star, Trash2 } from 'lucide-react'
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
              <TableHead>Descrição padrão</TableHead>
              <TableHead className="text-right">Valor padrão</TableHead>
              <TableHead />
            </TableRow>
          </TableHeader>
          <TableBody>
            {servicos.length === 0 && (
              <TableRow>
                <TableCell colSpan={6} className="text-muted-foreground py-6 text-center">
                  Nenhum serviço cadastrado.
                </TableCell>
              </TableRow>
            )}
            {servicos.map((s) => (
              <TableRow key={s.id}>
                <TableCell className="font-medium">
                  {s.apelido}{' '}
                  {s.padrao && (
                    <Badge variant="secondary" className="ml-1">
                      <Star /> padrão
                    </Badge>
                  )}
                </TableCell>
                <TableCell>{s.codigoTributacaoNacional}</TableCell>
                <TableCell>{s.codigoNBS || '—'}</TableCell>
                <TableCell className="max-w-64 truncate">{s.descricao}</TableCell>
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
      <DialogContent className="sm:max-w-lg">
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
