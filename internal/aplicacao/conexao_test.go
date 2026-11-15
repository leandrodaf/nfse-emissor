package aplicacao

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestSemInternetContinuaEIntegraQuandoVolta(t *testing.T) {
	var rede atomic.Bool
	rede.Store(true)
	c := novoCenarioEmissao(t, func(cfg *Config) {
		cfg.SondarConexao = func(context.Context) error {
			if rede.Load() {
				return nil
			}
			return errors.New("sem rota")
		}
	})
	id := c.clientePronto(t)
	if i := c.app.Conexao(); !i.Online {
		t.Fatal("começa com internet")
	}
	// Cai a internet: ela continua lançando e mandando para a fila.
	rede.Store(false)
	c.app.conexao.Sondar(context.Background())
	if i := c.app.Conexao(); i.Online || !strings.Contains(i.Texto, "Sem internet") {
		t.Fatalf("sem internet: %+v", i)
	}
	if r := c.app.SalvarNota(id, NotaLinha{DataServico: hoje(), Valor: "85,00", ServicoID: "0", TomadorNome: "Maria", TomadorDoc: "529.982.247-25"}); !r.OK {
		t.Fatal(r)
	}
	if r := c.app.Emitir(id, 1); !r.OK {
		t.Fatalf("emitir sem internet entra na fila: %+v", r)
	}
	time.Sleep(300 * time.Millisecond)
	res, _ := c.app.ResultadoLote(id)
	if res.NaFila != 1 || res.Emitidas != 0 || res.Atencao != 0 {
		t.Fatalf("sem internet a nota espera na fila: %+v", res)
	}
	// Volta a internet: a fila acorda sozinha e emite.
	rede.Store(true)
	c.app.conexao.Sondar(context.Background())
	limite := time.Now().Add(10 * time.Second)
	for time.Now().Before(limite) {
		if res, _ := c.app.ResultadoLote(id); res.Emitidas == 1 {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("a nota não saiu quando a internet voltou")
}
