package fila

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/notas"
	"github.com/leandrodaf/nfse-emissor/internal/sefin/sefinteste"
	"github.com/leandrodaf/nfse-emissor/internal/store"
)

// Dois computadores com a mesma série: o outro já usou o número 1 numa nota
// diferente. Este computador NÃO pode colar aqui a chave da nota do outro.
func TestNumeroUsadoPorOutroComputador(t *testing.T) {
	outro := novoCenario(t, nil)
	cliOutro := outro.cliente(cnpjProva)
	outro.iniciar()
	idOutro := outro.lancar(cliOutro, 1)[0] // R$ 10,00
	outro.esperar("emitida no outro computador", outro.estado(idOutro, notas.Emitida))

	este := novoCenario(t, nil)
	este.gov = outro.gov // o mesmo governo
	cli := este.cliente(cnpjProva)
	ctx := context.Background()
	n := &notas.Nota{ClienteID: cli, DataServico: notas.Dia(time.Now()), Valor: 50000, TomadorDoc: "52998224725", TomadorNome: "Maria"}
	if err := este.banco.SalvarNota(ctx, n); err != nil {
		t.Fatal(err)
	}
	if _, err := este.banco.Enfileirar(ctx, cli, []int64{n.ID}); err != nil {
		t.Fatal(err)
	}
	este.iniciar()
	este.esperar("atenção", este.estado(n.ID, notas.Atencao))
	got := este.nota(n.ID)
	if !strings.Contains(got.Mensagem, "já foi usado no governo por OUTRA nota") || !strings.Contains(got.Mensagem, "valor R$ 10,00 em vez de R$ 500,00") {
		t.Fatalf("mensagem: %s", got.Mensagem)
	}
	if got.ChaveAcesso != "" || got.DPSEstado == store.Emitida {
		t.Fatalf("não pode registrar a chave da outra nota: %+v", got)
	}
	if recebidos, _, _, _, _, _ := outro.gov.Copia(); len(recebidos) != 1 {
		t.Fatalf("nada novo vai ao governo: %d envios", len(recebidos))
	}
}

// A mesma nota (resposta perdida): confere, bate e registra com o XML da NFS-e.
func TestRespostaPerdidaRegistraComOXML(t *testing.T) {
	c := novoCenario(t, nil)
	cli := c.cliente(cnpjProva)
	c.gov.Programar(sefinteste.GerarEPerder)
	c.iniciar()
	id := c.lancar(cli, 1)[0]
	c.esperar("emitida", c.estado(id, notas.Emitida))
	x, _, err := c.banco.NFSeDaNota(context.Background(), id)
	if err != nil || len(x) == 0 {
		t.Fatalf("a nota registrada pela consulta guarda o XML da NFS-e: %d bytes, %v", len(x), err)
	}
}
