package store

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/leandrodaf/nfse-emissor/internal/acesso"
)

func TestUsuarios(t *testing.T) {
	ctx := context.Background()
	s := abrir(t, filepath.Join(t.TempDir(), "nfse.db"))

	if _, err := s.Dono(ctx); !errors.Is(err, ErrUsuarioNaoEncontrado) {
		t.Fatalf("sem dono ainda: %v", err)
	}
	donoID, err := s.CriarUsuario(ctx, acesso.Usuario{Nome: "Leandro", Login: "leandro", Papel: acesso.Administrador, Dono: true, Ativo: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CriarUsuario(ctx, acesso.Usuario{Nome: "Outro dono", Login: "x", Papel: acesso.Administrador, Dono: true, Ativo: true}, nil); err == nil {
		t.Fatal("só um dono")
	}
	biaID, err := s.CriarUsuario(ctx, acesso.Usuario{Nome: "Bia", Login: " Bia ", Papel: acesso.Operador, Ativo: true, TrocarSenha: true}, []byte("cred-1"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CriarUsuario(ctx, acesso.Usuario{Nome: "Bia 2", Login: "bia", Papel: acesso.Consulta, Ativo: true}, nil); !errors.Is(err, ErrLoginEmUso) {
		t.Fatalf("login repetido: %v", err)
	}
	if _, err := s.CriarUsuario(ctx, acesso.Usuario{Nome: "Zé", Login: "ze", Papel: "chefe", Ativo: true}, nil); err == nil {
		t.Fatal("papel inválido barrado pelo banco")
	}

	u, err := s.UsuarioPorLogin(ctx, "BIA")
	if err != nil || u.ID != biaID || u.Papel != acesso.Operador || !u.TrocarSenha || u.Dono {
		t.Fatalf("por login = %+v %v", u, err)
	}
	u.Papel, u.Login = acesso.Financeiro, "bia.lima"
	if err := s.AtualizarUsuario(ctx, *u); err != nil {
		t.Fatal(err)
	}
	if err := s.TrocarCredencial(ctx, biaID, []byte("cred-2"), false); err != nil {
		t.Fatal(err)
	}
	if err := s.TrocarCredencial(ctx, donoID, []byte("x"), false); !errors.Is(err, ErrUsuarioNaoEncontrado) {
		t.Fatalf("dono não tem credencial: %v", err)
	}
	if c, _ := s.Credencial(ctx, biaID); string(c) != "cred-2" {
		t.Fatalf("credencial = %q", c)
	}
	if err := s.MarcarUso(ctx, biaID); err != nil {
		t.Fatal(err)
	}
	l, err := s.Usuarios(ctx)
	if err != nil || len(l) != 2 || !l[0].Dono || l[1].Login != "bia.lima" || l[1].Papel != acesso.Financeiro || l[1].TrocarSenha || l[1].UltimoUso.IsZero() {
		t.Fatalf("equipe = %+v %v", l, err)
	}
	if err := s.AuditarPessoa(ctx, biaID, "Bia", "Entrou no app", 0, 0, ""); err != nil {
		t.Fatal(err)
	}
}
