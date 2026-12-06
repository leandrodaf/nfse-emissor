import { Campo } from '@/components/Campo'
import { Label } from '@/components/ui/label'
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '@/components/ui/select'
import type { aplicacao } from '@/lib/backend'
import { SecaoProfissionais } from './SecaoProfissionais'
import { completarDinheiro, mascaraDinheiro, mascaraPercentual, soNumeros } from '@/lib/mascaras'

type Props = {
  form: aplicacao.ClienteForm
  erros: Record<string, string>
  opcoes: aplicacao.OpcoesCadastro
  mudar: (campo: keyof aplicacao.ClienteForm, valor: string) => void
  mudarBool: (campo: keyof aplicacao.ClienteForm, valor: boolean) => void
}

export function AbaTributacao({ form, erros, opcoes, mudar, mudarBool }: Props) {
  // Quais campos aparecem em cada regime é decidido no backend.
  const campos = new Set(opcoes.camposPorRegime[form.regime] ?? [])

  return (
    <div className="grid items-start gap-4 sm:grid-cols-2">
      <Seletor
        id="regime"
        rotulo="Situação no Simples Nacional"
        valor={form.regime}
        opcoes={opcoes.regimes}
        aoMudar={(v) => mudar('regime', v)}
        erro={erros.regime}
      />
      {campos.has('apuracao') && (
        <Seletor
          id="apuracao"
          rotulo="Regime de apuração"
          valor={form.apuracao}
          opcoes={opcoes.apuracoes}
          aoMudar={(v) => mudar('apuracao', v)}
          erro={erros.apuracao}
        />
      )}
      {campos.has('anexoSimples') && (
        <Seletor
          id="anexoSimples"
          rotulo="Anexo do Simples (para estimar o DAS)"
          valor={form.anexoSimples}
          opcoes={opcoes.anexos}
          aoMudar={(v) => mudar('anexoSimples', v)}
          erro={erros.anexoSimples}
          dica={opcoes.dicaAnexo}
        />
      )}
      {campos.has('percentualTributosSN') && (
        <Campo
          id="percentualTributosSN"
          mascara={mascaraPercentual}
          completar={completarDinheiro}
          inputMode="decimal"
          rotulo="% aproximado de tributos do Simples"
          valor={form.percentualTributosSN}
          aoMudar={(v) => mudar('percentualTributosSN', v)}
          erro={erros.percentualTributosSN}
          placeholder="6,00"
          dica="Vai na nota como pTotTribSN."
        />
      )}
      {campos.has('issRetido') && (
        <label className="flex items-start gap-2 self-center pt-5 text-sm">
          <input type="checkbox" className="mt-0.5" checked={form.issRetido} onChange={(e) => mudarBool('issRetido', e.target.checked)} />
          <span>
            ISS retido quando o tomador é empresa (CNPJ)
            <span className="text-muted-foreground block text-xs">Notas para pessoa física seguem sem retenção.</span>
            {erros.issRetido && <span className="text-destructive block text-xs">{erros.issRetido}</span>}
          </span>
        </label>
      )}
      {campos.has('aliquotaISS') && form.issRetido && (
        <Campo
          id="aliquotaISS"
          mascara={mascaraPercentual}
          completar={completarDinheiro}
          inputMode="decimal"
          rotulo="Alíquota do ISS retido (%)"
          valor={form.aliquotaISS}
          aoMudar={(v) => mudar('aliquotaISS', v)}
          erro={erros.aliquotaISS}
          placeholder="2,00"
          dica="Vai na nota como pAliq quando o tomador retém (de 2,00 a 5,00)."
        />
      )}
      {campos.has('serie') && (
        <Campo
          id="serie"
          mascara={soNumeros(5)}
          inputMode="numeric"
          rotulo="Série da DPS"
          valor={form.serie}
          aoMudar={(v) => mudar('serie', v)}
          erro={erros.serie}
          dica="Cada computador usa uma série própria (1 a 49999)."
        />
      )}
      {campos.has('proximoNumero') && (
        <Campo
          id="proximoNumero"
          mascara={soNumeros(15)}
          inputMode="numeric"
          rotulo="Próximo número"
          valor={form.proximoNumero}
          aoMudar={(v) => mudar('proximoNumero', v)}
          erro={erros.proximoNumero}
          dica="Para continuar a numeração de outro emissor. Só avança."
        />
      )}
      {campos.has('limiteAnual') && (
        <Campo
          id="limiteAnual"
          mascara={mascaraDinheiro}
          completar={completarDinheiro}
          inputMode="decimal"
          rotulo="Limite anual de faturamento"
          valor={form.limiteAnual}
          aoMudar={(v) => mudar('limiteAnual', v)}
          erro={erros.limiteAnual}
          placeholder={opcoes.limitePorRegime[form.regime]?.replace('R$ ', '')}
          dica={`Vazio = o do regime (${opcoes.limitePorRegime[form.regime] ?? ''}). Use outro se o limite do ano for proporcional.`}
        />
      )}
      {campos.has('alertaLimite') && (
        <Campo
          id="alertaLimite"
          mascara={soNumeros(3)}
          inputMode="numeric"
          rotulo="Avisar ao chegar em (% do limite)"
          valor={form.alertaLimite}
          aoMudar={(v) => mudar('alertaLimite', v)}
          erro={erros.alertaLimite}
          placeholder={opcoes.alertaPadrao}
          dica="A revisão pergunta antes de emitir o lote que chega nesse ponto."
        />
      )}
      {campos.has('salaoParceiro') && (
        <label className="flex items-start gap-2 text-sm sm:col-span-2">
          <input type="checkbox" className="mt-0.5" checked={form.salaoParceiro} onChange={(e) => mudarBool('salaoParceiro', e.target.checked)} />
          <span>
            Salão-parceiro (Lei 13.352/2016)
            <span className="text-muted-foreground block text-xs">As notas dividem o valor entre o salão e o profissional-parceiro.</span>
          </span>
        </label>
      )}
      {form.salaoParceiro &&
        (form.id ? (
          <SecaoProfissionais clienteID={form.id} />
        ) : (
          <p className="text-muted-foreground text-xs sm:col-span-2">Salve o cliente para cadastrar os profissionais.</p>
        ))}
    </div>
  )
}

function Seletor({
  id,
  rotulo,
  valor,
  opcoes,
  aoMudar,
  erro,
  dica,
}: {
  id: string
  rotulo: string
  valor: string
  opcoes: aplicacao.Opcao[]
  aoMudar: (v: string) => void
  erro?: string
  dica?: string
}) {
  return (
    <div className="grid gap-1.5">
      <Label htmlFor={id}>{rotulo}</Label>
      <Select value={valor} onValueChange={aoMudar}>
        <SelectTrigger id={id} className="w-full" aria-invalid={erro ? true : undefined}>
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          {opcoes.map((o) => (
            <SelectItem key={o.valor} value={o.valor}>
              {o.rotulo}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
      {erro ? <p className="text-destructive text-xs">{erro}</p> : dica && <p className="text-muted-foreground text-xs">{dica}</p>}
    </div>
  )
}
