package fila

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/notas"
	"github.com/leandrodaf/nfse-emissor/internal/sefin/sefinteste"
)

// Cada tentativa guarda o XML enviado e a resposta do governo. Numa correção
// de rejeitada, o XML da tentativa rejeitada não se perde (a DPS troca o dela).
func TestTentativaGuardaXMLEResposta(t *testing.T) {
	c := novoCenario(t, nil)
	cli := c.cliente(cnpjProva)
	c.gov.CodigoRejeicao = "E0206"
	c.gov.Programar(sefinteste.Rejeitar)
	c.iniciar()
	id := c.lancar(cli, 1)[0]
	c.esperar("rejeitada", c.estado(id, notas.Rascunho))

	n := c.nota(id)
	nn := n.Nota
	nn.Valor = 4321
	if err := c.banco.SalvarNota(context.Background(), &nn); err != nil {
		t.Fatal(err)
	}
	_, _ = c.banco.Enfileirar(context.Background(), cli, []int64{id})
	c.fila.Acordar()
	c.esperar("emitida", c.estado(id, notas.Emitida))

	l, err := c.banco.TentativasDaDPS(context.Background(), n.DPSID)
	if err != nil || len(l) != 2 {
		t.Fatalf("duas tentativas: %+v %v", l, err)
	}
	recebidos, _, _, _, _, _ := c.gov.Copia()
	rej, ok := l[0], l[1]
	if rej.Resultado != "rejeitada" || !bytes.Equal(rej.XMLEnviado, recebidos[0]) || !strings.Contains(rej.Resposta, `"Codigo":"E0206"`) {
		t.Fatalf("tentativa rejeitada: %s / %q", rej.Resultado, rej.Resposta)
	}
	if ok.Resultado != "emitida" || !bytes.Equal(ok.XMLEnviado, recebidos[1]) || !strings.Contains(ok.Resposta, `"chaveAcesso"`) ||
		strings.Contains(ok.Resposta, "H4sI") { // sem o XML compactado (gzip em base64)
		t.Fatalf("tentativa emitida: %s / %q", ok.Resultado, ok.Resposta)
	}
	// O código da rejeição fica registrado (candidato a regra se não tiver explicação).
	if l, err := c.banco.Rejeicoes(context.Background()); err != nil || len(l) != 1 || l[0].Codigo != "E0206" || l[0].Vezes != 1 || l[0].UltimaDPS != n.DPSID {
		t.Fatalf("rejeições registradas: %+v %v", l, err)
	}
	if bytes.Equal(rej.XMLEnviado, ok.XMLEnviado) || !bytes.Contains(ok.XMLEnviado, []byte("<vServ>43.21</vServ>")) {
		t.Fatal("o XML da rejeitada fica guardado como foi; o da correção é outro")
	}
}

// Tentar agora: a nota que espera nova tentativa sai na hora, com a mesma
// DPS e o mesmo número, e o governo recebe uma nota só (não duplica).
func TestTentarAgoraAntecipaSemDuplicar(t *testing.T) {
	c := novoCenario(t, func(cfg *Config) { cfg.Esperas = []time.Duration{time.Hour, time.Hour} })
	cli := c.cliente("11222333000181")
	c.gov.Programar(sefinteste.Falhar)
	c.iniciar()
	id := c.lancar(cli, 1)[0]
	c.esperar("esperando nova tentativa", func() bool {
		n := c.nota(id)
		return n.Estado == notas.NaFila && n.Tentativas == 1
	})
	if k, err := c.fila.TentarAgora(context.Background(), 0); err != nil || k != 1 {
		t.Fatalf("antecipar: %d %v", k, err)
	}
	c.esperar("emitida", c.estado(id, notas.Emitida))
	_, emitidas, _, _, _, _ := c.gov.Copia()
	if len(emitidas) != 1 || c.nota(id).DPSNumero != 1 {
		t.Fatalf("uma nota só, mesmo número: %d notas, número %d", len(emitidas), c.nota(id).DPSNumero)
	}
	// Nada esperando: não antecipa nada.
	if k, err := c.fila.TentarAgora(context.Background(), cli); err != nil || k != 0 {
		t.Fatalf("sem nada esperando: %d %v", k, err)
	}
}

// Corrida: muitos "tentar agora" ao mesmo tempo (tela e assistente), enquanto
// a nota falha e é reenviada, não geram nota a mais nem envio paralelo.
func TestTentarAgoraConcorrenteNaoDuplica(t *testing.T) {
	c := novoCenario(t, func(cfg *Config) { cfg.Esperas = []time.Duration{time.Hour, time.Hour, time.Hour} })
	cli := c.cliente("11222333000181")
	c.gov.Programar(sefinteste.Falhar, sefinteste.GerarEPerder)
	c.iniciar()
	id := c.lancar(cli, 1)[0]
	var wg sync.WaitGroup
	parar := make(chan struct{})
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-parar:
					return
				default:
					_, _ = c.fila.TentarAgora(context.Background(), 0)
				}
			}
		}()
	}
	c.esperar("emitida", c.estado(id, notas.Emitida))
	close(parar)
	wg.Wait()
	_, emitidas, _, _, _, _ := c.gov.Copia()
	if len(emitidas) != 1 || c.nota(id).DPSNumero != 1 {
		t.Fatalf("uma nota só, mesmo número: %d notas, número %d", len(emitidas), c.nota(id).DPSNumero)
	}
	if c.nota(id).UltimaTentativa.IsZero() {
		t.Fatal("a hora da última tentativa fica registrada")
	}
}

// Com a fila pausada, tentar agora avisa em vez de antecipar.
func TestTentarAgoraComFilaPausada(t *testing.T) {
	c := novoCenario(t, nil)
	c.iniciar()
	if err := c.fila.Pausar(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := c.fila.TentarAgora(context.Background(), 0); !errors.Is(err, ErrFilaPausada) {
		t.Fatalf("pausada: %v", err)
	}
}
