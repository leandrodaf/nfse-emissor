import { useEffect } from 'react'

import { ouvir } from '@/lib/plataforma'

// Evento que o backend manda quando uma nota da fila muda (ver aplicacao.EventoFila).
export const EVENTO_FILA = 'fila:nota'

// Chama aoMudar sempre que a fila avisar uma mudança.
export function useEventosDaFila(aoMudar: () => void) {
  useEffect(() => {
    const desligar = ouvir(EVENTO_FILA, () => aoMudar())
    return () => desligar()
  }, [aoMudar])
}

// Evento que o backend manda quando um e-mail muda ou um resumo fica pronto (aplicacao.EventoEmail).
export const EVENTO_EMAIL = 'fila:email'

// Chama aoMudar sempre que a fila de e-mails avisar uma mudança.
export function useEventosDeEmail(aoMudar: () => void) {
  useEffect(() => {
    const desligar = ouvir(EVENTO_EMAIL, () => aoMudar())
    return () => desligar()
  }, [aoMudar])
}
