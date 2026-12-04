package atualizacao

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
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
