package aplicacao

import (
	"strings"
	"sync"
	"testing"
	"time"
)

// Relógio do computador fora do horário do governo (mais de 1 minuto): o
// "Testar conexão" mostra, a faixa de avisos mostra e a tela é avisada; quando
// o relógio volta ao normal, o aviso some.
func TestRelogioForaDoHorarioDoGoverno(t *testing.T) {
	var mu sync.Mutex
	var eventos []any
	c := novoCenarioEmissao(t, func(cfg *Config) {
		anterior := cfg.Eventos
		cfg.Eventos = func(nome string, dados any) {
			anterior(nome, dados)
			if nome == EventoRelogio {
				mu.Lock()
				eventos = append(eventos, dados)
				mu.Unlock()
			}
		}
	})
	id := c.clientePronto(t)

	r := c.app.TestarConexao(id)
	if !r.OK || strings.Contains(strings.Join(r.Detalhes, " "), "relógio") || c.app.Estado().Aviso != "" {
		t.Fatalf("relógio certo: %+v / %q", r, c.app.Estado().Aviso)
	}

	c.gov.AjustarRelogio(5 * time.Minute) // o governo 5 min à frente: este computador está atrasado
	r = c.app.TestarConexao(id)
	if !r.OK || !strings.Contains(strings.Join(r.Detalhes, " "), "Atenção: O relógio deste computador está 5 min atrasado") {
		t.Fatalf("teste de conexão: %+v", r)
	}
	if a := c.app.Estado().Aviso; !strings.Contains(a, "5 min atrasado") {
		t.Fatalf("faixa de avisos: %q", a)
	}

	c.gov.AjustarRelogio(0)
	_ = c.app.TestarConexao(id)
	if a := c.app.Estado().Aviso; a != "" {
		t.Fatalf("relógio acertado, aviso some: %q", a)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(eventos) != 2 || eventos[0] != true || eventos[1] != false {
		t.Fatalf("a tela é avisada quando passa do limite e quando volta: %v", eventos)
	}
}

// Configurações → Fila: envios ao mesmo tempo (spec: "até 2 ... (ajustável)").
func TestEnviosSimultaneosAjustaveis(t *testing.T) {
	c := novoCenarioEmissao(t)
	if tela, _ := c.app.Configuracoes(); tela.EnviosSimultaneos != 2 {
		t.Fatalf("padrão 2: %d", tela.EnviosSimultaneos)
	}
	for _, n := range []int{0, 5} {
		if r := c.app.DefinirEnviosSimultaneos(n); r.OK || r.Erros["enviosSimultaneos"] == "" {
			t.Fatalf("%d fora do limite: %+v", n, r)
		}
	}
	if r := c.app.DefinirEnviosSimultaneos(3); !r.OK {
		t.Fatalf("3: %+v", r)
	}
	if tela, _ := c.app.Configuracoes(); tela.EnviosSimultaneos != 3 {
		t.Fatalf("gravado: %d", tela.EnviosSimultaneos)
	}
}
