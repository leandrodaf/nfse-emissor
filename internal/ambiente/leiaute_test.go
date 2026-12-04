package ambiente

import (
	"testing"
	"time"
)

// A produção troca de leiaute em 07/12/2026 (cronograma oficial da NT 009);
// a produção restrita já está na NT 009.
func TestLeiautePorAmbienteEData(t *testing.T) {
	brt := time.FixedZone("BRT", -3*60*60)
	casos := []struct {
		amb  Ambiente
		t    time.Time
		quer Leiaute
	}{
		{Producao, time.Date(2026, 11, 15, 10, 0, 0, 0, brt), LeiauteNT004},
		{Producao, time.Date(2026, 12, 6, 23, 59, 59, 0, brt), LeiauteNT004},
		{Producao, time.Date(2026, 12, 7, 0, 0, 0, 0, brt), LeiauteNT009},
		// 07/12 00:30 em Brasília, escrito em UTC: já é o leiaute novo.
		{Producao, time.Date(2026, 12, 7, 3, 30, 0, 0, time.UTC), LeiauteNT009},
		// 06/12 23:30 em Brasília, escrito em UTC (já 07/12 lá): ainda o antigo.
		{Producao, time.Date(2026, 12, 7, 2, 30, 0, 0, time.UTC), LeiauteNT004},
		{Producao, time.Date(2027, 1, 5, 9, 0, 0, 0, brt), LeiauteNT009},
		{ProducaoRestrita, time.Date(2026, 11, 15, 10, 0, 0, 0, brt), LeiauteNT009},
		{ProducaoRestrita, time.Date(2027, 1, 5, 9, 0, 0, 0, brt), LeiauteNT009},
	}
	for _, c := range casos {
		if got := c.amb.Leiaute(c.t); got != c.quer {
			t.Errorf("%v em %s: %v, esperado %v", c.amb, c.t, got, c.quer)
		}
	}
	if LeiauteNT004.String() != "NT 004" || LeiauteNT009.String() != "NT 009" {
		t.Error("nomes dos leiautes")
	}
}
