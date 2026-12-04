package acesso

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestPapeis(t *testing.T) {
	for _, p := range Papeis {
		if !p.Valido() || !p.Pode(Ver) {
			t.Errorf("%s: todo papel vê", p)
		}
	}
	if !Administrador.Pode(Equipe) || Operador.Pode(Equipe) || Financeiro.Pode(Emitir) || Consulta.Pode(Lancar) {
		t.Error("permissões dos papéis erradas")
	}
	if !Operador.Pode(Emitir) || !Operador.Pode(Cancelar) || Operador.Pode(Certificados) || Operador.Pode(Configurar) {
		t.Error("operador emite e cancela, mas não mexe em certificado nem configuração")
	}
	if !Financeiro.Pode(Honorarios) || Operador.Pode(Honorarios) {
		t.Error("honorários são do financeiro e do administrador")
	}
	if Papel("dono").Valido() {
		t.Error("papel inventado")
	}
}

func TestExigir(t *testing.T) {
	a := Ator{Nome: "Bia", Papel: Consulta}
	err := a.Exigir(Emitir)
	if !errors.Is(err, ErrSemPermissao) || !strings.Contains(err.Error(), "Bia (Só consulta) não pode emitir notas") {
		t.Fatalf("erro = %v", err)
	}
	if (Ator{Papel: Administrador}).Exigir(Equipe) != nil {
		t.Fatal("administrador pode tudo")
	}
}

func TestValidar(t *testing.T) {
	if e := Validar("Ana Lima", " Ana.Lima ", Operador); len(e) != 0 {
		t.Fatalf("válido: %v", e)
	}
	e := Validar(" ", "ana lima", "chefe")
	if e["nome"] == "" || e["login"] == "" || e["papel"] == "" {
		t.Fatalf("erros = %v", e)
	}
	if NormalizarLogin(" Ana.Lima ") != "ana.lima" {
		t.Fatal("login normalizado")
	}
}

func TestConferirMudanca(t *testing.T) {
	dono := Usuario{ID: 1, Papel: Administrador, Ativo: true, Dono: true}
	bia := Usuario{ID: 2, Papel: Administrador, Ativo: true}
	caio := Usuario{ID: 3, Papel: Operador, Ativo: true}
	equipe := []Usuario{dono, bia, caio}

	rebaixado := dono
	rebaixado.Papel = Operador
	if !errors.Is(ConferirMudanca(equipe, dono, rebaixado), ErrDono) {
		t.Error("dono não é rebaixado")
	}
	inativo := dono
	inativo.Ativo = false
	if !errors.Is(ConferirMudanca(equipe, dono, inativo), ErrDono) {
		t.Error("dono não é desativado")
	}
	biaOp := bia
	biaOp.Papel = Operador
	if ConferirMudanca(equipe, bia, biaOp) != nil {
		t.Error("ainda sobra o dono como administrador")
	}
	// Equipe sem dono (ex.: dados antigos): o último administrador não sai.
	if !errors.Is(ConferirMudanca([]Usuario{bia, caio}, bia, biaOp), ErrUltimoAdministrador) {
		t.Error("último administrador")
	}
	caioAdm := caio
	caioAdm.Papel = Administrador
	if ConferirMudanca(equipe, caio, caioAdm) != nil {
		t.Error("promover é livre")
	}
}

func TestSessaoLocal(t *testing.T) {
	ctx := context.Background()
	var s SessaoLocal
	if _, ok := s.Atual(ctx); ok {
		t.Fatal("começa sem ninguém")
	}
	s.Entrar(ctx, Ator{ID: 2, Nome: "Bia", Papel: Operador})
	if a, ok := s.Atual(ctx); !ok || a.Nome != "Bia" {
		t.Fatalf("atual = %+v %v", a, ok)
	}
	s.Sair(ctx)
	if _, ok := s.Atual(ctx); ok {
		t.Fatal("saiu")
	}
}
