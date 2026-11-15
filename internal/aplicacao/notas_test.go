package aplicacao

import (
	"context"
	"crypto/x509"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/zalando/go-keyring"

	"github.com/leandrodaf/nfse-emissor/internal/ambiente"
	"github.com/leandrodaf/nfse-emissor/internal/cert/certteste"
	"github.com/leandrodaf/nfse-emissor/internal/cert/icpbrasil"
	"github.com/leandrodaf/nfse-emissor/internal/cofre"
	"github.com/leandrodaf/nfse-emissor/internal/formato"
	"github.com/leandrodaf/nfse-emissor/internal/sefin"
	"github.com/leandrodaf/nfse-emissor/internal/sefin/sefinteste"
)

type cenarioEmissao struct {
	app     *App
	gov     *sefinteste.Governo
	cadeia  *certteste.Cadeia
	mu      sync.Mutex
	eventos []string
	salvo   []byte
}

func novoCenarioEmissao(t *testing.T, ajustes ...func(*Config)) *cenarioEmissao {
	t.Helper()
	keyring.MockInit()
	c := &cenarioEmissao{gov: sefinteste.Novo(t), cadeia: certteste.Nova(t, certteste.Opcoes{})}
	cfg := Config{
		Versao: "teste", ArquivoBanco: filepath.Join(t.TempDir(), "nfse.db"),
		Cofre:       cofre.NovoParaTeste("nfse-emissor-teste"),
		ICP:         icpbrasil.NovoConjunto([]*x509.Certificate{c.cadeia.Raiz}, nil),
		OpcoesSefin: func(a ambiente.Ambiente) sefin.Opcoes { return c.gov.Opcoes(a) },
		Eventos: func(nome string, dados any) {
			c.mu.Lock()
			c.eventos = append(c.eventos, nome)
			c.mu.Unlock()
		},
		SalvarArquivo: func(_ string, conteudo []byte) (string, error) {
			c.salvo = conteudo
			return "/tmp/modelo.csv", nil
		},
		EsperasFila: []time.Duration{20 * time.Millisecond}, IntervaloIncerta: 20 * time.Millisecond,
		OciosoFila: 50 * time.Millisecond,
	}
	for _, aj := range ajustes {
		aj(&cfg)
	}
	c.app = Nova(cfg)
	Iniciar(c.app, context.Background())
	t.Cleanup(func() { Encerrar(c.app) })
	if r := c.app.CriarCofre("senha mestra boa", "senha mestra boa"); !r.OK {
		t.Fatal(r)
	}
	return c
}

// clientePronto: MEI com certificado e serviço padrão com NBS.
func (c *cenarioEmissao) clientePronto(t *testing.T) int64 {
	t.Helper()
	f := c.app.NovoCliente()
	f.CNPJ, f.RazaoSocial, f.Email = "11.222.333/0001-81", "Salão da Ana", "ana@example.com"
	r := c.app.SalvarCliente(f)
	if !r.OK {
		t.Fatal(r)
	}
	if rc := c.app.ImportarCertificado(r.ID, b64(c.cadeia.PFX), certteste.Senha); !rc.OK {
		t.Fatal(rc)
	}
	if rs := c.app.SalvarServico(r.ID, ServicoForm{Apelido: "Corte", CodigoTributacaoNacional: "060101",
		CodigoNBS: "126011100", Descricao: "Corte de cabelo"}); !rs.OK {
		t.Fatal(rs)
	}
	return r.ID
}

func hoje() string { return formato.Data(time.Now()) }

func TestFluxoCompletoDeEmissao(t *testing.T) {
	c := novoCenarioEmissao(t)
	id := c.clientePronto(t)

	// Modelo de CSV pelo "salvar como".
	if r := c.app.ModeloCSV(); !r.OK || !strings.Contains(string(c.salvo), "data_servico;valor") {
		t.Fatalf("modelo: %+v", r)
	}

	// CSV com erro: nada entra.
	ruim := b64([]byte("data;valor;servico\n" + hoje() + ";85,00;Escova\n"))
	if p := c.app.PreverImportacao(id, ruim); p.OK || !strings.Contains(strings.Join(p.Erros, " "), "'Escova' não está cadastrado") {
		t.Fatalf("serviço inexistente: %+v", p)
	}
	if r := c.app.ConfirmarImportacao(id, "ruim.csv", ruim); r.OK || r.Importadas != 0 {
		t.Fatalf("com erro nada é importado: %+v", r)
	}

	// CSV bom: prévia das 3 primeiras e importação.
	csvBom := "data;valor;servico;cpf;nome\n" +
		hoje() + ";85,00;Corte;529.982.247-25;Maria Souza\n" +
		hoje() + ";1.200;;;\n" +
		hoje() + ";90;;;\n" +
		hoje() + ";95;;;\n"
	p := c.app.PreverImportacao(id, b64([]byte(csvBom)))
	if !p.OK || len(p.Primeiras) != 3 || p.TotalLinhas != 4 || p.Duvidas != 1 || p.Primeiras[0].TomadorDoc != "529.982.247-25" {
		t.Fatalf("prévia: %+v", p)
	}
	if r := c.app.ConfirmarImportacao(id, "nov.csv", b64([]byte(csvBom))); !r.OK || r.Importadas != 4 {
		t.Fatalf("importar: %+v", r)
	}
	if r := c.app.ConfirmarImportacao(id, "copia.csv", b64([]byte(csvBom))); !strings.Contains(r.Erro, "já foi importado") {
		t.Fatalf("mesmo arquivo de novo: %+v", r)
	}

	// Colagem do Excel e lançamento manual.
	if r := c.app.ColarDoExcel(id, "70,00\n75,00", hoje()); !r.OK || r.Importadas != 2 {
		t.Fatalf("colagem: %+v", r)
	}
	if r := c.app.SalvarNota(id, NotaLinha{DataServico: hoje(), Valor: "1,234.56", ServicoID: "0"}); r.Erros["valor"] == "" {
		t.Fatalf("na digitação, valor ambíguo é recusado: %+v", r)
	}
	if r := c.app.SalvarNota(id, NotaLinha{DataServico: hoje(), Valor: "60,00", ServicoID: "0"}); !r.OK {
		t.Fatalf("manual: %+v", r)
	}
	tela, err := c.app.Lancamento(id)
	if err != nil || len(tela.Rascunhos) != 7 || !tela.Pronto {
		t.Fatalf("lançamento: %+v %v", tela, err)
	}

	// Revisão: a nota de "1.200" pergunta; as outras estão prontas.
	rev, err := c.app.Revisao(id)
	if err != nil {
		t.Fatal(err)
	}
	if rev.Quantidade != 7 || rev.Prontas != 6 || rev.Pendentes != 1 || rev.Bloqueadas != 0 {
		t.Fatalf("revisão: %+v", rev)
	}
	var pendente ItemRevisao
	for _, it := range rev.Itens {
		if it.Situacao == "pendente" {
			pendente = it
		}
	}
	if pendente.Cor != "amarelo" || !strings.Contains(pendente.Perguntas[0].Texto, "R$ 1.200,00") {
		t.Fatalf("pergunta: %+v", pendente)
	}
	if r := c.app.ResponderPergunta(id, pendente.Nota.ID, "chave-inventada"); r.OK {
		t.Fatal("chave que não é da nota deveria ser recusada")
	}
	if r := c.app.ResponderPergunta(id, pendente.Nota.ID, pendente.Perguntas[0].Chave); !r.OK {
		t.Fatalf("responder: %+v", r)
	}
	rev, _ = c.app.Revisao(id)
	if rev.Prontas != 7 || !strings.Contains(rev.Confirmacao, "Emitir 7 notas de Salão da Ana") {
		t.Fatalf("depois de responder: %+v", rev)
	}

	// Emitir: tudo vai para a fila; clique duplo não duplica.
	if r := c.app.Emitir(id, 0); !r.OK || r.Enfileiradas != 7 {
		t.Fatalf("emitir: %+v", r)
	}
	if r := c.app.Emitir(id, 0); r.OK {
		t.Fatal("segundo clique não tem o que emitir")
	}
	limite := time.Now().Add(10 * time.Second)
	var res *TelaResultado
	for time.Now().Before(limite) {
		res, _ = c.app.ResultadoLote(id)
		if res.Emitidas == 7 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if res.Emitidas != 7 || res.NaFila != 0 {
		t.Fatalf("resultado: %+v", res)
	}
	for _, it := range res.Itens {
		if it.Cor != "verde" || it.ChaveAcesso == "" || it.Numero == "" {
			t.Fatalf("item emitido: %+v", it)
		}
	}
	_, emitidas, _, _, _, _ := c.gov.Copia()
	if len(emitidas) != 7 {
		t.Fatalf("governo: %d notas", len(emitidas))
	}
	c.mu.Lock()
	qtdEventos := len(c.eventos)
	c.mu.Unlock()
	if qtdEventos < 7 {
		t.Fatalf("a tela deveria receber eventos: %d", qtdEventos)
	}
	if s, _ := c.app.SituacaoDaFila(); !s.Ligada || s.NaFila != 0 || s.Texto != "Fila vazia" {
		t.Fatalf("situação da fila: %+v", s)
	}
	// Lista de clientes conta as notas do mês.
	lista, _ := c.app.ListarClientes("")
	if lista[0].NotasNoMes != 7 {
		t.Fatalf("notas no mês: %+v", lista[0])
	}
}

func TestRejeicaoVoltaAoRascunhoEBloqueioDaFila(t *testing.T) {
	c := novoCenarioEmissao(t)
	id := c.clientePronto(t)
	c.gov.CodigoRejeicao = "E0207"
	c.gov.Programar(sefinteste.Rejeitar)
	_ = c.app.SalvarNota(id, NotaLinha{DataServico: hoje(), Valor: "85,00", ServicoID: "0"})
	if r := c.app.Emitir(id, 0); !r.OK {
		t.Fatal(r)
	}
	limite := time.Now().Add(10 * time.Second)
	var res *TelaResultado
	for time.Now().Before(limite) {
		res, _ = c.app.ResultadoLote(id)
		if res.Rejeitadas == 1 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if res.Rejeitadas != 1 || !strings.Contains(res.Itens[0].Nota.Mensagem, "E0207") {
		t.Fatalf("rejeição: %+v", res)
	}
	// Volta para o lançamento, numerada (não pode ser apagada) e com a explicação.
	tela, _ := c.app.Lancamento(id)
	if len(tela.Rascunhos) != 1 || !tela.Rascunhos[0].Numerada || !strings.Contains(tela.Rascunhos[0].Mensagem, "não existe na Receita") {
		t.Fatalf("rascunho rejeitado: %+v", tela.Rascunhos)
	}
	if r := c.app.RemoverNota(id, tela.Rascunhos[0].ID); r.OK {
		t.Fatal("nota numerada não pode ser apagada")
	}
	// Bloquear para a fila; abrir liga de novo.
	c.app.Bloquear()
	c.app.AbrirCofre("senha mestra boa")
	if s, _ := c.app.SituacaoDaFila(); !s.Ligada {
		t.Fatal("ao abrir, a fila liga de novo")
	}
	if r := c.app.PausarFila(); !r.OK {
		t.Fatal(r)
	}
	if s, _ := c.app.SituacaoDaFila(); !s.Pausada || !strings.Contains(s.Texto, "pausada") {
		t.Fatalf("pausada: %+v", s)
	}
	_ = c.app.RetomarFila()
}

func TestProducaoExigeDigitarQuantidade(t *testing.T) {
	c := novoCenarioEmissao(t)
	id := c.clientePronto(t)
	// Muda o cliente para produção direto no banco (a tela ainda não oferece).
	cli, _ := c.app.banco.BuscarCliente(context.Background(), id)
	cli.Ambiente = ambiente.Producao
	_ = c.app.banco.SalvarCliente(context.Background(), cli)
	_ = c.app.SalvarNota(id, NotaLinha{DataServico: hoje(), Valor: "85,00", ServicoID: "0"})
	rev, _ := c.app.Revisao(id)
	if !rev.ExigeDigitar || !strings.Contains(rev.Confirmacao, "PRODUÇÃO") {
		t.Fatalf("revisão em produção: %+v", rev)
	}
	_ = c.app.PausarFila() // não queremos enviar de verdade neste teste
	if r := c.app.Emitir(id, 0); r.OK || !strings.Contains(r.Erro, "digite a quantidade") {
		t.Fatalf("sem digitar: %+v", r)
	}
	if r := c.app.Emitir(id, 1); !r.OK {
		t.Fatalf("com a quantidade certa: %+v", r)
	}
}

func TestNavegacaoCabecalhoEEnvios(t *testing.T) {
	c := novoCenarioEmissao(t)
	id := c.clientePronto(t)
	_ = c.app.SalvarNota(id, NotaLinha{DataServico: hoje(), Valor: "85,00", ServicoID: "0"})
	_ = c.app.SalvarNota(id, NotaLinha{DataServico: hoje(), Valor: "90,00", ServicoID: "0"})
	cab, err := c.app.Cabecalho(id)
	if err != nil || !cab.Pronto || cab.Rascunhos != 2 || cab.RazaoSocial != "Salão da Ana" {
		t.Fatalf("cabeçalho: %+v %v", cab, err)
	}
	if e, _ := c.app.Envios(); len(e) != 0 {
		t.Fatalf("sem envio ainda: %+v", e)
	}
	_ = c.app.PausarFila()
	_ = c.app.Emitir(id, 0)
	cab, _ = c.app.Cabecalho(id)
	if cab.Rascunhos != 0 || cab.NaFila != 2 {
		t.Fatalf("depois de emitir (fila pausada): %+v", cab)
	}
	envios, _ := c.app.Envios()
	if len(envios) != 1 || envios[0].NaFila != 2 || envios[0].Cor != "amarelo" || envios[0].Resumo != "2 na fila" {
		t.Fatalf("envios: %+v", envios)
	}
}
