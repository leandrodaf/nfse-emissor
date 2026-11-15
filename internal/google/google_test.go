package google_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/backup"
	"github.com/leandrodaf/nfse-emissor/internal/google"
	"github.com/leandrodaf/nfse-emissor/internal/google/googleteste"
)

func conectar(t *testing.T, s *googleteste.Servidor) (*google.Google, *google.Conta, error) {
	t.Helper()
	g := google.Novo(google.Credenciais{ClientID: "id", ClientSecret: "s"}, s.Endpoints(), nil)
	ctx, cancelar := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelar()
	c, err := g.Conectar(ctx, s.Consentir, google.EscopoGmail, google.EscopoDrive)
	return g, c, err
}

func TestLoginGmailEDrive(t *testing.T) {
	s := googleteste.Novo(t)
	g, c, err := conectar(t, s)
	if err != nil || c.Email != "ana@gmail.com" || c.Renovacao == "" || !c.Tem(google.EscopoDrive) || !c.Tem(google.EscopoGmail) {
		t.Fatalf("login: %+v %v", c, err)
	}
	ctx := context.Background()
	if err := g.EnviarEmail(ctx, []byte("From: ana@gmail.com\r\nSubject: oi\r\n\r\ncorpo")); err != nil {
		t.Fatal(err)
	}
	if len(s.Enviados) != 1 || !strings.Contains(string(s.Enviados[0]), "Subject: oi") {
		t.Fatalf("gmail: %q", s.Enviados)
	}

	// Outro processo (app reaberto): só o refresh token guardado.
	g2 := google.Novo(google.Credenciais{ClientID: "id"}, s.Endpoints(), nil)
	g2.Usar(c)
	d := &google.Drive{G: g2}
	n1, n2 := backup.NomeArquivo(time.Now().Add(-time.Hour)), backup.NomeArquivo(time.Now())
	for _, n := range []string{n1, n2} {
		if err := d.Enviar(ctx, n, []byte("cifrado:"+n)); err != nil {
			t.Fatal(err)
		}
	}
	l, err := d.Listar(ctx)
	if err != nil || len(l) != 2 {
		t.Fatalf("listar: %+v %v", l, err)
	}
	if b, err := d.Baixar(ctx, n2); err != nil || string(b) != "cifrado:"+n2 {
		t.Fatalf("baixar: %q %v", b, err)
	}
	if err := d.Apagar(ctx, n1); err != nil {
		t.Fatal(err)
	}
	if l, _ := d.Listar(ctx); len(l) != 1 {
		t.Fatalf("depois de apagar: %+v", l)
	}
	pastas := 0
	for _, a := range s.Arquivos {
		if a.Tipo == "application/vnd.google-apps.folder" {
			pastas++
		}
	}
	if pastas != 1 {
		t.Fatalf("uma pasta só: %d", pastas)
	}

	// Permissão retirada: erro claro.
	s.Revogar()
	g3 := google.Novo(google.Credenciais{ClientID: "id"}, s.Endpoints(), nil)
	g3.Usar(c)
	if err := g3.EnviarEmail(ctx, []byte("x")); !errors.Is(err, google.ErrDesconectado) {
		t.Fatalf("revogado: %v", err)
	}
}

func TestLoginRecusado(t *testing.T) {
	s := googleteste.Novo(t)
	s.Recusar = true
	if _, _, err := conectar(t, s); !errors.Is(err, google.ErrCancelado) {
		t.Fatalf("recusado: %v", err)
	}
	if _, err := google.Novo(google.Credenciais{}, s.Endpoints(), nil).Conectar(context.Background(), s.Consentir); err == nil {
		t.Fatal("sem credenciais")
	}
}
