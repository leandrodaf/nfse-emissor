package fila

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/leandrodaf/nfse-emissor/internal/notas"
	"github.com/leandrodaf/nfse-emissor/internal/sefin/sefinteste"
)

// Cada tentativa guarda o XML enviado e a resposta do governo. Numa correção
// de rejeitada, o XML da tentativa rejeitada não se perde (a DPS troca o dela).
func TestTentativaGuardaXMLEResposta(t *testing.T) {
	c := novoCenario(t, nil)
	cli := c.cliente(cnpjProva)
	c.gov.CodigoRejeicao = "E0206"
	c.gov.Programar(sefinteste.Rejeitar)
	c.iniciar()
	id := c.lancar(cli, 1)[0]
	c.esperar("rejeitada", c.estado(id, notas.Rascunho))

	n := c.nota(id)
	nn := n.Nota
	nn.Valor = 4321
	if err := c.banco.SalvarNota(context.Background(), &nn); err != nil {
		t.Fatal(err)
	}
	_, _ = c.banco.Enfileirar(context.Background(), cli, []int64{id})
	c.fila.Acordar()
	c.esperar("emitida", c.estado(id, notas.Emitida))

	l, err := c.banco.TentativasDaDPS(context.Background(), n.DPSID)
	if err != nil || len(l) != 2 {
		t.Fatalf("duas tentativas: %+v %v", l, err)
	}
	recebidos, _, _, _, _, _ := c.gov.Copia()
	rej, ok := l[0], l[1]
	if rej.Resultado != "rejeitada" || !bytes.Equal(rej.XMLEnviado, recebidos[0]) || !strings.Contains(rej.Resposta, `"Codigo":"E0206"`) {
		t.Fatalf("tentativa rejeitada: %s / %q", rej.Resultado, rej.Resposta)
	}
	if ok.Resultado != "emitida" || !bytes.Equal(ok.XMLEnviado, recebidos[1]) || !strings.Contains(ok.Resposta, `"chaveAcesso"`) ||
		strings.Contains(ok.Resposta, "H4sI") { // sem o XML compactado (gzip em base64)
		t.Fatalf("tentativa emitida: %s / %q", ok.Resultado, ok.Resposta)
	}
	// O código da rejeição fica registrado (candidato a regra se não tiver explicação).
	if l, err := c.banco.Rejeicoes(context.Background()); err != nil || len(l) != 1 || l[0].Codigo != "E0206" || l[0].Vezes != 1 || l[0].UltimaDPS != n.DPSID {
		t.Fatalf("rejeições registradas: %+v %v", l, err)
	}
	if bytes.Equal(rej.XMLEnviado, ok.XMLEnviado) || !bytes.Contains(ok.XMLEnviado, []byte("<vServ>43.21</vServ>")) {
		t.Fatal("o XML da rejeitada fica guardado como foi; o da correção é outro")
	}
}
