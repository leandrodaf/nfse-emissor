package aplicacao

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/ambiente"
	"github.com/leandrodaf/nfse-emissor/internal/das"
	"github.com/leandrodaf/nfse-emissor/internal/dps"
	"github.com/leandrodaf/nfse-emissor/internal/formato"
)

func TestEstimativaDASDoMEI(t *testing.T) {
	c := novoCenarioEmissao(t)
	id := c.clientePronto(t) // MEI

	d, err := c.app.EstimativaDAS(id, "2026-11")
	if err != nil || d.Titulo != "DAS do MEI de novembro/2026" || d.Valor != "R$ 86,05" || d.Regime != "MEI" || !d.Estimado ||
		d.AliquotaEfetiva != "" || !strings.Contains(d.Aviso, "Estimativa") || !strings.Contains(d.Aviso, "PGMEI") {
		t.Fatalf("MEI 2026: %+v %v", d, err)
	}
	if d, _ := c.app.EstimativaDAS(id, "2025-03"); d.Valor != "R$ 80,90" {
		t.Fatalf("MEI 2025: %+v", d)
	}
	d, _ = c.app.EstimativaDAS(id, "2027-01")
	if d.Valor != "R$ 86,05" || !slices.Contains(d.Observacoes, "Valor do salário mínimo de 2026 — confira o de 2027.") {
		t.Fatalf("MEI ano sem tabela: %+v", d)
	}
	if _, err := c.app.EstimativaDAS(id, "2026-13"); err == nil || !strings.Contains(err.Error(), "AAAA-MM") {
		t.Fatalf("mês inválido: %v", err)
	}
	if _, err := c.app.EstimativaDAS(9999, "2026-11"); err == nil {
		t.Fatal("cliente inexistente")
	}

	// Pelo assistente de IA (consulta).
	ligar(t, c, ConfigAssistente{Ligado: true, Nivel: NivelConsultar, Emissao: EmissaoNoApp}, "")
	s := conectarIA(t, c, nil)
	m, erro := chamar(t, s, "estimativa_das", map[string]any{"cliente_id": id, "mes": "2026-11"})
	if erro != "" || m["valor"] != "R$ 86,05" || !strings.Contains(m["aviso"].(string), "Estimativa") {
		t.Fatalf("assistente: %v %s", m, erro)
	}
	if _, erro := chamar(t, s, "estimativa_das", map[string]any{"cliente_id": id}); !strings.Contains(erro, "falta o mês") {
		t.Fatalf("sem mês: %q", erro)
	}
}

func TestEstimativaDASDeMEEPP(t *testing.T) {
	c := novoCenarioEmissao(t)
	id := c.clientePronto(t)
	ctx := context.Background()

	mudarCadastro := func(anexo string) {
		t.Helper()
		cli, err := c.app.ObterCliente(id)
		if err != nil {
			t.Fatal(err)
		}
		f := cli.Form
		f.Regime, f.Apuracao, f.PercentualTributosSN, f.AnexoSimples = "meepp", "1", "6,00", anexo
		if r := c.app.SalvarCliente(f); !r.OK {
			t.Fatalf("salvar ME/EPP: %+v", r)
		}
		if lido, _ := c.app.ObterCliente(id); lido.Form.AnexoSimples != anexo {
			t.Fatalf("anexo lido: %q", lido.Form.AnexoSimples)
		}
	}
	mudarCadastro("III")
	if r := c.app.SalvarCliente(ClienteForm{ID: id, CNPJ: "11.222.333/0001-81", RazaoSocial: "Salão da Ana", Regime: "meepp",
		Apuracao: "1", AnexoSimples: "IV"}); r.OK || r.Erros["anexoSimples"] == "" {
		t.Fatalf("anexo inválido: %+v", r)
	}

	agora := time.Now().In(dps.FusoBrasilia)
	mes := agora.Format("2006-01")
	inicioMes := time.Date(agora.Year(), agora.Month(), 1, 12, 0, 0, 0, dps.FusoBrasilia)
	ultimoDiaAnterior := inicioMes.AddDate(0, 0, -1)
	mesAnterior := ultimoDiaAnterior.Format("2006-01")

	// Nota no ambiente de testes: não conta.
	c.emitir(t, id, "300,00")
	if err := c.app.banco.DefinirAmbiente(ctx, id, ambiente.Producao); err != nil {
		t.Fatal(err)
	}
	c.emitirEm(t, id, formato.Data(ultimoDiaAnterior), "500,00")
	c.emitirEm(t, id, hoje(), "1.000,00")
	cancelada := c.emitirEm(t, id, hoje(), "200,00")
	if r := c.app.CancelarNotaConfirmando(cancelada, "1", "Valor digitado errado na emissão", "escritorio", true); !r.OK {
		t.Fatalf("cancelar: %+v", r)
	}

	// Mês atual: 1 mês anterior (R$ 500,00) → RBT12 proporcional R$ 6.000,00 → 6,00%.
	d, err := c.app.EstimativaDAS(id, mes)
	if err != nil || d.Titulo != "DAS estimado de "+rotuloMes(mes) || d.Regime != "ME/EPP" || !d.Estimado ||
		d.Valor != "R$ 60,00" || d.AliquotaEfetiva != "6,00%" || d.Anexo != "Anexo III" ||
		d.Faixa != "1ª faixa (até R$ 180.000,00)" || d.RBT12 != "R$ 6.000,00 (proporcional, início de atividade)" ||
		d.ReceitaMes != "R$ 1.000,00" || !strings.Contains(d.Aviso, "PGDAS-D") {
		t.Fatalf("ME/EPP mês atual: %+v %v", d, err)
	}
	obs := strings.Join(d.Observacoes, "\n")
	if !strings.Contains(obs, "início de atividade considerado é "+rotuloMes(mesAnterior)) ||
		!strings.Contains(obs, "notas emitidas fora do app não entram") || strings.Contains(obs, "ambiente de testes") {
		t.Fatalf("observações: %s", obs)
	}

	// Mês anterior: primeiro mês de atividade → receita × 12.
	d, _ = c.app.EstimativaDAS(id, mesAnterior)
	if d.Valor != "R$ 30,00" || d.ReceitaMes != "R$ 500,00" || !strings.HasPrefix(d.RBT12, "R$ 6.000,00") {
		t.Fatalf("ME/EPP mês anterior: %+v", d)
	}

	// Anexo V: 15,50% na 1ª faixa.
	mudarCadastro("V")
	d, _ = c.app.EstimativaDAS(id, mes)
	if d.Valor != "R$ 155,00" || d.AliquotaEfetiva != "15,50%" || d.Anexo != "Anexo V" {
		t.Fatalf("anexo V: %+v", d)
	}
}

func TestLinhaDASDoFechamento(t *testing.T) {
	if s := linhaDAS(das.MEI(2026)); s != "DAS do MEI: R$ 86,05" {
		t.Fatal(s)
	}
	r := das.Simples(das.Entrada{Anexo: das.AnexoIII, ReceitaMes: 10_000_00, Anteriores: []dps.Centavos{25_000_00, 25_000_00}})
	if s := linhaDAS(r); s != "DAS estimado: R$ 808,00 (alíquota efetiva 8,08%) — estimativa, confira no PGDAS-D" {
		t.Fatal(s)
	}
	r = das.Simples(das.Entrada{Anexo: das.AnexoIII, ReceitaMes: 1_00, Anteriores: []dps.Centavos{500_000_00}})
	if s := linhaDAS(r); !strings.Contains(s, "passou do limite do Simples") || !strings.Contains(s, "PGDAS-D") {
		t.Fatal(s)
	}
}
