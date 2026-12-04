package acesso

import (
	"errors"
	"strings"
	"testing"
)

// A matriz de permissões é regra de segurança: travada aqui para uma mudança
// sem querer (ex.: Operador ganhar "equipe") quebrar o teste.
func TestMatrizDePermissoes(t *testing.T) {
	todas := []Permissao{Ver, Lancar, Emitir, Cancelar, Clientes, Certificados, Honorarios, Comunicacao, Configurar, Equipe}
	esperado := map[Papel][]Permissao{
		Administrador: todas,
		Operador:      {Ver, Lancar, Emitir, Cancelar, Comunicacao},
		Financeiro:    {Ver, Honorarios, Comunicacao},
		Consulta:      {Ver},
	}
	for _, papel := range Papeis {
		pode := map[Permissao]bool{}
		for _, p := range esperado[papel] {
			pode[p] = true
		}
		for _, perm := range todas {
			if papel.Pode(perm) != pode[perm] {
				t.Errorf("%s pode %s = %v, esperado %v", papel, perm, papel.Pode(perm), pode[perm])
			}
		}
		if len(papel.Permissoes()) != len(esperado[papel]) {
			t.Errorf("%s: %v", papel, papel.Permissoes())
		}
	}
	// Só o administrador mexe em equipe, configurações, certificados e cadastro.
	for _, perm := range []Permissao{Equipe, Configurar, Certificados, Clientes} {
		for _, papel := range Papeis {
			if papel != Administrador && papel.Pode(perm) {
				t.Errorf("%s não pode %s", papel, perm)
			}
		}
	}
	// Papel desconhecido não pode nada.
	var estranho Papel = "dono-supremo"
	if estranho.Valido() || estranho.Pode(Ver) || len(estranho.Permissoes()) != 0 {
		t.Fatal("papel desconhecido")
	}
	// Permissoes devolve cópia: mexer nela não muda o papel.
	l := Operador.Permissoes()
	l[0] = Equipe
	if Operador.Pode(Equipe) {
		t.Fatal("a lista devolvida é uma cópia")
	}
}

func TestRotulosEDescricoes(t *testing.T) {
	vistos := map[string]bool{}
	for _, papel := range Papeis {
		if papel.Rotulo() == "" || papel.Rotulo() == string(papel) || papel.Descricao() == "" {
			t.Errorf("%s sem rótulo ou descrição", papel)
		}
	}
	if Papel("x").Rotulo() != "x" || Papel("x").Descricao() != "" {
		t.Error("papel desconhecido mostra o próprio nome e sem descrição")
	}
	for _, perm := range []Permissao{Ver, Lancar, Emitir, Cancelar, Clientes, Certificados, Honorarios, Comunicacao, Configurar, Equipe} {
		r := perm.Rotulo()
		if r == "" || vistos[r] {
			t.Errorf("rótulo de %s: %q", perm, r)
		}
		vistos[r] = true
	}
	if Permissao("x").Rotulo() != "x" {
		t.Error("permissão desconhecida mostra o próprio nome")
	}
}

func TestUsuarioParaAtor(t *testing.T) {
	u := Usuario{ID: 7, Nome: "Bia", Papel: Financeiro, Dono: false, Ativo: true}
	a := u.Ator()
	if a.ID != 7 || a.Nome != "Bia" || a.Papel != Financeiro || a.Dono {
		t.Fatalf("ator: %+v", a)
	}
	err := a.Exigir(Emitir)
	if !errors.Is(err, ErrSemPermissao) || !strings.Contains(err.Error(), "Bia (Financeiro) não pode emitir notas") {
		t.Fatalf("mensagem: %v", err)
	}
	if a.Exigir(Honorarios) != nil {
		t.Fatal("financeiro cuida dos honorários")
	}
}
