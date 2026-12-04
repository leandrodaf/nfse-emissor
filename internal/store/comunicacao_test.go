package store

import (
	"context"
	"testing"
	"time"
)

// notaParaCancelar: nota emitida às 01:30 UTC de 05/11 (22:30 de 04/11 em
// Brasília), com a data do serviço e o momento em que foi para a fila.
func notaParaCancelar(t *testing.T) (s *Store, cli, id int64, mes, enfileirada string) {
	t.Helper()
	s, cli = comCliente(t)
	id = notaEm(t, s, cli, time.Date(2026, 11, 5, 1, 30, 0, 0, time.UTC), false)
	var dataServico string
	if err := s.db.QueryRowContext(context.Background(), `SELECT data_servico, enfileirada_em FROM notas WHERE id = ?`, id).
		Scan(&dataServico, &enfileirada); err != nil {
		t.Fatal(err)
	}
	return s, cli, id, dataServico[:7], enfileirada
}

func email(t *testing.T, s *Store, cli int64, chave, tipo, ref, estado string) {
	t.Helper()
	if err := s.CriarEmail(context.Background(), &Email{Chave: chave, ClienteID: cli, Tipo: tipo, Referencia: ref,
		Estado: EstadoEmail(estado), Para: "dono@example.com", Assunto: "a", Corpo: "c"}); err != nil {
		t.Fatal(err)
	}
}

// Antes de cancelar: a nota já saiu num e-mail enviado ao dono?
func TestComunicacaoDaNotaEmail(t *testing.T) {
	ctx := context.Background()
	s, cli, id, mes, enfileirada := notaParaCancelar(t)
	if c, err := s.ComunicacaoDaNota(ctx, id); err != nil || c.EmailEnviado || c.StatusMes != "" {
		t.Fatalf("sem e-mail e sem cobrança: %+v %v", c, err)
	}
	// Não contam: lote ainda não enviado, dia em UTC (não Brasília), outro mês.
	email(t, s, cli, "a", "lote", enfileirada, "na_fila")
	email(t, s, cli, "b", "diario", "2026-11-05", "enviado")
	email(t, s, cli, "c", "fechamento", "2026-10", "enviado")
	if c, _ := s.ComunicacaoDaNota(ctx, id); c.EmailEnviado {
		t.Fatalf("nenhum desses e-mails tem a nota: %+v", c)
	}

	casos := map[string]func(mes, enfileirada string) (tipo, ref string){
		"lote":       func(_, enf string) (string, string) { return "lote", enf },
		"diário":     func(_, _ string) (string, string) { return "diario", "2026-11-04" }, // dia da emissão em Brasília
		"fechamento": func(m, _ string) (string, string) { return "fechamento", m },
	}
	for nome, caso := range casos {
		t.Run(nome, func(t *testing.T) {
			s, cli, id, mes, enfileirada := notaParaCancelar(t)
			tipo, ref := caso(mes, enfileirada)
			email(t, s, cli, "x", tipo, ref, "enviado")
			if c, err := s.ComunicacaoDaNota(ctx, id); err != nil || !c.EmailEnviado || c.EmailPara != "dono@example.com" {
				t.Fatalf("%s enviado: %+v %v", nome, c, err)
			}
		})
	}
	_ = mes
}

// Antes de cancelar: o mês da nota já foi cobrado (ou pago)?
func TestComunicacaoDaNotaMesCobrado(t *testing.T) {
	ctx := context.Background()
	s, cli, id, mes, _ := notaParaCancelar(t)
	if err := s.GravarFechamento(ctx, &Fechamento{ClienteID: cli, Mes: mes, Usuario: "ana"}); err != nil {
		t.Fatal(err)
	}
	if c, _ := s.ComunicacaoDaNota(ctx, id); c.StatusMes != "" {
		t.Fatalf("fechado mas pendente não é cobrado: %+v", c)
	}
	for _, st := range []string{"cobrado", "pago"} {
		if err := s.MudarStatusFechamento(ctx, cli, mes, st); err != nil {
			t.Fatal(err)
		}
		if c, _ := s.ComunicacaoDaNota(ctx, id); c.StatusMes != st {
			t.Fatalf("mês %s: %+v", st, c)
		}
	}
}
