package aplicacao

import (
	"context"
	"crypto/x509"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/ambiente"
	"github.com/leandrodaf/nfse-emissor/internal/cert/icpbrasil"
	"github.com/leandrodaf/nfse-emissor/internal/cofre"
	"github.com/leandrodaf/nfse-emissor/internal/google"
	"github.com/leandrodaf/nfse-emissor/internal/google/googleteste"
	"github.com/leandrodaf/nfse-emissor/internal/sefin"
)

func TestEntrarComGoogleEmailEDrive(t *testing.T) {
	g := googleteste.Novo(t)
	comGoogle := func(cfg *Config) {
		cfg.Google = google.Credenciais{ClientID: "id-teste", ClientSecret: "s"}
		cfg.GoogleEndpoints = g.Endpoints()
		cfg.AbrirNavegador = g.Consentir
		cfg.KDFBackup = &kdfLeve
	}
	c := novoCenarioEmissao(t, comGoogle)
	if i := c.app.ContaGoogle(); !i.Disponivel || i.Conectado {
		t.Fatalf("antes: %+v", i)
	}
	if p, _ := c.app.PrimeirosPassos(); len(p.Passos) != 3 || p.Passos[0].Chave != "google" || p.Passos[0].Feito {
		t.Fatalf("primeiros passos começam pela conta Google: %+v", p.Passos)
	}
	r := c.app.EntrarComGoogle()
	if !r.OK || !strings.Contains(r.Titulo, "ana@gmail.com") {
		t.Fatalf("entrar: %+v", r)
	}
	if p, _ := c.app.PrimeirosPassos(); !p.Passos[0].Feito || !p.Passos[1].Feito || p.Pendentes != 1 {
		t.Fatalf("depois do Google, só falta a senha de backup: %+v", p)
	}
	if i := c.app.ContaGoogle(); !i.Conectado || !i.UsaEmail || !i.UsaDrive || i.Email != "ana@gmail.com" {
		t.Fatalf("depois: %+v", i)
	}
	if len(g.Enviados) != 1 || !strings.Contains(string(g.Enviados[0]), "Notefy") {
		t.Fatalf("e-mail de teste pela Gmail API: %d", len(g.Enviados))
	}
	// Backup direto no Drive, só com a senha de backup.
	if r := c.app.ConfigurarBackup("senha de backup boa", "senha de backup boa", "drive", ""); !r.OK {
		t.Fatalf("backup no Drive: %+v", r)
	}
	tb, _ := c.app.Backup()
	if tb.Destino != "drive" || len(tb.Copias) != 1 || tb.DriveConta != "ana@gmail.com" {
		t.Fatalf("tela do backup: %+v", tb)
	}
	// Bloquear e abrir de novo: a conta continua conectada (guardada no cofre).
	c.app.Bloquear()
	if r := c.app.AbrirCofre("senha mestra boa"); !r.OK {
		t.Fatal(r)
	}
	if i := c.app.ContaGoogle(); !i.Conectado {
		t.Fatal("a conta Google volta ao abrir o app")
	}

	// Computador novo: entrar com o Google e restaurar do Drive.
	Encerrar(c.app)
	_ = c.app.cfg.Cofre.Apagar()
	cfg := Config{Versao: "teste", ArquivoBanco: filepath.Join(t.TempDir(), "nfse.db"), Cofre: cofre.NovoParaTeste("nfse-emissor-teste"),
		ICP:         icpbrasil.NovoConjunto([]*x509.Certificate{c.cadeia.Raiz}, nil),
		OpcoesSefin: func(a ambiente.Ambiente) sefin.Opcoes { return c.gov.Opcoes(a) }, IntervaloGuardiao: 20 * time.Millisecond}
	comGoogle(&cfg)
	novo := Nova(cfg)
	Iniciar(novo, context.Background())
	defer Encerrar(novo)
	copias, err := novo.CopiasNoGoogle()
	if err != nil || len(copias) != 1 {
		t.Fatalf("cópias no Drive: %+v %v", copias, err)
	}
	if r := novo.RestaurarDoGoogle(copias[0].Nome, "senha de backup boa", "senha mestra boa"); !r.OK {
		t.Fatalf("restaurar do Drive: %+v", r)
	}
	if i := novo.ContaGoogle(); !i.Conectado || !i.UsaDrive {
		t.Fatalf("depois de restaurar continua no Drive: %+v", i)
	}
	if r := novo.DesconectarGoogle(); !r.OK {
		t.Fatal(r)
	}
	if i := novo.ContaGoogle(); i.Conectado || i.UsaEmail {
		t.Fatalf("desconectado: %+v", i)
	}
}

func TestSemLoginDoGoogleNoBuild(t *testing.T) {
	c := novoCenarioEmissao(t)
	if i := c.app.ContaGoogle(); i.Disponivel {
		t.Fatal("sem credenciais o botão some")
	}
	if r := c.app.EntrarComGoogle(); r.OK {
		t.Fatal("sem credenciais")
	}
}
