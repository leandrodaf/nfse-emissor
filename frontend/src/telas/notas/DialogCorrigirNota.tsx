import { Eye, Save } from 'lucide-react'
import { useCallback, useState } from 'react'
import { toast } from 'sonner'

import { Campo } from '@/components/Campo'
import { VisualizadorPDF } from '@/components/VisualizadorPDF'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { api, type aplicacao } from '@/lib/backend'
import { completarDinheiro, mascaraData, mascaraDinheiro, mascaraDocumento } from '@/lib/mascaras'

// Revisão: a nota como vai sair (prévia em PDF) e a correção ali mesmo.
// Quem valida é o backend (SalvarNota devolve os erros por campo).
export function DialogCorrigirNota({ clienteID, nota, fechar, aoSalvar }: { clienteID: number; nota: aplicacao.NotaLinha; fechar: () => void; aoSalvar: () => void }) {
  const [linha, setLinha] = useState<aplicacao.NotaLinha>(nota)
  const [erros, setErros] = useState<Record<string, string>>({})
  const [salvando, setSalvando] = useState(false)
  const [vendo, setVendo] = useState(false)
  const carregarPrevia = useCallback(() => api.PreviaDaNota(clienteID, nota.id), [clienteID, nota.id])

  const mudar = (campo: keyof aplicacao.NotaLinha, v: string) => {
    setLinha((l) => ({ ...l, [campo]: v }) as aplicacao.NotaLinha)
    setErros(({ [campo]: _, ...resto }) => resto)
  }

  async function salvar() {
    setSalvando(true)
    try {
      const r = await api.SalvarNota(clienteID, linha)
      setErros(r.erros ?? {})
      if (r.erro) toast.error(r.erro)
      if (r.ok) {
        toast.success('Nota corrigida')
        aoSalvar()
      }
    } finally {
      setSalvando(false)
    }
  }

  return (
    <>
      <Dialog open onOpenChange={(a) => !a && fechar()}>
        <DialogContent className="sm:max-w-lg">
          <DialogHeader>
            <DialogTitle>Corrigir a nota</DialogTitle>
            <DialogDescription>Veja como ela vai sair e corrija aqui mesmo; a revisão confere tudo de novo.</DialogDescription>
          </DialogHeader>
          <div className="grid gap-3 sm:grid-cols-2">
            <Campo id="c-data" rotulo="Data do serviço" valor={linha.dataServico} mascara={mascaraData} inputMode="numeric" aoMudar={(v) => mudar('dataServico', v)} erro={erros.dataServico} />
            <Campo
              id="c-valor"
              rotulo="Valor"
              valor={linha.valor}
              mascara={mascaraDinheiro}
              completar={completarDinheiro}
              inputMode="decimal"
              aoMudar={(v) => mudar('valor', v)}
              erro={erros.valor}
            />
            <Campo id="c-doc" rotulo="CPF/CNPJ do tomador" valor={linha.tomadorDoc} mascara={mascaraDocumento} aoMudar={(v) => mudar('tomadorDoc', v)} erro={erros.tomadorDoc} />
            <Campo id="c-nome" rotulo="Nome do tomador" valor={linha.tomadorNome} aoMudar={(v) => mudar('tomadorNome', v)} erro={erros.tomadorNome} />
            <Campo id="c-email" rotulo="E-mail do tomador" tipo="email" valor={linha.tomadorEmail} aoMudar={(v) => mudar('tomadorEmail', v)} erro={erros.tomadorEmail} />
            <Campo id="c-desc" rotulo="Descrição" valor={linha.descricao} aoMudar={(v) => mudar('descricao', v)} erro={erros.descricao} placeholder="a do serviço" />
          </div>
          <DialogFooter className="gap-2 sm:justify-between">
            <Button variant="outline" onClick={() => setVendo(true)}>
              <Eye /> Ver como vai sair
            </Button>
            <div className="flex gap-2">
              <Button variant="ghost" onClick={fechar}>
                Voltar
              </Button>
              <Button onClick={salvar} disabled={salvando}>
                <Save /> {salvando ? 'Salvando…' : 'Salvar'}
              </Button>
            </div>
          </DialogFooter>
        </DialogContent>
      </Dialog>
      {vendo && <VisualizadorPDF titulo="Prévia da nota" carregar={carregarPrevia} fechar={() => setVendo(false)} />}
    </>
  )
}
