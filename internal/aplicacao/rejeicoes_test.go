package aplicacao

import (
	"testing"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/sefin/sefinteste"
)

// Rejeição nova do governo fica registrada; sem explicação no app, é
// candidata a regra (Configurações mostra).
func TestRejeicaoNovaViraCandidata(t *testing.T) {
	c := novoCenarioEmissao(t)
	id := c.clientePronto(t)
	c.gov.CodigoRejeicao = "E9999"
	c.gov.Programar(sefinteste.Rejeitar)
	if r := c.app.SalvarNota(id, NotaLinha{DataServico: hoje(), Valor: "85,00", ServicoID: "0", TomadorNome: "Maria Souza", TomadorDoc: "529.982.247-25"}); !r.OK {
		t.Fatal(r)
	}
	if r := c.app.Emitir(id, 1); !r.OK {
		t.Fatal(r)
	}
	limite := time.Now().Add(10 * time.Second)
	for time.Now().Before(limite) {
		tela, err := c.app.Configuracoes()
		if err == nil && len(tela.Rejeicoes) == 1 {
			r := tela.Rejeicoes[0]
			if r.Codigo != "E9999" || r.Vezes != 1 || r.TemExplicacao || r.Ultima == "" {
				t.Fatalf("rejeição: %+v", r)
			}
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("a rejeição não foi registrada")
}
