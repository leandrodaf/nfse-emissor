import { useEffect, useState } from 'react'

import { Badge } from '@/components/ui/badge'
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
import { Separator } from '@/components/ui/separator'
import { Ambiente, Versao } from '../wailsjs/go/main/App'
import type { main } from '../wailsjs/go/models'

// Tela provisória da Etapa 1: só confirma que o app sobe e mostra o ambiente.
// As telas reais (Clientes, Lançar notas, Revisão...) chegam nas próximas etapas.
// O frontend não decide nada: ambiente, rótulo e regras vêm do backend em Go.
export default function App() {
  const [versao, setVersao] = useState('')
  const [ambiente, setAmbiente] = useState<main.InfoAmbiente | null>(null)

  useEffect(() => {
    Versao().then(setVersao)
    Ambiente().then(setAmbiente)
  }, [])

  const producao = ambiente?.producao ?? false

  return (
    <div className="flex min-h-svh flex-col">
      <div
        className={
          producao
            ? 'bg-red-600 py-1 text-center text-sm font-semibold text-white'
            : 'bg-orange-500 py-1 text-center text-sm font-semibold text-white'
        }
      >
        {ambiente?.rotulo ?? '…'}
      </div>
      <main className="flex flex-1 items-center justify-center p-6">
        <Card className="w-full max-w-md">
          <CardHeader>
            <CardTitle>Emissor NFS-e</CardTitle>
            <CardDescription>
              Etapa 1: prova técnica de assinatura e envio da DPS.
            </CardDescription>
          </CardHeader>
          <Separator />
          <CardContent className="flex items-center justify-between text-sm">
            <span className="text-muted-foreground">Versão</span>
            <Badge variant="secondary">{versao || '…'}</Badge>
          </CardContent>
        </Card>
      </main>
    </div>
  )
}
