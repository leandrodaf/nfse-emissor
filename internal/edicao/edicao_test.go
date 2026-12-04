package edicao

import "testing"

func TestNome(t *testing.T) {
	if Loja && Nome() != NomeLoja {
		t.Fatalf("edição da loja sem rótulo: %q", Nome())
	}
	if !Loja && Nome() != "" {
		t.Fatalf("edição de fora da loja não tem rótulo: %q", Nome())
	}
}
