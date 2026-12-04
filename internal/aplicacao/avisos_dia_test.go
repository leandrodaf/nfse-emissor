package aplicacao

import (
	"strings"
	"sync"
	"testing"
	"time"
)

// Certificado perto de vencer: avisa ao abrir o app, uma vez por dia.
func TestAvisosDoDiaCertificado(t *testing.T) {
	var mu sync.Mutex
	agora := time.Now()
	c := novoCenarioEmissao(t, func(cfg *Config) {
		cfg.Agora = func() time.Time { mu.Lock(); defer mu.Unlock(); return agora }
	})
	ir := func(d time.Time) { mu.Lock(); agora = d; mu.Unlock() }
	c.clientePronto(t) // certificado de 1 ano, emitido ontem

	if l, err := c.app.AvisosDoDia(); err != nil || len(l) != 0 {
		t.Fatalf("certificado novo, nada a avisar: %+v %v", l, err)
	}
	inicio := time.Now()
	ir(inicio.AddDate(0, 0, 340)) // faltam uns 24 dias
	l, err := c.app.AvisosDoDia()
	if err != nil || len(l) != 1 || l[0].Grave || !strings.Contains(l[0].Texto, "O certificado de Salão da Ana vence em") {
		t.Fatalf("perto de vencer: %+v %v", l, err)
	}
	if l, _ := c.app.AvisosDoDia(); len(l) != 0 {
		t.Fatalf("uma vez por dia: %+v", l)
	}
	ir(inicio.AddDate(0, 0, 341))
	if l, _ := c.app.AvisosDoDia(); len(l) != 1 {
		t.Fatalf("no dia seguinte avisa de novo: %+v", l)
	}
	ir(inicio.AddDate(0, 0, 400))
	if l, _ := c.app.AvisosDoDia(); len(l) != 1 || !l[0].Grave || !strings.Contains(l[0].Texto, "venceu") {
		t.Fatalf("vencido: %+v", l)
	}
}

// Lembrete de fechamento: no mês seguinte, enquanto o mês passado está aberto
// para clientes com plano, o aviso do dia leva para Honorários.
func TestAvisosDoDiaLembreteDeFechamento(t *testing.T) {
	var mu sync.Mutex
	agora := time.Now()
	c := novoCenarioEmissao(t, func(cfg *Config) {
		cfg.Agora = func() time.Time { mu.Lock(); defer mu.Unlock(); return agora }
	})
	c.clientePronto(t)
	mes := c.app.mesAtual()
	if r := c.app.SalvarPlanoPadrao(PlanoForm{Vigencia: mes, ValorAte: "4,00", Limite: "0", ValorAcima: "4,00", Mensalidade: "50,00"}); !r.OK {
		t.Fatal(r)
	}
	if l, _ := c.app.AvisosDoDia(); len(l) != 0 {
		t.Fatalf("o mês ainda não terminou: %+v", l)
	}
	mu.Lock()
	inicio := time.Date(agora.Year(), agora.Month(), 1, 12, 0, 0, 0, agora.Location())
	agora = inicio.AddDate(0, 1, 0) // dia 1 do mês seguinte
	mu.Unlock()
	l, err := c.app.AvisosDoDia()
	if err != nil || len(l) != 1 || l[0].Tela != "honorarios" || !strings.Contains(l[0].Texto, "ainda não foi fechado (1 cliente)") {
		t.Fatalf("lembrete: %+v %v", l, err)
	}
}
