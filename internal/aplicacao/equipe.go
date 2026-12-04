package aplicacao

import (
	"context"
	"errors"
	"strings"

	"github.com/leandrodaf/nfse-emissor/internal/acesso"
	"github.com/leandrodaf/nfse-emissor/internal/cofre"
	"github.com/leandrodaf/nfse-emissor/internal/store"
)

// Multiusuário (equipe do escritório).
//
// A aplicação conversa com duas portas do pacote acesso: a Sessao (quem está
// usando; no desktop, uma pessoa por vez) e o Repositorio (a equipe; aqui, o
// SQLite). Toda ação que muda dados passa por exigir(permissão) — a tela só
// esconde o que a pessoa não pode, quem decide é sempre o backend. A lista de
// cada método e a sua permissão fica em permissoes.go (e um teste confere).

// ator da sessão atual.
func (a *App) ator() (acesso.Ator, bool) { return a.sessao.Atual(a.ctx) }

// nomeDeQuem aparece no registro de uso: a pessoa que entrou ou, sem sessão
// (rotinas em segundo plano), o usuário do sistema operacional.
func (a *App) nomeDeQuem() string {
	if at, ok := a.ator(); ok {
		return at.Nome
	}
	return usuarioDoSistema()
}

// auditar grava no registro de uso com a pessoa da sessão (se houver).
func (a *App) auditar(ctx context.Context, usuario, acao string, clienteID, notaID int64, detalhe string) error {
	var id int64
	if at, ok := a.ator(); ok {
		id = at.ID
	}
	return a.banco.AuditarPessoa(ctx, id, usuario, acao, clienteID, notaID, detalhe)
}

// ErrTrocarSenha: a pessoa entrou com uma senha definida por um administrador
// e precisa criar a própria antes de usar o app.
var ErrTrocarSenha = errors.New("crie a sua senha antes de continuar (a atual foi definida por um administrador)")

// exigir confere app pronto, alguém na sessão e a permissão.
func (a *App) exigir(p acesso.Permissao) error {
	if err := a.pronto(); err != nil {
		return err
	}
	at, ok := a.ator()
	if !ok {
		return ErrCofreFechado
	}
	if a.trocarSenha.Load() {
		return ErrTrocarSenha
	}
	return at.Exigir(p)
}

// exigirDono: só a pessoa da senha mestra (trocar a senha mestra, Touch ID).
func (a *App) exigirDono() error {
	if err := a.pronto(); err != nil {
		return err
	}
	if at, ok := a.ator(); !ok || !at.Dono {
		return errors.New("só a pessoa da senha mestra pode fazer isso")
	}
	return nil
}

// entrarComoDono põe a pessoa da senha mestra na sessão (criando o cadastro
// dela na primeira vez, inclusive em bancos de antes do multiusuário).
func (a *App) entrarComoDono(ctx context.Context) error {
	d, err := a.banco.Dono(ctx)
	if errors.Is(err, store.ErrUsuarioNaoEncontrado) {
		u := acesso.Usuario{Nome: "Administrador", Login: "admin", Papel: acesso.Administrador, Dono: true, Ativo: true}
		if u.ID, err = a.banco.CriarUsuario(ctx, u, nil); err != nil {
			return err
		}
		d = &u
	} else if err != nil {
		return err
	}
	a.trocarSenha.Store(false)
	a.sessao.Entrar(ctx, d.Ator())
	_ = a.banco.MarcarUso(ctx, d.ID)
	return nil
}

// aoDestravar liga o que precisa do cofre aberto.
func (a *App) aoDestravar() {
	// A fila precisa decifrar os certificados: só liga com o cofre aberto.
	a.carregarGoogle(a.ctx)
	a.iniciarFila()
	a.iniciarCarteiro()
	a.iniciarGuardiao()
	a.iniciarCaptador()
}

// equipeComOutros diz se há mais alguém ativo além do dono (a tela de
// bloqueio passa a pedir o login).
func (a *App) equipeComOutros(ctx context.Context) bool {
	if a.banco == nil {
		return false
	}
	l, err := a.banco.Usuarios(ctx)
	if err != nil {
		return false
	}
	for _, u := range l {
		if !u.Dono && u.Ativo {
			return true
		}
	}
	return false
}

// PessoaSessao é quem está usando, para a tela esconder o que não pode.
type PessoaSessao struct {
	ID          int64    `json:"id"`
	Nome        string   `json:"nome"`
	Papel       string   `json:"papel"`
	PapelRotulo string   `json:"papelRotulo"`
	Dono        bool     `json:"dono"`
	Permissoes  []string `json:"permissoes"`
	TrocarSenha bool     `json:"trocarSenha"`
}

func (a *App) pessoaSessao() *PessoaSessao {
	at, ok := a.ator()
	if !ok {
		return nil
	}
	p := &PessoaSessao{ID: at.ID, Nome: at.Nome, Papel: string(at.Papel), PapelRotulo: at.Papel.Rotulo(), Dono: at.Dono,
		TrocarSenha: a.trocarSenha.Load()}
	for _, perm := range at.Papel.Permissoes() {
		p.Permissoes = append(p.Permissoes, string(perm))
	}
	return p
}

// Entrar destrava o app com o login e a senha de uma pessoa da equipe. Login
// vazio (ou o da pessoa da senha mestra) usa a senha mestra.
func (a *App) Entrar(login, senha string) Resultado {
	if err := a.antesDoCofre(); err != nil {
		return falha(err)
	}
	login = acesso.NormalizarLogin(login)
	if login == "" {
		return a.AbrirCofre(senha)
	}
	u, err := a.banco.UsuarioPorLogin(a.ctx, login)
	if errors.Is(err, store.ErrUsuarioNaoEncontrado) {
		return errosCampo(map[string]string{"senha": "login ou senha incorretos"})
	} else if err != nil {
		return falha(err)
	}
	if u.Dono {
		r := a.AbrirCofre(senha)
		if r.Erros["senha"] != "" {
			r.Erros["senha"] = "login ou senha incorretos"
		}
		return r
	}
	if !u.Ativo {
		return falha(errors.New("o acesso de " + u.Nome + " está desativado; fale com um administrador"))
	}
	cred, err := a.banco.Credencial(a.ctx, u.ID)
	if err != nil {
		return falha(err)
	}
	if err := a.cfg.Cofre.AbrirComCredencial(cred, senha); err != nil {
		if errors.Is(err, cofre.ErrSenhaErrada) {
			return errosCampo(map[string]string{"senha": "login ou senha incorretos"})
		}
		return falha(err)
	}
	a.trocarSenha.Store(u.TrocarSenha)
	a.sessao.Entrar(a.ctx, u.Ator())
	_ = a.banco.MarcarUso(a.ctx, u.ID)
	_ = a.auditar(a.ctx, u.Nome, "Entrou no app", 0, 0, u.Papel.Rotulo())
	a.aoDestravar()
	return Resultado{OK: true}
}

// antesDoCofre: o banco precisa estar aberto para conferir a equipe.
func (a *App) antesDoCofre() error {
	if a.erroBanco != nil {
		return a.erroBanco
	}
	if a.banco == nil {
		return errors.New("o app ainda está iniciando")
	}
	return nil
}

// OpcaoPapel para o seletor da tela de equipe.
type OpcaoPapel struct {
	Valor     string `json:"valor"`
	Rotulo    string `json:"rotulo"`
	Descricao string `json:"descricao"`
}

// PessoaLinha da tela de equipe.
type PessoaLinha struct {
	ID          int64  `json:"id"`
	Nome        string `json:"nome"`
	Login       string `json:"login"`
	Papel       string `json:"papel"`
	PapelRotulo string `json:"papelRotulo"`
	Dono        bool   `json:"dono"`
	Ativo       bool   `json:"ativo"`
	TrocarSenha bool   `json:"trocarSenha"`
	UltimoUso   string `json:"ultimoUso"`
	Voce        bool   `json:"voce"`
}

// TelaEquipe (Configurações → Equipe).
type TelaEquipe struct {
	Pessoas            []PessoaLinha `json:"pessoas"`
	Papeis             []OpcaoPapel  `json:"papeis"`
	TamanhoMinimoSenha int           `json:"tamanhoMinimoSenha"`
}

// Equipe lista as pessoas do escritório.
func (a *App) Equipe() (*TelaEquipe, error) {
	if err := a.exigir(acesso.Equipe); err != nil {
		return nil, err
	}
	if err := a.exigir(acesso.Equipe); err != nil {
		return nil, err
	}
	l, err := a.banco.Usuarios(a.ctx)
	if err != nil {
		return nil, err
	}
	eu, _ := a.ator()
	t := &TelaEquipe{TamanhoMinimoSenha: cofre.TamanhoMinimoSenha, Pessoas: []PessoaLinha{}}
	for _, p := range acesso.Papeis {
		t.Papeis = append(t.Papeis, OpcaoPapel{Valor: string(p), Rotulo: p.Rotulo(), Descricao: p.Descricao()})
	}
	for _, u := range l {
		uso := "nunca entrou"
		if !u.UltimoUso.IsZero() {
			uso = dataHora(u.UltimoUso)
		}
		t.Pessoas = append(t.Pessoas, PessoaLinha{ID: u.ID, Nome: u.Nome, Login: u.Login, Papel: string(u.Papel),
			PapelRotulo: u.Papel.Rotulo(), Dono: u.Dono, Ativo: u.Ativo, TrocarSenha: u.TrocarSenha, UltimoUso: uso, Voce: u.ID == eu.ID})
	}
	return t, nil
}

// PessoaForm cria (ID 0, com senha inicial) ou altera uma pessoa.
type PessoaForm struct {
	ID          int64  `json:"id"`
	Nome        string `json:"nome"`
	Login       string `json:"login"`
	Papel       string `json:"papel"`
	Ativo       bool   `json:"ativo"`
	Senha       string `json:"senha"`
	Confirmacao string `json:"confirmacao"`
}

// SalvarPessoa grava a pessoa. Na criação, a senha inicial é definida pelo
// administrador e a pessoa cria a própria no primeiro acesso.
func (a *App) SalvarPessoa(f PessoaForm) ResultadoSalvar {
	if err := a.exigir(acesso.Equipe); err != nil {
		return ResultadoSalvar{Resultado: falha(err)}
	}
	if err := a.exigir(acesso.Equipe); err != nil {
		return ResultadoSalvar{Resultado: falha(err)}
	}
	ctx := a.ctx
	papel := acesso.Papel(f.Papel)
	erros := acesso.Validar(f.Nome, f.Login, papel)
	if f.ID == 0 {
		if f.Senha != f.Confirmacao {
			erros["confirmacao"] = "as senhas não são iguais"
		}
		if len([]rune(f.Senha)) < cofre.TamanhoMinimoSenha {
			erros["senha"] = cofre.ErrSenhaCurta.Error()
		}
	}
	if len(erros) > 0 {
		return ResultadoSalvar{Resultado: errosCampo(erros)}
	}
	if f.ID == 0 {
		cred, err := a.cfg.Cofre.CriarCredencial(f.Senha)
		if err != nil {
			return ResultadoSalvar{Resultado: falha(err)}
		}
		u := acesso.Usuario{Nome: f.Nome, Login: f.Login, Papel: papel, Ativo: true, TrocarSenha: true}
		id, err := a.banco.CriarUsuario(ctx, u, cred)
		if errors.Is(err, store.ErrLoginEmUso) {
			return ResultadoSalvar{Resultado: errosCampo(map[string]string{"login": err.Error()})}
		} else if err != nil {
			return ResultadoSalvar{Resultado: falha(err)}
		}
		_ = a.auditar(ctx, a.nomeDeQuem(), "Pessoa incluída na equipe", 0, 0, strings.TrimSpace(f.Nome)+" ("+papel.Rotulo()+")")
		return ResultadoSalvar{Resultado: Resultado{OK: true}, ID: id}
	}
	antes, err := a.banco.Usuario(ctx, f.ID)
	if err != nil {
		return ResultadoSalvar{Resultado: falha(err)}
	}
	depois := *antes
	depois.Nome, depois.Login, depois.Papel, depois.Ativo = f.Nome, f.Login, papel, f.Ativo
	equipe, err := a.banco.Usuarios(ctx)
	if err != nil {
		return ResultadoSalvar{Resultado: falha(err)}
	}
	if err := acesso.ConferirMudanca(equipe, *antes, depois); err != nil {
		return ResultadoSalvar{Resultado: falha(err)}
	}
	if eu, _ := a.ator(); eu.ID == antes.ID && (!depois.Ativo || depois.Papel != acesso.Administrador) {
		return ResultadoSalvar{Resultado: falha(errors.New("você não pode tirar o seu próprio acesso de administrador; peça a outro administrador"))}
	}
	if err := a.banco.AtualizarUsuario(ctx, depois); errors.Is(err, store.ErrLoginEmUso) {
		return ResultadoSalvar{Resultado: errosCampo(map[string]string{"login": err.Error()})}
	} else if err != nil {
		return ResultadoSalvar{Resultado: falha(err)}
	}
	detalhe := strings.TrimSpace(depois.Nome) + " (" + depois.Papel.Rotulo() + ")"
	if !depois.Ativo {
		detalhe += ", acesso desativado"
	}
	_ = a.auditar(ctx, a.nomeDeQuem(), "Pessoa da equipe alterada", 0, 0, detalhe)
	// Quem está na sessão e mudou de nome continua na sessão com o nome novo.
	if eu, _ := a.ator(); eu.ID == depois.ID {
		a.sessao.Entrar(ctx, depois.Ator())
	}
	return ResultadoSalvar{Resultado: Resultado{OK: true}, ID: f.ID}
}

// RedefinirSenhaPessoa: um administrador define uma senha nova para alguém
// que esqueceu a sua (a pessoa cria a própria no próximo acesso).
func (a *App) RedefinirSenhaPessoa(id int64, senha, confirmacao string) Resultado {
	if err := a.exigir(acesso.Equipe); err != nil {
		return falha(err)
	}
	if err := a.exigir(acesso.Equipe); err != nil {
		return falha(err)
	}
	u, err := a.banco.Usuario(a.ctx, id)
	if err != nil {
		return falha(err)
	}
	if u.Dono {
		return falha(errors.New("a senha mestra só é trocada pela própria pessoa, em Configurações"))
	}
	if senha != confirmacao {
		return errosCampo(map[string]string{"confirmacao": "as senhas não são iguais"})
	}
	cred, err := a.cfg.Cofre.CriarCredencial(senha)
	if errors.Is(err, cofre.ErrSenhaCurta) {
		return errosCampo(map[string]string{"senha": err.Error()})
	} else if err != nil {
		return falha(err)
	}
	if err := a.banco.TrocarCredencial(a.ctx, id, cred, true); err != nil {
		return falha(err)
	}
	_ = a.auditar(a.ctx, a.nomeDeQuem(), "Senha redefinida por administrador", 0, 0, u.Nome)
	return Resultado{OK: true}
}

// TrocarMinhaSenha: a pessoa da sessão troca a própria senha (a da senha
// mestra usa TrocarSenhaMestra).
func (a *App) TrocarMinhaSenha(atual, nova, confirmacao string) Resultado {
	if err := a.pronto(); err != nil {
		return falha(err)
	}
	eu, ok := a.ator()
	if !ok {
		return falha(ErrCofreFechado)
	}
	if eu.Dono {
		return a.TrocarSenhaMestra(atual, nova, confirmacao)
	}
	if nova != confirmacao {
		return errosCampo(map[string]string{"confirmacao": "as senhas não são iguais"})
	}
	if nova == atual {
		return errosCampo(map[string]string{"nova": "escolha uma senha diferente da atual"})
	}
	cred, err := a.banco.Credencial(a.ctx, eu.ID)
	if err != nil {
		return falha(err)
	}
	if err := a.cfg.Cofre.ConferirCredencial(cred, atual); err != nil {
		if errors.Is(err, cofre.ErrSenhaErrada) {
			return errosCampo(map[string]string{"atual": "senha atual incorreta"})
		}
		return falha(err)
	}
	nc, err := a.cfg.Cofre.CriarCredencial(nova)
	if errors.Is(err, cofre.ErrSenhaCurta) {
		return errosCampo(map[string]string{"nova": err.Error()})
	} else if err != nil {
		return falha(err)
	}
	if err := a.banco.TrocarCredencial(a.ctx, eu.ID, nc, false); err != nil {
		return falha(err)
	}
	a.trocarSenha.Store(false)
	_ = a.auditar(a.ctx, eu.Nome, "Trocou a própria senha", 0, 0, "")
	return Resultado{OK: true}
}
