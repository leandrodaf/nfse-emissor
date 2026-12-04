package aplicacao

import (
	"sync"
	"testing"
	"time"
)

// Prova da especificação: clicar duas vezes em Emitir ao mesmo tempo (duplo
// clique de verdade, as duas chamadas em paralelo) não manda nenhuma nota a
// mais. Só um dos cliques enfileira; o governo recebe um envio por nota.
func TestDuploCliqueSimultaneoEmEmitir(t *testing.T) {
	c := novoCenarioEmissao(t)
	id := c.clientePronto(t)
	if r := c.app.ColarDoExcel(id, "70,00\n75,00\n80,00", hoje()); !r.OK || r.Importadas != 3 {
		t.Fatalf("colagem: %+v", r)
	}
	if rev, err := c.app.Revisao(id); err != nil || rev.Prontas != 3 {
		t.Fatalf("revisão: %+v %v", rev, err)
	}

	var wg sync.WaitGroup
	res := make([]ResultadoEmissao, 2)
	for i := range res {
		wg.Go(func() { res[i] = c.app.Emitir(id, 0) })
	}
	wg.Wait()
	if res[0].Enfileiradas+res[1].Enfileiradas != 3 || (res[0].OK && res[1].OK && res[0].Enfileiradas > 0 && res[1].Enfileiradas > 0) {
		t.Fatalf("só um clique enfileira as 3 notas: %+v / %+v", res[0], res[1])
	}

	limite := time.Now().Add(10 * time.Second)
	var tela *TelaResultado
	for time.Now().Before(limite) {
		tela, _ = c.app.ResultadoLote(id)
		if tela.Emitidas == 3 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if tela.Emitidas != 3 {
		t.Fatalf("resultado: %+v", tela)
	}
	time.Sleep(150 * time.Millisecond) // alguns ciclos da fila: nada mais pode sair
	recebidos, emitidas, _, _, _, _ := c.gov.Copia()
	if len(recebidos) != 3 || len(emitidas) != 3 {
		t.Fatalf("um envio e uma nota por lançamento: %d envios, %d notas", len(recebidos), len(emitidas))
	}
}
