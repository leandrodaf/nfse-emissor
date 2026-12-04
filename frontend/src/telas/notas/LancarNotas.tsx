import { ClipboardPaste, Download, FileUp, ListChecks, Repeat, Trash2, TriangleAlert } from 'lucide-react'
import { useCallback, useEffect, useRef, useState, type ClipboardEvent, type KeyboardEvent } from 'react'
import { toast } from 'sonner'

import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Skeleton } from '@/components/ui/skeleton'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { completarDinheiro, mascaraData, mascaraDinheiro, mascaraDocumento } from '@/lib/mascaras'
import { api, type aplicacao } from '@/lib/backend'
import { cn, plural } from '@/lib/utils'

import { DialogImportarCSV } from './DialogImportarCSV'

type Props = {
  clienteID: number
  aoRevisar: () => void
  aoAbrirCadastro: () => void
}

type Campo = 'dataServico' | 'valor' | 'servicoId' | 'descricao' | 'tomadorDoc' | 'tomadorNome' | 'tomadorEmail' | 'profissionalCnpj'

// Tela 2: lançamento rápido tipo planilha. Enter salva a linha e vai para a
// próxima; colar várias linhas do Excel cria várias notas (o backend interpreta).
export function LancarNotas({ clienteID, aoRevisar, aoAbrirCadastro }: Props) {
  const [tela, setTela] = useState<aplicacao.TelaLancamento | null>(null)
  const [importando, setImportando] = useState(false)
  // Competência escolhida no topo: a data das linhas novas e da colagem vem dela.
  const [competencia, setCompetencia] = useState('')

  const carregar = useCallback(async () => {
    setTela(await api.Lancamento(clienteID))
  }, [clienteID])

  useEffect(() => {
    carregar().catch((e) => toast.error(String(e)))
  }, [carregar])

  async function colar(e: ClipboardEvent) {
    const texto = e.clipboardData.getData('text')
    // Uma linha só: deixa o campo colar normalmente.
    if (!texto.includes('\n') && !texto.includes('\t')) return
    e.preventDefault()
    const r = await api.ColarDoExcel(clienteID, texto, dataPadrao)
    if (r.erro) return toast.error(r.erro)
    if (r.erros.length > 0) return toast.error('Nada foi colado', { description: r.erros.slice(0, 5).join('\n') })
    toast.success(`${plural(r.importadas, 'nota colada', 'notas coladas')}`)
    carregar()
  }

  // Notas recorrentes do mês escolhido: só cria rascunhos (o backend decide o que é devido).
  async function gerarRecorrentes() {
    if (!escolhida) return
    const r = await api.GerarRecorrentes(clienteID, escolhida.valor)
    if (r.erro) return toast.error(r.erro)
    ;(r.geradas > 0 ? toast.success : toast.info)(r.mensagem, { description: r.detalhes.join('\n') })
    carregar()
  }

  const escolhida = tela?.competencias.find((c) => c.valor === competencia) ?? tela?.competencias[0]
  const dataPadrao = escolhida?.dataPadrao ?? tela?.novaLinha.dataServico ?? ''

  if (!tela) {
    return (
      <div className="mx-auto grid w-full max-w-6xl gap-3 p-6">
        <Skeleton className="h-8 w-72" />
        <Skeleton className="h-64 w-full" />
      </div>
    )
  }

  return (
    <div className="mx-auto grid w-full max-w-7xl gap-4 p-6" onPaste={colar}>
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <h1 className="flex items-center gap-2 text-xl font-semibold">
            Lançar notas
            <select
              aria-label="Competência"
              className="border-input h-7 rounded-md border bg-background px-2 text-[13px] font-normal shadow-xs"
              value={escolhida?.valor ?? ''}
              onChange={(e) => setCompetencia(e.target.value)}
            >
              {tela.competencias.map((c) => (
                <option key={c.valor} value={c.valor}>
                  {c.rotulo}
                </option>
              ))}
            </select>
          </h1>
          <p className="text-muted-foreground text-sm">
            {tela.total} em rascunho
            {tela.faixa && <span className="ml-2 rounded-full bg-sky-500/15 px-2 py-0.5 text-[11px] text-sky-700 dark:text-sky-300">{tela.faixa}</span>}
          </p>
        </div>
        <div className="flex flex-wrap gap-2">
          {escolhida?.recorrentes && (
            <Button variant="outline" onClick={gerarRecorrentes}>
              <Repeat /> {escolhida.recorrentes}
            </Button>
          )}
          <Button variant="outline" onClick={() => api.ModeloCSV()}>
            <Download /> Modelo CSV
          </Button>
          <Button variant="outline" onClick={() => setImportando(true)}>
            <FileUp /> Importar CSV
          </Button>
          <Button onClick={aoRevisar} disabled={tela.rascunhos.length === 0}>
            <ListChecks /> Revisar e emitir
          </Button>
        </div>
      </div>

      {!tela.pronto && (
        <Alert>
          <TriangleAlert />
          <AlertTitle>O cadastro do cliente não está pronto para emitir</AlertTitle>
          <AlertDescription>
            <span>{tela.pendencias.join(' · ')}</span>
            <Button variant="link" className="ml-1.5 h-auto p-0" onClick={aoAbrirCadastro}>
              Abrir cadastro
            </Button>
          </AlertDescription>
        </Alert>
      )}

      <p className="text-muted-foreground flex items-center gap-1.5 text-xs">
        <ClipboardPaste className="size-3.5" /> Dá para colar várias linhas copiadas do Excel em qualquer campo. Enter salva a linha e
        abre a próxima.
      </p>

      <div className="rounded-lg border">
        <Table className={cn('table-fixed', tela.profissionais.length > 0 ? 'min-w-[1120px]' : 'min-w-[900px]')}>
          <TableHeader>
            <TableRow>
              <TableHead className="w-[112px]">Data</TableHead>
              <TableHead className="w-[132px] text-right">Valor</TableHead>
              <TableHead className="w-[150px]">Serviço</TableHead>
              <TableHead>Descrição (vazio = padrão)</TableHead>
              <TableHead className="w-[170px]">CPF/CNPJ</TableHead>
              <TableHead>Nome do tomador</TableHead>
              {tela.profissionais.length > 0 && <TableHead className="w-[170px]">Profissional</TableHead>}
              <TableHead className="w-10" />
            </TableRow>
          </TableHeader>
          <TableBody>
            {tela.rascunhos.map((n) => (
              <LinhaNota key={n.id} clienteID={clienteID} inicial={n} servicos={tela.servicos} profissionais={tela.profissionais} aoMudar={carregar} />
            ))}
            <LinhaNota
              key={`nova-${tela.rascunhos.length}-${escolhida?.valor ?? ''}`}
              clienteID={clienteID}
              inicial={{ ...tela.novaLinha, dataServico: dataPadrao } as aplicacao.NotaLinha}
              servicos={tela.servicos}
              profissionais={tela.profissionais}
              aoMudar={carregar}
              nova
            />
          </TableBody>
        </Table>
      </div>

      <DialogImportarCSV
        clienteID={clienteID}
        aberto={importando}
        fechar={() => setImportando(false)}
        aoImportar={() => {
          setImportando(false)
          carregar()
        }}
      />
    </div>
  )
}

function LinhaNota({
  clienteID,
  inicial,
  servicos,
  profissionais,
  aoMudar,
  nova = false,
}: {
  clienteID: number
  inicial: aplicacao.NotaLinha
  servicos: aplicacao.Opcao[]
  profissionais: aplicacao.Opcao[]
  aoMudar: () => void
  nova?: boolean
}) {
  const [linha, setLinha] = useState(inicial)
  const [erros, setErros] = useState<Record<string, string>>({})
  const [sujo, setSujo] = useState(false)
  const primeiro = useRef<HTMLInputElement>(null)

  const mudar = (campo: Campo, valor: string) => {
    setLinha((l) => ({ ...l, [campo]: valor }) as aplicacao.NotaLinha)
    setSujo(true)
  }

  async function salvar() {
    if (!sujo || (nova && !linha.valor)) return
    const r = await api.SalvarNota(clienteID, linha)
    setErros(r.erros ?? {})
    if (r.erro) toast.error(r.erro)
    if (r.ok) {
      setSujo(false)
      aoMudar()
    }
  }

  async function teclar(e: KeyboardEvent) {
    if (e.key === 'Enter') {
      e.preventDefault()
      await salvar()
    }
  }

  async function remover() {
    const r = await api.RemoverNota(clienteID, linha.id)
    if (!r.ok) return toast.error(r.erro ?? 'Não foi possível apagar')
    aoMudar()
  }

  useEffect(() => {
    if (nova) primeiro.current?.focus()
  }, [nova])

  // Máscaras por coluna (só formatam; quem valida é o backend).
  const mascaras: Partial<Record<Campo, (v: string, anterior: string) => string>> = { dataServico: mascaraData, valor: mascaraDinheiro, tomadorDoc: mascaraDocumento }
  const modos: Partial<Record<Campo, 'numeric' | 'decimal'>> = { dataServico: 'numeric', valor: 'decimal' }

  const celula = (campo: Campo, props: { placeholder?: string; className?: string; ref?: typeof primeiro } = {}) => (
    <div className="grid gap-0.5">
      <Input
        ref={props.ref}
        value={String(linha[campo] ?? '')}
        placeholder={props.placeholder}
        inputMode={modos[campo]}
        onChange={(e) => mudar(campo, mascaras[campo] ? mascaras[campo](e.target.value, String(linha[campo] ?? '')) : e.target.value)}
        onBlur={campo === 'valor' && linha.valor ? () => completarDinheiro(linha.valor) !== linha.valor && mudar('valor', completarDinheiro(linha.valor)) : undefined}
        onKeyDown={teclar}
        aria-invalid={erros[campo] ? true : undefined}
        className={cn('h-8', props.className)}
      />
      {erros[campo] && <span className="text-destructive text-[11px] leading-tight break-words whitespace-normal">{erros[campo]}</span>}
    </div>
  )

  return (
    <>
      <TableRow
        className={cn(nova && 'bg-muted/30', (linha.mensagem || linha.substitui) && 'border-b-0')}
        onBlur={(e) => {
          if (!e.currentTarget.contains(e.relatedTarget as Node)) salvar()
        }}
      >
        <TableCell className="align-top">{celula('dataServico', { placeholder: 'dd/mm/aaaa' })}</TableCell>
        <TableCell className="align-top">{celula('valor', { placeholder: '85,00', className: 'text-right', ref: nova ? primeiro : undefined })}</TableCell>
        <TableCell className="align-top">
          <select
            className="border-input h-8 w-full rounded-md border bg-background px-2 text-[13px] shadow-xs"
            value={linha.servicoId}
            onChange={(e) => mudar('servicoId', e.target.value)}
            onKeyDown={teclar}
          >
            {servicos.map((s) => (
              <option key={s.valor} value={s.valor}>
                {s.rotulo}
              </option>
            ))}
          </select>
        </TableCell>
        <TableCell className="align-top">{celula('descricao')}</TableCell>
        <TableCell className="align-top">{celula('tomadorDoc')}</TableCell>
        <TableCell className="align-top">{celula('tomadorNome')}</TableCell>
        {profissionais.length > 0 && (
          <TableCell className="align-top">
            <select
              aria-label="Profissional-parceiro"
              className="border-input h-8 w-full rounded-md border bg-background px-2 text-[13px] shadow-xs"
              value={linha.profissionalCnpj}
              onChange={(e) => mudar('profissionalCnpj', e.target.value)}
              onKeyDown={teclar}
            >
              <option value="">— nenhum —</option>
              {profissionais.map((p) => (
                <option key={p.valor} value={p.valor}>
                  {p.rotulo}
                </option>
              ))}
            </select>
            {erros.profissionalCnpj && <span className="text-destructive text-[11px]">{erros.profissionalCnpj}</span>}
          </TableCell>
        )}
        <TableCell className="align-top">
          {!nova && !linha.numerada && (
            <Button variant="ghost" size="icon" className="size-8" onClick={remover} aria-label="Apagar">
              <Trash2 />
            </Button>
          )}
        </TableCell>
      </TableRow>
      {linha.substitui && (
        <TableRow className={cn('hover:bg-transparent', linha.mensagem && 'border-b-0')}>
          <TableCell colSpan={profissionais.length > 0 ? 8 : 7} className="pt-0 text-xs text-sky-700 dark:text-sky-300">
            {linha.substitui}
          </TableCell>
        </TableRow>
      )}
      {linha.mensagem && (
        <TableRow className="hover:bg-transparent">
          <TableCell colSpan={profissionais.length > 0 ? 8 : 7} className="text-destructive pt-0 text-xs">
            {linha.mensagem}
          </TableCell>
        </TableRow>
      )}
    </>
  )
}
