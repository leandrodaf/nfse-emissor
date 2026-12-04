import { CheckCircle2, FilePlus2, History, Plus, Search } from 'lucide-react'
import { useEffect, useState } from 'react'

import { SeloCertificado } from '@/components/SeloCertificado'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Skeleton } from '@/components/ui/skeleton'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { api, type aplicacao } from '@/lib/backend'
import { usePode } from '@/lib/pessoa'
import { cn } from '@/lib/utils'

type Props = {
  aoAbrir: (id: number | null) => void
  aoLancar: (id: number) => void
  aoResultado: (id: number) => void
}

// Tela 1: lista de clientes com o selo de "pronto para emitir".
export function ListaClientes({ aoAbrir, aoLancar, aoResultado }: Props) {
  const podeCadastrar = usePode('clientes')
  const [busca, setBusca] = useState('')
  const [clientes, setClientes] = useState<aplicacao.ClienteResumo[] | null>(null)
  const [erro, setErro] = useState('')

  useEffect(() => {
    let ativo = true
    api
      .ListarClientes(busca)
      .then((lista) => ativo && (setClientes(lista), setErro('')))
      .catch((e) => ativo && setErro(String(e)))
    return () => {
      ativo = false
    }
  }, [busca])

  return (
    <div className="mx-auto grid w-full max-w-6xl gap-4 p-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-xl font-semibold">Clientes</h1>
          <p className="text-muted-foreground text-sm">Cadastro de cada empresa que emite nota pelo escritório.</p>
        </div>
        <div className="flex items-center gap-2">
          <div className="relative">
            <Search className="text-muted-foreground absolute top-2.5 left-2.5 size-4" />
            <Input
              className="w-64 pl-8"
              placeholder="Buscar por nome ou CNPJ"
              value={busca}
              onChange={(e) => setBusca(e.target.value)}
            />
          </div>
          {podeCadastrar && (
            <Button onClick={() => aoAbrir(null)}>
              <Plus /> Novo cliente
            </Button>
          )}
        </div>
      </div>

      {erro && <p className="text-destructive text-sm">{erro}</p>}

      <div className="rounded-lg border">
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>Cliente</TableHead>
              <TableHead>Simples</TableHead>
              <TableHead>Certificado</TableHead>
              <TableHead className="text-right">Notas no mês</TableHead>
              <TableHead className="hidden lg:table-cell">Última emissão</TableHead>
              <TableHead>Situação</TableHead>
              <TableHead />
            </TableRow>
          </TableHeader>
          <TableBody>
            {clientes === null &&
              Array.from({ length: 3 }, (_, i) => (
                <TableRow key={i}>
                  <TableCell colSpan={7}>
                    <Skeleton className="h-5 w-full" />
                  </TableCell>
                </TableRow>
              ))}
            {clientes?.length === 0 && (
              <TableRow>
                <TableCell colSpan={7} className="text-muted-foreground py-10 text-center">
                  {busca ? 'Nenhum cliente encontrado.' : podeCadastrar ? 'Nenhum cliente ainda. Comece em “Novo cliente”.' : 'Nenhum cliente ainda.'}
                </TableCell>
              </TableRow>
            )}
            {clientes?.map((c) => (
              <TableRow
                key={c.id}
                className={cn('cursor-pointer', !c.pronto && 'text-muted-foreground bg-muted/40')}
                onClick={() => aoAbrir(c.id)}
              >
                <TableCell texto>
                  <div className={cn('font-medium', c.pronto && 'text-foreground')}>{c.razaoSocial}</div>
                  <div className="text-xs">{c.cnpj}</div>
                </TableCell>
                <TableCell>{c.regime}</TableCell>
                <TableCell>
                  <SeloCertificado selo={c.certificado} />
                </TableCell>
                <TableCell className="text-right tabular-nums">{c.notasNoMes}</TableCell>
                <TableCell className="hidden lg:table-cell">{c.ultimaEmissao}</TableCell>
                <TableCell texto>
                  {c.pronto ? (
                    <Badge className="bg-emerald-600 hover:bg-emerald-600">
                      <CheckCircle2 /> Pronto para emitir
                    </Badge>
                  ) : (
                    <span className="text-xs">{c.pendencias.join(' · ')}</span>
                  )}
                </TableCell>
                <TableCell className="text-right whitespace-nowrap" onClick={(e) => e.stopPropagation()}>
                  <Button variant="outline" size="sm" onClick={() => aoLancar(c.id)} aria-label="Lançar notas" title="Lançar notas">
                    <FilePlus2 /> <span className="hidden lg:inline">Lançar notas</span>
                  </Button>
                  <Button variant="ghost" size="icon" className="ml-1" onClick={() => aoResultado(c.id)} aria-label="Resultado dos envios">
                    <History />
                  </Button>
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </div>
    </div>
  )
}
