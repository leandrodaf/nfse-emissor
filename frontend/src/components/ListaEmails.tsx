import { SeloCor } from '@/components/Cor'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import type { aplicacao } from '@/lib/backend'

// Tabela de e-mails; clicar abre a prévia.
export function ListaEmails({
  emails,
  comCliente,
  vazio,
  aoAbrir,
}: {
  emails: aplicacao.LinhaEmail[]
  comCliente?: boolean
  vazio: string
  aoAbrir: (id: number) => void
}) {
  return (
    <div className="rounded-lg border">
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>Quando</TableHead>
            {comCliente && <TableHead>Cliente</TableHead>}
            <TableHead>Assunto</TableHead>
            <TableHead>Situação</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {emails.length === 0 && (
            <TableRow>
              <TableCell colSpan={comCliente ? 4 : 3} className="text-muted-foreground py-6 text-center">
                {vazio}
              </TableCell>
            </TableRow>
          )}
          {emails.map((e) => (
            <TableRow key={e.id} className="cursor-pointer" onClick={() => aoAbrir(e.id)}>
              <TableCell className="text-sm whitespace-nowrap tabular-nums">{e.quando}</TableCell>
              {comCliente && <TableCell texto>{e.cliente}</TableCell>}
              <TableCell texto>
                <div className="text-sm">{e.assunto}</div>
                <div className="text-muted-foreground text-xs">
                  {e.tipo} · para {e.para}
                </div>
              </TableCell>
              <TableCell>
                <SeloCor cor={e.cor}>{e.estadoTexto}</SeloCor>
              </TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
    </div>
  )
}
