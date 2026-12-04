package aplicacao

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Computador ativo: a marca fica junto das cópias. Este computador se marca;
// quando outro assume, este para de emitir (fila e botão Emitir) e avisa; ao
// "Usar este computador", volta a emitir.
func TestComputadorAtivo(t *testing.T) {
	c := novoCenarioEmissao(t, func(cfg *Config) { cfg.KDFBackup = &kdfLeve; cfg.IntervaloGuardiao = time.Hour })
	id := c.clientePronto(t)
	pasta := t.TempDir()
	if r := c.app.ConfigurarBackup("senha de backup boa", "senha de backup boa", "pasta", pasta); !r.OK {
		t.Fatal(r)
	}
	ctx := context.Background()
	c.app.conferirComputadorAtivo(ctx, true)
	var m marcaAtivo
	b, err := os.ReadFile(filepath.Join(pasta, arquivoAtivo))
	if err != nil || json.Unmarshal(b, &m) != nil {
		t.Fatalf("sem marca, este computador se marca: %v", err)
	}
	meu, _ := c.app.instalacaoID()
	if m.Instalacao != meu || c.app.bloqueioDeComputador() != "" {
		t.Fatalf("marca: %+v", m)
	}

	// Outro computador assume (restaurou o backup lá).
	outro, _ := json.Marshal(marcaAtivo{Instalacao: strings.Repeat("ab", 16), Nome: "notebook-da-ana", Desde: time.Now()})
	if err := os.WriteFile(filepath.Join(pasta, arquivoAtivo), outro, 0o600); err != nil {
		t.Fatal(err)
	}
	c.app.conferirComputadorAtivo(ctx, true)
	if aviso := c.app.bloqueioDeComputador(); !strings.Contains(aviso, "Outro computador (notebook-da-ana)") {
		t.Fatalf("bloqueio: %q", aviso)
	}
	if e := c.app.Estado(); !strings.Contains(e.Aviso, "notebook-da-ana") || !e.OutroComputador {
		t.Fatalf("aviso no topo: %q", e.Aviso)
	}
	_ = c.app.SalvarNota(id, NotaLinha{DataServico: hoje(), Valor: "85,00", ServicoID: "0"})
	if r := c.app.Emitir(id, 1); r.OK || !strings.Contains(r.Erro, "Outro computador") {
		t.Fatalf("emitir bloqueado: %+v", r)
	}

	// Volta a ser este.
	if r := c.app.UsarEsteComputador(); !r.OK {
		t.Fatalf("usar este: %+v", r)
	}
	if aviso := c.app.bloqueioDeComputador(); aviso != "" {
		t.Fatalf("liberado: %q", aviso)
	}
	b, _ = os.ReadFile(filepath.Join(pasta, arquivoAtivo))
	_ = json.Unmarshal(b, &m)
	if m.Instalacao != meu {
		t.Fatalf("a marca é deste de novo: %+v", m)
	}
	if r := c.app.Emitir(id, 1); !r.OK {
		t.Fatalf("emitir liberado: %+v", r)
	}
}

// O identificador deste computador fica fora do banco e é estável.
func TestInstalacaoID(t *testing.T) {
	c := novoCenarioEmissao(t)
	a, err := c.app.instalacaoID()
	b, _ := c.app.instalacaoID()
	if err != nil || len(a) != 32 || a != b {
		t.Fatalf("id: %q %q %v", a, b, err)
	}
}
