import { useCallback, useEffect, useState } from 'react'
import { toast } from 'sonner'

import { SeloCor } from '@/components/Cor'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { api, type aplicacao } from '@/lib/backend'
import { useEventosDaFila } from '@/lib/eventos'
import type { Navegar } from '@/lib/navegacao'

const rotulo: Record<string, string> = { vermelho: 'Precisa de ação', amarelo: 'Enviando', verde: 'Tudo emitido' }

// Envios de todos os clientes: o que está na fila, precisa de atenção ou saiu nas últimas 24 horas.
export function Envios({ navegar }: { navegar: Navegar }) {
  const [lista, setLista] = useState<aplicacao.EnvioCliente[] | null>(null)

  const carregar = useCallback(() => {
    api
      .Envios()
      .then(setLista)
      .catch((e) => toast.error(String(e)))
  }, [])
  useEffect(carregar, [carregar])
  useEventosDaFila(carregar)

  return (
    <div className="mx-auto grid w-full max-w-6xl gap-4 p-6">
      <div>
        <h1 className="text-xl font-semibold">Envios</h1>
        <p className="text-muted-foreground text-sm">Notas na fila, que precisam de atenção ou foram enviadas nas últimas 24 horas.</p>
      </div>
      <div className="rounded-lg border">
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>Cliente</TableHead>
              <TableHead>Situação</TableHead>
              <TableHead>Notas</TableHead>
              <TableHead />
            </TableRow>
          </TableHeader>
          <TableBody>
            {lista === null && (
              <TableRow>
                <TableCell colSpan={4}>
                  <Skeleton className="h-5 w-full" />
                </TableCell>
              </TableRow>
            )}
            {lista?.length === 0 && (
              <TableRow>
                <TableCell colSpan={4} className="text-muted-foreground py-10 text-center">
                  Nada na fila nem enviado nas últimas 24 horas.
                </TableCell>
              </TableRow>
            )}
            {lista?.map((e) => (
              <TableRow key={e.clienteId} className="cursor-pointer" onClick={() => navegar({ nome: 'resultado', id: e.clienteId })}>
                <TableCell>
                  <div className="font-medium">{e.razaoSocial}</div>
                  <div className="text-muted-foreground text-xs">{e.cnpj}</div>
                </TableCell>
                <TableCell>
                  <SeloCor cor={e.cor}>{rotulo[e.cor]}</SeloCor>
                </TableCell>
                <TableCell className="text-sm">{e.resumo}</TableCell>
                <TableCell className="text-right">
                  <Button variant="outline" size="sm">
                    Ver resultado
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
