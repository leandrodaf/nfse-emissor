package aplicacao

import (
	"strings"
	"testing"

	"github.com/leandrodaf/nfse-emissor/internal/sefin/sefinteste"
)

// Tela 4: "Tirar da fila" (nota ainda sem número) e "Tentar de novo" (nota em atenção).
func TestTirarDaFilaETentarDeNovo(t *testing.T) {
	c := novoCenarioEmissao(t)
	id := c.clientePronto(t)
	// Fila pausada: a nota fica na fila sem número.
	if r := c.app.PausarFila(); !r.OK {
		t.Fatal(r)
	}
	_ = c.app.SalvarNota(id, NotaLinha{DataServico: hoje(), Valor: "85,00", ServicoID: "0"})
	if r := c.app.Emitir(id, 1); !r.OK {
		t.Fatal(r)
	}
	res, _ := c.app.ResultadoLote(id)
	if len(res.Itens) != 1 || !res.Itens[0].PodeTirar {
		t.Fatalf("na fila, sem número: %+v", res.Itens)
	}
	nota := res.Itens[0].Nota.ID
	if r := c.app.TirarDaFila(id, []int64{nota}); !r.OK || r.Erro != "" {
		t.Fatalf("tirar: %+v", r)
	}
	if tela, _ := c.app.Lancamento(id); len(tela.Rascunhos) != 1 {
		t.Fatal("voltou para o rascunho")
	}

	// Governo fora: a nota pede atenção; "Tentar de novo" põe de volta e sai.
	c.gov.Programar(sefinteste.Falhar, sefinteste.Falhar, sefinteste.Falhar, sefinteste.Falhar)
	if r := c.app.Emitir(id, 1); !r.OK {
		t.Fatal(r)
	}
	_ = c.app.RetomarFila()
	esperar(t, "atenção", func() bool { r, _ := c.app.ResultadoLote(id); return r.Atencao == 1 })
	res, _ = c.app.ResultadoLote(id)
	if !res.Itens[0].PodeVoltar || !strings.Contains(res.Itens[0].Estado, "atenção") {
		t.Fatalf("atenção: %+v", res.Itens[0])
	}
	c.gov.LimparRoteiro()
	if r := c.app.VoltarParaFila(id, []int64{res.Itens[0].Nota.ID}); !r.OK {
		t.Fatalf("tentar de novo: %+v", r)
	}
	esperar(t, "emitida", func() bool { r, _ := c.app.ResultadoLote(id); return r.Emitidas == 1 })
	// Nota já numerada não sai mais da fila.
	if r := c.app.TirarDaFila(id, []int64{res.Itens[0].Nota.ID}); r.Erro == "" {
		t.Fatalf("numerada: %+v", r)
	}
}

func TestListarERemoverProfissional(t *testing.T) {
	c := novoCenarioEmissao(t)
	id := c.clientePronto(t)
	r := c.app.SalvarProfissional(id, ProfissionalForm{Nome: "Ana Lima", CNPJ: "45.997.418/0001-53", Cota: "60,00"})
	if !r.OK {
		t.Fatal(r)
	}
	l, err := c.app.ProfissionaisDoCliente(id)
	if err != nil || len(l) != 1 || l[0].CNPJ != "45.997.418/0001-53" || l[0].Cota != "60,00" {
		t.Fatalf("lista: %+v %v", l, err)
	}
	if r := c.app.RemoverProfissional(id, l[0].ID); !r.OK {
		t.Fatal(r)
	}
	if l, _ := c.app.ProfissionaisDoCliente(id); len(l) != 0 {
		t.Fatal("removido")
	}
}

// "Fazer backup agora": sem backup configurado, avisa; configurado, grava mais uma cópia.
func TestFazerBackupAgora(t *testing.T) {
	c := novoCenarioEmissao(t, func(cfg *Config) { cfg.KDFBackup = &kdfLeve; cfg.IntervaloGuardiao = 0 })
	if r := c.app.FazerBackupAgora(); r.OK {
		t.Fatal("sem backup configurado não faz cópia")
	}
	pasta := t.TempDir()
	if r := c.app.ConfigurarBackup("senha de backup boa", "senha de backup boa", "pasta", pasta); !r.OK {
		t.Fatal(r)
	}
	antes := len(copiasNa(t, pasta))
	if r := c.app.FazerBackupAgora(); !r.OK {
		t.Fatalf("backup agora: %+v", r)
	}
	if depois := len(copiasNa(t, pasta)); depois < antes {
		t.Fatalf("cópias: %d → %d", antes, depois)
	}
}
