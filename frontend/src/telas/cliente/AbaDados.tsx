import { FileKey2 } from 'lucide-react'
import { useState } from 'react'

import { Campo } from '@/components/Campo'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { lerComoDataURL } from '@/lib/arquivo'
import { mascaraCNPJ, mascaraTelefone, soNumeros } from '@/lib/mascaras'
import { api, type aplicacao } from '@/lib/backend'

type Props = {
  form: aplicacao.ClienteForm
  erros: Record<string, string>
  mudar: (campo: keyof aplicacao.ClienteForm, valor: string) => void
}

export function AbaDados({ form, erros, mudar }: Props) {
  const [sugerindo, setSugerindo] = useState(false)

  return (
    <div className="grid gap-4">
      {!form.id && (
        <div className="bg-muted/50 flex items-center justify-between gap-4 rounded-lg border p-3 text-sm">
          <span className="text-muted-foreground">Tem o certificado do cliente? Dá para preencher CNPJ e razão social por ele.</span>
          <Button variant="outline" size="sm" onClick={() => setSugerindo(true)}>
            <FileKey2 /> Preencher pelo certificado
          </Button>
        </div>
      )}
      <div className="grid items-start gap-4 sm:grid-cols-2">
        <Campo id="cnpj" rotulo="CNPJ" valor={form.cnpj} aoMudar={(v) => mudar('cnpj', v)} erro={erros.cnpj} placeholder="00.000.000/0000-00" mascara={mascaraCNPJ} />
        <Campo id="razaoSocial" rotulo="Razão social" valor={form.razaoSocial} aoMudar={(v) => mudar('razaoSocial', v)} erro={erros.razaoSocial} />
        <Campo
          id="inscricaoMunicipal"
          rotulo="Inscrição municipal"
          valor={form.inscricaoMunicipal}
          aoMudar={(v) => mudar('inscricaoMunicipal', v)}
          erro={erros.inscricaoMunicipal}
          dica="Obrigatória se o cliente tiver cadastro complementar no município."
        />
        <Campo
          id="municipio"
          mascara={soNumeros(7)}
          inputMode="numeric"
          rotulo="Município emissor (código IBGE)"
          valor={form.municipio}
          aoMudar={(v) => mudar('municipio', v)}
          erro={erros.municipio}
          dica="Diadema/SP = 3513801"
        />
        <Campo id="email" rotulo="E-mail do dono" tipo="email" valor={form.email} aoMudar={(v) => mudar('email', v)} erro={erros.email} />
        <Campo id="telefone" rotulo="Telefone" valor={form.telefone} aoMudar={(v) => mudar('telefone', v)} erro={erros.telefone} mascara={mascaraTelefone} inputMode="tel" />
      </div>
      <DialogSugestao
        aberto={sugerindo}
        fechar={() => setSugerindo(false)}
        aoSugerir={(cnpj, razao) => {
          mudar('cnpj', cnpj)
          mudar('razaoSocial', razao)
          setSugerindo(false)
        }}
      />
    </div>
  )
}

function DialogSugestao({
  aberto,
  fechar,
  aoSugerir,
}: {
  aberto: boolean
  fechar: () => void
  aoSugerir: (cnpj: string, razao: string) => void
}) {
  const [arquivo, setArquivo] = useState<File | null>(null)
  const [senha, setSenha] = useState('')
  const [erro, setErro] = useState('')

  async function ler() {
    if (!arquivo) return setErro('Escolha o arquivo .pfx')
    const r = await api.SugerirDoCertificado(await lerComoDataURL(arquivo), senha)
    if (!r.ok) return setErro(r.erro ?? 'Não foi possível ler o certificado')
    setErro('')
    aoSugerir(r.cnpj, r.razaoSocial)
  }

  return (
    <Dialog open={aberto} onOpenChange={(a) => !a && fechar()}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>Preencher pelo certificado</DialogTitle>
          <DialogDescription>Nada é guardado agora; o certificado é importado na aba Certificado.</DialogDescription>
        </DialogHeader>
        <div className="grid gap-3">
          <div className="grid gap-1.5">
            <Label htmlFor="pfx-sugestao">Arquivo .pfx</Label>
            <Input id="pfx-sugestao" type="file" accept=".pfx,.p12" onChange={(e) => setArquivo(e.target.files?.[0] ?? null)} />
          </div>
          <Campo id="senha-sugestao" rotulo="Senha do certificado" tipo="password" valor={senha} aoMudar={setSenha} erro={erro} />
        </div>
        <DialogFooter>
          <Button variant="outline" onClick={fechar}>
            Cancelar
          </Button>
          <Button onClick={ler}>Preencher</Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
