package aplicacao

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/ambiente"
	"github.com/leandrodaf/nfse-emissor/internal/clientes"
	"github.com/leandrodaf/nfse-emissor/internal/email"
	"github.com/leandrodaf/nfse-emissor/internal/formato"
)

// Chaves das configurações gerais no banco.
const (
	cfgEmailConta = "email.conta"
	cfgEmailSenha = "email.senha" // cifrada pelo cofre
	ctxEmailSenha = "config:email:senha"
)

// AmbienteCliente é uma linha do ambiente por cliente.
type AmbienteCliente struct {
	ClienteID int64  `json:"clienteId"`
	Cliente   string `json:"cliente"`
	CNPJ      string `json:"cnpj"`
	Producao  bool   `json:"producao"`
	Ambiente  string `json:"ambiente"` // "Testes (produção restrita)" | "Produção"
	Notas     string `json:"notas"`    // "3 de teste · 0 em produção"
	Acao      string `json:"acao"`     // texto do botão
	PodeMudar bool   `json:"podeMudar"`
	Motivo    string `json:"motivo"` // por que não pode, ou o que acontece ao mudar
}

// EmailForm é a conta SMTP na tela (a senha nunca volta para a tela).
type EmailForm struct {
	Servidor  string `json:"servidor"`
	Porta     string `json:"porta"`
	Seguranca string `json:"seguranca"`
	Usuario   string `json:"usuario"`
	Senha     string `json:"senha"`
	Remetente string `json:"remetente"`
	Nome      string `json:"nome"`
	TemSenha  bool   `json:"temSenha"`
}

// TelaConfiguracoes é a tela única da engrenagem.
type TelaConfiguracoes struct {
	Clientes         []AmbienteCliente `json:"clientes"`
	Email            EmailForm         `json:"email"`
	Segurancas       []Opcao           `json:"segurancas"`
	EmailConfigurado bool              `json:"emailConfigurado"`
	Versao           string            `json:"versao"`
	PastaDados       string            `json:"pastaDados"`
	// Aviso do simulador: nada vai para o governo nem por e-mail.
	Simulador string `json:"simulador"`
}

// Configuracoes monta a tela.
func (a *App) Configuracoes() (*TelaConfiguracoes, error) {
	if err := a.pronto(); err != nil {
		return nil, err
	}
	ctx := a.ctx
	t := &TelaConfiguracoes{Clientes: []AmbienteCliente{}, Versao: a.cfg.Versao, PastaDados: a.pasta,
		Segurancas: []Opcao{{Valor: email.SSL, Rotulo: "SSL (porta 465)"}, {Valor: email.STARTTLS, Rotulo: "STARTTLS (porta 587)"}}}
	if a.cfg.RotuloAmbiente != "" {
		t.Simulador = "Simulador ligado: a produção também é simulada e os e-mails ficam na pasta emails-simulados, dentro da pasta de dados."
	}
	clis, err := a.banco.ListarClientes(ctx)
	if err != nil {
		return nil, err
	}
	for i := range clis {
		l, err := a.ambienteCliente(ctx, &clis[i])
		if err != nil {
			return nil, err
		}
		t.Clientes = append(t.Clientes, *l)
	}
	conta, temSenha, err := a.contaEmail(ctx)
	if err != nil {
		return nil, err
	}
	t.Email = EmailForm{Servidor: conta.Servidor, Seguranca: conta.Seguranca, Usuario: conta.Usuario,
		Remetente: conta.Remetente, Nome: conta.Nome, TemSenha: temSenha}
	if conta.Porta != 0 {
		t.Email.Porta = strconv.Itoa(conta.Porta)
	}
	if t.Email.Seguranca == "" {
		t.Email.Seguranca, t.Email.Porta = email.SSL, "465"
	}
	t.EmailConfigurado = conta.Configurada()
	return t, nil
}

func (a *App) ambienteCliente(ctx context.Context, cli *clientes.Cliente) (*AmbienteCliente, error) {
	teste, prod, err := a.banco.NotasPorAmbiente(ctx, cli.ID)
	if err != nil {
		return nil, err
	}
	l := &AmbienteCliente{ClienteID: cli.ID, Cliente: cli.RazaoSocial, CNPJ: formato.CNPJ(cli.CNPJ),
		Producao: cli.Ambiente == ambiente.Producao,
		Notas:    fmt.Sprintf("%d de teste · %d em produção", teste, prod)}
	if l.Producao {
		l.Ambiente, l.Acao = "Produção", "Voltar para testes"
	} else {
		l.Ambiente, l.Acao = "Testes (produção restrita)", "Passar para produção"
	}
	l.Motivo, l.PodeMudar = a.podeMudarAmbiente(ctx, cli, !l.Producao, teste)
	return l, nil
}

// podeMudarAmbiente aplica as regras da troca e explica o resultado.
func (a *App) podeMudarAmbiente(ctx context.Context, cli *clientes.Cliente, paraProducao bool, notasTeste int) (string, bool) {
	if n, err := a.banco.NotasEmAndamento(ctx, cli.ID); err != nil {
		return err.Error(), false
	} else if n > 0 {
		return fmt.Sprintf("Há %s na fila ou esperando atenção: termine (ou corrija) antes de trocar o ambiente.",
			plural(n, "nota", "notas")), false
	}
	if !paraProducao {
		return "As próximas notas voltam a ser de teste, sem valor fiscal.", true
	}
	if notasTeste == 0 {
		return "Para passar para produção, emita antes ao menos uma nota de teste com sucesso para este cliente.", false
	}
	_, servicos, cert, err := a.dadosCliente(ctx, cli.ID)
	if err != nil {
		return err.Error(), false
	}
	if p := clientes.Pendencias(*cli, servicos, cert, a.cfg.Agora()); len(p) > 0 {
		return "Resolva antes: " + strings.Join(p, " · "), false
	}
	return "A partir daí as notas valem de verdade (com valor fiscal) e entram no honorário.", true
}

// MudarAmbiente passa o cliente para produção ou de volta para testes.
func (a *App) MudarAmbiente(clienteID int64, producao bool) Resultado {
	if err := a.pronto(); err != nil {
		return falha(err)
	}
	ctx := a.ctx
	cli, err := a.banco.BuscarCliente(ctx, clienteID)
	if err != nil {
		return falha(err)
	}
	if (cli.Ambiente == ambiente.Producao) == producao {
		return Resultado{OK: true}
	}
	teste, _, err := a.banco.NotasPorAmbiente(ctx, clienteID)
	if err != nil {
		return falha(err)
	}
	if motivo, ok := a.podeMudarAmbiente(ctx, cli, producao, teste); !ok {
		return falha(errors.New(motivo))
	}
	novo, texto := ambiente.ProducaoRestrita, "testes (produção restrita)"
	if producao {
		novo, texto = ambiente.Producao, "produção"
	}
	if err := a.banco.DefinirAmbiente(ctx, clienteID, novo); err != nil {
		return falha(err)
	}
	_ = a.banco.Auditar(ctx, usuarioDoSistema(), "Ambiente trocado para "+texto, clienteID, 0, "")
	return Resultado{OK: true}
}

// SalvarEmail grava a conta SMTP. Senha em branco mantém a já guardada.
func (a *App) SalvarEmail(f EmailForm) Resultado {
	if err := a.pronto(); err != nil {
		return falha(err)
	}
	ctx := a.ctx
	c := email.Conta{Servidor: strings.TrimSpace(f.Servidor), Seguranca: f.Seguranca, Usuario: strings.TrimSpace(f.Usuario),
		Remetente: strings.TrimSpace(f.Remetente), Nome: strings.TrimSpace(f.Nome)}
	erros := map[string]string{}
	if p, err := strconv.Atoi(strings.TrimSpace(f.Porta)); err == nil {
		c.Porta = p
	}
	for k, v := range c.Validar() {
		erros[k] = v
	}
	if c.Seguranca == email.Nenhuma {
		erros["seguranca"] = "escolha SSL ou STARTTLS: a senha não pode ir aberta pela internet"
	}
	_, temSenha, err := a.contaEmail(ctx)
	if err != nil {
		return falha(err)
	}
	if f.Senha == "" && !temSenha && c.Usuario != "" {
		erros["senha"] = "informe a senha (no Gmail, uma senha de app)"
	}
	if len(erros) > 0 {
		return errosCampo(erros)
	}
	j, _ := json.Marshal(c)
	if err := a.banco.DefinirConfiguracao(ctx, cfgEmailConta, string(j)); err != nil {
		return falha(err)
	}
	if f.Senha != "" {
		cif, err := a.cfg.Cofre.Cifrar([]byte(f.Senha), ctxEmailSenha)
		if err != nil {
			return falha(err)
		}
		if err := a.banco.DefinirConfiguracao(ctx, cfgEmailSenha, base64.StdEncoding.EncodeToString(cif)); err != nil {
			return falha(err)
		}
	}
	_ = a.banco.Auditar(ctx, usuarioDoSistema(), "Conta de e-mail salva", 0, 0, c.Remetente+" via "+c.Servidor)
	return Resultado{OK: true}
}

// TestarEmail manda um e-mail de teste para o próprio remetente.
func (a *App) TestarEmail() ResultadoConexao {
	if err := a.pronto(); err != nil {
		return ResultadoConexao{Titulo: "Não deu para testar", Detalhes: []string{err.Error()}}
	}
	ctx, cancelar := context.WithTimeout(a.ctx, time.Minute)
	defer cancelar()
	c, _, err := a.contaEmail(ctx)
	if err != nil || !c.Configurada() {
		return ResultadoConexao{Titulo: "Configure a conta de e-mail primeiro", Detalhes: []string{"Preencha e salve os dados do SMTP."}}
	}
	m := email.Mensagem{Para: []string{c.Remetente}, Assunto: "Teste do Emissor NFS-e",
		Texto: "Este é um e-mail de teste enviado pelo Emissor NFS-e.\n\nSe chegou, a conta está pronta para mandar os resumos aos clientes.\n"}
	if err := a.cfg.EnviarEmail(ctx, c, m); err != nil {
		return ResultadoConexao{Titulo: "O e-mail não foi enviado", Detalhes: []string{err.Error()}}
	}
	if a.cfg.RotuloAmbiente != "" {
		return ResultadoConexao{OK: true, Titulo: "E-mail de teste gravado (simulador)",
			Detalhes: []string{"Nada saiu pela internet: o e-mail está em " + filepath.Join(a.pasta, "emails-simulados") + "."}}
	}
	return ResultadoConexao{OK: true, Titulo: "E-mail de teste enviado", Detalhes: []string{"Confira a caixa de entrada de " + c.Remetente + "."}}
}

// contaEmail lê a conta SMTP (com a senha decifrada).
func (a *App) contaEmail(ctx context.Context) (email.Conta, bool, error) {
	var c email.Conta
	j, err := a.banco.Configuracao(ctx, cfgEmailConta)
	if err != nil || j == "" {
		return c, false, err
	}
	if err := json.Unmarshal([]byte(j), &c); err != nil {
		return c, false, fmt.Errorf("configuração de e-mail ilegível: %w", err)
	}
	s, err := a.banco.Configuracao(ctx, cfgEmailSenha)
	if err != nil || s == "" {
		return c, false, err
	}
	cif, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		return c, false, err
	}
	senha, err := a.cfg.Cofre.Decifrar(cif, ctxEmailSenha)
	if err != nil {
		return c, false, fmt.Errorf("senha do e-mail: %w", err)
	}
	c.Senha = string(senha)
	return c, true, nil
}
