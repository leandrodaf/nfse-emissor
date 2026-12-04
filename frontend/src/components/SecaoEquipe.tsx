import { KeyRound, Pencil, UserPlus, Users } from 'lucide-react'
import { useCallback, useEffect, useState } from 'react'
import { toast } from 'sonner'

import { Campo } from '@/components/Campo'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Checkbox } from '@/components/ui/checkbox'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Label } from '@/components/ui/label'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import { api, type aplicacao } from '@/lib/backend'

type Formulario = {
  id: number
  nome: string
  login: string
  papel: string
  ativo: boolean
  senha: string
  confirmacao: string
}

const vazio: Formulario = {
  id: 0,
  nome: '',
  login: '',
  papel: 'operador',
  ativo: true,
  senha: '',
  confirmacao: '',
}

// Configurações → Equipe: quem usa o Notefy neste escritório e o que cada um pode.
export function SecaoEquipe() {
  const [tela, setTela] = useState<aplicacao.TelaEquipe | null>(null)
  const [editando, setEditando] = useState<Formulario | null>(null)
  const [redefinindo, setRedefinindo] = useState<aplicacao.PessoaLinha | null>(null)

  const carregar = useCallback(() => {
    api
      .Equipe()
      .then(setTela)
      .catch((e) => toast.error(String(e)))
  }, [])
  useEffect(carregar, [carregar])

  if (!tela) return null
  return (
    <Card>
      <CardHeader>
        <CardTitle className="flex items-center gap-2 text-base">
          <Users className="size-4" /> Equipe
        </CardTitle>
        <CardDescription>
          Cada pessoa entra com o próprio login e senha, e o registro de uso de cada nota mostra quem fez o quê. A senha de cada um abre o mesmo cofre
          de certificados.
        </CardDescription>
      </CardHeader>
      <CardContent className="grid gap-3">
        <ul className="divide-y rounded-lg border">
          {tela.pessoas.map((p) => (
            <li key={p.id} className="flex flex-wrap items-center gap-3 px-3 py-2">
              <div className="min-w-0 flex-1">
                <div className="flex flex-wrap items-center gap-2 text-[13px] font-medium">
                  {p.nome}
                  {p.voce && <Badge variant="secondary">você</Badge>}
                  {p.dono && <Badge variant="outline">senha mestra</Badge>}
                  {!p.ativo && <Badge variant="destructive">desativado</Badge>}
                  {p.trocarSenha && p.ativo && <Badge variant="outline">cria a senha no próximo acesso</Badge>}
                </div>
                <div className="text-muted-foreground text-xs">
                  {p.login} · {p.papelRotulo} · último acesso: {p.ultimoUso}
                </div>
              </div>
              <Button
                size="sm"
                variant="ghost"
                onClick={() =>
                  setEditando({
                    id: p.id,
                    nome: p.nome,
                    login: p.login,
                    papel: p.papel,
                    ativo: p.ativo,
                    senha: '',
                    confirmacao: '',
                  })
                }
              >
                <Pencil /> Alterar
              </Button>
              {!p.dono && (
                <Button size="sm" variant="ghost" onClick={() => setRedefinindo(p)}>
                  <KeyRound /> Redefinir senha
                </Button>
              )}
            </li>
          ))}
        </ul>
        <div className="flex justify-end">
          <Button size="sm" onClick={() => setEditando({ ...vazio })}>
            <UserPlus /> Incluir pessoa
          </Button>
        </div>
      </CardContent>
      {editando && (
        <DialogPessoa
          inicial={editando}
          papeis={tela.papeis}
          minimo={tela.tamanhoMinimoSenha}
          aoFechar={() => setEditando(null)}
          aoSalvar={() => {
            setEditando(null)
            carregar()
          }}
        />
      )}
      {redefinindo && (
        <DialogRedefinir
          pessoa={redefinindo}
          minimo={tela.tamanhoMinimoSenha}
          aoFechar={() => setRedefinindo(null)}
          aoSalvar={() => {
            setRedefinindo(null)
            carregar()
          }}
        />
      )}
    </Card>
  )
}

function DialogPessoa({
  inicial,
  papeis,
  minimo,
  aoFechar,
  aoSalvar,
}: {
  inicial: Formulario
  papeis: aplicacao.OpcaoPapel[]
  minimo: number
  aoFechar: () => void
  aoSalvar: () => void
}) {
  const [f, setF] = useState(inicial)
  const [erros, setErros] = useState<Record<string, string>>({})
  const [ocupado, setOcupado] = useState(false)
  const nova = f.id === 0

  const mudar = <K extends keyof Formulario>(campo: K, valor: Formulario[K]) => {
    setF({ ...f, [campo]: valor })
    setErros(({ [campo]: _, ...resto }) => resto)
  }

  async function salvar() {
    setOcupado(true)
    try {
      const r = await api.SalvarPessoa(f)
      setErros(r.erros ?? {})
      if (r.erro) toast.error(r.erro)
      if (r.ok) {
        toast.success(nova ? `${f.nome} incluída na equipe` : 'Alteração salva')
        aoSalvar()
      }
    } finally {
      setOcupado(false)
    }
  }

  const papel = papeis.find((p) => p.valor === f.papel)
  return (
    <Dialog open onOpenChange={(aberto) => !aberto && aoFechar()}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{nova ? 'Incluir pessoa' : `Alterar ${inicial.nome}`}</DialogTitle>
          <DialogDescription>
            {nova ? 'Combine a senha inicial com a pessoa: no primeiro acesso ela cria a própria.' : 'O papel decide o que a pessoa pode fazer.'}
          </DialogDescription>
        </DialogHeader>
        <div className="grid gap-4">
          <div className="grid gap-4 sm:grid-cols-2">
            <Campo id="pessoa-nome" rotulo="Nome" valor={f.nome} aoMudar={(v) => mudar('nome', v)} erro={erros.nome} autoFocus />
            <Campo id="pessoa-login" rotulo="Login" valor={f.login} aoMudar={(v) => mudar('login', v)} erro={erros.login} dica="ex.: ana.lima" />
          </div>
          <div className="grid gap-1.5">
            <Label htmlFor="pessoa-papel">Papel</Label>
            <Select value={f.papel} onValueChange={(v) => mudar('papel', v)}>
              <SelectTrigger id="pessoa-papel" className="w-full" aria-invalid={erros.papel ? true : undefined}>
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                {papeis.map((p) => (
                  <SelectItem key={p.valor} value={p.valor}>
                    {p.rotulo}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
            {papel && <p className="text-muted-foreground text-xs">{papel.descricao}</p>}
            {erros.papel && <p className="text-destructive text-xs">{erros.papel}</p>}
          </div>
          {nova ? (
            <div className="grid gap-4 sm:grid-cols-2">
              <Campo
                id="pessoa-senha"
                rotulo="Senha inicial"
                tipo="password"
                valor={f.senha}
                aoMudar={(v) => mudar('senha', v)}
                erro={erros.senha}
                dica={`pelo menos ${minimo} caracteres`}
                autoComplete="new-password"
              />
              <Campo
                id="pessoa-confirmacao"
                rotulo="Repita a senha"
                tipo="password"
                valor={f.confirmacao}
                aoMudar={(v) => mudar('confirmacao', v)}
                erro={erros.confirmacao}
                autoComplete="new-password"
              />
            </div>
          ) : (
            <label className="flex items-center gap-2 text-[13px]">
              <Checkbox checked={f.ativo} onCheckedChange={(v) => mudar('ativo', v === true)} />
              Acesso ativo (desmarque para a pessoa não entrar mais)
            </label>
          )}
        </div>
        <DialogFooter>
          <Button variant="ghost" onClick={aoFechar}>
            Cancelar
          </Button>
          <Button onClick={salvar} disabled={ocupado}>
            {ocupado ? 'Salvando…' : 'Salvar'}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

function DialogRedefinir({
  pessoa,
  minimo,
  aoFechar,
  aoSalvar,
}: {
  pessoa: aplicacao.PessoaLinha
  minimo: number
  aoFechar: () => void
  aoSalvar: () => void
}) {
  const [senha, setSenha] = useState('')
  const [confirmacao, setConfirmacao] = useState('')
  const [erros, setErros] = useState<Record<string, string>>({})
  const [ocupado, setOcupado] = useState(false)

  async function salvar() {
    setOcupado(true)
    try {
      const r = await api.RedefinirSenhaPessoa(pessoa.id, senha, confirmacao)
      setErros(r.erros ?? {})
      if (r.erro) toast.error(r.erro)
      if (r.ok) {
        toast.success(`Senha de ${pessoa.nome} redefinida`)
        aoSalvar()
      }
    } finally {
      setOcupado(false)
    }
  }

  return (
    <Dialog open onOpenChange={(aberto) => !aberto && aoFechar()}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>Redefinir a senha de {pessoa.nome}</DialogTitle>
          <DialogDescription>Para quem esqueceu a senha. No próximo acesso, {pessoa.nome} cria uma senha nova.</DialogDescription>
        </DialogHeader>
        <div className="grid gap-4 sm:grid-cols-2">
          <Campo
            id="senha-redefinida"
            rotulo="Senha nova"
            tipo="password"
            valor={senha}
            aoMudar={setSenha}
            erro={erros.senha}
            dica={`pelo menos ${minimo} caracteres`}
            autoFocus
            autoComplete="new-password"
          />
          <Campo
            id="confirmacao-redefinida"
            rotulo="Repita a senha"
            tipo="password"
            valor={confirmacao}
            aoMudar={setConfirmacao}
            erro={erros.confirmacao}
            autoComplete="new-password"
          />
        </div>
        <DialogFooter>
          <Button variant="ghost" onClick={aoFechar}>
            Cancelar
          </Button>
          <Button onClick={salvar} disabled={ocupado || !senha}>
            Redefinir
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
