package aplicacao

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"strings"
	"testing"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/formato"
)

// emitirEm lança uma nota na data e espera a fila emitir; devolve o ID.
func (c *cenarioEmissao) emitirEm(t *testing.T, id int64, data, valor string) int64 {
	t.Helper()
	antes, _ := c.app.Historico(FiltroHistorico{ClienteID: id})
	if r := c.app.SalvarNota(id, NotaLinha{DataServico: data, Valor: valor, ServicoID: "0", TomadorNome: "Maria Souza", TomadorDoc: "529.982.247-25"}); !r.OK {
		t.Fatal(r)
	}
	rev, _ := c.app.Revisao(id)
	for _, it := range rev.Itens {
		for _, p := range it.Perguntas {
			c.app.ResponderPergunta(id, it.Nota.ID, p.Chave)
		}
	}
	if r := c.app.Emitir(id, 1); !r.OK {
		t.Fatal(r)
	}
	limite := time.Now().Add(10 * time.Second)
	for time.Now().Before(limite) {
		h, _ := c.app.Historico(FiltroHistorico{ClienteID: id})
		if h != nil && h.Quantidade > antes.Quantidade {
			return h.Itens[0].NotaID
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("a nota não foi emitida a tempo")
	return 0
}

func lerCSV(t *testing.T, b []byte) []map[string]string {
	t.Helper()
	r := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(b, []byte("\ufeff"))))
	r.Comma = ';'
	linhas, err := r.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	var saida []map[string]string
	for _, l := range linhas[1:] {
		m := map[string]string{}
		for i, c := range linhas[0] {
			m[c] = l[i]
		}
		saida = append(saida, m)
	}
	return saida
}

func TestExportarParaContabilidade(t *testing.T) {
	c := novoCenarioEmissao(t)
	id := c.clientePronto(t)
	agora := time.Now()
	mesAtual := agora.Format("2006-01")
	inicioMes := time.Date(agora.Year(), agora.Month(), 1, 12, 0, 0, 0, time.Local)
	ultimoDiaAnterior := inicioMes.AddDate(0, 0, -1)
	mesAnterior := ultimoDiaAnterior.Format("2006-01")

	velha := c.emitirEm(t, id, formato.Data(ultimoDiaAnterior), "70,00")
	ativa := c.emitirEm(t, id, hoje(), "85,00")
	cancelada := c.emitirEm(t, id, hoje(), "90,00")
	for _, n := range []int64{velha, cancelada} {
		if r := c.app.CancelarNotaConfirmando(n, "1", "Valor digitado errado na emissão", "escritorio", true); !r.OK {
			t.Fatalf("cancelar: %+v", r)
		}
	}

	tela, err := c.app.ExportacaoContabil()
	if err != nil || len(tela.Clientes) != 2 || len(tela.Meses) != 13 || tela.Mes != mesAnterior ||
		tela.Leiaute != "planilha-completa" || len(tela.Leiautes) != 2 || tela.Ajuda == "" || tela.Leiautes[1].Descricao == "" {
		t.Fatalf("tela: %+v %v", tela, err)
	}

	// Validação por campo.
	r := c.app.ExportarParaContabilidade(PedidoExportacaoContabil{ClienteID: 999, Mes: "11/2026", Leiaute: "dominio"})
	if r.OK || r.Erros["mes"] == "" || r.Erros["leiaute"] == "" || r.Erros["cliente"] == "" {
		t.Fatalf("validação: %+v", r)
	}
	if r := c.app.ExportarParaContabilidade(PedidoExportacaoContabil{Mes: "2020-01", Leiaute: "planilha-completa"}); r.OK || !strings.Contains(r.Erro, "nenhuma nota") {
		t.Fatalf("mês vazio: %+v", r)
	}

	// Mês atual, todos os clientes: as duas do mês e o cancelamento da velha.
	r = c.app.ExportarParaContabilidade(PedidoExportacaoContabil{Mes: mesAtual, Leiaute: "planilha-completa"})
	if !r.OK || r.Mensagem == "" || !strings.Contains(r.Mensagem, "2 notas de") || !strings.Contains(r.Mensagem, "(1 cancelada)") ||
		!strings.Contains(r.Mensagem, "1 cancelamento de nota de mês anterior") {
		t.Fatalf("exportar: %+v", r)
	}
	linhas := lerCSV(t, c.salvo)
	if len(linhas) != 3 {
		t.Fatalf("%d linhas", len(linhas))
	}
	porValor := map[string]map[string]string{}
	for _, l := range linhas {
		porValor[l["valor_servico"]] = l
	}
	if l := porValor["85,00"]; l["situacao"] != "emitida" || l["registro"] != "nota do mês" || l["data_cancelamento"] != "" ||
		l["prestador_cnpj"] != "11.222.333/0001-81" || l["prestador_razao_social"] != "Salão da Ana" || l["numero_nfse"] == "" ||
		len(l["chave_acesso"]) != 50 || l["tomador_documento"] != "529.982.247-25" || l["codigo_tributacao_nacional"] != "060101" ||
		l["codigo_nbs"] != "126011100" || l["iss_retido"] != "não" || l["descricao"] != "Corte de cabelo" || l["valor_liquido"] != "85,00" {
		t.Fatalf("ativa: %v", l)
	}
	if l := porValor["90,00"]; l["situacao"] != "cancelada" || l["data_cancelamento"] == "" || l["cancelada_apos_fechamento"] != "não" {
		t.Fatalf("cancelada: %v", l)
	}
	if l := porValor["70,00"]; l["registro"] != "cancelamento de nota de mês anterior" || l["situacao"] != "cancelada" ||
		!strings.HasSuffix(l["data_competencia"], ultimoDiaAnterior.Format("/01/2006")) || linhas[2]["valor_servico"] != "70,00" {
		t.Fatalf("de mês anterior (vai no fim): %v", linhas)
	}

	// Mês anterior, só o cliente: a velha aparece cancelada, com a data do cancelamento.
	r = c.app.ExportarParaContabilidade(PedidoExportacaoContabil{ClienteID: id, Mes: mesAnterior, Leiaute: "planilha-completa"})
	if !r.OK {
		t.Fatal(r)
	}
	if linhas := lerCSV(t, c.salvo); len(linhas) != 1 || linhas[0]["situacao"] != "cancelada" || linhas[0]["registro"] != "nota do mês" ||
		!strings.Contains(linhas[0]["data_cancelamento"], agora.Format("/01/2006")) {
		t.Fatalf("mês anterior: %v", linhas)
	}

	// ZIP: NFS-e das duas do mês, cancelamento da cancelada e o da velha.
	r = c.app.ExportarParaContabilidade(PedidoExportacaoContabil{ClienteID: id, Mes: mesAtual, Leiaute: "xml-zip"})
	if !r.OK {
		t.Fatal(r)
	}
	z, err := zip.NewReader(bytes.NewReader(c.salvo), int64(len(c.salvo)))
	if err != nil {
		t.Fatal(err)
	}
	var nfse, canc int
	for _, f := range z.File {
		switch {
		case strings.HasPrefix(f.Name, "NFSe-"):
			nfse++
		case strings.HasPrefix(f.Name, "Cancelamento-"):
			canc++
		}
	}
	if nfse != 2 || canc != 2 || len(z.File) != 4 {
		t.Fatalf("zip: %d NFS-e, %d cancelamentos, %d arquivos", nfse, canc, len(z.File))
	}
	_ = ativa
}
