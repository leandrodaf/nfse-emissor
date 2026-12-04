package notas

import "testing"

// Só rascunho é editável; na fila, emitida ou em atenção, a nota fica só leitura.
func TestEditavel(t *testing.T) {
	for estado, ok := range map[Estado]bool{Rascunho: true, NaFila: false, Emitida: false, Atencao: false} {
		if (Nota{Estado: estado}).Editavel() != ok {
			t.Errorf("%s editável = %v", estado, !ok)
		}
	}
}
