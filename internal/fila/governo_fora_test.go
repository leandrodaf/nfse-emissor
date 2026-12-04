package fila

import (
	"sync/atomic"
	"testing"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/ambiente"
	"github.com/leandrodaf/nfse-emissor/internal/cert"
	"github.com/leandrodaf/nfse-emissor/internal/notas"
	"github.com/leandrodaf/nfse-emissor/internal/sefin"
)

// Governo fora do ar (a conexão nem abre; a internet está boa): a fila
// inteira pausa sem gastar tentativas nem pedir atenção, avisa, e retoma
// sozinha quando o governo volta.
func TestGovernoForaDoArPausaAFilaInteira(t *testing.T) {
	var fora atomic.Bool
	fora.Store(true)
	var c *cenario
	c = novoCenario(t, func(cfg *Config) {
		cfg.Sefin = func(cc *cert.Certificado, a ambiente.Ambiente) (*sefin.Cliente, error) {
			op := c.gov.Opcoes(a)
			if fora.Load() {
				op.BaseURL, op.BaseURLADN = "https://127.0.0.1:1/SefinNacional", "https://127.0.0.1:1" // porta fechada
			}
			return sefin.Novo(cc.TLS(), op)
		}
	})
	a := c.cliente(cnpjProva)
	b := c.cliente("45997418000153")
	c.iniciar()
	ids := append(c.lancar(a, 2), c.lancar(b, 2)...)

	c.esperar("fila pausada pelo governo", func() bool { return !c.fila.Situacao().GovernoForaAte.IsZero() })
	time.Sleep(300 * time.Millisecond) // várias esperas: a fila tenta de tempos em tempos
	for _, id := range ids {
		n := c.nota(id)
		if n.Estado != notas.NaFila || n.Tentativas != 0 {
			t.Fatalf("governo fora não gasta tentativa nem pede atenção: %+v", n)
		}
	}
	if recebidos, _, _, _, _, _ := c.gov.Copia(); len(recebidos) != 0 {
		t.Fatalf("nada chegou ao governo: %d", len(recebidos))
	}

	fora.Store(false) // o governo voltou
	for _, id := range ids {
		c.esperar("emitida quando o governo volta", c.estado(id, notas.Emitida))
	}
	_, emitidas, _, _, _, _ := c.gov.Copia()
	if len(emitidas) != 4 {
		t.Fatalf("4 notas, uma por DPS: %d", len(emitidas))
	}
	for i, id := range ids {
		if n := c.nota(id); n.DPSNumero != int64(i%2+1) {
			t.Fatalf("nota %d: número %d", i, n.DPSNumero)
		}
	}
	if !c.fila.Situacao().GovernoForaAte.IsZero() {
		t.Fatal("governo de volta: a fila não está mais pausada")
	}
}

// Ajustar os envios ao mesmo tempo vale na hora: com 1, um cliente por vez.
func TestEnviosSimultaneosAjustados(t *testing.T) {
	c := novoCenario(t, nil)
	c.gov.Atraso = 40 * time.Millisecond
	if err := c.fila.DefinirEnviosSimultaneos(0); err == nil {
		t.Fatal("0 é recusado")
	}
	if err := c.fila.DefinirEnviosSimultaneos(1); err != nil {
		t.Fatal(err)
	}
	a := c.cliente(cnpjProva)
	b := c.cliente("45997418000153")
	c.iniciar()
	ids := append(c.lancar(a, 2), c.lancar(b, 2)...)
	for _, id := range ids {
		c.esperar("emitida", c.estado(id, notas.Emitida))
	}
	if _, _, _, maxEmCurso, _, _ := c.gov.Copia(); maxEmCurso != 1 {
		t.Fatalf("um envio por vez: %d", maxEmCurso)
	}
}

