// O que depende de onde o app roda (desktop × navegador), num lugar só:
// avisos do backend em tempo real, abrir link e trazer a janela para a frente.
// No desktop usa o runtime do Wails; na versão web, Server-Sent Events em
// /api/eventos e as APIs do navegador.
import * as runtime from '../../wailsjs/runtime/runtime'

const noDesktop = typeof window !== 'undefined' && 'runtime' in window

let fonteWeb: EventSource | null = null

// ouvir chama aoReceber a cada aviso `nome` do backend; devolve a função que desliga.
export function ouvir<T = unknown>(nome: string, aoReceber: (dados: T) => void): () => void {
  if (noDesktop) return runtime.EventsOn(nome, aoReceber as (...d: unknown[]) => void)
  fonteWeb ??= new EventSource('/api/eventos', { withCredentials: true })
  const ouvinte = (e: MessageEvent) => aoReceber((e.data ? JSON.parse(e.data) : undefined) as T)
  fonteWeb.addEventListener(nome, ouvinte)
  return () => fonteWeb?.removeEventListener(nome, ouvinte)
}

// abrirLink abre um endereço no navegador do sistema.
export function abrirLink(url: string) {
  if (noDesktop) runtime.BrowserOpenURL(url)
  else window.open(url, '_blank', 'noopener')
}

// trazerJanela traz o app para a frente (pedido do assistente de IA).
export function trazerJanela() {
  if (noDesktop) {
    runtime.WindowUnminimise()
    runtime.WindowShow()
  } else window.focus()
}
