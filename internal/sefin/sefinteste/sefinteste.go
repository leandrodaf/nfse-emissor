// Package sefinteste dá aos testes o governo falso do pacote simulador.
package sefinteste

import (
	"testing"

	"github.com/leandrodaf/nfse-emissor/internal/simulador"
)

// Governo falso (ver simulador.Governo).
type Governo = simulador.Governo

// Comportamento de um POST /nfse.
type Comportamento = simulador.Comportamento

// Comportamentos disponíveis.
const (
	Emitir        = simulador.Emitir
	Rejeitar      = simulador.Rejeitar
	Falhar        = simulador.Falhar
	GerarEPerder  = simulador.GerarEPerder
	RecusarAcesso = simulador.RecusarAcesso
)

// ChaveDe é a chave de acesso que o governo falso gera para o Id da DPS.
func ChaveDe(id string) string { return simulador.ChaveDe(id) }

// Novo sobe o governo falso e o desliga no fim do teste.
func Novo(t testing.TB) *Governo {
	t.Helper()
	g := simulador.Novo()
	t.Cleanup(g.Fechar)
	return g
}
