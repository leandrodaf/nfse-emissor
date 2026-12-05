package email_test

import (
	"context"
	"io"
	"mime"
	"mime/multipart"
	"net/mail"
	"strings"
	"testing"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/email"
	"github.com/leandrodaf/nfse-emissor/internal/email/emailteste"
)

func conta(porta int, seg string) email.Conta {
	return email.Conta{Servidor: "127.0.0.1", Porta: porta, Seguranca: seg, Usuario: "ana@example.com", Senha: "senha-de-app",
		Remetente: "ana@example.com", Nome: "Ana Contabilidade"}
}

func mensagem() email.Mensagem {
	return email.Mensagem{Para: []string{"dono@salao.com"}, Assunto: "Notas emitidas — Salão X — novembro/2026",
		Texto: "Olá,\nsegue o resumo: R$ 4.250,00.\n", Chave: "lote:1:42",
		Anexos: []email.Anexo{{Nome: "notas-novembro.zip", Tipo: "application/zip", Dados: []byte("PK\x03\x04 conteúdo")}}}
}

func TestMontarMIME(t *testing.T) {
	corpo, err := email.Montar(conta(25, email.Nenhuma), mensagem(), time.Date(2026, 11, 15, 10, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	m, err := mail.ReadMessage(strings.NewReader(string(corpo)))
	if err != nil {
		t.Fatal(err)
	}
	dec := new(mime.WordDecoder)
	assunto, _ := dec.DecodeHeader(m.Header.Get("Subject"))
	if assunto != "Notas emitidas — Salão X — novembro/2026" {
		t.Fatalf("assunto = %q", assunto)
	}
	de, _ := m.Header.AddressList("From")
	if len(de) != 1 || de[0].Name != "Ana Contabilidade" || de[0].Address != "ana@example.com" {
		t.Fatalf("de = %v", de)
	}
	// Mesma chave → mesmo Message-ID (o destinatário reconhece reenvio).
	outro, _ := email.Montar(conta(25, email.Nenhuma), mensagem(), time.Now())
	m2, _ := mail.ReadMessage(strings.NewReader(string(outro)))
	if id := m.Header.Get("Message-ID"); id == "" || id != m2.Header.Get("Message-ID") || !strings.HasSuffix(id, "@example.com>") {
		t.Fatalf("Message-ID = %q / %q", id, m2.Header.Get("Message-ID"))
	}
	_, params, _ := mime.ParseMediaType(m.Header.Get("Content-Type"))
	mr := multipart.NewReader(m.Body, params["boundary"])
	texto, _ := mr.NextPart()
	b, _ := io.ReadAll(texto) // multipart.Reader já decodifica quoted-printable
	if !strings.Contains(string(b), "R$ 4.250,00") {
		t.Fatalf("texto = %q", b)
	}
	anexo, err := mr.NextPart()
	if err != nil || anexo.FileName() != "notas-novembro.zip" {
		t.Fatalf("anexo: %v %v", anexo, err)
	}
	if _, err := email.Montar(conta(25, email.Nenhuma), email.Mensagem{}, time.Now()); err == nil {
		t.Fatal("sem destinatário deveria falhar")
	}
}

func TestEnviarNosTresModos(t *testing.T) {
	srvTLS, cliTLS := emailteste.TLS(t)
	casos := []struct {
		nome string
		seg  string
		o    emailteste.Opcoes
	}{
		{"sem TLS (local)", email.Nenhuma, emailteste.Opcoes{}},
		{"SSL", email.SSL, emailteste.Opcoes{TLS: srvTLS, SSL: true}},
		{"STARTTLS", email.STARTTLS, emailteste.Opcoes{TLS: srvTLS}},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			s := emailteste.Novo(t, c.o)
			s.Senha = "senha-de-app"
			if err := email.Enviar(context.Background(), conta(s.Porta, c.seg), mensagem(), cliTLS); err != nil {
				t.Fatal(err)
			}
			cx := s.Caixa()
			if len(cx) != 1 || cx[0].De != "ana@example.com" || cx[0].Para[0] != "dono@salao.com" || cx[0].Login != "ana@example.com" ||
				!strings.Contains(cx[0].Dados, "notas-novembro.zip") {
				t.Fatalf("caixa = %+v", cx)
			}
		})
	}
}

func TestFalhasExplicadas(t *testing.T) {
	s := emailteste.Novo(t, emailteste.Opcoes{})
	s.Senha = "outra"
	err := email.Enviar(context.Background(), conta(s.Porta, email.Nenhuma), mensagem(), nil)
	if err == nil || !strings.Contains(err.Error(), "senha de app") {
		t.Fatalf("senha errada: %v", err)
	}
	s.Senha, s.Falhar = "", "451 tente mais tarde"
	if err := email.Enviar(context.Background(), conta(s.Porta, email.Nenhuma), mensagem(), nil); err == nil || !strings.Contains(err.Error(), "451") {
		t.Fatalf("recusa temporária: %v", err)
	}
	// STARTTLS pedido a um servidor que não oferece.
	if err := email.Enviar(context.Background(), conta(s.Porta, email.STARTTLS), mensagem(), nil); err == nil || !strings.Contains(err.Error(), "STARTTLS") {
		t.Fatalf("sem STARTTLS: %v", err)
	}
	ruim := conta(0, "x")
	ruim.Remetente = "nada"
	if e := ruim.Validar(); e["porta"] == "" || e["seguranca"] == "" || e["remetente"] == "" {
		t.Fatalf("validar: %v", e)
	}
}

func TestEnderecos(t *testing.T) {
	l, err := email.EnderecosValidos("dono@salao.com; socia@salao.com,\n contador@x.com")
	if err != nil || len(l) != 3 {
		t.Fatalf("%v %v", l, err)
	}
	if _, err := email.EnderecosValidos("dono@salao.com, sem-arroba"); err == nil {
		t.Fatal("deveria recusar")
	}
}

// Com HTML, o e-mail leva texto e HTML como alternativas, e os anexos à parte.
func TestMontarComHTML(t *testing.T) {
	m := email.Mensagem{Para: []string{"dono@salao.com"}, Assunto: "Notas", Texto: "Olá, texto.", HTML: "<p>Olá, <b>HTML</b>.</p>",
		Anexos: []email.Anexo{{Nome: "nota.pdf", Tipo: "application/pdf", Dados: []byte("%PDF")}}, Chave: "lote:1:x"}
	bruto, err := email.Montar(email.Conta{Remetente: "escritorio@x.com", Nome: "Escritório"}, m, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	s := string(bruto)
	for _, quer := range []string{"multipart/mixed", "multipart/alternative", "text/plain; charset=utf-8", "text/html; charset=utf-8",
		"application/pdf"} {
		if !strings.Contains(s, quer) {
			t.Fatalf("faltou %q:\n%s", quer, s)
		}
	}
	if strings.Index(s, "text/plain") > strings.Index(s, "text/html") {
		t.Fatal("o texto vem antes do HTML (o programa mostra a última alternativa que entende)")
	}
}
