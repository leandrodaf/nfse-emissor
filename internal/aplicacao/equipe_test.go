package aplicacao

import (
	"database/sql"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"reflect"
	"strings"
	"testing"

	"github.com/leandrodaf/nfse-emissor/internal/acesso"
)

// Todo método exposto à tela está na tabela de permissões, e o que não é
// livre nem "ver" começa conferindo exatamente a permissão da tabela.
func TestTodoMetodoTemPermissao(t *testing.T) {
	tipo := reflect.TypeOf(&App{})
	for i := range tipo.NumMethod() {
		nome := tipo.Method(i).Name
		if _, ok := permissaoDoMetodo[nome]; !ok {
			t.Errorf("%s não está em permissaoDoMetodo (permissoes.go): classifique o método novo", nome)
		}
	}
	for nome := range permissaoDoMetodo {
		if _, ok := tipo.MethodByName(nome); !ok {
			t.Errorf("%s está em permissaoDoMetodo mas não existe mais", nome)
		}
	}

	fset := token.NewFileSet()
	pacotes, err := parser.ParseDir(fset, ".", func(fi fs.FileInfo) bool {
		return !strings.HasSuffix(fi.Name(), "_test.go")
	}, 0)
	if err != nil {
		t.Fatal(err)
	}
	confere := map[string]string{} // método → permissão que o código confere
	for _, p := range pacotes {
		for _, f := range p.Files {
			for _, d := range f.Decls {
				fn, ok := d.(*ast.FuncDecl)
				if !ok || fn.Recv == nil || !fn.Name.IsExported() || fn.Body == nil {
					continue
				}
				ast.Inspect(fn.Body, func(n ast.Node) bool {
					call, ok := n.(*ast.CallExpr)
					if !ok {
						return true
					}
					sel, ok := call.Fun.(*ast.SelectorExpr)
					if !ok || sel.Sel.Name != "exigir" || len(call.Args) != 1 {
						return true
					}
					if arg, ok := call.Args[0].(*ast.SelectorExpr); ok && confere[fn.Name.Name] == "" {
						confere[fn.Name.Name] = arg.Sel.Name
					}
					return true
				})
			}
		}
	}
	nomes := map[acesso.Permissao]string{acesso.Lancar: "Lancar", acesso.Emitir: "Emitir", acesso.Cancelar: "Cancelar",
		acesso.Clientes: "Clientes", acesso.Certificados: "Certificados", acesso.Honorarios: "Honorarios",
		acesso.Comunicacao: "Comunicacao", acesso.Configurar: "Configurar", acesso.Equipe: "Equipe"}
	for metodo, perm := range permissaoDoMetodo {
		if perm == "" || perm == acesso.Ver {
			continue
		}
		if got := confere[metodo]; got != nomes[perm] {
			t.Errorf("%s: a tabela diz %s, o código confere %q", metodo, perm, got)
		}
	}
}

// Cenário com o dono e mais uma pessoa de cada papel.
func (c *cenario) pessoa(t *testing.T, nome, login string, papel acesso.Papel) {
	t.Helper()
	r := c.app.SalvarPessoa(PessoaForm{Nome: nome, Login: login, Papel: string(papel), Ativo: true, Senha: "senha inicial", Confirmacao: "senha inicial"})
	if !r.OK {
		t.Fatalf("salvar %s: %+v", nome, r)
	}
}

func TestEquipeEntrarEPermissoes(t *testing.T) {
	c := novoCenario(t)
	if r := c.app.CriarCofre("senha mestra boa", "senha mestra boa"); !r.OK {
		t.Fatal(r)
	}
	e := c.app.Estado()
	if e.Pessoa == nil || !e.Pessoa.Dono || e.Pessoa.Papel != "administrador" || e.Equipe {
		t.Fatalf("dono entra ao criar o cofre: %+v", e.Pessoa)
	}
	cliente := c.clienteMEI(t)

	// Validações do cadastro.
	if r := c.app.SalvarPessoa(PessoaForm{Nome: "Bia", Login: "bia lima", Papel: "operador", Senha: "curta", Confirmacao: "outra"}); r.Erros["login"] == "" || r.Erros["senha"] == "" || r.Erros["confirmacao"] == "" {
		t.Fatalf("erros por campo: %+v", r)
	}
	c.pessoa(t, "Bia", "bia", acesso.Operador)
	c.pessoa(t, "Fábio", "fabio", acesso.Financeiro)
	c.pessoa(t, "Clara", "clara", acesso.Consulta)
	if r := c.app.SalvarPessoa(PessoaForm{Nome: "Bia 2", Login: "BIA", Papel: "consulta", Senha: "senha inicial", Confirmacao: "senha inicial"}); r.Erros["login"] == "" {
		t.Fatalf("login repetido: %+v", r)
	}
	tela, err := c.app.Equipe()
	if err != nil || len(tela.Pessoas) != 4 || !tela.Pessoas[0].Dono || !tela.Pessoas[0].Voce || len(tela.Papeis) != 4 {
		t.Fatalf("tela equipe = %+v %v", tela, err)
	}

	// Bloqueia: a tela pede login. Senha errada e login inexistente dão a mesma resposta.
	c.app.Bloquear()
	if e := c.app.Estado(); !e.Equipe || e.CofreAberto || e.Pessoa != nil {
		t.Fatalf("bloqueado: %+v", e)
	}
	if r := c.app.Entrar("bia", "errada errada"); r.Erros["senha"] != "login ou senha incorretos" {
		t.Fatalf("senha errada: %+v", r)
	}
	if r := c.app.Entrar("ninguem", "senha inicial"); r.Erros["senha"] != "login ou senha incorretos" {
		t.Fatalf("login inexistente: %+v", r)
	}

	// Bia (operador) entra com a senha inicial: precisa criar a própria antes de tudo.
	if r := c.app.Entrar(" Bia ", "senha inicial"); !r.OK {
		t.Fatalf("entrar bia: %+v", r)
	}
	if e := c.app.Estado(); e.Pessoa == nil || e.Pessoa.Nome != "Bia" || !e.Pessoa.TrocarSenha {
		t.Fatalf("bia: %+v", e.Pessoa)
	}
	if r := c.app.SalvarNota(cliente, NotaLinha{}); !strings.Contains(r.Erro, "crie a sua senha") {
		t.Fatalf("antes de trocar a senha: %+v", r)
	}
	if r := c.app.TrocarMinhaSenha("errada errada", "senha da bia", "senha da bia"); r.Erros["atual"] == "" {
		t.Fatalf("senha atual errada: %+v", r)
	}
	if r := c.app.TrocarMinhaSenha("senha inicial", "senha da bia", "senha da bia"); !r.OK {
		t.Fatalf("trocar: %+v", r)
	}
	// Operador lança e emite, mas não mexe em cliente, certificado, honorários nem equipe.
	if r := c.app.SalvarCliente(c.app.NovoCliente()); !strings.Contains(r.Erro, "Bia (Operador) não pode alterar o cadastro de clientes") {
		t.Fatalf("operador e cadastro: %+v", r)
	}
	if r := c.app.MudarAmbiente(cliente, true); !strings.Contains(r.Erro, "não pode mexer em certificados") {
		t.Fatalf("operador e ambiente: %+v", r)
	}
	if _, err := c.app.Honorarios("2026-11"); !errors.Is(err, acesso.ErrSemPermissao) {
		t.Fatalf("operador e honorários: %v", err)
	}
	if _, err := c.app.Equipe(); !errors.Is(err, acesso.ErrSemPermissao) {
		t.Fatalf("operador e equipe: %v", err)
	}
	if r := c.app.TrocarSenhaMestra("senha mestra boa", "nova senha mestra", "nova senha mestra"); r.OK {
		t.Fatal("só o dono troca a senha mestra")
	}
	if _, err := c.app.ListarClientes(""); err != nil {
		t.Fatalf("operador consulta: %v", err)
	}
	if r := c.app.SalvarNota(cliente, NotaLinha{}); strings.Contains(r.Erro, "não pode") {
		t.Fatalf("operador lança: %+v", r)
	}

	// Clara (consulta) só vê.
	c.app.Bloquear()
	if r := c.app.Entrar("clara", "senha inicial"); !r.OK {
		t.Fatal(r)
	}
	if r := c.app.TrocarMinhaSenha("senha inicial", "senha da clara", "senha da clara"); !r.OK {
		t.Fatal(r)
	}
	if r := c.app.SalvarNota(cliente, NotaLinha{}); !strings.Contains(r.Erro, "não pode lançar notas") {
		t.Fatalf("consulta não lança: %+v", r)
	}
	if r := c.app.Emitir(cliente, 0); !strings.Contains(r.Erro, "não pode emitir notas") {
		t.Fatalf("consulta não emite: %+v", r)
	}
	if _, err := c.app.Historico(FiltroHistorico{}); err != nil {
		t.Fatalf("consulta vê o histórico: %v", err)
	}

	// Desativar: a pessoa não entra mais.
	c.app.Bloquear()
	if r := c.app.Entrar("admin", "senha mestra boa"); !r.OK {
		t.Fatalf("dono pelo login: %+v", r)
	}
	tela, _ = c.app.Equipe()
	var clara PessoaLinha
	for _, p := range tela.Pessoas {
		if p.Login == "clara" {
			clara = p
		}
	}
	if r := c.app.SalvarPessoa(PessoaForm{ID: clara.ID, Nome: clara.Nome, Login: clara.Login, Papel: clara.Papel, Ativo: false}); !r.OK {
		t.Fatal(r)
	}
	// O dono não se rebaixa nem se desativa.
	dono := tela.Pessoas[0]
	if r := c.app.SalvarPessoa(PessoaForm{ID: dono.ID, Nome: "Leandro", Login: "leandro", Papel: "operador", Ativo: true}); !strings.Contains(r.Erro, "senha mestra") {
		t.Fatalf("dono rebaixado: %+v", r)
	}
	if r := c.app.SalvarPessoa(PessoaForm{ID: dono.ID, Nome: "Leandro", Login: "leandro", Papel: "administrador", Ativo: true}); !r.OK {
		t.Fatalf("dono renomeado: %+v", r)
	}
	if e := c.app.Estado(); e.Pessoa.Nome != "Leandro" {
		t.Fatalf("sessão com o nome novo: %+v", e.Pessoa)
	}
	c.app.Bloquear()
	if r := c.app.Entrar("clara", "senha da clara"); !strings.Contains(r.Erro, "desativado") {
		t.Fatalf("desativada: %+v", r)
	}

	// Esqueceu a senha: administrador redefine; a pessoa cria a própria de novo.
	if r := c.app.Entrar("", "senha mestra boa"); !r.OK {
		t.Fatal(r)
	}
	var bia PessoaLinha
	tela, _ = c.app.Equipe()
	for _, p := range tela.Pessoas {
		if p.Login == "bia" {
			bia = p
		}
	}
	if r := c.app.RedefinirSenhaPessoa(bia.ID, "senha nova 123", "senha nova 123"); !r.OK {
		t.Fatal(r)
	}
	if r := c.app.RedefinirSenhaPessoa(dono.ID, "senha nova 123", "senha nova 123"); r.OK {
		t.Fatal("senha mestra não é redefinida por aqui")
	}
	c.app.Bloquear()
	if r := c.app.Entrar("bia", "senha da bia"); r.OK {
		t.Fatal("senha antiga não vale mais")
	}
	if r := c.app.Entrar("bia", "senha nova 123"); !r.OK {
		t.Fatal(r)
	}
	if e := c.app.Estado(); !e.Pessoa.TrocarSenha {
		t.Fatal("redefinida: troca no próximo acesso")
	}
}

func TestEquipeRegistroDeUso(t *testing.T) {
	c := novoCenario(t)
	c.app.CriarCofre("senha mestra boa", "senha mestra boa")
	c.pessoa(t, "Bia", "bia", acesso.Operador)
	c.app.Bloquear()
	if r := c.app.Entrar("bia", "senha inicial"); !r.OK {
		t.Fatal(r)
	}
	var quem string
	var id int64
	db, err := sql.Open("sqlite", c.banco)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	err = db.QueryRow(`SELECT usuario, COALESCE(usuario_id, 0) FROM auditoria WHERE acao = 'Entrou no app'`).Scan(&quem, &id)
	if err != nil || quem != "Bia" || id == 0 {
		t.Fatalf("registro = %q %d %v", quem, id, err)
	}
}
