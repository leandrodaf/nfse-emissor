package store

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestPreferenciasEmailAtivoDesde(t *testing.T) {
	s, cli := comCliente(t)
	ctx := context.Background()
	p, err := s.PreferenciasDoCliente(ctx, cli)
	if err != nil || p.Quando != "lote" || !p.Anexos || p.Destinos != "" {
		t.Fatalf("padrão: %+v %v", p, err)
	}
	t0 := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	s.agora = func() time.Time { return t0 }
	_ = s.SalvarPreferenciasEmail(ctx, PreferenciasEmail{ClienteID: cli, Destinos: "dono@x.com", Quando: "diario", Pix: "chave"})
	s.agora = func() time.Time { return t0.Add(48 * time.Hour) }
	_ = s.SalvarPreferenciasEmail(ctx, PreferenciasEmail{ClienteID: cli, Destinos: "dono@x.com, socia@x.com", Quando: "lote"})
	p, _ = s.PreferenciasDoCliente(ctx, cli)
	if !p.AtivoDesde.Equal(t0) || p.Quando != "lote" || p.Destinos != "dono@x.com, socia@x.com" {
		t.Fatalf("mudar destinos não reinicia o início: %+v", p)
	}
	// Desligar e ligar de novo: começa de novo (não manda o que passou desligado).
	_ = s.SalvarPreferenciasEmail(ctx, PreferenciasEmail{ClienteID: cli, Quando: "lote"})
	t2 := t0.Add(96 * time.Hour)
	s.agora = func() time.Time { return t2 }
	_ = s.SalvarPreferenciasEmail(ctx, PreferenciasEmail{ClienteID: cli, Destinos: "dono@x.com", Quando: "lote"})
	p, _ = s.PreferenciasDoCliente(ctx, cli)
	if !p.AtivoDesde.Equal(t2) {
		t.Fatalf("religar: %+v", p.AtivoDesde)
	}
	if l, _ := s.ClientesComEmail(ctx); len(l) != 1 || l[0].ClienteID != cli {
		t.Fatalf("clientes com e-mail: %+v", l)
	}
}

func TestFilaDeEmails(t *testing.T) {
	s, cli := comCliente(t)
	ctx := context.Background()
	e := &Email{Chave: "lote:1:x", ClienteID: cli, Tipo: "lote", Referencia: "x", Estado: EmailPrevia, Para: "dono@x.com",
		Assunto: "Notas", Corpo: "corpo", Anexos: true}
	if err := s.CriarEmail(ctx, e); err != nil || e.ID == 0 {
		t.Fatal(err)
	}
	if err := s.CriarEmail(ctx, &Email{Chave: "lote:1:x", ClienteID: cli, Tipo: "lote", Estado: EmailPrevia}); !errors.Is(err, ErrEmailJaExiste) {
		t.Fatalf("mesma chave: %v", err)
	}
	if prox, _ := s.PegarProximoEmail(ctx, time.Now()); prox != nil {
		t.Fatal("prévia não sai sozinha")
	}
	if err := s.MudarEmail(ctx, e.ID, []EstadoEmail{EmailPrevia}, EmailNaFila, ""); err != nil {
		t.Fatal(err)
	}
	if err := s.MudarEmail(ctx, e.ID, []EstadoEmail{EmailPrevia}, EmailDescartado, ""); !errors.Is(err, ErrEmailNaoMuda) {
		t.Fatalf("descartar o que já foi para a fila: %v", err)
	}
	prox, err := s.PegarProximoEmail(ctx, time.Now())
	if err != nil || prox == nil || prox.Estado != EmailEnviando || prox.Tentativas != 1 {
		t.Fatalf("pegar: %+v %v", prox, err)
	}
	// Falha temporária: volta para a fila com hora marcada.
	depois := time.Now().Add(time.Minute)
	if err := s.ConcluirEmail(ctx, e.ID, EmailNaFila, "451 tente mais tarde", depois); err != nil {
		t.Fatal(err)
	}
	if prox, _ := s.PegarProximoEmail(ctx, time.Now()); prox != nil {
		t.Fatal("antes da hora não sai")
	}
	if h, _ := s.ProximaHoraEmail(ctx); h.Sub(depois).Abs() > time.Millisecond {
		t.Fatalf("próxima hora: %v", h)
	}
	prox, _ = s.PegarProximoEmail(ctx, depois.Add(time.Second))
	if prox == nil || prox.Tentativas != 2 {
		t.Fatalf("na hora sai: %+v", prox)
	}
	// App caiu durante o envio: incerto, não sai sozinho.
	if err := s.RecuperarEmails(ctx); err != nil {
		t.Fatal(err)
	}
	got, _ := s.BuscarEmail(ctx, e.ID)
	if got.Estado != EmailIncerto || got.Mensagem == "" {
		t.Fatalf("recuperar: %+v", got)
	}
	_ = s.MudarEmail(ctx, e.ID, []EstadoEmail{EmailIncerto, EmailFalhou}, EmailNaFila, "")
	prox, _ = s.PegarProximoEmail(ctx, time.Now())
	if prox.Tentativas != 1 {
		t.Fatalf("reenviar zera as tentativas: %+v", prox)
	}
	if err := s.ConcluirEmail(ctx, e.ID, EmailEnviado, "", time.Time{}); err != nil {
		t.Fatal(err)
	}
	got, _ = s.BuscarEmail(ctx, e.ID)
	if got.Estado != EmailEnviado || got.EnviadoEm.IsZero() {
		t.Fatalf("enviado: %+v", got)
	}
	if err := s.MudarEmail(ctx, e.ID, []EstadoEmail{EmailEnviado}, EmailNaFila, ""); err == nil {
		t.Fatal("enviado não muda")
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM emails`); err == nil {
		t.Fatal("e-mail não se apaga")
	}
	l, _ := s.ListarEmails(ctx, FiltroEmails{ClienteID: cli, Estados: []EstadoEmail{EmailEnviado}})
	if len(l) != 1 {
		t.Fatalf("listar: %+v", l)
	}
}

func TestLotesTerminados(t *testing.T) {
	s, cli := comCliente(t)
	ctx := context.Background()
	a := notaDe(cli, 3, 1000)
	b := notaDe(cli, 3, 2000)
	_ = s.SalvarNota(ctx, a)
	_ = s.SalvarNota(ctx, b)
	if _, err := s.Enfileirar(ctx, cli, []int64{a.ID, b.ID}); err != nil {
		t.Fatal(err)
	}
	desde := time.Now().Add(-time.Hour)
	if l, _ := s.LotesTerminados(ctx, cli, desde); len(l) != 0 {
		t.Fatalf("na fila não terminou: %+v", l)
	}
	_ = s.FinalizarNota(ctx, a.ID, "emitida", "")
	_ = s.FinalizarNota(ctx, b.ID, "atencao", "CPF inválido")
	l, err := s.LotesTerminados(ctx, cli, desde)
	if err != nil || len(l) != 1 || l[0].Emitidas != 1 || l[0].Pendentes != 1 {
		t.Fatalf("terminado: %+v %v", l, err)
	}
	notas, _ := s.NotasDoLote(ctx, cli, l[0].Referencia)
	if len(notas) != 2 {
		t.Fatalf("notas do lote: %d", len(notas))
	}
	if l, _ := s.LotesTerminados(ctx, cli, time.Now().Add(time.Hour)); len(l) != 0 {
		t.Fatal("lote antes do início não conta")
	}
}

func TestDevolverEmailSemContarTentativa(t *testing.T) {
	s, cli := comCliente(t)
	ctx := context.Background()
	e := &Email{Chave: "lote:1:y", ClienteID: cli, Tipo: "lote", Referencia: "y", Estado: EmailNaFila, Para: "a@b.com", Assunto: "a", Corpo: "b"}
	_ = s.CriarEmail(ctx, e)
	p, _ := s.PegarProximoEmail(ctx, time.Now())
	if p.Tentativas != 1 {
		t.Fatal(p.Tentativas)
	}
	if err := s.DevolverEmail(ctx, e.ID, "sem internet"); err != nil {
		t.Fatal(err)
	}
	got, _ := s.BuscarEmail(ctx, e.ID)
	if got.Estado != EmailNaFila || got.Tentativas != 0 || got.Mensagem != "sem internet" {
		t.Fatalf("devolvido: %+v", got)
	}
}
