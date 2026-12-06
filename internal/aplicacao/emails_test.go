package aplicacao

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/textproto"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/ambiente"
	"github.com/leandrodaf/nfse-emissor/internal/dps"
	"github.com/leandrodaf/nfse-emissor/internal/email"
	"github.com/leandrodaf/nfse-emissor/internal/store"
)

// caixaFalsa grava as mensagens "enviadas" e pode falhar de propósito.
type caixaFalsa struct {
	mu     sync.Mutex
	msgs   []email.Mensagem
	falhas []error
}

func (c *caixaFalsa) enviar(_ context.Context, _ email.Conta, m email.Mensagem) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.falhas) > 0 {
		e := c.falhas[0]
		c.falhas = c.falhas[1:]
		return e
	}
	c.msgs = append(c.msgs, m)
	return nil
}

func (c *caixaFalsa) mensagens() []email.Mensagem {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]email.Mensagem(nil), c.msgs...)
}

func esperarEmails(t *testing.T, c *cenarioEmissao, id int64, quer func([]LinhaEmail) bool) []LinhaEmail {
	t.Helper()
	// Prazo só contra travamento (volta assim que o estado chega): os anexos
	// trazem o DANFSe oficial, que sob -race leva segundos por PDF.
	limite := time.Now().Add(90 * time.Second)
	for time.Now().Before(limite) {
		tela, err := c.app.EmailsDoCliente(id)
		if err == nil && quer(tela.Emails) {
			return tela.Emails
		}
		time.Sleep(20 * time.Millisecond)
	}
	tela, _ := c.app.EmailsDoCliente(id)
	t.Fatalf("e-mails não chegaram ao estado esperado: %+v", tela.Emails)
	return nil
}

func estados(l []LinhaEmail) string {
	var s []string
	for _, e := range l {
		s = append(s, e.Estado)
	}
	return strings.Join(s, ",")
}

func TestResumosParaODono(t *testing.T) {
	cx := &caixaFalsa{}
	var deslocamento atomic.Int64
	c := novoCenarioEmissao(t, func(cfg *Config) {
		cfg.EnviarEmail = cx.enviar
		cfg.EsperasEmail = []time.Duration{10 * time.Millisecond}
		cfg.Agora = func() time.Time { return time.Now().Add(time.Duration(deslocamento.Load())) }
	})
	id := c.clientePronto(t)
	if r := c.app.SalvarEmail(EmailForm{Servidor: "smtp.example.com", Porta: "587", Seguranca: email.STARTTLS,
		Usuario: "escritorio@example.com", Senha: "x", Remetente: "escritorio@example.com", Nome: "Escritório da Ana"}); !r.OK {
		t.Fatal(r)
	}

	if tela, _ := c.app.EmailsDoCliente(id); tela.Form.Destinos != "ana@example.com" {
		t.Fatalf("sugere o e-mail do cadastro: %+v", tela.Form)
	}
	// Preferências: e-mail inválido é recusado.
	if r := c.app.SalvarPreferenciasEmail(id, PreferenciasForm{Destinos: "dono@salao.com, nada", Quando: "lote"}); r.OK || r.Erros["destinos"] == "" {
		t.Fatalf("destino inválido: %+v", r)
	}
	if r := c.app.SalvarPreferenciasEmail(id, PreferenciasForm{Destinos: "dono@salao.com; socia@salao.com", Quando: "lote", Anexos: true, Automatico: true}); !r.OK {
		t.Fatal(r)
	}

	// Lote em testes: vira prévia marcada como teste, mesmo no automático.
	c.emitir(t, id, "85,00", "90,00")
	l := esperarEmails(t, c, id, func(l []LinhaEmail) bool { return len(l) == 1 })
	if l[0].Estado != "previa" || !strings.HasPrefix(l[0].Assunto, "[TESTE — sem valor fiscal] Notas emitidas — Salão da Ana — ") ||
		!strings.HasSuffix(l[0].Assunto, "(2 notas, R$ 175,00)") || l[0].Para != "dono@salao.com, socia@salao.com" {
		t.Fatalf("prévia do lote: %+v", l[0])
	}
	d, err := c.app.VerEmail(l[0].ID)
	if err != nil || !d.PodeEnviar || !d.Teste || !strings.Contains(d.Corpo, "Maria Souza") || !strings.Contains(d.Corpo, "R$ 90,00") ||
		!strings.Contains(d.Corpo, "Escritório da Ana") || len(d.Anexos) != 1 {
		t.Fatalf("detalhe: %+v %v", d, err)
	}
	// Versão HTML: tabela, competência e o aviso de teste.
	if !strings.Contains(d.CorpoHTML, "<table") || !strings.Contains(d.CorpoHTML, "Maria Souza") ||
		!strings.Contains(d.CorpoHTML, "competência ") || !strings.Contains(d.CorpoHTML, "não têm valor fiscal") {
		t.Fatalf("HTML do resumo: %s", d.CorpoHTML)
	}
	if n, _ := c.app.prepararResumos(context.Background()); n != 0 {
		t.Fatalf("preparar de novo não duplica: %d", n)
	}
	if p, _ := c.app.EmailsPendentes(); len(p) != 1 || p[0].Cliente != "Salão da Ana" {
		t.Fatalf("pendentes: %+v", p)
	}

	// Conferiu e enviou: sai com os anexos.
	if r := c.app.EnviarEmail(l[0].ID); !r.OK {
		t.Fatal(r)
	}
	esperarEmails(t, c, id, func(l []LinhaEmail) bool { return l[0].Estado == "enviado" })
	msgs := cx.mensagens()
	if len(msgs) != 1 || len(msgs[0].Para) != 2 || len(msgs[0].Anexos) != 1 {
		t.Fatalf("mensagem: %+v", msgs)
	}
	z, err := zip.NewReader(bytes.NewReader(msgs[0].Anexos[0].Dados), int64(len(msgs[0].Anexos[0].Dados)))
	if err != nil {
		t.Fatal(err)
	}
	var nomes []string
	for _, f := range z.File {
		nomes = append(nomes, f.Name)
	}
	if len(nomes) != 3 || !strings.Contains(strings.Join(nomes, " "), "notas.csv") {
		t.Fatalf("zip: %v", nomes)
	}
	if r := c.app.EnviarEmail(l[0].ID); r.OK {
		t.Fatal("enviado não volta para a fila")
	}

	// Produção + automático: sai sozinho, sem marca de teste.
	if err := c.app.banco.DefinirAmbiente(context.Background(), id, ambiente.Producao); err != nil {
		t.Fatal(err)
	}
	c.emitir(t, id, "70,00")
	l = esperarEmails(t, c, id, func(l []LinhaEmail) bool { return len(l) == 2 && l[0].Estado == "enviado" })
	if strings.Contains(l[0].Assunto, "TESTE") || !strings.Contains(l[0].Assunto, "(1 nota, R$ 70,00)") {
		t.Fatalf("lote de produção: %+v", l[0])
	}

	// Falha permanente (senha) vira pendência; reenviar depois de corrigir.
	cx.mu.Lock()
	cx.falhas = []error{fmt.Errorf("login: %w", &textproto.Error{Code: 535, Msg: "senha"})}
	cx.mu.Unlock()
	c.emitir(t, id, "60,00")
	l = esperarEmails(t, c, id, func(l []LinhaEmail) bool { return len(l) == 3 && l[0].Estado == "falhou" })
	if l[0].Mensagem == "" || l[0].Cor != "vermelho" {
		t.Fatalf("falhou: %+v", l[0])
	}
	if r := c.app.ReenviarEmail(l[0].ID, false); !r.OK {
		t.Fatal(r)
	}
	esperarEmails(t, c, id, func(l []LinhaEmail) bool { return l[0].Estado == "enviado" })

	// Incerto: só reenvia com confirmação.
	inc := &store.Email{Chave: "lote:x:incerto", ClienteID: id, Tipo: "lote", Referencia: "x", Estado: store.EmailIncerto, Para: "dono@salao.com", Assunto: "a", Corpo: "b"}
	if err := c.app.banco.CriarEmail(context.Background(), inc); err != nil {
		t.Fatal(err)
	}
	if d, _ := c.app.VerEmail(inc.ID); d.Pergunta == "" || !d.PodeReenviar {
		t.Fatalf("incerto pergunta: %+v", d)
	}
	if r := c.app.ReenviarEmail(inc.ID, false); r.OK {
		t.Fatal("incerto sem confirmação")
	}
	if r := c.app.DescartarEmail(inc.ID); !r.OK {
		t.Fatal(r)
	}

	// Modelos editáveis.
	if r := c.app.SalvarModeloEmail("fechamento", "Fechamento {mes}", "Total {total} {tabela}"); r.OK || !strings.Contains(r.Erros["corpo"], "{tabela}") {
		t.Fatalf("campo desconhecido: %+v", r)
	}
	if r := c.app.SalvarModeloEmail("fechamento", "Fechamento {mes} — {cliente}", "Honorário: {honorario}\n{das}\n{demonstrativo}\n{pix}"); !r.OK {
		t.Fatal(r)
	}
	ms, _ := c.app.ModelosEmail()
	if len(ms) != 3 || ms[2].Padrao || !ms[0].Padrao {
		t.Fatalf("modelos: %+v", ms)
	}

	// Fechamento do mês: e-mail com o honorário e a chave Pix.
	if r := c.app.SalvarPreferenciasEmail(id, PreferenciasForm{Destinos: "dono@salao.com", Quando: "fechamento", Anexos: true, Automatico: false, Pix: "11.222.333/0001-81", PaginaCliente: true}); !r.OK {
		t.Fatal(r)
	}
	if te, _ := c.app.EmailsDoCliente(id); !te.Form.PaginaCliente {
		t.Fatalf("preferência da página do cliente: %+v", te.Form)
	}
	mes := time.Now().In(dps.FusoBrasilia).Format("2006-01")
	if r := c.app.SalvarPlano(id, PlanoForm{Vigencia: mes, ValorAte: "5,00", Limite: "30", ValorAcima: "3,00", CanceladasContam: true}); !r.OK {
		t.Fatal(r)
	}
	deslocamento.Store(int64(31 * 24 * time.Hour))
	if r := c.app.FecharMes(mes); !r.OK {
		t.Fatal(r)
	}
	l = esperarEmails(t, c, id, func(l []LinhaEmail) bool { return l[0].Tipo == "Fechamento do mês" })
	d, _ = c.app.VerEmail(l[0].ID)
	if d.Estado != "previa" || !strings.HasPrefix(d.Assunto, "Fechamento ") || !strings.Contains(d.Corpo, "Honorário: R$ 10,00") ||
		!strings.Contains(d.Corpo, "Chave Pix para pagamento: 11.222.333/0001-81") || len(d.Anexos) != 3 ||
		!strings.Contains(d.Corpo, "DAS do MEI: R$ ") {
		t.Fatalf("fechamento: %+v", d)
	}
	if r := c.app.EnviarEmail(d.ID); !r.OK {
		t.Fatal(r)
	}
	esperarEmails(t, c, id, func(l []LinhaEmail) bool { return l[0].Estado == "enviado" })
	ultima := cx.mensagens()[len(cx.mensagens())-1]
	if len(ultima.Anexos) != 3 || !bytes.HasPrefix(ultima.Anexos[0].Dados, []byte("%PDF-")) {
		t.Fatalf("anexos do fechamento: %+v", ultima.Anexos)
	}
	// A página do cliente vai junto (pedida nas preferências), com o ano do fechamento.
	if pag := ultima.Anexos[2]; pag.Tipo != "text/html" || !strings.HasSuffix(pag.Nome, mes[:4]+".html") ||
		!strings.Contains(string(pag.Dados), "Notas fiscais de serviço de "+mes[:4]) || !strings.Contains(string(pag.Dados), "Escritório da Ana") {
		t.Fatalf("página do cliente no fechamento: %s %s", pag.Nome, pag.Tipo)
	}
	_ = errors.New
}
