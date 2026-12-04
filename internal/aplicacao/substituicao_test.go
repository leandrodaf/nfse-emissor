package aplicacao

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/ambiente"
	"github.com/leandrodaf/nfse-emissor/internal/sefin/sefinteste"
	"github.com/leandrodaf/nfse-emissor/internal/store"
)

// notaPorValor acha, entre os itens do histórico, a nota do valor dado.
func notaPorValor(t *testing.T, itens []ItemHistorico, valor string) ItemHistorico {
	t.Helper()
	for _, it := range itens {
		if it.Valor == valor {
			return it
		}
	}
	t.Fatalf("nota de %s não está no histórico", valor)
	return ItemHistorico{}
}

const justificativaTeste = "O cliente pediu para corrigir o valor"

// Recusas: dados inválidos, nota não emitida, cancelada, com cancelamento em
// andamento, já com substituta pendente.
func TestSubstituirNotaRecusas(t *testing.T) {
	c := novoCenarioEmissao(t)
	id := c.clientePronto(t)
	itens := c.emitir(t, id, "85,00", "90,00", "95,00")
	a := notaPorValor(t, itens, "R$ 85,00").NotaID
	cancelada := notaPorValor(t, itens, "R$ 90,00").NotaID
	incerta := notaPorValor(t, itens, "R$ 95,00").NotaID

	if r := c.app.SubstituirNota(a, "07", "curta", "ninguém"); r.OK || r.Erros["motivo"] == "" ||
		r.Erros["justificativa"] == "" || r.Erros["origem"] == "" {
		t.Fatalf("validação: %+v", r)
	}

	// Rascunho (não emitida).
	if r := c.app.SalvarNota(id, NotaLinha{DataServico: hoje(), Valor: "10,00", ServicoID: "0"}); !r.OK {
		t.Fatal(r)
	} else if s := c.app.SubstituirNota(r.ID, "05", justificativaTeste, "cliente"); s.OK || !strings.Contains(s.Erro, "Só nota emitida") {
		t.Fatalf("rascunho: %+v", s)
	}

	// Cancelada.
	if r := c.app.CancelarNota(cancelada, "1", "Valor digitado errado na emissão", "escritorio"); !r.OK {
		t.Fatal(r)
	}
	if r := c.app.SubstituirNota(cancelada, "05", justificativaTeste, "cliente"); r.OK || !strings.Contains(r.Erro, "cancelada") {
		t.Fatalf("cancelada: %+v", r)
	}
	if d, _ := c.app.DetalheDaNota(cancelada); d.PodeSubstituir {
		t.Fatal("cancelada não oferece substituir")
	}

	// Cancelamento sem resposta do governo (incerto).
	c.gov.RoteiroEventos = []sefinteste.Comportamento{sefinteste.Falhar}
	if r := c.app.CancelarNota(incerta, "1", "Valor digitado errado na emissão", "escritorio"); r.OK {
		t.Fatal("deveria ficar incerto")
	}
	if r := c.app.SubstituirNota(incerta, "05", justificativaTeste, "cliente"); r.OK || !strings.Contains(r.Erro, "cancelamento desta nota em andamento") {
		t.Fatalf("cancelamento em andamento: %+v", r)
	}

	// Substituta pendente: a segunda é recusada, e o cancelamento também.
	if r := c.app.SubstituirNota(a, "05", justificativaTeste, "cliente"); !r.OK {
		t.Fatalf("substituir: %+v", r)
	}
	if r := c.app.SubstituirNota(a, "99", "Outro motivo qualquer para trocar", "escritorio"); r.OK || !strings.Contains(r.Erro, "substituta em andamento") {
		t.Fatalf("segunda substituta: %+v", r)
	}
	if r := c.app.CancelarNota(a, "1", "Valor digitado errado na emissão", "escritorio"); r.OK || !strings.Contains(r.Erro, "substituta") {
		t.Fatalf("cancelar com substituta pendente: %+v", r)
	}
	d, err := c.app.DetalheDaNota(a)
	if err != nil || d.PodeCancelar || d.PodeSubstituir || d.Substituicao == nil || d.Substituicao.Tela != "lancar" {
		t.Fatalf("detalhe com substituta pendente: %+v %v", d, err)
	}
}

// Fluxo completo: substituir cria o rascunho cópia, a revisão avisa, a fila
// emite a DPS com o grupo subst e a original aparece "Substituída".
func TestSubstituirNotaFluxoCompleto(t *testing.T) {
	c := novoCenarioEmissao(t)
	id := c.clientePronto(t)
	itens := c.emitir(t, id, "85,00", "90,00")
	orig := notaPorValor(t, itens, "R$ 85,00")

	d, err := c.app.DetalheDaNota(orig.NotaID)
	if err != nil || !d.PodeSubstituir || !d.PodeCancelar || len(d.MotivosSubstituicao) != 6 || d.Substituicao != nil {
		t.Fatalf("detalhe antes: %+v %v", d, err)
	}

	r := c.app.SubstituirNota(orig.NotaID, "05", "  O cliente pediu   para corrigir o valor ", "cliente")
	if !r.OK || r.NotaID == 0 || r.ClienteID != id || !strings.Contains(r.Mensagem, "nº "+orig.Numero) {
		t.Fatalf("substituir: %+v", r)
	}

	// O rascunho é cópia da original, ligado a ela.
	tela, err := c.app.Lancamento(id)
	if err != nil || len(tela.Rascunhos) != 1 {
		t.Fatalf("lançamento: %+v %v", tela, err)
	}
	l := tela.Rascunhos[0]
	if l.ID != r.NotaID || l.Valor != "85,00" || l.TomadorNome != "Maria Souza" || l.TomadorDoc != "529.982.247-25" ||
		!strings.Contains(l.Substitui, "Substitui a nota nº "+orig.Numero) {
		t.Fatalf("rascunho: %+v", l)
	}
	n, _ := c.app.banco.BuscarNota(c.app.ctx, r.NotaID)
	if n.SubstMotivo != "05" || n.SubstJustificativa != justificativaTeste || n.SubstOrigem != "cliente" {
		t.Fatalf("vínculo: %+v", n.Nota)
	}

	// Revisão: aviso informativo e nenhuma pergunta de duplicata.
	rev, _ := c.app.Revisao(id)
	if len(rev.Itens) != 1 {
		t.Fatalf("revisão: %+v", rev)
	}
	it := rev.Itens[0]
	if !strings.Contains(strings.Join(it.Avisos, "|"), "Esta nota substitui a nº "+orig.Numero+"; quando for emitida, a anterior é cancelada pelo governo") {
		t.Fatalf("aviso da revisão: %+v", it.Avisos)
	}
	for _, p := range it.Perguntas {
		if strings.HasPrefix(p.Chave, "duplicata") {
			t.Fatalf("a substituta não é duplicata da original: %+v", p)
		}
	}

	// Corrige o valor e emite.
	l.Valor = "80,00"
	if s := c.app.SalvarNota(id, l); !s.OK {
		t.Fatal(s)
	}
	rev, _ = c.app.Revisao(id)
	for _, p := range rev.Itens[0].Perguntas {
		c.app.ResponderPergunta(id, rev.Itens[0].Nota.ID, p.Chave)
	}
	if e := c.app.Emitir(id, 1); !e.OK {
		t.Fatal(e)
	}
	limite := time.Now().Add(10 * time.Second)
	for {
		if d, _ := c.app.DetalheDaNota(orig.NotaID); d != nil && d.Situacao == "Substituída" {
			break
		}
		if time.Now().After(limite) {
			t.Fatal("a original não ficou substituída a tempo")
		}
		time.Sleep(20 * time.Millisecond)
	}

	// O governo recebeu a DPS com o grupo subst e a chave da original.
	recebidos, _, _, _, _, _ := c.gov.Copia()
	ultimo := recebidos[len(recebidos)-1]
	if !bytes.Contains(ultimo, []byte("<subst><chSubstda>"+orig.ChaveAcesso+"</chSubstda><cMotivo>05</cMotivo><xMotivo>"+justificativaTeste+"</xMotivo></subst>")) {
		t.Fatalf("DPS sem o grupo subst:\n%s", ultimo)
	}

	h, err := c.app.Historico(FiltroHistorico{ClienteID: id})
	if err != nil || h.Quantidade != 3 || h.TotalEmitido != "R$ 170,00" || h.Canceladas != 1 || h.TotalCancelado != "R$ 85,00" {
		t.Fatalf("histórico: %+v %v", h, err)
	}
	nova := notaPorValor(t, h.Itens, "R$ 80,00")
	velha := notaPorValor(t, h.Itens, "R$ 85,00")
	if velha.Situacao != "Substituída" || velha.Observacao != "Substituída pela nº "+nova.Numero {
		t.Fatalf("original: %+v", velha)
	}
	if nova.Situacao != "Emitida" || nova.Observacao != "Substitui a nº "+orig.Numero {
		t.Fatalf("substituta: %+v", nova)
	}

	d, _ = c.app.DetalheDaNota(orig.NotaID)
	if d.PodeCancelar || d.PodeSubstituir || d.PodeEnviarTomador || d.Cancelamento == nil ||
		d.Cancelamento.Estado != "Cancelada por substituição" || d.Cancelamento.Motivo != "O cliente recusou a nota" ||
		d.Substituicao == nil || d.Substituicao.NotaID != nova.NotaID {
		t.Fatalf("detalhe da original: %+v %+v %+v", d, d.Cancelamento, d.Substituicao)
	}
	dn, _ := c.app.DetalheDaNota(nova.NotaID)
	if dn.Situacao != "Emitida" || !dn.PodeSubstituir || dn.Substituicao == nil || dn.Substituicao.NotaID != orig.NotaID {
		t.Fatalf("detalhe da substituta: %+v", dn)
	}
	if r := c.app.SubstituirNota(orig.NotaID, "05", justificativaTeste, "cliente"); r.OK || !strings.Contains(r.Erro, "já foi substituída") {
		t.Fatalf("substituir de novo: %+v", r)
	}
	if r := c.app.CancelarNota(orig.NotaID, "1", "Valor digitado errado na emissão", "escritorio"); r.OK {
		t.Fatal("cancelar a substituída")
	}
	// Faturado do ano sem a original; o registro de uso conta a história.
	if f, _ := c.app.banco.FaturadoNoAno(c.app.ctx, id, time.Now().Year(), ambiente.ProducaoRestrita); f != 17000 {
		t.Fatalf("faturado: %d", f)
	}
	passos := []string{}
	for _, p := range d.LinhaDoTempo {
		passos = append(passos, p.Texto)
	}
	if todos := strings.Join(passos, " | "); !strings.Contains(todos, "Substituição solicitada") || !strings.Contains(todos, "Nota cancelada por substituição") {
		t.Fatalf("linha do tempo: %s", todos)
	}
	if ev, _ := c.app.banco.EventoDaNota(c.app.ctx, orig.NotaID, store.TipoCancelamentoSubstituicao); ev == nil || ev.Origem != "cliente" {
		t.Fatalf("evento: %+v", ev)
	}
}

// Resposta perdida: o governo gerou a substituta mas não respondeu. A fila
// confere, registra pela consulta (caminho "já emitida") e a original fica
// substituída do mesmo jeito.
func TestSubstituicaoComRespostaPerdida(t *testing.T) {
	c := novoCenarioEmissao(t)
	id := c.clientePronto(t)
	orig := c.emitir(t, id, "85,00")[0]
	r := c.app.SubstituirNota(orig.NotaID, "99", "Descrição do serviço estava errada", "escritorio")
	if !r.OK {
		t.Fatal(r)
	}
	c.gov.Programar(sefinteste.GerarEPerder)
	if e := c.app.Emitir(id, 1); !e.OK {
		t.Fatal(e)
	}
	limite := time.Now().Add(10 * time.Second)
	for {
		h, _ := c.app.Historico(FiltroHistorico{ClienteID: id})
		if h != nil && h.Quantidade == 2 && h.Canceladas == 1 {
			break
		}
		if time.Now().After(limite) {
			t.Fatalf("a substituta não foi registrada a tempo: %+v", h)
		}
		time.Sleep(20 * time.Millisecond)
	}
	ev, _ := c.app.banco.EventoDaNota(c.app.ctx, orig.NotaID, store.TipoCancelamentoSubstituicao)
	if ev == nil || ev.Estado != store.EventoRegistrado || ev.Origem != "escritorio" || ev.Motivo != "99" {
		t.Fatalf("evento: %+v", ev)
	}
	_, emitidas, _, _, _, _ := c.gov.Copia()
	if len(emitidas) != 2 {
		t.Fatalf("o governo gerou %d notas (sem reenvio em dobro)", len(emitidas))
	}
}
