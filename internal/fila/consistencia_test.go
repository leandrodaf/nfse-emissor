package fila

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/ambiente"
	"github.com/leandrodaf/nfse-emissor/internal/cert"
	"github.com/leandrodaf/nfse-emissor/internal/notas"
	"github.com/leandrodaf/nfse-emissor/internal/sefin"
	"github.com/leandrodaf/nfse-emissor/internal/store"
)

// Provas da especificação ("Consistência" → "Como provar"): queda do app em
// cada passo do envio, internet cortada no meio do lote e governo lento. Em
// todas, no fim: no máximo uma nota no governo por DPS e nenhum número gasto à toa.

const cnpjProva = "11222333000181"

// reabrir simula fechar e abrir o app: para a fila atual (como se o processo
// morresse) e liga outra, nova, sobre o mesmo banco e o mesmo governo.
func (c *cenario) reabrir() {
	c.t.Helper()
	c.fila.Parar()
	c.fila = Nova(c.cfg)
	c.iniciar()
}

// umaNotaPorDPS confere o governo e o banco depois da recuperação.
func (c *cenario) umaNotaPorDPS(id int64, enviosMax int) {
	c.t.Helper()
	c.esperar("nota emitida", c.estado(id, notas.Emitida))
	n := c.nota(id)
	recebidos, emitidas, _, _, _, _ := c.gov.Copia()
	if len(emitidas) != 1 || emitidas[n.DPSID] == "" {
		c.t.Fatalf("o governo deveria ter exatamente 1 nota (a da DPS %s): %v", n.DPSID, emitidas)
	}
	if len(recebidos) > enviosMax {
		c.t.Fatalf("envios ao governo: %d (máximo %d)", len(recebidos), enviosMax)
	}
	if n.DPSNumero != 1 || n.ChaveAcesso != emitidas[n.DPSID] {
		c.t.Fatalf("nota: número %d, chave %q", n.DPSNumero, n.ChaveAcesso)
	}
	if prox, _ := c.banco.ProximoNumero(context.Background(), cnpjProva, "3513801", 1); prox != 2 {
		c.t.Fatalf("nenhum número a mais pode ter sido gasto: próximo = %d", prox)
	}
}

// reservar deixa a nota numerada e assinada de verdade no banco (o mesmo
// passo da fila), no estado pedido, como se o app tivesse morrido logo depois.
func (c *cenario) reservar(cli int64, estado store.Estado) (int64, string) {
	c.t.Helper()
	ctx := context.Background()
	n := &notas.Nota{ClienteID: cli, DataServico: notas.Dia(time.Now()), Valor: 1000}
	if err := c.banco.SalvarNota(ctx, n); err != nil {
		c.t.Fatal(err)
	}
	if k, err := c.banco.Enfileirar(ctx, cli, []int64{n.ID}); err != nil || k != 1 {
		c.t.Fatalf("enfileirar: %d %v", k, err)
	}
	cliente, err := c.banco.BuscarCliente(ctx, cli)
	if err != nil {
		c.t.Fatal(err)
	}
	c.mu.Lock()
	certificado := c.certs[cli]
	c.mu.Unlock()
	reg, err := c.fila.garantirDPS(ctx, *c.nota(n.ID), cliente, certificado)
	if err != nil {
		c.t.Fatal(err)
	}
	if estado == store.Enviando {
		if err := c.banco.MudarEstado(ctx, reg.ID, store.Assinada, store.Enviando, ""); err != nil {
			c.t.Fatal(err)
		}
	}
	return n.ID, reg.ID
}

// Morte do app em cada passo da sequência de envio (passos montados no banco).
func TestQuedaDoAppEmCadaPasso(t *testing.T) {
	casos := []struct {
		nome       string
		estado     store.Estado
		govTemNota bool
		enviosMax  int
	}{
		// Numerou e assinou, caiu antes de enviar: confere e envia uma vez.
		{"assinada, antes do envio", store.Assinada, false, 1},
		// Caiu com a DPS "enviando" e o governo não recebeu: confere (incerta)
		// até ter certeza e só então envia, com o mesmo número.
		{"enviando, governo não recebeu", store.Enviando, false, 1},
		// Caiu com a DPS "enviando" e o governo gerou: só registra, sem reenviar.
		{"enviando, governo gerou", store.Enviando, true, 0},
	}
	for _, cs := range casos {
		t.Run(cs.nome, func(t *testing.T) {
			c := novoCenario(t, nil)
			cli := c.cliente(cnpjProva)
			id, idDPS := c.reservar(cli, cs.estado)
			if cs.govTemNota {
				c.gov.MarcarEmitida(idDPS)
			}
			c.iniciar() // "abre o app"
			c.umaNotaPorDPS(id, cs.enviosMax)
			if c.nota(id).DPSID != idDPS {
				t.Fatal("a nota tem de sair com o Id reservado antes da queda")
			}
		})
	}
}

// Morte do app de verdade, no meio da requisição: a fila para com o envio em
// curso; o governo termina e gera a nota sem o app saber. Ao reabrir, o app
// consulta e só registra.
func TestQuedaDoAppNoMeioDoEnvio(t *testing.T) {
	c := novoCenario(t, nil)
	c.gov.Atraso = 400 * time.Millisecond
	cli := c.cliente(cnpjProva)
	c.iniciar()
	id := c.lancar(cli, 1)[0]
	c.esperar("envio em curso", func() bool {
		recebidos, _, _, _, _, _ := c.gov.Copia()
		return len(recebidos) == 1
	})
	c.fila.Parar() // o app morre com a requisição no ar
	c.esperar("governo gera a nota", func() bool {
		_, emitidas, _, _, _, _ := c.gov.Copia()
		return len(emitidas) == 1
	})
	if e := c.nota(id).Estado; e == notas.Emitida {
		t.Fatal("o app parou antes da resposta: não poderia saber da nota")
	}
	c.gov.Atraso = 0
	c.fila = Nova(c.cfg)
	c.iniciar()
	c.umaNotaPorDPS(id, 1)
}

// Já emitida e gravada: reabrir o app não manda nada de novo.
func TestReabrirDepoisDeEmitidaNaoReenvia(t *testing.T) {
	c := novoCenario(t, nil)
	cli := c.cliente(cnpjProva)
	c.iniciar()
	id := c.lancar(cli, 1)[0]
	c.esperar("emitida", c.estado(id, notas.Emitida))
	c.reabrir()
	time.Sleep(200 * time.Millisecond) // alguns ciclos da fila
	c.umaNotaPorDPS(id, 1)
}

// conexaoFalsa liga e desliga a "internet" do teste.
type conexaoFalsa struct{ online atomic.Bool }

func (x *conexaoFalsa) Online() bool { return x.online.Load() }
func (x *conexaoFalsa) SemInternet(_ context.Context, _ error) bool {
	return !x.online.Load()
}

// Internet cai no meio do lote: o que estava no ar termina (ou fica incerto e é
// conferido), nada novo sai sem conexão, nenhuma tentativa é gasta e, quando
// volta, o lote termina na ordem, uma nota por DPS.
func TestInternetCaiNoMeioDoLote(t *testing.T) {
	net := &conexaoFalsa{}
	net.online.Store(true)
	c := novoCenario(t, func(cfg *Config) { cfg.Conexao = net })
	c.gov.Atraso = 30 * time.Millisecond
	cli := c.cliente(cnpjProva)
	c.iniciar()
	ids := c.lancar(cli, 6)
	c.esperar("duas emitidas", c.estado(ids[1], notas.Emitida))

	net.online.Store(false) // corta a internet com o lote pela metade
	recebidosAoCair, _, _, _, _, _ := c.gov.Copia()
	time.Sleep(400 * time.Millisecond) // vários ciclos sem internet
	recebidosOffline, _, _, _, _, _ := c.gov.Copia()
	if len(recebidosOffline) > len(recebidosAoCair)+1 { // no máximo o que já estava no ar
		t.Fatalf("sem internet nada novo sai: %d → %d envios", len(recebidosAoCair), len(recebidosOffline))
	}
	if c.nota(ids[len(ids)-1]).Estado == notas.Emitida {
		t.Fatal("o corte tinha de pegar o lote pela metade")
	}
	for _, id := range ids {
		if n := c.nota(id); n.Estado == notas.Atencao {
			t.Fatalf("sem internet não gasta tentativa nem pede atenção: %+v", n)
		}
	}

	net.online.Store(true)
	c.fila.Acordar()
	for _, id := range ids {
		c.esperar("emitida depois da volta", c.estado(id, notas.Emitida))
	}
	_, emitidas, ordem, _, _, _ := c.gov.Copia()
	if len(emitidas) != 6 || len(ordem) != 6 {
		t.Fatalf("6 notas, uma por DPS: %d", len(emitidas))
	}
	for i, id := range ids {
		if n := c.nota(id); n.DPSNumero != int64(i+1) || ordem[i] != n.DPSID {
			t.Fatalf("nota %d: número %d, ordem no governo %v", i, n.DPSNumero, ordem)
		}
	}
}

// Governo lento, mas dentro do tempo limite: o lote sai inteiro, na ordem,
// sem nenhum reenvio.
func TestGovernoLentoDentroDoPrazo(t *testing.T) {
	c := novoCenario(t, nil)
	c.gov.Atraso = 150 * time.Millisecond
	cli := c.cliente(cnpjProva)
	c.iniciar()
	ids := c.lancar(cli, 3)
	for _, id := range ids {
		c.esperar("emitida", c.estado(id, notas.Emitida))
	}
	recebidos, emitidas, _, _, _, _ := c.gov.Copia()
	if len(recebidos) != 3 || len(emitidas) != 3 {
		t.Fatalf("3 envios e 3 notas: %d e %d", len(recebidos), len(emitidas))
	}
}

// Governo mais lento que o tempo limite do app: a resposta não chega, a nota
// fica incerta e o app consulta antes de qualquer reenvio. Quando o governo
// termina e gera a nota, a consulta acha e o app só registra: um envio só.
func TestGovernoLentoAlemDoPrazoNaoDuplica(t *testing.T) {
	var c *cenario
	c = novoCenario(t, func(cfg *Config) {
		cfg.Sefin = func(cc *cert.Certificado, a ambiente.Ambiente) (*sefin.Cliente, error) {
			op := c.gov.Opcoes(a)
			op.Timeout = 150 * time.Millisecond
			return sefin.Novo(cc.TLS(), op)
		}
		cfg.Esperas = []time.Duration{20 * time.Millisecond, 20 * time.Millisecond, 20 * time.Millisecond}
		// A 2ª consulta só depois de o governo terminar (400 ms).
		cfg.IntervaloIncerta = 600 * time.Millisecond
	})
	c.gov.Atraso = 400 * time.Millisecond
	cli := c.cliente(cnpjProva)
	c.iniciar()
	id := c.lancar(cli, 1)[0]
	c.umaNotaPorDPS(id, 1)
}
