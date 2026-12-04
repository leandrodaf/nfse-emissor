import { Plus, Trash2 } from 'lucide-react'
import { useCallback, useEffect, useState } from 'react'
import { toast } from 'sonner'

import { Campo } from '@/components/Campo'
import { Button } from '@/components/ui/button'
import { api, type aplicacao } from '@/lib/backend'
import { mascaraCNPJ, mascaraPercentual } from '@/lib/mascaras'

// Salão-parceiro: os profissionais e a cota de cada um. Quem valida é o backend.
export function SecaoProfissionais({ clienteID }: { clienteID: number }) {
  const [lista, setLista] = useState<aplicacao.ProfissionalForm[]>([])
  const [novo, setNovo] = useState<aplicacao.ProfissionalForm>({ id: 0, nome: '', cnpj: '', cota: '' })
  const [erros, setErros] = useState<Record<string, string>>({})

  const carregar = useCallback(() => {
    api
      .ProfissionaisDoCliente(clienteID)
      .then(setLista)
      .catch((e) => toast.error(String(e)))
  }, [clienteID])
  useEffect(carregar, [carregar])

  async function incluir() {
    const r = await api.SalvarProfissional(clienteID, novo)
    setErros(r.erros ?? {})
    if (r.erro) toast.error(r.erro)
    if (r.ok) {
      setNovo({ id: 0, nome: '', cnpj: '', cota: '' })
      carregar()
    }
  }

  async function remover(id: number) {
    const r = await api.RemoverProfissional(clienteID, id)
    if (!r.ok) toast.error(r.erro ?? 'Não foi possível')
    carregar()
  }

  return (
    <div className="grid gap-3 rounded-md border p-3 sm:col-span-2">
      <p className="text-sm font-medium">Profissionais-parceiros</p>
      {lista.length === 0 && <p className="text-muted-foreground text-xs">Nenhum profissional cadastrado ainda.</p>}
      {lista.map((p) => (
        <div key={p.id} className="flex items-center gap-3 text-sm">
          <span className="flex-1">{p.nome}</span>
          <span className="text-muted-foreground tabular-nums">{p.cnpj}</span>
          <span className="tabular-nums">{p.cota}%</span>
          <Button size="icon" variant="ghost" aria-label={`Remover ${p.nome}`} onClick={() => remover(p.id)}>
            <Trash2 />
          </Button>
        </div>
      ))}
      <div className="grid items-end gap-2 sm:grid-cols-[1fr_170px_110px_auto]">
        <Campo id="prof-nome" rotulo="Nome" valor={novo.nome} aoMudar={(v) => setNovo({ ...novo, nome: v })} erro={erros.nome} />
        <Campo id="prof-cnpj" rotulo="CNPJ" valor={novo.cnpj} mascara={mascaraCNPJ} aoMudar={(v) => setNovo({ ...novo, cnpj: v })} erro={erros.cnpj} />
        <Campo
          id="prof-cota"
          rotulo="Cota do profissional (%)"
          valor={novo.cota}
          mascara={mascaraPercentual}
          inputMode="decimal"
          aoMudar={(v) => setNovo({ ...novo, cota: v })}
          erro={erros.cota}
          placeholder="60,00"
        />
        <Button variant="outline" onClick={incluir}>
          <Plus /> Incluir
        </Button>
      </div>
      <p className="text-muted-foreground text-xs">
        Na nota, a cota do profissional é calculada sobre o valor (arredondada para baixo no centavo) e o resto é a cota do salão. As duas vão na
        discriminação do serviço.
      </p>
    </div>
  )
}
