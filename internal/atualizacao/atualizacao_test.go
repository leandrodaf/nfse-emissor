package atualizacao

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/leandrodaf/nfse-emissor/internal/edicao"
)

func TestMaisNova(t *testing.T) {
	casos := []struct {
		a, b string
		ok   bool
	}{
		{"1.2.0", "1.1.9", true}, {"1.10.0", "1.9.0", true}, {"2.0.0", "1.99.99", true},
		{"1.2.0", "1.2.0", false}, {"1.1.0", "1.2.0", false}, {"lixo", "1.0.0", false}, {"1.2", "1.0.0", false},
	}
	for _, c := range casos {
		if got := MaisNova(c.a, c.b); got != c.ok {
			t.Errorf("MaisNova(%s, %s) = %v", c.a, c.b, got)
		}
	}
}

func TestUltima(t *testing.T) {
	if edicao.Loja {
		t.Skip("edição da loja: ver TestUltimaNaLoja")
	}
	var resposta string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") == "" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		_, _ = w.Write([]byte(resposta))
	}))
	defer srv.Close()
	resposta = `{"tag_name":"v1.3.0","html_url":"https://github.com/x/y/releases/tag/v1.3.0","draft":false,"prerelease":false}`
	r, err := Ultima(context.Background(), srv.Client(), srv.URL)
	if err != nil || r.Versao != "1.3.0" || r.URL == "" {
		t.Fatalf("release: %+v %v", r, err)
	}
	resposta = `{"tag_name":"v1.4.0-beta","prerelease":true}`
	if _, err := Ultima(context.Background(), srv.Client(), srv.URL); err == nil {
		t.Fatal("prévia não conta")
	}
}

// Edição da loja: nem chega a consultar o GitHub.
func TestUltimaNaLoja(t *testing.T) {
	if !edicao.Loja {
		t.Skip("só no build com -tags loja")
	}
	var pedidos atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		pedidos.Add(1)
		_, _ = w.Write([]byte(`{"tag_name":"v9.0.0","html_url":"https://x","draft":false,"prerelease":false}`))
	}))
	defer srv.Close()
	if _, err := Ultima(context.Background(), srv.Client(), srv.URL); !errors.Is(err, ErrEdicaoDaLoja) || pedidos.Load() != 0 {
		t.Fatalf("esperava ErrEdicaoDaLoja sem consulta: %v (%d pedidos)", err, pedidos.Load())
	}
}
