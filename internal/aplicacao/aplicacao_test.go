package aplicacao

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/zalando/go-keyring"

	"github.com/leandrodaf/nfse-emissor/internal/ambiente"
	"github.com/leandrodaf/nfse-emissor/internal/cert/certteste"
	"github.com/leandrodaf/nfse-emissor/internal/cert/icpbrasil"
	"github.com/leandrodaf/nfse-emissor/internal/cofre"
	"github.com/leandrodaf/nfse-emissor/internal/sefin"
)

type cenario struct {
	app    *App
	cadeia *certteste.Cadeia
	banco  string
}

// adnFalso responde ao convênio de Diadema como o ADN, exigindo certificado de cliente.
func adnFalso(t *testing.T) (*httptest.Server, *x509.CertPool) {
	t.Helper()
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if len(r.TLS.PeerCertificates) == 0 || r.URL.Path != "/parametrizacao/3513801/convenio" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = w.Write([]byte(`{"parametrosConvenio":{"tipoConvenioDeserializationSetter":1,"aderenteAmbienteNacional":1,"aderenteEmissorNacional":0,"situacaoEmissaoPadraoContribuintesRFB":1,"aderenteMAN":0}}`))
	}))
	srv.TLS = &tls.Config{ClientAuth: tls.RequireAnyClientCert}
	srv.StartTLS()
	t.Cleanup(srv.Close)
	raizes := x509.NewCertPool()
	raizes.AddCert(srv.Certificate())
	return srv, raizes
}

func novoCenario(t *testing.T) *cenario {
	t.Helper()
	keyring.MockInit()
	cadeia := certteste.Nova(t, certteste.Opcoes{})
	srv, raizes := adnFalso(t)
	banco := filepath.Join(t.TempDir(), "nfse.db")
	app := Nova(Config{
		Versao: "teste", ArquivoBanco: banco, Cofre: cofre.NovoParaTeste("nfse-emissor-teste"),
		ICP: icpbrasil.NovoConjunto([]*x509.Certificate{cadeia.Raiz}, nil),
		OpcoesSefin: func(a ambiente.Ambiente) sefin.Opcoes {
			return sefin.Opcoes{Ambiente: a, BaseURL: srv.URL, BaseURLADN: srv.URL, RaizesServidor: raizes, Timeout: 5 * time.Second}
		},
	})
	Iniciar(app, context.Background())
	t.Cleanup(func() { Encerrar(app) })
	return &cenario{app: app, cadeia: cadeia, banco: banco}
}

func b64(b []byte) string { return base64.StdEncoding.EncodeToString(b) }

func (c *cenario) clienteMEI(t *testing.T) int64 {
	t.Helper()
	f := c.app.NovoCliente()
	f.CNPJ, f.RazaoSocial = "11.222.333/0001-81", "Salão da Ana"
	r := c.app.SalvarCliente(f)
	if !r.OK {
		t.Fatalf("salvar cliente: %+v", r)
	}
	return r.ID
}

func TestPrimeiroUsoEBloqueio(t *testing.T) {
	c := novoCenario(t)
	e := c.app.Estado()
	if e.Erro != "" || e.CofreCriado || e.CofreAberto || e.Ambiente.Codigo != "producao_restrita" {
		t.Fatalf("estado inicial: %+v", e)
	}
	if _, err := c.app.ListarClientes(""); !errors.Is(err, ErrCofreFechado) {
		t.Fatalf("sem cofre nada pode ser lido: %v", err)
	}
	if r := c.app.CriarCofre("senha mestra boa", "outra senha"); r.Erros["confirmacao"] == "" {
		t.Fatalf("confirmação diferente: %+v", r)
	}
	if r := c.app.CriarCofre("curta", "curta"); r.Erros["senha"] == "" {
		t.Fatalf("senha curta: %+v", r)
	}
	if r := c.app.CriarCofre("senha mestra boa", "senha mestra boa"); !r.OK {
		t.Fatalf("criar cofre: %+v", r)
	}
	if e := c.app.Estado(); !e.CofreCriado || !e.CofreAberto {
		t.Fatalf("depois de criar: %+v", e)
	}
	c.app.Bloquear()
	if _, err := c.app.ListarClientes(""); !errors.Is(err, ErrCofreFechado) {
		t.Fatal("bloqueado não lista clientes")
	}
	if r := c.app.AbrirCofre("errada errada"); r.Erros["senha"] == "" {
		t.Fatalf("senha errada: %+v", r)
	}
	if r := c.app.AbrirCofre("senha mestra boa"); !r.OK {
		t.Fatalf("abrir: %+v", r)
	}
}

func TestCadastroCompletoAtePronto(t *testing.T) {
	c := novoCenario(t)
	c.app.CriarCofre("senha mestra boa", "senha mestra boa")

	// Erros por campo, com os nomes da tela.
	ruim := c.app.NovoCliente()
	ruim.CNPJ, ruim.Regime, ruim.Apuracao, ruim.PercentualTributosSN = "123", "meepp", "9", "seis"
	r := c.app.SalvarCliente(ruim)
	for _, campo := range []string{"cnpj", "razaoSocial", "apuracao", "percentualTributosSN"} {
		if r.Erros[campo] == "" {
			t.Errorf("esperava erro em %s: %+v", campo, r.Erros)
		}
	}

	id := c.clienteMEI(t)
	dup := c.app.NovoCliente()
	dup.CNPJ, dup.RazaoSocial = "11222333000181", "Outro"
	if r := c.app.SalvarCliente(dup); !strings.Contains(r.Erros["cnpj"], "já existe") {
		t.Fatalf("CNPJ repetido: %+v", r)
	}

	lista, err := c.app.ListarClientes("")
	if err != nil || len(lista) != 1 {
		t.Fatalf("lista: %+v %v", lista, err)
	}
	l := lista[0]
	if l.Pronto || l.Certificado.Cor != "vermelho" || l.CNPJ != "11.222.333/0001-81" || l.Regime != "MEI" ||
		!slices.Contains(l.Pendencias, "falta o certificado") || !slices.Contains(l.Pendencias, "falta cadastrar um serviço") {
		t.Fatalf("cliente novo: %+v", l)
	}

	// Certificado: senha errada e CNPJ errado não guardam nada.
	if r := c.app.ImportarCertificado(id, b64(c.cadeia.PFX), "errada"); r.OK || !slices.Contains(r.Falhas, "senha do certificado incorreta") {
		t.Fatalf("senha errada: %+v", r)
	}
	outro := certteste.Nova(t, certteste.Opcoes{CNPJ: "12ABC34501DE35"})
	if r := c.app.ImportarCertificado(id, b64(outro.PFX), certteste.Senha); r.OK || !strings.Contains(strings.Join(r.Falhas, " "), "diferente do CNPJ do cliente") {
		t.Fatalf("certificado de outro CNPJ: %+v", r)
	}
	if r := c.app.ImportarCertificado(id, "data:application/x-pkcs12;base64,"+b64(c.cadeia.PFX), certteste.Senha); !r.OK || r.Certificado.Selo.Cor != "verde" {
		t.Fatalf("certificado certo: %+v", r)
	}

	// Serviço: o primeiro já vira padrão; sem NBS ainda há pendência.
	sv := ServicoForm{Apelido: "Corte", CodigoTributacaoNacional: "06.01.01", Descricao: "Corte de cabelo", ValorPadrao: "85,00"}
	if r := c.app.SalvarServico(id, sv); !r.OK {
		t.Fatalf("serviço: %+v", r)
	}
	d, _ := c.app.ObterCliente(id)
	if len(d.Servicos) != 1 || !d.Servicos[0].Padrao || d.Servicos[0].ValorPadrao != "85,00" || d.Servicos[0].ValorExibicao != "R$ 85,00" ||
		!slices.Equal(d.Pendencias, []string{"falta código NBS no serviço padrão"}) {
		t.Fatalf("depois do serviço: %+v", d)
	}
	sv = d.Servicos[0]
	sv.CodigoNBS = "126011100"
	if r := c.app.SalvarServico(id, sv); !r.OK {
		t.Fatalf("serviço com NBS: %+v", r)
	}
	lista, _ = c.app.ListarClientes("ana")
	if len(lista) != 1 || !lista[0].Pronto || len(lista[0].Pendencias) != 0 {
		t.Fatalf("deveria estar pronto para emitir: %+v", lista)
	}
	if lista, _ = c.app.ListarClientes("11.222"); len(lista) != 1 {
		t.Fatal("busca por CNPJ")
	}
	if lista, _ = c.app.ListarClientes("zzz"); len(lista) != 0 {
		t.Fatal("busca sem resultado")
	}

	// O banco só tem o certificado cifrado.
	g, _ := c.app.banco.BuscarCertificado(context.Background(), id)
	if bytes.Equal(g.PFXCifrado, c.cadeia.PFX) || bytes.Contains(g.SenhaCifrada, []byte(certteste.Senha)) {
		t.Fatal("certificado e senha não podem ficar em claro no banco")
	}
}

func TestMEEPPEProximoNumero(t *testing.T) {
	c := novoCenario(t)
	c.app.CriarCofre("senha mestra boa", "senha mestra boa")
	f := c.app.NovoCliente()
	f.CNPJ, f.RazaoSocial, f.Regime, f.Apuracao, f.PercentualTributosSN, f.ProximoNumero =
		"12.ABC.345/01DE-35", "Studio B LTDA", "meepp", "1", "6,00", "501"
	r := c.app.SalvarCliente(f)
	if !r.OK {
		t.Fatalf("ME/EPP: %+v", r)
	}
	d, _ := c.app.ObterCliente(r.ID)
	if d.Form.Regime != "meepp" || d.Form.PercentualTributosSN != "6,00" || d.Form.ProximoNumero != "501" {
		t.Fatalf("formulário relido: %+v", d.Form)
	}
	// Trocar para MEI zera o que não se aplica.
	f = d.Form
	f.Regime = "mei"
	if r := c.app.SalvarCliente(f); !r.OK {
		t.Fatalf("virar MEI: %+v", r)
	}
	d, _ = c.app.ObterCliente(r.ID)
	if d.Form.PercentualTributosSN != "" {
		t.Fatalf("MEI não guarda %% do Simples: %+v", d.Form)
	}
}

func TestSugerirDoCertificado(t *testing.T) {
	c := novoCenario(t)
	c.app.CriarCofre("senha mestra boa", "senha mestra boa")
	s := c.app.SugerirDoCertificado(b64(c.cadeia.PFX), certteste.Senha)
	if !s.OK || s.CNPJ != "11.222.333/0001-81" || s.RazaoSocial != "EMPRESA DE TESTE LTDA" {
		t.Fatalf("sugestão: %+v", s)
	}
	if s := c.app.SugerirDoCertificado("não é base64!", "x"); s.OK {
		t.Fatal("arquivo inválido deveria falhar")
	}
}

func TestTestarConexao(t *testing.T) {
	c := novoCenario(t)
	c.app.CriarCofre("senha mestra boa", "senha mestra boa")
	id := c.clienteMEI(t)
	if r := c.app.TestarConexao(id); r.OK || !strings.Contains(strings.Join(r.Detalhes, " "), "certificado") {
		t.Fatalf("sem certificado: %+v", r)
	}
	c.app.ImportarCertificado(id, b64(c.cadeia.PFX), certteste.Senha)
	r := c.app.TestarConexao(id)
	if !r.OK || !strings.Contains(r.Titulo, "Conexão OK") {
		t.Fatalf("conexão: %+v", r)
	}
	todos := strings.Join(r.Detalhes, " | ")
	for _, trecho := range []string{"convênio pleno", "Aderente ao emissor nacional: não", "MEI pode emitir", "E0039"} {
		if !strings.Contains(todos, trecho) {
			t.Errorf("detalhes sem %q: %s", trecho, todos)
		}
	}
}
