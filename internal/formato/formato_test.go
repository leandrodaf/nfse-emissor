package formato

import (
	"testing"
	"time"
)

func TestLerCentesimos(t *testing.T) {
	bons := map[string]int64{"85": 8500, "85,5": 8550, "85,50": 8550, "85.50": 8550, "R$ 1,00": 100, "0,01": 1, "6,00%": 600}
	for s, want := range bons {
		if got, err := LerCentesimos(s); err != nil || got != want {
			t.Errorf("%q = %d, %v; esperado %d", s, got, err, want)
		}
	}
	for _, s := range []string{"1.234,56", "1,234", "abc", "", "-5", "10,"} {
		if _, err := LerCentesimos(s); err == nil {
			t.Errorf("%q deveria ser recusado", s)
		}
	}
}

func TestEscrever(t *testing.T) {
	casos := map[string]string{
		Reais(123456):          "R$ 1.234,56",
		Reais(5):               "R$ 0,05",
		Reais(100000000):       "R$ 1.000.000,00",
		Decimal(600):           "6,00",
		CNPJ("11222333000181"): "11.222.333/0001-81",
		CNPJ("12ABC34501DE35"): "12.ABC.345/01DE-35",
		Data(time.Time{}):      "—",
		Data(time.Date(2026, 11, 16, 1, 0, 0, 0, time.UTC)): "15/11/2026",
	}
	for got, want := range casos {
		if got != want {
			t.Errorf("%q, esperado %q", got, want)
		}
	}
}
