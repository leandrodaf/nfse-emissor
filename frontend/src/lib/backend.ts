// Porta única com o backend em Go. A tela só chama `api` e mostra o
// resultado: nenhuma regra aqui.
//
// Portas e adaptadores: `api` não sabe como a chamada viaja. No desktop o
// transporte é o Wails (bindings gerados); na versão web basta trocar para o
// transporte HTTP (POST /api/<Metodo> com os argumentos em JSON), sem mexer
// em nenhuma tela. Os tipos continuam vindo dos bindings do Wails.
import * as wails from '../../wailsjs/go/aplicacao/App'

export type { aplicacao } from '../../wailsjs/go/models'

type Api = typeof wails

// Transporte leva uma chamada de método ao backend e devolve a resposta.
export interface Transporte {
  chamar(metodo: string, args: unknown[]): Promise<unknown>
}

// Adaptador do desktop: chama o método exposto pelo Wails.
export const transporteWails: Transporte = {
  chamar(metodo, args) {
    const f = (wails as unknown as Record<string, (...a: unknown[]) => Promise<unknown>>)[metodo]
    if (!f) return Promise.reject(new Error(`método desconhecido: ${metodo}`))
    return f(...args)
  },
}

// Adaptador da web: POST <base>/<Metodo> com os argumentos em JSON. A sessão
// vai no cookie (credentials: 'include'); o servidor devolve o mesmo JSON que
// o Wails devolveria, ou um erro em texto.
export function transporteHTTP(base: string): Transporte {
  return {
    async chamar(metodo, args) {
      const r = await fetch(`${base}/${metodo}`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(args),
        credentials: 'include',
      })
      if (!r.ok) throw new Error((await r.text()) || `erro ${r.status}`)
      return r.status === 204 ? undefined : r.json()
    },
  }
}

// Cria a `api` tipada sobre qualquer transporte.
export function criarApi(t: Transporte): Api {
  return new Proxy({} as Api, {
    get:
      (_, metodo) =>
      (...args: unknown[]) =>
        t.chamar(String(metodo), args),
  })
}

// Dentro do app de desktop o Wails injeta window.go; fora dele, HTTP.
const noDesktop = typeof window !== 'undefined' && 'go' in window

export const api: Api = criarApi(noDesktop ? transporteWails : transporteHTTP('/api'))
