package honorario

import (
	"testing"
	"time"
)

var planoSpec = Plano{Vigencia: "2026-01", ValorAte: 500, Limite: 30, ValorAcima: 300, CanceladasContam: true}

func TestCalcularExemploDaSpec(t *testing.T) {
	// X = R$ 5,00, Y = 30, Z = R$ 3,00: 40 notas = 30 × 5 + 10 × 3 = R$ 180,00.
	c := Calcular(planoSpec, 40, 0)
	if c.Total != 18000 || c.Faixa1 != 30 || c.Faixa2 != 10 || c.ValorFaixa1 != 15000 || c.ValorFaixa2 != 3000 {
		t.Fatalf("cálculo = %+v", c)
	}
	if c := Calcular(planoSpec, 30, 0); c.Total != 15000 || c.Faixa2 != 0 {
		t.Fatalf("30 notas = %+v", c)
	}
	if c := Calcular(planoSpec, 0, 0); c.Total != 0 {
		t.Fatalf("0 notas = %+v", c)
	}
}

func TestMensalidadeMinimoEAjuste(t *testing.T) {
	p := planoSpec
	p.Mensalidade = 2000
	p.Minimo = 5000
	// 4 notas: 4×5 + 20 = 40 < 50 → complemento de 10.
	c := Calcular(p, 4, 0)
	if c.Total != 5000 || c.ComplementoMinimo != 1000 {
		t.Fatalf("mínimo: %+v", c)
	}
	// 10 notas: 50 + 20 = 70 ≥ 50 → sem complemento; ajuste de −5 de um mês anterior.
	c = Calcular(p, 10, -500)
	if c.Total != 6500 || c.ComplementoMinimo != 0 || c.Ajustes != -500 {
		t.Fatalf("ajuste: %+v", c)
	}
}

func TestQuemConta(t *testing.T) {
	prod := Nota{Producao: true}
	teste := Nota{Producao: false}
	pedidoCliente := Nota{Producao: true, Cancelada: true, OrigemCancelamento: OrigemCliente}
	erroEscritorio := Nota{Producao: true, Cancelada: true, OrigemCancelamento: OrigemEscritorio}

	casos := []struct {
		nome  string
		plano Plano
		nota  Nota
		conta bool
	}{
		{"emitida em produção", planoSpec, prod, true},
		{"nota de teste nunca", planoSpec, teste, false},
		{"cancelada a pedido do cliente (plano conta)", planoSpec, pedidoCliente, true},
		{"cancelada por erro do escritório nunca", planoSpec, erroEscritorio, false},
		{"cancelada a pedido do cliente (plano não conta)", Plano{CanceladasContam: false}, pedidoCliente, false},
		{"teste cancelada", planoSpec, Nota{Cancelada: true, OrigemCancelamento: OrigemCliente}, false},
	}
	for _, c := range casos {
		if got := Conta(c.plano, c.nota); got != c.conta {
			t.Errorf("%s: conta = %v", c.nome, got)
		}
	}
	contam, nao, tst := Contar(planoSpec, []Nota{prod, teste, pedidoCliente, erroEscritorio})
	if len(contam) != 2 || len(nao) != 1 || len(tst) != 1 {
		t.Fatalf("Contar: %d %d %d", len(contam), len(nao), len(tst))
	}
}

func TestPlanoDoMesPelaVigencia(t *testing.T) {
	planos := []Plano{{Vigencia: "2026-03", ValorAte: 100}, {Vigencia: "2027-01", ValorAte: 200}, {Vigencia: "2026-10", ValorAte: 150}}
	casos := map[string]int64{"2026-02": 0, "2026-03": 100, "2026-09": 100, "2026-10": 150, "2026-12": 150, "2027-01": 200, "2030-05": 200}
	for mes, quer := range casos {
		p := PlanoDoMes(planos, mes)
		switch {
		case quer == 0 && p != nil:
			t.Errorf("%s: esperava sem plano, veio %+v", mes, p)
		case quer != 0 && (p == nil || p.ValorAte != quer):
			t.Errorf("%s: plano = %+v, quer valor %d", mes, p, quer)
		}
	}
}

func TestAjusteDeCancelamento(t *testing.T) {
	// Mês fechado com 31 notas (30 na faixa 1 + 1 na faixa 2): a primeira nota
	// que deixa de contar sai da faixa 2 (−3), a segunda já sai da faixa 1 (−5).
	if a := AjusteDeCancelamento(planoSpec, 31, 0); a != -300 {
		t.Fatalf("primeiro ajuste = %d", a)
	}
	if a := AjusteDeCancelamento(planoSpec, 31, 1); a != -500 {
		t.Fatalf("segundo ajuste = %d", a)
	}
	// Com mínimo, cancelar abaixo do mínimo não muda nada.
	p := planoSpec
	p.Minimo = 10000
	if a := AjusteDeCancelamento(p, 5, 0); a != 0 {
		t.Fatalf("abaixo do mínimo = %d", a)
	}
}

func TestFaixaEMes(t *testing.T) {
	if s := Faixa(planoSpec, 28); s != "28 de 30 notas na faixa 1" {
		t.Fatal(s)
	}
	if s := Faixa(planoSpec, 35); s != "Faixa 2: 35 notas no mês (5 acima do limite de 30)" {
		t.Fatal(s)
	}
	sp := time.FixedZone("BRT", -3*3600)
	// 23:59 do dia 31 em São Paulo ainda é outubro (já é novembro em UTC).
	t1 := time.Date(2026, 11, 1, 2, 59, 0, 0, time.UTC)
	if m := MesDe(t1, sp); m != "2026-10" {
		t.Fatalf("virada de mês = %s", m)
	}
	ini, fim, err := IntervaloDoMes("2026-10", sp)
	if err != nil || !ini.Equal(time.Date(2026, 10, 1, 3, 0, 0, 0, time.UTC)) || !fim.Equal(time.Date(2026, 11, 1, 3, 0, 0, 0, time.UTC)) {
		t.Fatalf("intervalo = %v %v %v", ini, fim, err)
	}
	if l := MesesAte("2026-02", 3); len(l) != 3 || l[0] != "2026-02" || l[2] != "2025-12" {
		t.Fatalf("meses = %v", l)
	}
}

func TestValidarPlano(t *testing.T) {
	if e := planoSpec.Validar(); e != nil {
		t.Fatal(e)
	}
	e := Plano{Vigencia: "x", ValorAte: -1}.Validar()
	if e["vigencia"] == "" || e["valorAte"] == "" {
		t.Fatalf("erros = %v", e)
	}
	if e := (Plano{Vigencia: "2026-01"}).Validar(); e["valorAte"] == "" {
		t.Fatalf("plano zerado deveria falhar: %v", e)
	}
}

func TestPlanoEfetivo(t *testing.T) {
	padrao := []Plano{{Vigencia: "2026-01", ValorAte: 500}, {Vigencia: "2026-07", ValorAte: 600}}
	cliente := []Plano{{Vigencia: "2026-03", ValorAte: 900}, {Vigencia: "2026-09", UsaPadrao: true}}
	casos := map[string]struct {
		valor  int64
		padrao bool
	}{"2026-02": {500, true}, "2026-03": {900, false}, "2026-08": {900, false}, "2026-09": {600, true}, "2027-01": {600, true}}
	for mes, q := range casos {
		p := PlanoEfetivo(cliente, padrao, mes)
		if p == nil || p.ValorAte != q.valor || p.DoPadrao != q.padrao {
			t.Errorf("%s: %+v", mes, p)
		}
	}
	if p := PlanoEfetivo(nil, nil, "2026-01"); p != nil {
		t.Fatal("sem plano nenhum")
	}
	if p := PlanoEfetivo(nil, padrao, "2025-12"); p != nil {
		t.Fatal("antes de qualquer vigência")
	}
	if e := (Plano{Vigencia: "2026-01", UsaPadrao: true}).Validar(); e != nil {
		t.Fatalf("usar o padrão não precisa de valores: %v", e)
	}
}
