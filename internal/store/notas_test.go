package store

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/dps"
	"github.com/leandrodaf/nfse-emissor/internal/notas"
)

func notaDe(clienteID int64, dia int, valor dps.Centavos) *notas.Nota {
	return &notas.Nota{ClienteID: clienteID, DataServico: time.Date(2026, 11, dia, 0, 0, 0, 0, dps.FusoBrasilia), Valor: valor}
}

func comCliente(t *testing.T) (*Store, int64) {
	t.Helper()
	s := abrir(t, filepath.Join(t.TempDir(), "nfse.db"))
	c := clienteMEI()
	if err := s.SalvarCliente(context.Background(), c); err != nil {
		t.Fatal(err)
	}
	return s, c.ID
}

func TestRascunhoEditaApagaEFicaSoLeituraNaFila(t *testing.T) {
	s, cli := comCliente(t)
	ctx := context.Background()
	n := notaDe(cli, 3, 8500)
	if err := s.SalvarNota(ctx, n); err != nil || n.ID == 0 || n.Estado != notas.Rascunho {
		t.Fatalf("criar: %+v %v", n, err)
	}
	n.Valor = 9000
	if err := s.SalvarNota(ctx, n); err != nil {
		t.Fatal(err)
	}
	if k, err := s.Enfileirar(ctx, cli, []int64{n.ID}); err != nil || k != 1 {
		t.Fatalf("enfileirar: %d %v", k, err)
	}
	// Clique duplo em Emitir: a segunda vez não pega nada.
	if k, _ := s.Enfileirar(ctx, cli, []int64{n.ID}); k != 0 {
		t.Fatalf("segundo enfileirar pegou %d", k)
	}
	n.Valor = 1
	if err := s.SalvarNota(ctx, n); !errors.Is(err, ErrNotaNaoEditavel) {
		t.Fatalf("editar na fila: %v", err)
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE notas SET valor = 1 WHERE id = ?`, n.ID); err == nil {
		t.Fatal("o banco deveria recusar alterar nota fora de rascunho")
	}
	if err := s.RemoverNota(ctx, cli, n.ID); err == nil {
		t.Fatal("nota na fila não pode ser apagada")
	}
	if k, _ := s.TirarDaFila(ctx, cli, []int64{n.ID}); k != 1 {
		t.Fatal("tirar da fila (ainda sem número)")
	}
	if err := s.RemoverNota(ctx, cli, n.ID); err != nil {
		t.Fatalf("apagar rascunho sem número: %v", err)
	}
}

func TestImportacaoDoMesmoArquivo(t *testing.T) {
	s, cli := comCliente(t)
	ctx := context.Background()
	lista := []notas.Nota{*notaDe(cli, 1, 100), *notaDe(cli, 2, 200)}
	for i := range lista {
		lista[i].Origem, lista[i].Linha = notas.OrigemCSV, i+2
	}
	lista[1].AlertasImportacao = []string{"valor ambíguo"}
	if _, err := s.ImportarNotas(ctx, Importacao{ClienteID: cli, Hash: "abc", NomeArquivo: "nov.csv"}, lista); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ImportarNotas(ctx, Importacao{ClienteID: cli, Hash: "abc", NomeArquivo: "copia.csv"}, lista); !errors.Is(err, ErrArquivoJaImportado) {
		t.Fatalf("mesmo arquivo: %v", err)
	}
	todas, _ := s.ListarNotas(ctx, FiltroNotas{ClienteID: cli})
	if len(todas) != 2 || todas[1].Linha != 3 || len(todas[1].AlertasImportacao) != 1 {
		t.Fatalf("notas importadas: %+v", todas)
	}
	// Editar limpa a dúvida da importação.
	n := todas[1].Nota
	_ = s.SalvarNota(ctx, &n)
	lida, _ := s.BuscarNota(ctx, n.ID)
	if len(lida.AlertasImportacao) != 0 {
		t.Fatal("editar deveria limpar os alertas da importação")
	}
}

func TestFilaUmaPorClienteNaOrdem(t *testing.T) {
	s, cliA := comCliente(t)
	ctx := context.Background()
	b := clienteMEI()
	b.CNPJ = "12ABC34501DE35"
	_ = s.SalvarCliente(ctx, b)

	var ids []int64
	for i := 1; i <= 3; i++ {
		n := notaDe(cliA, i, dps.Centavos(i*100))
		_ = s.SalvarNota(ctx, n)
		ids = append(ids, n.ID)
	}
	nb := notaDe(b.ID, 1, 500)
	_ = s.SalvarNota(ctx, nb)
	_, _ = s.Enfileirar(ctx, cliA, ids)
	_, _ = s.Enfileirar(ctx, b.ID, []int64{nb.ID})

	agora := time.Now().Add(time.Minute)
	prox, err := s.ProximasDaFila(ctx, agora, nil)
	if err != nil || len(prox) != 2 || prox[0].ID != ids[0] || prox[1].ID != nb.ID {
		t.Fatalf("uma por cliente, a da frente: %+v %v", prox, err)
	}
	if prox, _ := s.ProximasDaFila(ctx, agora, []int64{cliA}); len(prox) != 1 || prox[0].ClienteID != b.ID {
		t.Fatalf("ignorando cliente em andamento: %+v", prox)
	}
	// A da frente agendada para depois: a de trás espera (ordem da numeração).
	_ = s.Agendar(ctx, ids[0], agora.Add(time.Hour), 0, "sem resposta", true)
	if prox, _ := s.ProximasDaFila(ctx, agora, []int64{b.ID}); len(prox) != 0 {
		t.Fatalf("a de trás não pode passar na frente: %+v", prox)
	}
	if quando, _ := s.ProximaTentativaDaFila(ctx); quando.IsZero() {
		t.Fatal("deveria haver próxima tentativa agendada")
	}
}

func TestNumeracaoLigadaANota(t *testing.T) {
	s, cli := comCliente(t)
	ctx := context.Background()
	n := notaDe(cli, 3, 8500)
	_ = s.SalvarNota(ctx, n)
	_, _ = s.Enfileirar(ctx, cli, []int64{n.ID})
	montar := func(num int64) (string, []byte, error) { return idPara(1, num), []byte("<DPS/>"), nil }
	reg, err := s.ReservarParaNota(ctx, n.ID, reserva, montar)
	if err != nil {
		t.Fatal(err)
	}
	lida, _ := s.BuscarNota(ctx, n.ID)
	if lida.DPSID != reg.ID || lida.DPSNumero != 1 || lida.DPSEstado != Assinada {
		t.Fatalf("nota numerada: %+v", lida)
	}
	// Não numera duas vezes: o número 2 não é consumido.
	if _, err := s.ReservarParaNota(ctx, n.ID, reserva, montar); err == nil {
		t.Fatal("nota já numerada deveria ser recusada")
	}
	if prox, _ := s.ProximoNumero(ctx, cnpj, municipio, 1); prox != 2 {
		t.Fatalf("a tentativa recusada não pode consumir número: próximo = %d", prox)
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE notas SET dps_id = NULL WHERE id = ?`, n.ID); err == nil {
		t.Fatal("o banco deveria recusar soltar a DPS da nota")
	}

	// App fechou no meio do envio: ao abrir, vira incerta.
	_ = s.MudarEstado(ctx, reg.ID, Assinada, Enviando, "")
	if k, _ := s.RecuperarEnvios(ctx); k != 1 {
		t.Fatal("deveria recuperar 1 envio")
	}
	if r, _ := s.Buscar(ctx, reg.ID); r.Estado != Incerta {
		t.Fatalf("estado depois de recuperar: %s", r.Estado)
	}

	if err := s.FinalizarNota(ctx, n.ID, notas.Emitida, ""); err != nil {
		t.Fatal(err)
	}
	if err := s.FinalizarNota(ctx, n.ID, notas.Atencao, ""); !errors.Is(err, ErrEstadoMudou) {
		t.Fatalf("finalizar de novo: %v", err)
	}
}

func TestConfirmacoesSoInclusao(t *testing.T) {
	s, cli := comCliente(t)
	ctx := context.Background()
	n := notaDe(cli, 3, 8500)
	_ = s.SalvarNota(ctx, n)
	if err := s.Confirmar(ctx, n.ID, "valor_alto:8500", "R$ 85,00 é alto. Está certo?", "ana"); err != nil {
		t.Fatal(err)
	}
	_ = s.Confirmar(ctx, n.ID, "valor_alto:8500", "repetida", "ana") // idempotente
	m, _ := s.Confirmadas(ctx, cli)
	if !m[n.ID]["valor_alto:8500"] {
		t.Fatalf("confirmações: %v", m)
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM confirmacoes`); err == nil {
		t.Fatal("confirmação não pode ser apagada")
	}
	// Apagar o rascunho mantém o histórico de confirmação.
	if err := s.RemoverNota(ctx, cli, n.ID); err != nil {
		t.Fatal(err)
	}
}

func TestHistoricoDoCliente(t *testing.T) {
	s, cli := comCliente(t)
	ctx := context.Background()
	for i, v := range []dps.Centavos{10000, 20000, 30000} {
		n := notaDe(cli, i+1, v)
		n.TomadorDoc, n.TomadorNome = "52998224725", fmt.Sprintf("Maria %d", i)
		_ = s.SalvarNota(ctx, n)
		_, _ = s.Enfileirar(ctx, cli, []int64{n.ID})
		_ = s.FinalizarNota(ctx, n.ID, notas.Emitida, "")
	}
	h, err := s.HistoricoCliente(ctx, cli, time.Date(2026, 8, 1, 0, 0, 0, 0, dps.FusoBrasilia), 3)
	if err != nil {
		t.Fatal(err)
	}
	if h.MediaValor != 20000 || h.QtdNotas != 3 || h.MediaPorMes != 1 || h.NomePorDocumento["52998224725"] != "Maria 2" {
		t.Fatalf("histórico: %+v", h)
	}
	if h.Existentes[ChaveDuplicata(notas.Nota{DataServico: time.Date(2026, 11, 1, 0, 0, 0, 0, dps.FusoBrasilia), TomadorDoc: "52998224725", Valor: 10000})] != 1 {
		t.Fatalf("existentes: %v", h.Existentes)
	}
}
