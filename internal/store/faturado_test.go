package store

import (
	"context"
	"testing"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/ambiente"
)

// Faturado no ano: só emitidas, do ambiente pedido, do ano, sem canceladas.
func TestFaturadoNoAno(t *testing.T) {
	s, cli := comCliente(t)
	ctx := context.Background()
	quando := time.Date(2026, 11, 5, 12, 0, 0, 0, time.UTC)
	a := notaEm(t, s, cli, quando, true) // produção, R$ 85,00
	_ = notaEm(t, s, cli, quando, true)  // produção, R$ 85,00
	_ = notaEm(t, s, cli, quando, false) // testes: não conta em produção
	cancelar(t, s, a, "cliente")         // cancelada: não conta
	got, err := s.FaturadoNoAno(ctx, cli, 2026, ambiente.Producao)
	if err != nil || got != 8500 {
		t.Fatalf("produção 2026: %d %v", got, err)
	}
	if got, _ := s.FaturadoNoAno(ctx, cli, 2026, ambiente.ProducaoRestrita); got != 8500 {
		t.Fatalf("testes 2026: %d", got)
	}
	if got, _ := s.FaturadoNoAno(ctx, cli, 2025, ambiente.Producao); got != 0 {
		t.Fatalf("outro ano: %d", got)
	}
}
