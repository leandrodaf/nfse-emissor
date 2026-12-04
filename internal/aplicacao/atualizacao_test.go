package aplicacao

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/leandrodaf/nfse-emissor/internal/atualizacao"
)

// Versão nova publicada: aviso do dia com o link e destaque nas Configurações.
// Consulta no máximo uma vez por dia; sem internet, fica quieto.
func TestAvisoDeVersaoNova(t *testing.T) {
	var consultas atomic.Int32
	var ultima atomic.Value
	ultima.Store("1.0.0")
	c := novoCenarioEmissao(t, func(cfg *Config) {
		cfg.Versao = "1.2.0"
		cfg.UltimaVersao = func(context.Context) (atualizacao.Release, error) {
			consultas.Add(1)
			v := ultima.Load().(string)
			if v == "" {
				return atualizacao.Release{}, errors.New("sem internet")
			}
			return atualizacao.Release{Versao: v, URL: "https://github.com/x/releases/tag/v" + v}, nil
		}
	})
	if tela, _ := c.app.Configuracoes(); tela.Atualizacao.Nova != "" || tela.Atualizacao.Atual != "1.2.0" {
		t.Fatalf("em dia: %+v", tela.Atualizacao)
	}
	ultima.Store("1.3.0")
	if tela, _ := c.app.Configuracoes(); tela.Atualizacao.Nova != "" || consultas.Load() != 1 {
		t.Fatalf("uma consulta por dia (ainda não viu a 1.3.0): %+v / %d consultas", tela.Atualizacao, consultas.Load())
	}
	_ = c.app.banco.DefinirConfiguracao(context.Background(), cfgAtualizacaoDia, "") // vira o dia
	l, err := c.app.AvisosDoDia()
	if err != nil || len(l) != 1 || l[0].Tela != "atualizacao" || !strings.Contains(l[0].Texto, "Saiu o Notefy 1.3.0 (você usa a 1.2.0)") ||
		!strings.HasSuffix(l[0].URL, "/v1.3.0") {
		t.Fatalf("aviso: %+v %v", l, err)
	}
	if tela, _ := c.app.Configuracoes(); tela.Atualizacao.Nova != "1.3.0" {
		t.Fatalf("configurações: %+v", tela.Atualizacao)
	}
	// Sem internet no dia seguinte: mantém o que já sabia.
	ultima.Store("")
	_ = c.app.banco.DefinirConfiguracao(context.Background(), cfgAtualizacaoDia, "")
	if tela, _ := c.app.Configuracoes(); tela.Atualizacao.Nova != "1.3.0" {
		t.Fatalf("sem internet: %+v", tela.Atualizacao)
	}
}
