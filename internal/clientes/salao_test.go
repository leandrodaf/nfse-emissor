package clientes

import (
	"testing"

	"github.com/leandrodaf/nfse-emissor/internal/dps"
)

type (
	dpsC = dps.Centavos
	dpsP = dps.Percentual
)

func TestDividirCotas(t *testing.T) {
	for _, c := range []struct{ valor, cota, prof, salao int64 }{
		{8500, 6000, 5100, 3400},
		{8501, 6000, 5100, 3401}, // 51,006 → 51,00; a sobra fica com o salão
		{1, 5000, 0, 1},
		{10000, 9999, 9999, 1},
	} {
		p, s := DividirCotas(dpsCentavos(c.valor), dpsPercentual(c.cota))
		if int64(p) != c.prof || int64(s) != c.salao || int64(p+s) != c.valor {
			t.Errorf("%d a %d: %d + %d", c.valor, c.cota, p, s)
		}
	}
	p := Profissional{Nome: "  Ana   Lima ", CNPJ: "45.997.418/0001-53", Cota: 6000}
	if e := p.Normalizar(); e != nil || p.Nome != "Ana Lima" || p.CNPJ != "45997418000153" {
		t.Fatalf("normalizar: %+v %v", p, e)
	}
	for _, ruim := range []Profissional{{Nome: "", CNPJ: "45997418000153", Cota: 6000}, {Nome: "A", CNPJ: "1", Cota: 6000}, {Nome: "A", CNPJ: "45997418000153", Cota: 0}, {Nome: "A", CNPJ: "45997418000153", Cota: 10000}} {
		if e := ruim.Normalizar(); e == nil {
			t.Errorf("aceitou %+v", ruim)
		}
	}
}

func dpsCentavos(v int64) dpsC   { return dpsC(v) }
func dpsPercentual(v int64) dpsP { return dpsP(v) }
