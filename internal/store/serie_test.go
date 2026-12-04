package store

import (
	"context"
	"testing"
	"time"
)

// Série livre: acima de qualquer série já usada pelo CNPJ (DPS ou numeração).
func TestSerieLivre(t *testing.T) {
	s, cli := comCliente(t)
	ctx := context.Background()
	c, _ := s.BuscarCliente(ctx, cli)
	if n, err := s.SerieLivre(ctx, c.CNPJ, c.Municipio, c.Serie); err != nil || n != 2 {
		t.Fatalf("sem nada usado: %d %v", n, err)
	}
	_ = notaEm(t, s, cli, time.Now(), false)                                       // DPS na série 1
	if err := s.AjustarProximoNumero(ctx, c.CNPJ, c.Municipio, 5, 1); err != nil { // numeração na série 5
		t.Fatal(err)
	}
	if n, _ := s.SerieLivre(ctx, c.CNPJ, c.Municipio, c.Serie); n != 6 {
		t.Fatalf("acima da série 5 já usada: %d", n)
	}
	if err := s.DefinirSerie(ctx, cli, 6); err != nil {
		t.Fatal(err)
	}
	if c2, _ := s.BuscarCliente(ctx, cli); c2.Serie != 6 || c2.Ambiente != c.Ambiente || c2.RazaoSocial != c.RazaoSocial {
		t.Fatalf("só a série muda: %+v", c2)
	}
	if err := s.DefinirSerie(ctx, cli, 0); err == nil {
		t.Fatal("série 0 é recusada")
	}
}
