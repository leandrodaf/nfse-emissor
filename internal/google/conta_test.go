package google_test

import (
	"testing"

	"github.com/leandrodaf/nfse-emissor/internal/google"
)

// Conta atual e o nome do Drive na tela (com e sem conta conectada).
func TestContaAtualENomeDoDrive(t *testing.T) {
	g := google.Novo(google.Credenciais{ClientID: "x", ClientSecret: "y"}, google.Endpoints{}, nil)
	d := &google.Drive{G: g}
	if g.ContaAtual() != nil || d.Nome() != "Google Drive" {
		t.Fatalf("sem conta: %v %q", g.ContaAtual(), d.Nome())
	}
	g.Usar(&google.Conta{Email: "ana@gmail.com", Escopos: []string{google.EscopoDrive}})
	if c := g.ContaAtual(); c == nil || c.Email != "ana@gmail.com" || d.Nome() != "Google Drive (ana@gmail.com)" {
		t.Fatalf("com conta: %+v %q", c, d.Nome())
	}
	g.Usar(nil)
	if g.ContaAtual() != nil {
		t.Fatal("desconectado")
	}
}
