import { LockKeyhole, ShieldCheck } from 'lucide-react'
import { useState, type FormEvent } from 'react'

import { Campo } from '@/components/Campo'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { api } from '@/lib/backend'

type Props = {
  criado: boolean
  aoAbrir: () => void
}

// Primeiro uso: cria a senha mestra. Depois: pede a senha para destravar.
export function TelaCofre({ criado, aoAbrir }: Props) {
  const [senha, setSenha] = useState('')
  const [confirmacao, setConfirmacao] = useState('')
  const [erros, setErros] = useState<Record<string, string>>({})
  const [erro, setErro] = useState('')
  const [enviando, setEnviando] = useState(false)

  async function enviar(e: FormEvent) {
    e.preventDefault()
    setEnviando(true)
    try {
      const r = criado ? await api.AbrirCofre(senha) : await api.CriarCofre(senha, confirmacao)
      setErros(r.erros ?? {})
      setErro(r.erro ?? '')
      if (r.ok) aoAbrir()
    } finally {
      setEnviando(false)
    }
  }

  return (
    <div className="flex flex-1 items-center justify-center p-6">
      <Card className="w-full max-w-md">
        <CardHeader>
          <div className="bg-muted mb-2 flex size-10 items-center justify-center rounded-full">
            {criado ? <LockKeyhole className="size-5" /> : <ShieldCheck className="size-5" />}
          </div>
          <CardTitle>{criado ? 'Emissor NFS-e bloqueado' : 'Crie a senha mestra'}</CardTitle>
          <CardDescription>
            {criado
              ? 'Digite a senha mestra para abrir os clientes e certificados.'
              : 'Ela protege os certificados dos clientes neste computador. Guarde num gerenciador de senhas: sem ela, os certificados precisam ser importados de novo.'}
          </CardDescription>
        </CardHeader>
        <CardContent>
          <form className="grid gap-4" onSubmit={enviar}>
            <Campo id="senha" rotulo="Senha mestra" tipo="password" valor={senha} aoMudar={setSenha} erro={erros.senha} autoFocus />
            {!criado && (
              <Campo
                id="confirmacao"
                rotulo="Repita a senha"
                tipo="password"
                valor={confirmacao}
                aoMudar={setConfirmacao}
                erro={erros.confirmacao}
              />
            )}
            {erro && (
              <Alert variant="destructive">
                <AlertDescription>{erro}</AlertDescription>
              </Alert>
            )}
            <Button type="submit" disabled={enviando}>
              {criado ? 'Abrir' : 'Criar e abrir'}
            </Button>
          </form>
        </CardContent>
      </Card>
    </div>
  )
}
