import { FileSpreadsheet } from 'lucide-react'
import { useState } from 'react'
import { toast } from 'sonner'

import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { lerComoDataURL } from '@/lib/arquivo'
import { plural } from '@/lib/utils'
import { api, type aplicacao } from '@/lib/backend'

type Props = {
  clienteID: number
  aberto: boolean
  fechar: () => void
  aoImportar: () => void
}

// Importar CSV: primeiro mostra as 3 primeiras linhas já interpretadas.
export function DialogImportarCSV({ clienteID, aberto, fechar, aoImportar }: Props) {
  const [arquivo, setArquivo] = useState<{ nome: string; dados: string } | null>(null)
  const [previa, setPrevia] = useState<aplicacao.PreviaImportacao | null>(null)
  const [enviando, setEnviando] = useState(false)

  async function escolher(f: File | undefined) {
    if (!f) return
    const dados = await lerComoDataURL(f)
    setArquivo({ nome: f.name, dados })
    setPrevia(await api.PreverImportacao(clienteID, dados))
  }

  async function importar() {
    if (!arquivo) return
    setEnviando(true)
    try {
      const r = await api.ConfirmarImportacao(clienteID, arquivo.nome, arquivo.dados)
      if (r.erro) return toast.error(r.erro)
      if (r.erros.length > 0) return toast.error('Nada foi importado', { description: r.erros.slice(0, 5).join('\n') })
      toast.success(plural(r.importadas, 'nota importada', 'notas importadas'), r.porCliente?.length ? { description: r.porCliente.join('\n') } : undefined)
      limpar()
      aoImportar()
    } finally {
      setEnviando(false)
    }
  }

  function limpar() {
    setArquivo(null)
    setPrevia(null)
  }

  return (
    <Dialog
      open={aberto}
      onOpenChange={(a) => {
        if (!a) {
          limpar()
          fechar()
        }
      }}
    >
      <DialogContent className="sm:max-w-2xl">
        <DialogHeader>
          <DialogTitle>Importar CSV</DialogTitle>
          <DialogDescription>
            Aceita ponto e vírgula ou vírgula, valores com vírgula decimal e datas dd/mm/aaaa. Baixe o modelo para ver as colunas.
          </DialogDescription>
        </DialogHeader>

        <label className="border-muted-foreground/30 flex cursor-pointer flex-col items-center gap-2 rounded-lg border-2 border-dashed p-5 text-sm">
          <FileSpreadsheet className="text-muted-foreground size-6" />
          <span>{arquivo ? arquivo.nome : 'Clique para escolher o arquivo .csv'}</span>
          <input type="file" accept=".csv,.txt" className="hidden" onChange={(e) => escolher(e.target.files?.[0])} />
        </label>

        {previa?.erro && <p className="text-destructive text-sm">{previa.erro}</p>}

        {previa && !previa.erro && (
          <div className="grid gap-3">
            <p className="text-sm">
              <span className="font-medium">{previa.total}</span> no arquivo ({previa.totalLinhas} linhas).
              {previa.duvidas > 0 && ` ${previa.duvidas} valor(es) lido(s) com dúvida: a revisão vai perguntar.`}
            </p>
            {previa.porCliente.length > 0 && (
              <div className="grid gap-1 rounded-md border p-3 text-sm">
                <span className="font-medium">O arquivo tem notas de {previa.porCliente.length} clientes; cada uma vai para o seu:</span>
                <ul className="text-muted-foreground list-disc pl-4">
                  {previa.porCliente.map((l) => (
                    <li key={l}>{l}</li>
                  ))}
                </ul>
              </div>
            )}
            {previa.primeiras.length > 0 && (
              <div className="rounded-md border">
                <Table>
                  <TableHeader>
                    <TableRow>
                      <TableHead>Data</TableHead>
                      <TableHead className="text-right">Valor</TableHead>
                      <TableHead>Serviço</TableHead>
                      <TableHead>Tomador</TableHead>
                    </TableRow>
                  </TableHeader>
                  <TableBody>
                    {previa.primeiras.map((n, i) => (
                      <TableRow key={i}>
                        <TableCell>{n.dataServico}</TableCell>
                        <TableCell className="text-right tabular-nums">{n.valorExibicao}</TableCell>
                        <TableCell texto>{n.servico}</TableCell>
                        <TableCell texto>{[n.tomadorNome, n.tomadorDoc].filter(Boolean).join(' · ') || '—'}</TableCell>
                      </TableRow>
                    ))}
                  </TableBody>
                </Table>
              </div>
            )}
            {previa.erros.length > 0 && (
              <Alert variant="destructive">
                <AlertTitle>Corrija o arquivo: com erro, nada é importado</AlertTitle>
                <AlertDescription>
                  <ul className="max-h-40 list-disc overflow-auto pl-4">
                    {previa.erros.map((e) => (
                      <li key={e}>{e}</li>
                    ))}
                  </ul>
                </AlertDescription>
              </Alert>
            )}
          </div>
        )}

        <DialogFooter>
          <Button variant="outline" onClick={fechar}>
            Cancelar
          </Button>
          <Button onClick={importar} disabled={!previa?.ok || enviando}>
            {enviando ? 'Importando…' : 'Importar'}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
