package aplicacao

import (
	"context"
	"strings"
	"sync"
	"testing"

	"github.com/leandrodaf/nfse-emissor/internal/email"
)

// Tela 4 / Histórico: mandar o PDF (e o XML) da nota ao tomador.
func TestEnviarPDFAoTomador(t *testing.T) {
	var mu sync.Mutex
	var enviadas []email.Mensagem
	c := novoCenarioEmissao(t, func(cfg *Config) {
		cfg.EnviarEmail = func(_ context.Context, _ email.Conta, m email.Mensagem) error {
			mu.Lock()
			enviadas = append(enviadas, m)
			mu.Unlock()
			return nil
		}
	})
	id := c.clientePronto(t)
	nota := c.emitir(t, id, "85,00")[0].NotaID

	if r := c.app.EnviarPDFAoTomador(nota, "maria@example.com"); r.OK || !strings.Contains(r.Erro, "configure o e-mail") {
		t.Fatalf("sem conta de e-mail: %+v", r)
	}
	if r := c.app.SalvarEmail(EmailForm{Servidor: "smtp.example.com", Porta: "587", Seguranca: email.STARTTLS,
		Usuario: "escritorio@example.com", Senha: "x", Remetente: "escritorio@example.com", Nome: "Escritório da Ana"}); !r.OK {
		t.Fatal(r)
	}
	if r := c.app.EnviarPDFAoTomador(nota, ""); r.OK || r.Erros["para"] == "" {
		t.Fatalf("nota sem e-mail do tomador: %+v", r)
	}
	if r := c.app.EnviarPDFAoTomador(nota, "não é e-mail"); r.OK || r.Erros["para"] == "" {
		t.Fatalf("e-mail inválido: %+v", r)
	}
	if r := c.app.EnviarPDFAoTomador(nota, "maria@example.com"); !r.OK {
		t.Fatalf("enviar: %+v", r)
	}
	mu.Lock()
	defer mu.Unlock()
	var m *email.Mensagem
	for i := range enviadas {
		if len(enviadas[i].Para) == 1 && enviadas[i].Para[0] == "maria@example.com" {
			m = &enviadas[i]
		}
	}
	if m == nil {
		t.Fatalf("e-mail ao tomador não saiu: %+v", enviadas)
	}
	if !strings.HasPrefix(m.Assunto, "[TESTE — sem valor fiscal] NFS-e nº 1 — Salão da Ana") ||
		!strings.Contains(m.Texto, "no valor de R$ 85,00") || !strings.Contains(m.Texto, "Escritório da Ana") {
		t.Fatalf("mensagem: %q / %q", m.Assunto, m.Texto)
	}
	if len(m.Anexos) != 2 || m.Anexos[0].Tipo != "application/pdf" || m.Anexos[1].Tipo != "application/xml" {
		t.Fatalf("anexos: %d", len(m.Anexos))
	}
}
