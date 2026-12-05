package aplicacao

import (
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/dps"
)

// Tela 2: a competência escolhida no topo define a data das linhas novas
// (hoje no mês atual; o último dia nos meses passados). A revisão mostra a
// competência do lote.
func TestCompetenciaNoTopo(t *testing.T) {
	// O certificado de teste vale desde "ontem" no relógio real: importa com o
	// relógio real e só depois fixa a data (senão o teste quebra com o tempo).
	var mu sync.Mutex
	var agora time.Time
	c := novoCenarioEmissao(t, func(cfg *Config) {
		cfg.Agora = func() time.Time {
			mu.Lock()
			defer mu.Unlock()
			if agora.IsZero() {
				return time.Now()
			}
			return agora
		}
	})
	id := c.clientePronto(t)
	mu.Lock()
	agora = time.Date(2026, 12, 4, 10, 0, 0, 0, dps.FusoBrasilia)
	mu.Unlock()
	tela, err := c.app.Lancamento(id)
	if err != nil {
		t.Fatal(err)
	}
	got := tela.Competencias
	if len(got) != 3 || got[0].Valor != "2026-12" || got[0].DataPadrao != "04/12/2026" ||
		got[1].Valor != "2026-11" || got[1].DataPadrao != "30/11/2026" || got[2].DataPadrao != "31/10/2026" ||
		!strings.HasPrefix(got[1].Rotulo, "Novembro") {
		t.Fatalf("competências: %+v", got)
	}
	_ = c.app.SalvarNota(id, NotaLinha{DataServico: "30/11/2026", Valor: "85,00", ServicoID: "0"})
	rev, _ := c.app.Revisao(id)
	if !strings.HasPrefix(rev.Competencia, "Competência: novembro") {
		t.Fatalf("revisão: %q", rev.Competencia)
	}
	_ = c.app.SalvarNota(id, NotaLinha{DataServico: "04/12/2026", Valor: "90,00", ServicoID: "0"})
	rev, _ = c.app.Revisao(id)
	if !strings.Contains(rev.Competencia, "lote com mais de um mês") {
		t.Fatalf("revisão com dois meses: %q", rev.Competencia)
	}
}
