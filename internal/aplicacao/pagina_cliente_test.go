package aplicacao

import (
	"database/sql"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/documentos"
)

func TestPaginaDoCliente(t *testing.T) {
	var (
		nomeSalvo, banco string
		salvo            []byte
	)
	c := novoCenarioEmissao(t, func(cfg *Config) {
		banco = cfg.ArquivoBanco
		cfg.SalvarArquivo = func(nome string, conteudo []byte) (string, error) {
			nomeSalvo, salvo = nome, conteudo
			return "/tmp/" + nome, nil
		}
	})
	id := c.clientePronto(t)
	ano := time.Now().Year()

	if r := c.app.PaginaDoCliente(id, ano); r.OK || !strings.Contains(r.Erro, "nenhuma nota emitida em "+strconv.Itoa(ano)) {
		t.Fatalf("sem notas: %+v", r)
	}
	if r := c.app.PaginaDoCliente(id, 0); r.OK || r.Erros["ano"] == "" {
		t.Fatalf("sem ano: %+v", r)
	}

	// Ambiente de testes: vão as notas de teste, com a faixa no topo.
	itens := c.emitir(t, id, "85,00", "90,00")
	if r := c.app.CancelarNotaConfirmando(itens[0].NotaID, "1", "Valor digitado errado na emissão", "escritorio", true); !r.OK {
		t.Fatalf("cancelar: %+v", r)
	}
	h, _ := c.app.Historico(FiltroHistorico{ClienteID: id})
	var valida, cancelada ItemHistorico
	for _, it := range h.Itens {
		if it.Situacao == "Cancelada" {
			cancelada = it
		} else {
			valida = it
		}
	}
	tela, err := c.app.OpcoesPaginaDoCliente(id)
	if err != nil || tela.Ano != ano || len(tela.Anos) != 1 || tela.Anos[0].Valor != strconv.Itoa(ano) || !tela.Teste || tela.Aviso == "" || tela.Explicacao == "" {
		t.Fatalf("opções: %+v %v", tela, err)
	}
	r := c.app.PaginaDoCliente(id, ano)
	if !r.OK || !strings.Contains(r.Mensagem, "2 notas") {
		t.Fatalf("gerar: %+v", r)
	}
	if nomeSalvo != "Notas-Salao-da-Ana-"+strconv.Itoa(ano)+".html" {
		t.Fatalf("nome do arquivo: %q", nomeSalvo)
	}
	s := string(salvo)
	for _, deve := range []string{
		"SEM VALOR FISCAL — teste", "Salão da Ana", "11.222.333/0001-81", "Notas fiscais de serviço de " + strconv.Itoa(ano),
		"Total emitido no ano", valida.Valor, "1 cancelada (" + cancelada.Valor + "), fora do total",
		strings.ReplaceAll(documentos.URLConsultaPublica, "&", "&amp;") + valida.ChaveAcesso,
		"529.***.***-25", "Uso do limite anual de R$ 81.000,00", "Como ver suas notas no portal oficial",
	} {
		if !strings.Contains(s, deve) {
			t.Errorf("faltou %q", deve)
		}
	}
	if strings.Contains(s, "529.982.247-25") || strings.Contains(s, "DAS do MEI") {
		t.Error("CPF inteiro não sai; DAS só com notas de produção")
	}
	if r := c.app.PaginaDoCliente(id, ano-1); r.OK {
		t.Fatalf("ano sem notas: %+v", r)
	}

	// Registro de uso.
	db, err := sql.Open("sqlite", banco)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var detalhe string
	if err := db.QueryRow(`SELECT detalhe FROM auditoria WHERE acao = 'Gerou a página do cliente' AND cliente_id = ?`, id).Scan(&detalhe); err != nil ||
		detalhe != strconv.Itoa(ano)+" · 2 notas" {
		t.Fatalf("auditoria: %q %v", detalhe, err)
	}

	// Em produção: só as notas de produção, sem a faixa, com o DAS do MEI.
	if r := c.app.MudarAmbiente(id, true); !r.OK {
		t.Fatalf("produção: %+v", r)
	}
	if r := c.app.PaginaDoCliente(id, ano); r.OK {
		t.Fatalf("em produção, as notas de teste não entram: %+v", r)
	}
	antes := len(h.Itens)
	if r := c.app.SalvarNota(id, NotaLinha{DataServico: hoje(), Valor: "120,00", ServicoID: "0", TomadorNome: "Empresa <b>X</b>", TomadorDoc: "11.444.777/0001-61"}); !r.OK {
		t.Fatal(r)
	}
	rev, _ := c.app.Revisao(id)
	for _, it := range rev.Itens {
		for _, p := range it.Perguntas {
			c.app.ResponderPergunta(id, it.Nota.ID, p.Chave)
		}
	}
	if r := c.app.Emitir(id, 1); !r.OK {
		t.Fatalf("emitir em produção: %+v", r)
	}
	limite := time.Now().Add(10 * time.Second)
	for time.Now().Before(limite) {
		if h, _ = c.app.Historico(FiltroHistorico{ClienteID: id}); len(h.Itens) > antes {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if r := c.app.PaginaDoCliente(id, ano); !r.OK || !strings.Contains(r.Mensagem, "1 nota)") {
		t.Fatalf("produção: %+v", r)
	}
	s = string(salvo)
	if strings.Contains(s, "SEM VALOR FISCAL") || strings.Contains(s, valida.ChaveAcesso) || !strings.Contains(s, "R$ 120,00") ||
		!strings.Contains(s, "DAS do MEI de") || !strings.Contains(s, "11.444.777/0001-61") || !strings.Contains(s, "Empresa &lt;b&gt;X&lt;/b&gt;") {
		t.Fatalf("página de produção:\n%s", s)
	}
}

func TestNomePaginaCliente(t *testing.T) {
	for razao, nome := range map[string]string{
		"Salão da Ana":                "Notas-Salao-da-Ana-2026.html",
		"  J&M Serviços/ME: <ltda>  ": "Notas-JeM-Servicos-ME-ltda-2026.html",
		"???":                         "Notas-cliente-2026.html",
	} {
		if got := nomePaginaCliente(razao, 2026); got != nome {
			t.Errorf("%q: %q, queria %q", razao, got, nome)
		}
	}
}
