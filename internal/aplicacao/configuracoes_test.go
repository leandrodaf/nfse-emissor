package aplicacao

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/leandrodaf/nfse-emissor/internal/email"
	"github.com/leandrodaf/nfse-emissor/internal/email/emailteste"
)

func TestAmbientePorCliente(t *testing.T) {
	c := novoCenarioEmissao(t)
	id := c.clientePronto(t)

	tela, err := c.app.Configuracoes()
	if err != nil || len(tela.Clientes) != 1 {
		t.Fatalf("tela: %+v %v", tela, err)
	}
	l := tela.Clientes[0]
	if l.Producao || l.PodeMudar || l.Acao != "Passar para produção" || !strings.Contains(l.Motivo, "nota de teste") {
		t.Fatalf("sem nota de teste não passa: %+v", l)
	}
	if r := c.app.MudarAmbiente(id, true); r.OK || !strings.Contains(r.Erro, "nota de teste") {
		t.Fatalf("mudar sem nota de teste: %+v", r)
	}

	c.emitir(t, id, "85,00")
	tela, _ = c.app.Configuracoes()
	if l := tela.Clientes[0]; !l.PodeMudar || l.Notas != "1 de teste · 0 em produção" {
		t.Fatalf("com nota de teste: %+v", l)
	}
	if r := c.app.MudarAmbiente(id, true); !r.OK {
		t.Fatalf("passar para produção: %+v", r)
	}
	tela, _ = c.app.Configuracoes()
	if l := tela.Clientes[0]; !l.Producao || l.Acao != "Voltar para testes" || !l.PodeMudar {
		t.Fatalf("em produção: %+v", l)
	}
	lanc, _ := c.app.Lancamento(id)
	if !lanc.Ambiente.Producao {
		t.Fatalf("a Tela 2 tem de mostrar produção: %+v", lanc.Ambiente)
	}

	// Com nota na fila não troca (misturaria testes e produção). A fila fica
	// pausada para a nota não sair antes da conferência.
	if r := c.app.PausarFila(); !r.OK {
		t.Fatal(r)
	}
	if r := c.app.SalvarNota(id, NotaLinha{DataServico: hoje(), Valor: "70,00", ServicoID: "0", TomadorNome: "João", TomadorDoc: "529.982.247-25"}); !r.OK {
		t.Fatal(r)
	}
	if _, err := c.app.banco.Enfileirar(context.Background(), id, primeiroRascunho(t, c, id)); err != nil {
		t.Fatal(err)
	}
	if r := c.app.MudarAmbiente(id, false); r.OK || !strings.Contains(r.Erro, "na fila") {
		t.Fatalf("com fila: %+v", r)
	}
}

func primeiroRascunho(t *testing.T, c *cenarioEmissao, id int64) []int64 {
	t.Helper()
	l, err := c.app.Lancamento(id)
	if err != nil || len(l.Rascunhos) == 0 {
		t.Fatalf("rascunhos: %v", err)
	}
	return []int64{l.Rascunhos[0].ID}
}

func TestContaDeEmail(t *testing.T) {
	c := novoCenarioEmissao(t)
	srvTLS, cliTLS := emailteste.TLS(t)
	smtp := emailteste.Novo(t, emailteste.Opcoes{TLS: srvTLS})
	smtp.Senha = "senha-de-app"
	c.app.cfg.EnviarEmail = func(ctx context.Context, conta email.Conta, m email.Mensagem) error {
		return email.Enviar(ctx, conta, m, cliTLS)
	}

	if r := c.app.TestarEmail(); r.OK || !strings.Contains(r.Titulo, "Configure") {
		t.Fatalf("sem conta: %+v", r)
	}
	f := EmailForm{Servidor: "127.0.0.1", Porta: "abc", Seguranca: "nenhuma", Usuario: "ana@example.com", Remetente: "ana@example.com"}
	r := c.app.SalvarEmail(f)
	if r.OK || r.Erros["porta"] == "" || r.Erros["seguranca"] == "" || r.Erros["senha"] == "" {
		t.Fatalf("erros: %+v", r)
	}
	f.Porta, f.Seguranca, f.Senha, f.Nome = strconv.Itoa(smtp.Porta), email.STARTTLS, "senha-de-app", "Ana Contabilidade"
	if r := c.app.SalvarEmail(f); !r.OK {
		t.Fatalf("salvar: %+v", r)
	}
	tela, _ := c.app.Configuracoes()
	if !tela.EmailConfigurado || !tela.Email.TemSenha || tela.Email.Senha != "" || tela.Email.Porta != f.Porta {
		t.Fatalf("a senha não volta para a tela: %+v", tela.Email)
	}
	// Senha guardada cifrada, nunca em texto no banco.
	if v, _ := c.app.banco.Configuracao(context.Background(), cfgEmailSenha); v == "" || strings.Contains(v, "senha-de-app") {
		t.Fatalf("senha no banco: %q", v)
	}
	// Salvar de novo sem senha mantém a guardada.
	f.Senha = ""
	if r := c.app.SalvarEmail(f); !r.OK {
		t.Fatal(r)
	}
	if r := c.app.TestarEmail(); !r.OK {
		t.Fatalf("teste: %+v", r)
	}
	if cx := smtp.Caixa(); len(cx) != 1 || cx[0].Para[0] != "ana@example.com" || !strings.Contains(cx[0].Dados, "Notefy") {
		t.Fatalf("caixa: %+v", cx)
	}
	smtp.Senha = "trocada"
	if r := c.app.TestarEmail(); r.OK || !strings.Contains(strings.Join(r.Detalhes, " "), "senha de app") {
		t.Fatalf("senha errada: %+v", r)
	}
}

func TestCaixaSimulada(t *testing.T) {
	pasta := t.TempDir()
	enviar := email.GravarEmPasta(filepath.Join(pasta, "emails-simulados"))
	err := enviar(context.Background(), email.Conta{Remetente: "ana@example.com"}, email.Mensagem{Para: []string{"x@y.com"}, Assunto: "Oi", Chave: "lote:1:2"})
	if err != nil {
		t.Fatal(err)
	}
	l, _ := os.ReadDir(filepath.Join(pasta, "emails-simulados"))
	if len(l) != 1 || !strings.HasSuffix(l[0].Name(), "lote-1-2.eml") {
		t.Fatalf("arquivos: %v", l)
	}
}

func TestAssistenteGmail(t *testing.T) {
	var recebidas []email.Mensagem
	c := novoCenarioEmissao(t, func(cfg *Config) {
		cfg.EnviarEmail = func(_ context.Context, conta email.Conta, m email.Mensagem) error {
			if conta.Servidor != "smtp.gmail.com" || conta.Porta != 465 || conta.Senha != "abcdefghijklmnop" || conta.Usuario != "ana@gmail.com" {
				return errors.New("conta errada: " + conta.Servidor)
			}
			recebidas = append(recebidas, m)
			return nil
		}
	})
	a := c.app.AssistenteDeEmail("ana@gmail.com")
	if !a.Reconhecido || a.Provedor != "Gmail" || len(a.Passos) != 3 || a.Passos[1].Link != "https://myaccount.google.com/apppasswords" {
		t.Fatalf("assistente: %+v", a)
	}
	if a := c.app.AssistenteDeEmail("ana"); a.Reconhecido || a.Aviso == "" {
		t.Fatalf("incompleto: %+v", a)
	}
	if r := c.app.ConfigurarEmailRapido("ana@gmail.com", "", "Ana"); r.OK {
		t.Fatal("sem senha")
	}
	r := c.app.ConfigurarEmailRapido("ana@gmail.com", "abcd efgh ijkl mnop", "Escritório da Ana")
	if !r.OK || len(recebidas) != 1 {
		t.Fatalf("rápido: %+v", r)
	}
	tela, _ := c.app.Configuracoes()
	if !tela.EmailConfigurado || tela.Email.Servidor != "smtp.gmail.com" || tela.Email.Nome != "Escritório da Ana" || !tela.Email.TemSenha {
		t.Fatalf("conta: %+v", tela.Email)
	}
}

func TestPrimeirosPassos(t *testing.T) {
	c := novoCenarioEmissao(t)
	if e := c.app.Estado(); !e.PrimeirosPassos {
		t.Fatalf("logo depois de criar o cofre o guia aparece: %+v", e)
	}
	p, _ := c.app.PrimeirosPassos()
	if len(p.Passos) != 2 || p.Passos[0].Chave != "email" || p.Passos[1].Chave != "backup" || p.Pendentes != 2 {
		t.Fatalf("passos: %+v", p)
	}
	if r := c.app.ConcluirPrimeirosPassos(); !r.OK {
		t.Fatal(r)
	}
	if e := c.app.Estado(); e.PrimeirosPassos {
		t.Fatal("depois de concluir não aparece mais")
	}
}

func TestEmailDeTesteSaiDeVerdadeNoSimulador(t *testing.T) {
	var simulados, reais int
	c := novoCenarioEmissao(t, func(cfg *Config) {
		cfg.RotuloAmbiente = "SIMULADOR"
		cfg.EnviarEmail = func(context.Context, email.Conta, email.Mensagem) error { simulados++; return nil }
		cfg.EnviarEmailTeste = func(context.Context, email.Conta, email.Mensagem) error { reais++; return nil }
	})
	r := c.app.ConfigurarEmailRapido("ana@gmail.com", "abcd efgh ijkl mnop", "Ana")
	if !r.OK || reais != 1 || simulados != 0 || strings.Contains(r.Titulo, "simulador") {
		t.Fatalf("teste: %+v reais=%d simulados=%d", r, reais, simulados)
	}
}

// Com a produção restrita do município fora do ar, um teste de conexão OK em
// produção vale no lugar da nota de teste (por 24 horas).
func TestProducaoComTesteDeConexao(t *testing.T) {
	c := novoCenarioEmissao(t)
	id := c.clientePronto(t)

	if r := c.app.MudarAmbiente(id, true); r.OK || !strings.Contains(r.Erro, "teste de conexão em produção") {
		t.Fatalf("sem nota e sem teste não passa: %+v", r)
	}
	c.app.marcarProducaoTestada(id)
	tela, _ := c.app.Configuracoes()
	if l := tela.Clientes[0]; !l.PodeMudar {
		t.Fatalf("com teste de conexão em produção: %+v", l)
	}
	if outro := id + 1000; c.app.producaoTestadaRecente(outro) {
		t.Fatal("o teste vale só para o cliente testado")
	}
	if r := c.app.MudarAmbiente(id, true); !r.OK {
		t.Fatalf("passar para produção: %+v", r)
	}
}
