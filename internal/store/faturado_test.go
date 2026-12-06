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

// Histórico por ano (data do serviço) e por ambiente da DPS.
func TestHistoricoPorAnoEAmbiente(t *testing.T) {
	s, cli := comCliente(t)
	ctx := context.Background()
	quando := time.Date(2026, 11, 5, 12, 0, 0, 0, time.UTC)
	prod := notaEm(t, s, cli, quando, true)
	teste := notaEm(t, s, cli, quando, false)
	if l, err := s.ListarHistorico(ctx, FiltroHistorico{ClienteID: cli, Ano: 2026, Ambiente: ambiente.Producao}); err != nil || len(l) != 1 || l[0].ID != prod {
		t.Fatalf("produção 2026: %+v %v", l, err)
	}
	if l, _ := s.ListarHistorico(ctx, FiltroHistorico{ClienteID: cli, Ambiente: ambiente.ProducaoRestrita}); len(l) != 1 || l[0].ID != teste {
		t.Fatalf("testes: %+v", l)
	}
	if l, _ := s.ListarHistorico(ctx, FiltroHistorico{ClienteID: cli, Ano: 2026}); len(l) != 2 {
		t.Fatalf("2026, os dois ambientes: %d", len(l))
	}
	if l, _ := s.ListarHistorico(ctx, FiltroHistorico{ClienteID: cli, Ano: 2025}); len(l) != 0 {
		t.Fatalf("outro ano: %d", len(l))
	}
}
