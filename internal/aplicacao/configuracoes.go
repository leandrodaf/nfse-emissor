package aplicacao

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/leandrodaf/nfse-emissor/internal/acesso"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/ambiente"
	"github.com/leandrodaf/nfse-emissor/internal/clientes"
	"github.com/leandrodaf/nfse-emissor/internal/email"
	"github.com/leandrodaf/nfse-emissor/internal/fila"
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
	// Via: "" (SMTP) ou "google" (Gmail API com o login do Google).
	Via string `json:"via"`
}

// TelaConfiguracoes é a tela única da engrenagem.
type TelaConfiguracoes struct {
	Clientes         []AmbienteCliente `json:"clientes"`
	Email            EmailForm         `json:"email"`
	Segurancas       []Opcao           `json:"segurancas"`
	EmailConfigurado bool              `json:"emailConfigurado"`
	Versao           string            `json:"versao"`
	Nome             string            `json:"nome"`
	Autor            string            `json:"autor"`
	AutorURL         string            `json:"autorUrl"`
	PastaDados       string            `json:"pastaDados"`
	// Aviso do simulador: nada vai para o governo nem por e-mail.
	Simulador string `json:"simulador"`
	// EnviosSimultaneos: clientes diferentes enviando ao mesmo tempo (1 a 4).
	EnviosSimultaneos int `json:"enviosSimultaneos"`
	// Atualizacao: versão nova disponível (Nova vazio = em dia).
	Atualizacao InfoAtualizacao `json:"atualizacao"`
	// Edicao: "Edição da loja" ou "" (a de fora da loja). Na da loja, quem
	// atualiza é a loja: a tela não fala em baixar versão nova.
	Edicao string `json:"edicao,omitempty"`
	// Rejeicoes que o governo já devolveu; as sem explicação são candidatas a regra.
	Rejeicoes []LinhaRejeicao `json:"rejeicoes"`
}

// LinhaRejeicao: um código de rejeição já visto.
type LinhaRejeicao struct {
	Codigo        string `json:"codigo"`
	Descricao     string `json:"descricao"`
	Vezes         int    `json:"vezes"`
	Ultima        string `json:"ultima"`
	TemExplicacao bool   `json:"temExplicacao"`
}

// Configuracoes monta a tela.
func (a *App) Configuracoes() (*TelaConfiguracoes, error) {
	if err := a.pronto(); err != nil {
		return nil, err
	}
	ctx := a.ctx
	t := &TelaConfiguracoes{Clientes: []AmbienteCliente{}, Versao: a.cfg.Versao, PastaDados: a.pasta, Nome: NomeApp, Autor: Autor, AutorURL: AutorURL,
		Segurancas: []Opcao{{Valor: email.SSL, Rotulo: "SSL (porta 465)"}, {Valor: email.STARTTLS, Rotulo: "STARTTLS (porta 587)"}}}
	t.EnviosSimultaneos = a.enviosSimultaneos(ctx)
	t.Atualizacao = a.verificarAtualizacao(ctx)
	t.Edicao = a.nomeEdicao()
	t.Rejeicoes = []LinhaRejeicao{}
	if l, err := a.banco.Rejeicoes(ctx); err == nil {
		for _, r := range l {
			t.Rejeicoes = append(t.Rejeicoes, LinhaRejeicao{Codigo: r.Codigo, Descricao: r.Descricao, Vezes: r.Vezes,
				Ultima: dataHora(r.UltimaEm), TemExplicacao: fila.TemExplicacao(r.Codigo)})
		}
	}
	if a.cfg.RotuloAmbiente != "" {
		t.Simulador = "Simulador ligado: a produção também é simulada e os resumos aos clientes ficam na pasta emails-simulados, dentro da pasta de dados. O e-mail de teste sai de verdade, só para você."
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
		Remetente: conta.Remetente, Nome: conta.Nome, TemSenha: temSenha, Via: conta.Via}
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
	if notasTeste == 0 && !a.producaoTestadaRecente(cli.ID) {
		return "Para passar para produção, emita antes ao menos uma nota de teste com sucesso para este cliente " +
			"(ou, se a produção restrita do município estiver fora do ar, faça um teste de conexão em produção).", false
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
	if err := a.exigir(acesso.Certificados); err != nil {
		return falha(err)
	}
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
	_ = a.auditar(ctx, a.nomeDeQuem(), "Ambiente trocado para "+texto, clienteID, 0, "")
	a.avisarAmbiente(clienteID)
	return Resultado{OK: true}
}

// SalvarEmail grava a conta SMTP. Senha em branco mantém a já guardada.
func (a *App) SalvarEmail(f EmailForm) Resultado {
	if err := a.exigir(acesso.Configurar); err != nil {
		return falha(err)
	}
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
	if err := a.gravarConta(ctx, c, f.Senha); err != nil {
		return falha(err)
	}
	return Resultado{OK: true}
}

// gravarConta grava a conta e, se veio, a senha cifrada no cofre.
func (a *App) gravarConta(ctx context.Context, c email.Conta, senha string) error {
	j, _ := json.Marshal(c)
	if err := a.banco.DefinirConfiguracao(ctx, cfgEmailConta, string(j)); err != nil {
		return err
	}
	if senha != "" {
		cif, err := a.cfg.Cofre.Cifrar([]byte(senha), ctxEmailSenha)
		if err != nil {
			return err
		}
		if err := a.banco.DefinirConfiguracao(ctx, cfgEmailSenha, base64.StdEncoding.EncodeToString(cif)); err != nil {
			return err
		}
	}
	_ = a.auditar(ctx, a.nomeDeQuem(), "Conta de e-mail salva", 0, 0, c.Remetente+" via "+c.Servidor)
	return nil
}

// AssistenteEmail é o que a tela mostra para configurar o e-mail em poucos cliques.
type AssistenteEmail struct {
	Reconhecido bool          `json:"reconhecido"`
	Provedor    string        `json:"provedor"`
	Passos      []email.Passo `json:"passos"`
	Aviso       string        `json:"aviso"`
}

// AssistenteDeEmail reconhece o provedor pelo endereço e devolve os passos
// (com os links) para gerar a senha de app.
func (a *App) AssistenteDeEmail(endereco string) AssistenteEmail {
	endereco = strings.TrimSpace(endereco)
	if _, err := email.EnderecosValidos(endereco); err != nil || !strings.Contains(endereco, "@") {
		return AssistenteEmail{Passos: []email.Passo{}, Aviso: "Digite o e-mail completo (ex.: ana@gmail.com)."}
	}
	ctx, cancelar := context.WithTimeout(a.ctx, 5*time.Second)
	defer cancelar()
	p, ok := email.ProvedorDe(ctx, endereco)
	if !ok {
		return AssistenteEmail{Passos: []email.Passo{}, Aviso: "Não reconheci este provedor: use a configuração manual com os dados que o provedor informa."}
	}
	return AssistenteEmail{Reconhecido: true, Provedor: p.Nome, Passos: p.Passos}
}

// ConfigurarEmailRapido configura a conta só com o endereço e a senha de app,
// e já manda o e-mail de teste.
func (a *App) ConfigurarEmailRapido(endereco, senha, nome string) ResultadoConexao {
	if err := a.exigir(acesso.Configurar); err != nil {
		return ResultadoConexao{Titulo: err.Error()}
	}
	if err := a.pronto(); err != nil {
		return ResultadoConexao{Titulo: "Não deu para configurar", Detalhes: []string{err.Error()}}
	}
	endereco = strings.TrimSpace(endereco)
	ctx, cancelar := context.WithTimeout(a.ctx, 5*time.Second)
	p, ok := email.ProvedorDe(ctx, endereco)
	cancelar()
	if !ok {
		return ResultadoConexao{Titulo: "Provedor não reconhecido", Detalhes: []string{"Use a configuração manual."}}
	}
	senha = p.LimparSenha(senha)
	if senha == "" {
		return ResultadoConexao{Titulo: "Cole a senha de app", Detalhes: []string{"Gere a senha de app seguindo os passos acima e cole no campo."}}
	}
	c := email.Conta{Servidor: p.Servidor, Porta: p.Porta, Seguranca: p.Seguranca, Usuario: endereco, Remetente: endereco,
		Nome: strings.TrimSpace(nome)}
	if e := c.Validar(); e != nil {
		return ResultadoConexao{Titulo: "E-mail inválido", Detalhes: []string{e["remetente"]}}
	}
	if err := a.gravarConta(a.ctx, c, senha); err != nil {
		return ResultadoConexao{Titulo: "Não deu para salvar", Detalhes: []string{err.Error()}}
	}
	r := a.TestarEmail()
	if !r.OK {
		r.Titulo = "Conta salva, mas o e-mail de teste não saiu"
		if p.SemEspacos {
			r.Detalhes = append(r.Detalhes, "Confira se colou a senha de app (16 letras), e não a senha normal do e-mail.")
		}
	}
	return r
}

// TestarEmail manda um e-mail de teste para o próprio remetente.
func (a *App) TestarEmail() ResultadoConexao {
	if err := a.exigir(acesso.Configurar); err != nil {
		return ResultadoConexao{Titulo: err.Error()}
	}
	if err := a.pronto(); err != nil {
		return ResultadoConexao{Titulo: "Não deu para testar", Detalhes: []string{err.Error()}}
	}
	ctx, cancelar := context.WithTimeout(a.ctx, time.Minute)
	defer cancelar()
	c, _, err := a.contaEmail(ctx)
	if err != nil || !c.Configurada() {
		return ResultadoConexao{Titulo: "Configure a conta de e-mail primeiro", Detalhes: []string{"Preencha e salve os dados do SMTP."}}
	}
	m := email.Mensagem{Para: []string{c.Remetente}, Assunto: "Teste do " + NomeApp,
		Texto: "Este é um e-mail de teste enviado pelo " + NomeApp + ".\n\nSe chegou, a conta está pronta para mandar os resumos aos clientes.\n"}
	if err := a.despachar(ctx, c, m, true); err != nil {
		return ResultadoConexao{Titulo: "O e-mail não foi enviado", Detalhes: []string{err.Error()}}
	}
	if a.cfg.RotuloAmbiente != "" && a.cfg.EnviarEmailTeste == nil && c.Via != email.ViaGoogle {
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
