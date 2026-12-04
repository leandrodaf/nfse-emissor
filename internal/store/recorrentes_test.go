package store

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/dps"
	"github.com/leandrodaf/nfse-emissor/internal/notas"
	"github.com/leandrodaf/nfse-emissor/internal/recorrencia"
)

func TestRecorrentesTravaERascunhoApagado(t *testing.T) {
	s := abrir(t, filepath.Join(t.TempDir(), "nfse.db"))
	ctx := context.Background()
	c := clienteMEI()
	if err := s.SalvarCliente(ctx, c); err != nil {
		t.Fatal(err)
	}
	m := recorrencia.Modelo{ClienteID: c.ID, Nome: "Aluguel", TomadorNome: "Maria", Valor: 150000, Dia: recorrencia.UltimoDia,
		Inicio: time.Date(2026, 10, 1, 0, 0, 0, 0, dps.FusoBrasilia), Ativo: true}
	if err := s.SalvarModelo(ctx, &m); err != nil || m.ID == 0 {
		t.Fatalf("salvar: %v", err)
	}
	m.Fim = time.Date(2027, 6, 1, 0, 0, 0, 0, dps.FusoBrasilia)
	if err := s.SalvarModelo(ctx, &m); err != nil {
		t.Fatal(err)
	}
	if l, _ := s.ModelosDoCliente(ctx, c.ID); len(l) != 1 || l[0].Fim.Format("2006-01") != "2027-06" || l[0].Dia != recorrencia.UltimoDia {
		t.Fatalf("lido: %+v", l)
	}

	g := recorrencia.Geracao{ModeloID: m.ID, ClienteID: c.ID, Competencia: "2026-11", NomeModelo: m.Nome, Usuario: "Ana"}
	n := m.Nota(time.Date(2026, 11, 1, 0, 0, 0, 0, dps.FusoBrasilia))
	if ok, err := s.GerarRascunho(ctx, g, &n); !ok || err != nil || n.ID == 0 {
		t.Fatalf("gerar: %v %v", ok, err)
	}
	dup := n
	dup.ID = 0
	if ok, err := s.GerarRascunho(ctx, g, &dup); ok || err != nil {
		t.Fatalf("a trava impede a segunda: %v %v", ok, err)
	}
	if l, _ := s.ListarNotas(ctx, FiltroNotas{ClienteID: c.ID}); len(l) != 1 || l[0].DataServico.Format("02/01/2006") != "30/11/2026" {
		t.Fatalf("notas: %+v", l)
	}
	if nomes, _ := s.NomesPorNota(ctx, c.ID); nomes[n.ID] != "Aluguel" {
		t.Fatalf("nome por nota: %v", nomes)
	}

	// Apagar o rascunho registra a decisão (não volta sozinho no mês).
	if err := s.RemoverNota(ctx, c.ID, n.ID); err != nil {
		t.Fatal(err)
	}
	ger, _ := s.Geracoes(ctx, c.ID, "2026-11")
	if x := ger[m.ID]; x.Situacao != recorrencia.Apagada || x.NotaID != 0 {
		t.Fatalf("apagada: %+v", x)
	}
	if ok, _ := s.GerarRascunho(ctx, g, &dup); ok {
		t.Fatal("apagada continua travada")
	}
	if err := s.LiberarApagada(ctx, m.ID, "2026-11"); err != nil {
		t.Fatal(err)
	}
	if ok, err := s.GerarRascunho(ctx, g, &dup); !ok || err != nil {
		t.Fatalf("de novo, a pedido: %v %v", ok, err)
	}
	if err := s.LiberarApagada(ctx, m.ID, "2026-11"); err == nil {
		t.Fatal("gerada (não apagada) não se libera")
	}
	if l, _ := s.ListarNotas(ctx, FiltroNotas{ClienteID: c.ID, Estados: []notas.Estado{notas.Rascunho}}); len(l) != 1 {
		t.Fatalf("um rascunho: %d", len(l))
	}

	if v, _ := s.GerarSozinho(ctx, c.ID); v {
		t.Fatal("desligado por padrão")
	}
	if err := s.DefinirGerarSozinho(ctx, c.ID, true); err != nil {
		t.Fatal(err)
	}
	if v, _ := s.GerarSozinho(ctx, c.ID); !v {
		t.Fatal("ligado")
	}
	if err := s.RemoverModelo(ctx, c.ID, m.ID); err != nil {
		t.Fatal(err)
	}
	if nomes, _ := s.NomesPorNota(ctx, 0); nomes[dup.ID] != "Aluguel" {
		t.Fatalf("o nome fica depois de apagar o modelo: %v", nomes)
	}
}
