package aplicacao

import (
	"archive/zip"
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/sefin/sefinteste"
)

// emitir lança as notas e espera a fila emitir todas.
func (c *cenarioEmissao) emitir(t *testing.T, id int64, valores ...string) []ItemHistorico {
	t.Helper()
	for _, v := range valores {
		if r := c.app.SalvarNota(id, NotaLinha{DataServico: hoje(), Valor: v, ServicoID: "0", TomadorNome: "Maria Souza", TomadorDoc: "529.982.247-25"}); !r.OK {
			t.Fatal(r)
		}
	}
	rev, _ := c.app.Revisao(id)
	for _, it := range rev.Itens {
		for _, p := range it.Perguntas {
			c.app.ResponderPergunta(id, it.Nota.ID, p.Chave)
		}
	}
	if r := c.app.Emitir(id, len(valores)); !r.OK {
		t.Fatal(r)
	}
	limite := time.Now().Add(10 * time.Second)
	for time.Now().Before(limite) {
		h, _ := c.app.Historico(FiltroHistorico{ClienteID: id})
		if h != nil && h.Quantidade >= len(valores) {
			return h.Itens
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("as notas não foram emitidas a tempo")
	return nil
}

func TestHistoricoDetalhePDFEExportacoes(t *testing.T) {
	c := novoCenarioEmissao(t)
	id := c.clientePronto(t)
	itens := c.emitir(t, id, "85,00", "90,00")

	h, err := c.app.Historico(FiltroHistorico{Mes: time.Now().Format("2006-01")})
	if err != nil || h.Quantidade != 2 || h.TotalEmitido != "R$ 175,00" || len(h.Clientes) != 2 || len(h.Meses) != 14 {
		t.Fatalf("histórico: %+v %v", h, err)
	}
	if h.Itens[0].Situacao != "Emitida" || h.Itens[0].Cor != "verde" || h.Itens[0].Tomador != "Maria Souza · 529.982.247-25" {
		t.Fatalf("item: %+v", h.Itens[0])
	}

	// A fila marca a nota como emitida e grava o registro de uso logo depois:
	// espera o registro aparecer na linha do tempo antes de conferir.
	var d *DetalheNota
	esperar(t, "registro da emissão na linha do tempo", func() bool {
		d, err = c.app.DetalheDaNota(itens[0].NotaID)
		if err != nil || d == nil {
			return false
		}
		for _, p := range d.LinhaDoTempo {
			if strings.HasPrefix(p.Texto, "Nota emitida") {
				return true
			}
		}
		return false
	})
	if err != nil || !d.PodeCancelar || d.ChaveAcesso == "" || len(d.Motivos) != 3 || d.Descricao != "Corte de cabelo" {
		t.Fatalf("detalhe: %+v %v", d, err)
	}
	passos := []string{}
	for _, p := range d.LinhaDoTempo {
		passos = append(passos, p.Texto)
	}
	todos := strings.Join(passos, " | ")
	if !strings.Contains(todos, "Lançada (digitada)") || !strings.Contains(todos, "Emissão confirmada na revisão") || !strings.Contains(todos, "Nota emitida — fila de emissão") {
		t.Fatalf("linha do tempo: %s", todos)
	}
	for _, p := range d.LinhaDoTempo {
		if strings.HasPrefix(p.Texto, "Nota emitida") && !strings.Contains(p.Detalhe, "certificado de EMPRESA DE TESTE") {
			t.Fatalf("o registro de uso tem de dizer o certificado: %q", p.Detalhe)
		}
	}

	if r := c.app.SalvarPDF(itens[0].NotaID); !r.OK || !bytes.HasPrefix(c.salvo, []byte("%PDF-")) {
		t.Fatalf("PDF: %+v", r)
	}
	if v := c.app.VerPDF(itens[0].NotaID); !v.OK || !strings.HasPrefix(v.Base64, "JVBERi0") || !strings.HasSuffix(v.Nome, ".pdf") {
		t.Fatalf("ver PDF: ok=%v erro=%s nome=%s", v.OK, v.Erro, v.Nome)
	}
	if v := c.app.VerPDF(999); v.OK || v.Erro == "" {
		t.Fatal("nota que não existe")
	}
	if r := c.app.SalvarXML(itens[0].NotaID); !r.OK || !bytes.Contains(c.salvo, []byte("<infNFSe Id=\"NFS")) {
		t.Fatalf("XML: %+v %s", r, c.salvo)
	}
	if r := c.app.ExportarPlanilha(0, time.Now().Format("2006-01")); !r.OK || !strings.Contains(string(c.salvo), "Salão da Ana") {
		t.Fatalf("planilha: %+v", r)
	}
	if r := c.app.ExportarXMLs(id, ""); !r.OK {
		t.Fatalf("zip: %+v", r)
	}
	z, _ := zip.NewReader(bytes.NewReader(c.salvo), int64(len(c.salvo)))
	if len(z.File) != 2 {
		t.Fatalf("zip com %d arquivos", len(z.File))
	}
	if r := c.app.ExportarPlanilha(id, "2020-01"); r.OK {
		t.Fatal("mês sem notas não exporta")
	}
}

func TestCancelamento(t *testing.T) {
	c := novoCenarioEmissao(t)
	id := c.clientePronto(t)
	itens := c.emitir(t, id, "85,00", "90,00", "95,00")
	a, b, d := itens[0].NotaID, itens[1].NotaID, itens[2].NotaID

	// Validação por campo.
	r := c.app.CancelarNota(a, "7", "curta", "ninguém")
	if r.Erros["motivo"] == "" || r.Erros["justificativa"] == "" || r.Erros["origem"] == "" {
		t.Fatalf("validação: %+v", r)
	}

	// Cancelamento normal; de novo é recusado.
	if r := c.app.CancelarNota(a, "1", "Valor digitado errado na emissão", "escritorio"); !r.OK {
		t.Fatalf("cancelar: %+v", r)
	}
	if r := c.app.CancelarNota(a, "1", "Valor digitado errado na emissão", "escritorio"); r.OK || !strings.Contains(r.Erro, "já está cancelada") {
		t.Fatalf("cancelar de novo: %+v", r)
	}
	det, _ := c.app.DetalheDaNota(a)
	if det.Situacao != "Cancelada" || det.PodeCancelar || det.Cancelamento.Origem != "Erro do escritório" {
		t.Fatalf("detalhe cancelada: %+v", det)
	}
	h, _ := c.app.Historico(FiltroHistorico{ClienteID: id, Situacao: "cancelada"})
	if h.Quantidade != 1 || h.Canceladas != 1 || h.Itens[0].NotaID != a || h.TotalCancelado != itens[0].Valor {
		t.Fatalf("histórico de canceladas: %+v", h)
	}
	if r := c.app.SalvarPDF(a); !r.OK {
		t.Fatal(r)
	}

	// Resposta perdida: o governo registrou mas não respondeu. Na nova
	// tentativa o app confere e só registra, sem mandar outro pedido.
	c.gov.DefinirRoteiroEventos(sefinteste.GerarEPerder)
	if r := c.app.CancelarNota(b, "2", "Serviço não foi prestado ao cliente", "cliente"); r.OK || !strings.Contains(r.Erro, "pode ter sido registrado") {
		t.Fatalf("sem resposta: %+v", r)
	}
	if det, _ := c.app.DetalheDaNota(b); !det.PodeCancelar || !strings.Contains(det.Cancelamento.Estado, "Sem resposta") {
		t.Fatalf("incerto: %+v", det.Cancelamento)
	}
	if r := c.app.CancelarNota(b, "2", "Serviço não foi prestado ao cliente", "cliente"); !r.OK {
		t.Fatalf("depois de conferir: %+v", r)
	}

	// Recusa do governo (prazo): explicada; dá para tentar de novo.
	c.gov.DefinirRoteiroEventos(sefinteste.Rejeitar)
	if r := c.app.CancelarNota(d, "9", "Cliente pediu para cancelar a nota", "cliente"); r.OK || !strings.Contains(r.Erro, "E0840") || !strings.Contains(r.Erro, "prazo") {
		t.Fatalf("recusa: %+v", r)
	}
	if r := c.app.CancelarNota(d, "9", "Cliente pediu para cancelar a nota", "cliente"); !r.OK {
		t.Fatalf("nova tentativa depois da recusa: %+v", r)
	}
}
