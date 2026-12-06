package store

import (
	"context"
	"fmt"
	"maps"
	"testing"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/dps"
	"github.com/leandrodaf/nfse-emissor/internal/notas"
)

// notaNoDia cria uma nota emitida com a data do serviço e o valor dados;
// producao decide o ambiente da DPS.
func notaNoDia(t *testing.T, s *Store, cli int64, dia string, valor dps.Centavos, producao bool) int64 {
	t.Helper()
	ctx := context.Background()
	data, err := time.ParseInLocation("2006-01-02", dia, dps.FusoBrasilia)
	if err != nil {
		t.Fatal(err)
	}
	n := &notas.Nota{ClienteID: cli, DataServico: data, Valor: valor, TomadorDoc: "52998224725", TomadorNome: "Maria"}
	if err := s.SalvarNota(ctx, n); err != nil {
		t.Fatal(err)
	}
	_, _ = s.Enfileirar(ctx, cli, []int64{n.ID})
	if err := s.FinalizarNota(ctx, n.ID, notas.Emitida, ""); err != nil {
		t.Fatal(err)
	}
	amb := 2
	if producao {
		amb = 1
	}
	dpsID := fmt.Sprintf("DPS351380121122233300018100001%015d", n.ID)
	if _, err := s.db.ExecContext(ctx, `INSERT INTO dps (id, ambiente, cnpj, municipio, serie, numero, estado, xml_assinado, criado_em, atualizado_em)
		VALUES (?, ?, '11222333000181', '3513801', 1, ?, 'emitida', x'00', '', '')`, dpsID, amb, n.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE notas SET dps_id = ? WHERE id = ?`, dpsID, n.ID); err != nil {
		t.Fatal(err)
	}
	return n.ID
}

// Receita mensal (para o DAS): só produção, pela data do serviço, sem
// canceladas, substituídas, notas de teste nem rascunhos.
func TestReceitaPorMes(t *testing.T) {
	s, cli := comCliente(t)
	ctx := context.Background()

	if m, err := s.PrimeiroMesComReceita(ctx, cli); err != nil || m != "" {
		t.Fatalf("sem notas: %q %v", m, err)
	}

	notaNoDia(t, s, cli, "2025-12-31", 10_00, true) // fora do intervalo
	notaNoDia(t, s, cli, "2026-09-10", 100_00, true)
	notaNoDia(t, s, cli, "2026-09-20", 50_00, true)
	cancelada := notaNoDia(t, s, cli, "2026-10-05", 200_00, true)
	cancelar(t, s, cancelada, "cliente")
	original := notaNoDia(t, s, cli, "2026-10-06", 300_00, true)
	notaNoDia(t, s, cli, "2026-10-07", 999_00, false) // ambiente de testes
	notaNoDia(t, s, cli, "2026-11-03", 70_00, true)
	if err := s.SalvarNota(ctx, notaDe(cli, 4, 5_000_00)); err != nil { // rascunho
		t.Fatal(err)
	}

	// A substituta (R$ 90,00 em 03/11/2026) tira a original da receita.
	sub := substitutaDe(cli, original)
	if err := s.CriarSubstituta(ctx, sub, "ana"); err != nil {
		t.Fatal(err)
	}
	_, _ = s.Enfileirar(ctx, cli, []int64{sub.ID})
	ligarDPS(t, s, sub.ID)
	if err := s.FinalizarNota(ctx, sub.ID, notas.Emitida, "Emitida"); err != nil {
		t.Fatal(err)
	}

	got, err := s.ReceitaPorMes(ctx, cli, "2026-01", "2026-11")
	quer := map[string]dps.Centavos{"2026-09": 150_00, "2026-11": 160_00}
	if err != nil || !maps.Equal(got, quer) {
		t.Fatalf("receita por mês: %v %v", got, err)
	}
	if got, _ := s.ReceitaPorMes(ctx, cli, "2025-12", "2025-12"); got["2025-12"] != 10_00 || len(got) != 1 {
		t.Fatalf("um mês só: %v", got)
	}
	if got, _ := s.ReceitaPorMes(ctx, cli+1, "2020-01", "2030-12"); len(got) != 0 {
		t.Fatalf("outro cliente: %v", got)
	}
	if m, err := s.PrimeiroMesComReceita(ctx, cli); err != nil || m != "2025-12" {
		t.Fatalf("primeiro mês: %q %v", m, err)
	}
}
