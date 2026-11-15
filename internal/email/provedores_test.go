package email

import (
	"context"
	"errors"
	"net"
	"testing"
)

func TestProvedorDe(t *testing.T) {
	antes := BuscaMX
	defer func() { BuscaMX = antes }()
	BuscaMX = func(_ context.Context, d string) ([]*net.MX, error) {
		switch d {
		case "salaodaana.com.br":
			return []*net.MX{{Host: "aspmx.l.google.com."}}, nil
		case "empresa.com":
			return []*net.MX{{Host: "empresa-com.mail.protection.outlook.com."}}, nil
		}
		return nil, errors.New("sem MX")
	}
	casos := map[string]string{
		"Ana@Gmail.com": "smtp.gmail.com", "x@hotmail.com.br": "smtp-mail.outlook.com", "x@yahoo.com.br": "smtp.mail.yahoo.com",
		"x@icloud.com": "smtp.mail.me.com", "ana@salaodaana.com.br": "smtp.gmail.com", "x@empresa.com": "smtp.office365.com",
	}
	for end, srv := range casos {
		p, ok := ProvedorDe(context.Background(), end)
		if !ok || p.Servidor != srv {
			t.Errorf("%s: %+v %v", end, p, ok)
		}
	}
	if _, ok := ProvedorDe(context.Background(), "x@desconhecido.net"); ok {
		t.Error("desconhecido não deveria ser reconhecido")
	}
	p, _ := ProvedorDe(context.Background(), "a@gmail.com")
	if p.LimparSenha(" abcd efgh ijkl mnop ") != "abcdefghijklmnop" || len(p.Passos) != 3 || p.Passos[1].Link == "" {
		t.Fatalf("gmail: %+v", p)
	}
}
