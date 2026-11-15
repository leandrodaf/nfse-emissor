import { Component, type ErrorInfo, type ReactNode } from 'react'

import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'

type Props = { children: ReactNode; aoVoltarAoInicio: () => void }
type Estado = { erro: Error | null }

// Se uma tela quebrar, mostra o erro e um caminho de volta, em vez de deixar o
// app inteiro em branco. Recomeça sozinha quando a tela muda (key no pai).
export class ProtecaoDeErro extends Component<Props, Estado> {
  state: Estado = { erro: null }

  static getDerivedStateFromError(erro: Error): Estado {
    return { erro }
  }

  componentDidCatch(erro: Error, info: ErrorInfo) {
    console.error('Erro na tela:', erro, info.componentStack)
  }

  render() {
    if (!this.state.erro) return this.props.children
    return (
      <div className="flex flex-1 items-start justify-center p-6">
        <Alert variant="destructive" className="max-w-xl">
          <AlertTitle>Algo deu errado nesta tela</AlertTitle>
          <AlertDescription>
            <p>Nenhum dado foi perdido. Volte e tente de novo; se continuar, avise o suporte com a mensagem abaixo.</p>
            <code className="mt-2 block text-xs break-all">{this.state.erro.message}</code>
            <Button variant="outline" size="sm" className="mt-3" onClick={this.props.aoVoltarAoInicio}>
              Voltar para Clientes
            </Button>
          </AlertDescription>
        </Alert>
      </div>
    )
  }
}
