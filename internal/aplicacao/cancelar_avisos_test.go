package aplicacao

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/dps"
	"github.com/leandrodaf/nfse-emissor/internal/store"
)

// Cancelar nota que já foi ao dono por e-mail é uma Pergunta: o detalhe avisa
// e o cancelamento só segue se ela confirmar que leu.
func TestCancelarNotaJaEnviadaAoDonoPedeConfirmacao(t *testing.T) {
	c := novoCenarioEmissao(t)
	id := c.clientePronto(t)
	itens := c.emitir(t, id, "85,00", "90,00")
	a, b := itens[0].NotaID, itens[1].NotaID

	// Sem e-mail: nada a avisar, cancela direto.
	if d, err := c.app.DetalheDaNota(b); err != nil || len(d.AvisosCancelar) != 0 {
		t.Fatalf("sem avisos: %+v %v", d, err)
	}

	mes := time.Now().In(dps.FusoBrasilia).Format("2006-01")
	if err := c.app.banco.CriarEmail(context.Background(), &store.Email{Chave: "fechamento:teste", ClienteID: id, Tipo: "fechamento",
		Referencia: mes, Estado: store.EmailEnviado, Para: "ana@example.com", Assunto: "Fechamento", Corpo: "."}); err != nil {
		t.Fatal(err)
	}
	d, err := c.app.DetalheDaNota(a)
	if err != nil || len(d.AvisosCancelar) != 1 || !strings.Contains(d.AvisosCancelar[0], "já foi enviada ao dono da empresa (ana@example.com") {
		t.Fatalf("avisos: %+v %v", d.AvisosCancelar, err)
	}
	if r := c.app.CancelarNota(a, "1", "Valor digitado errado na emissão", "escritorio"); r.OK || r.Erros["avisos"] == "" {
		t.Fatalf("sem confirmar não cancela: %+v", r)
	}
	if r := c.app.CancelarNotaConfirmando(a, "1", "Valor digitado errado na emissão", "escritorio", true); !r.OK {
		t.Fatalf("confirmado, cancela: %+v", r)
	}
	if d, _ := c.app.DetalheDaNota(a); d.PodeCancelar || len(d.AvisosCancelar) != 0 {
		t.Fatalf("cancelada não oferece cancelar nem avisa: %+v", d)
	}
}
