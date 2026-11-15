import { WifiOff } from 'lucide-react'
import { useEffect, useState } from 'react'

import { api, type aplicacao } from '@/lib/backend'

import { EventsOn } from '../../wailsjs/runtime/runtime'

// Faixa discreta quando cai a internet: ela continua trabalhando e o app
// integra sozinho quando a conexão voltar.
export function AvisoConexao() {
  const [info, setInfo] = useState<aplicacao.InfoConexao | null>(null)
  useEffect(() => {
    api
      .Conexao()
      .then(setInfo)
      .catch(() => {})
    return EventsOn('conexao', (i: aplicacao.InfoConexao) => setInfo(i))
  }, [])
  if (!info || info.online) return null
  return (
    <div role="status" className="flex items-center gap-2 bg-amber-50 px-6 py-2 text-sm text-amber-900">
      <WifiOff className="size-4 shrink-0" /> {info.texto}
    </div>
  )
}
