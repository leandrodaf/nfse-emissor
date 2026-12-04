// Package acesso decide quem pode fazer o quê no Notefy.
//
// É o núcleo do multiusuário e não sabe nada de Wails, SQLite ou HTTP. Ele
// define as regras (papéis e permissões), o Ator que está agindo e as portas
// que a aplicação usa para guardar usuários e saber quem está na sessão.
//
// Arquitetura (portas e adaptadores):
//
//	porta Sessao       → quem está usando agora. Desktop: SessaoLocal (uma
//	                     pessoa por vez, no processo). Web, no futuro: a
//	                     sessão vem da requisição (cookie/token) pelo ctx.
//	porta Repositorio  → onde os usuários ficam. Desktop: SQLite (store).
//
// A aplicação só conversa com as portas; trocar o desktop pela web é trocar
// os adaptadores, sem mexer nas regras.
package acesso

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// Papel de uma pessoa no escritório.
type Papel string

const (
	// Administrador faz tudo, inclusive cuidar da equipe, dos certificados e das configurações.
	Administrador Papel = "administrador"
	// Operador lança, revisa, emite, cancela e manda e-mails; não mexe em cadastro sensível.
	Operador Papel = "operador"
	// Financeiro cuida dos honorários e da comunicação com os clientes.
	Financeiro Papel = "financeiro"
	// Consulta só vê (histórico, PDFs, relatórios).
	Consulta Papel = "consulta"
)

// Papeis na ordem em que a tela mostra.
var Papeis = []Papel{Administrador, Operador, Financeiro, Consulta}

// Permissao é uma ação do app que pode ser liberada ou não.
type Permissao string

const (
	// Ver consulta tudo (clientes, notas, histórico, PDFs). Todo usuário tem.
	Ver Permissao = "ver"
	// Lancar cria e corrige rascunhos, importa planilhas e revisa.
	Lancar Permissao = "lancar"
	// Emitir manda notas ao governo e cuida da fila.
	Emitir Permissao = "emitir"
	// Cancelar pede cancelamento de nota emitida.
	Cancelar Permissao = "cancelar"
	// Clientes cadastra e altera clientes, serviços e tributação.
	Clientes Permissao = "clientes"
	// Certificados importa certificados e muda o ambiente (testes × produção).
	Certificados Permissao = "certificados"
	// Honorarios cuida de planos, fechamento e cobrança.
	Honorarios Permissao = "honorarios"
	// Comunicacao manda e-mails aos clientes e tomadores.
	Comunicacao Permissao = "comunicacao"
	// Configurar mexe nas configurações do escritório (e-mail, backup, assistente, Google).
	Configurar Permissao = "configurar"
	// Equipe cria, altera e desativa usuários.
	Equipe Permissao = "equipe"
)

var permissoesDoPapel = map[Papel][]Permissao{
	Administrador: {Ver, Lancar, Emitir, Cancelar, Clientes, Certificados, Honorarios, Comunicacao, Configurar, Equipe},
	Operador:      {Ver, Lancar, Emitir, Cancelar, Comunicacao},
	Financeiro:    {Ver, Honorarios, Comunicacao},
	Consulta:      {Ver},
}

// Valido diz se o papel existe.
func (p Papel) Valido() bool {
	_, ok := permissoesDoPapel[p]
	return ok
}

// Pode diz se o papel tem a permissão.
func (p Papel) Pode(perm Permissao) bool {
	return slices.Contains(permissoesDoPapel[p], perm)
}

// Permissoes do papel, na ordem fixa.
func (p Papel) Permissoes() []Permissao {
	return slices.Clone(permissoesDoPapel[p])
}

// Rotulo do papel para a tela.
func (p Papel) Rotulo() string {
	switch p {
	case Administrador:
		return "Administrador"
	case Operador:
		return "Operador"
	case Financeiro:
		return "Financeiro"
	case Consulta:
		return "Só consulta"
	}
	return string(p)
}

// Descricao curta do que o papel faz (para a tela de equipe).
func (p Papel) Descricao() string {
	switch p {
	case Administrador:
		return "Faz tudo: equipe, certificados, produção, configurações e honorários."
	case Operador:
		return "Lança, revisa, emite e cancela notas; manda e-mails."
	case Financeiro:
		return "Cuida dos honorários e dos e-mails aos clientes; vê as notas."
	case Consulta:
		return "Só vê clientes, notas, PDFs e relatórios."
	}
	return ""
}

// Rotulo da permissão para mensagens ("você não pode <rótulo>").
func (p Permissao) Rotulo() string {
	switch p {
	case Ver:
		return "consultar"
	case Lancar:
		return "lançar notas"
	case Emitir:
		return "emitir notas"
	case Cancelar:
		return "cancelar notas"
	case Clientes:
		return "alterar o cadastro de clientes"
	case Certificados:
		return "mexer em certificados e no ambiente"
	case Honorarios:
		return "cuidar dos honorários"
	case Comunicacao:
		return "mandar e-mails"
	case Configurar:
		return "mudar as configurações"
	case Equipe:
		return "cuidar da equipe"
	}
	return string(p)
}

// Ator é quem está agindo agora.
type Ator struct {
	ID    int64
	Nome  string
	Papel Papel
	// Dono: a pessoa da senha mestra (o primeiro administrador). Nunca é
	// desativada nem perde o papel; é quem recupera o acesso dos outros.
	Dono bool
}

// Pode diz se o ator tem a permissão.
func (a Ator) Pode(perm Permissao) bool { return a.Papel.Pode(perm) }

// ErrSemPermissao: a pessoa da sessão não pode fazer a ação.
var ErrSemPermissao = errors.New("sem permissão")

// ErrSemSessao: ninguém entrou (app bloqueado).
var ErrSemSessao = errors.New("ninguém entrou no app")

// Exigir devolve nil se o ator pode; senão um erro pronto para a tela.
func (a Ator) Exigir(perm Permissao) error {
	if a.Pode(perm) {
		return nil
	}
	return fmt.Errorf("%w: %s (%s) não pode %s; peça a um administrador", ErrSemPermissao, a.Nome, a.Papel.Rotulo(), perm.Rotulo())
}

// Usuario cadastrado no escritório.
type Usuario struct {
	ID          int64
	Nome        string
	Login       string
	Papel       Papel
	Dono        bool
	Ativo       bool
	CriadoEm    time.Time
	UltimoUso   time.Time
	TrocarSenha bool // a senha foi definida por um administrador: trocar no próximo acesso
}

// Ator do usuário.
func (u Usuario) Ator() Ator { return Ator{ID: u.ID, Nome: u.Nome, Papel: u.Papel, Dono: u.Dono} }

// Limites do cadastro.
const (
	TamanhoMaxNome  = 60
	TamanhoMaxLogin = 30
)

// NormalizarLogin deixa o login em minúsculas e sem espaços nas pontas.
func NormalizarLogin(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

// Validar confere nome, login e papel. Devolve erros por campo (vazio = ok).
func Validar(nome, login string, papel Papel) map[string]string {
	erros := map[string]string{}
	nome = strings.TrimSpace(nome)
	switch {
	case nome == "":
		erros["nome"] = "informe o nome"
	case utf8.RuneCountInString(nome) > TamanhoMaxNome:
		erros["nome"] = fmt.Sprintf("use até %d caracteres", TamanhoMaxNome)
	}
	login = NormalizarLogin(login)
	switch {
	case login == "":
		erros["login"] = "informe o login"
	case utf8.RuneCountInString(login) > TamanhoMaxLogin:
		erros["login"] = fmt.Sprintf("use até %d caracteres", TamanhoMaxLogin)
	default:
		for _, r := range login {
			if (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '.' && r != '-' && r != '_' {
				erros["login"] = "use só letras sem acento, números, ponto, hífen ou sublinhado"
				break
			}
		}
	}
	if !papel.Valido() {
		erros["papel"] = "escolha o papel"
	}
	return erros
}

// ErrUltimoAdministrador: a mudança deixaria o escritório sem administrador ativo.
var ErrUltimoAdministrador = errors.New("o escritório precisa de pelo menos um administrador ativo")

// ErrDono: a pessoa da senha mestra não pode ser desativada nem rebaixada.
var ErrDono = errors.New("a pessoa da senha mestra é sempre administradora e não pode ser desativada")

// ConferirMudanca diz se é permitido mudar o usuário de antes para depois,
// olhando a equipe inteira (para não ficar sem administrador).
func ConferirMudanca(equipe []Usuario, antes, depois Usuario) error {
	if antes.Dono && (!depois.Ativo || depois.Papel != Administrador) {
		return ErrDono
	}
	eraAdmin := antes.Ativo && antes.Papel == Administrador
	seraAdmin := depois.Ativo && depois.Papel == Administrador
	if !eraAdmin || seraAdmin {
		return nil
	}
	for _, u := range equipe {
		if u.ID != antes.ID && u.Ativo && u.Papel == Administrador {
			return nil
		}
	}
	return ErrUltimoAdministrador
}

// Repositorio é a porta de saída para guardar a equipe.
type Repositorio interface {
	Usuarios(ctx context.Context) ([]Usuario, error)
	Usuario(ctx context.Context, id int64) (*Usuario, error)
	UsuarioPorLogin(ctx context.Context, login string) (*Usuario, error)
	// CriarUsuario grava o usuário com a credencial (cofre) e devolve o ID.
	CriarUsuario(ctx context.Context, u Usuario, credencial []byte) (int64, error)
	AtualizarUsuario(ctx context.Context, u Usuario) error
	Credencial(ctx context.Context, id int64) ([]byte, error)
	TrocarCredencial(ctx context.Context, id int64, credencial []byte, trocarNoProximo bool) error
	MarcarUso(ctx context.Context, id int64) error
}

// Sessao é a porta que diz quem está usando o app.
//
// No desktop há uma pessoa por vez (SessaoLocal). Na web cada requisição traz
// a sua (o adaptador lê do ctx); por isso Atual recebe o ctx.
type Sessao interface {
	Atual(ctx context.Context) (Ator, bool)
	Entrar(ctx context.Context, a Ator)
	Sair(ctx context.Context)
}
