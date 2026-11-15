package formato

import (
	"testing"
	"time"
)

func TestLerCentesimos(t *testing.T) {
	bons := map[string]int64{"85": 8500, "85,5": 8550, "85,50": 8550, "85.50": 8550, "R$ 1,00": 100, "0,01": 1, "6,00%": 600,
		"1.234,56": 123456, "1.200": 120000, "1.200,00": 120000, "12.345.678,90": 1234567890, "1.5": 150, "R$ 1.234,56": 123456,
		" 85 ": 8500, "R$\u00a085,00": 8500, "0,10": 10, "000,99": 99, "0": 0, "999.999,99": 99999999}
	for s, want := range bons {
		if got, err := LerCentesimos(s); err != nil || got != want {
			t.Errorf("%q = %d, %v; esperado %d", s, got, err, want)
		}
	}
	for _, s := range []string{"1,234", "abc", "", "-5", "10,", "1,234.56", "1.23.4", "12.34,56", "0.500", "1.2345", "85,,0",
		"1..2", "R$", ",50", "1.000.00", "85,5a", "12345678901234,00"} {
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

func TestDividirArredondado(t *testing.T) {
	casos := [][3]int64{{10, 3, 3}, {11, 3, 4}, {15, 10, 2}, {14, 10, 1}, {-15, 10, -2}, {18000, 40, 450}, {17000, 30, 567}, {5, 0, 0}}
	for _, c := range casos {
		if got := DividirArredondado(c[0], c[1]); got != c[2] {
			t.Errorf("%d/%d = %d, esperado %d", c[0], c[1], got, c[2])
		}
	}
}
