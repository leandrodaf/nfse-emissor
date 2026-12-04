package honorario

import (
	"testing"
	"time"
)

// Validação campo a campo: nenhum valor negativo e ao menos um valor cobrado.
func TestValidarCampos(t *testing.T) {
	base := Plano{Vigencia: "2026-11", ValorAte: 500}
	if e := base.Validar(); e != nil {
		t.Fatalf("plano bom: %v", e)
	}
	for campo, ajuste := range map[string]func(*Plano){
		"valorAte":    func(p *Plano) { p.ValorAte = -1 },
		"valorAcima":  func(p *Plano) { p.ValorAcima = -1 },
		"limite":      func(p *Plano) { p.Limite = -1 },
		"mensalidade": func(p *Plano) { p.Mensalidade = -1 },
		"minimo":      func(p *Plano) { p.Minimo = -1 },
		"vigencia":    func(p *Plano) { p.Vigencia = "11/2026" },
	} {
		p := base
		ajuste(&p)
		if e := p.Validar(); e[campo] == "" {
			t.Errorf("%s: %v", campo, e)
		}
	}
	if e := (Plano{Vigencia: "2026-11"}).Validar(); e["valorAte"] == "" {
		t.Error("sem nenhum valor cobrado")
	}
	// Seguir o padrão: só a vigência importa.
	if e := (Plano{Vigencia: "2026-11", UsaPadrao: true}).Validar(); e != nil {
		t.Errorf("segue o padrão: %v", e)
	}
	if e := (Plano{Vigencia: "x", UsaPadrao: true}).Validar(); e["vigencia"] == "" {
		t.Error("segue o padrão com vigência inválida")
	}
}

func TestFaixaTextos(t *testing.T) {
	casos := []struct {
		p     Plano
		notas int
		txt   string
	}{
		{Plano{}, 1, "1 nota no mês"},
		{Plano{}, 3, "3 notas no mês"},
		{Plano{Limite: 30}, 28, "28 de 30 notas na faixa 1"},
		{Plano{Limite: 30}, 30, "30 de 30 notas na faixa 1"},
		{Plano{Limite: 30}, 33, "Faixa 2: 33 notas no mês (3 acima do limite de 30)"},
	}
	for _, c := range casos {
		if got := Faixa(c.p, c.notas); got != c.txt {
			t.Errorf("%d notas: %q", c.notas, got)
		}
	}
}

func TestIntervaloEStatus(t *testing.T) {
	fuso := time.FixedZone("BRT", -3*3600)
	ini, fim, err := IntervaloDoMes("2026-12", fuso)
	if err != nil || ini.Format(time.RFC3339) != "2026-12-01T03:00:00Z" || fim.Format(time.RFC3339) != "2027-01-01T03:00:00Z" {
		t.Fatalf("dezembro: %v %v %v", ini, fim, err)
	}
	if _, _, err := IntervaloDoMes("12/2026", fuso); err == nil {
		t.Fatal("mês inválido")
	}
	if MesesAte("lixo", 3) != nil {
		t.Fatal("meses de data inválida")
	}
	for s, ok := range map[string]bool{Pendente: true, Cobrado: true, Pago: true, "": false, "pago!": false} {
		if StatusValido(s) != ok {
			t.Errorf("status %q", s)
		}
	}
}
