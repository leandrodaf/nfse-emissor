import { useEffect } from 'react'

import { EventsOn } from '../../wailsjs/runtime/runtime'

// Evento que o backend manda quando uma nota da fila muda (ver aplicacao.EventoFila).
export const EVENTO_FILA = 'fila:nota'

// Chama aoMudar sempre que a fila avisar uma mudança.
export function useEventosDaFila(aoMudar: () => void) {
  useEffect(() => {
    const desligar = EventsOn(EVENTO_FILA, () => aoMudar())
    return () => desligar()
  }, [aoMudar])
}

// Evento que o backend manda quando um e-mail muda ou um resumo fica pronto (aplicacao.EventoEmail).
export const EVENTO_EMAIL = 'fila:email'

// Chama aoMudar sempre que a fila de e-mails avisar uma mudança.
export function useEventosDeEmail(aoMudar: () => void) {
  useEffect(() => {
    const desligar = EventsOn(EVENTO_EMAIL, () => aoMudar())
    return () => desligar()
  }, [aoMudar])
}

// Evento que o backend manda quando a busca de notas recebidas de um cliente termina (aplicacao.EventoRecebidas).
export const EVENTO_RECEBIDAS = 'recebidas'

// Chama aoMudar sempre que uma busca de notas recebidas terminar.
export function useEventosDeRecebidas(aoMudar: () => void) {
  useEffect(() => {
    const desligar = EventsOn(EVENTO_RECEBIDAS, () => aoMudar())
    return () => desligar()
  }, [aoMudar])
}
