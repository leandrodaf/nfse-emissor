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
