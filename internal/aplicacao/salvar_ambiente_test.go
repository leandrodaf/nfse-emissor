package aplicacao

import (
	"context"
	"strings"
	"testing"

	"github.com/leandrodaf/nfse-emissor/internal/ambiente"
)

// Editar o cadastro (aba Dados/Tributação) não pode mexer no ambiente: só a
// troca de ambiente, com as conferências dela, passa um cliente de produção
// para testes ou o contrário.
func TestSalvarCadastroNaoMudaOAmbiente(t *testing.T) {
	c := novoCenarioEmissao(t)
	id := c.clientePronto(t)
	if err := c.app.banco.DefinirAmbiente(context.Background(), id, ambiente.Producao); err != nil {
		t.Fatal(err)
	}
	d, err := c.app.ObterCliente(id)
	if err != nil {
		t.Fatal(err)
	}
	f := d.Form
	f.Telefone = "(11) 4444-5555"
	if r := c.app.SalvarCliente(f); !r.OK {
		t.Fatalf("salvar: %+v", r)
	}
	cli, _ := c.app.banco.BuscarCliente(context.Background(), id)
	if cli.Ambiente != ambiente.Producao {
		t.Fatalf("salvar o cadastro trocou o ambiente para %v", cli.Ambiente)
	}
}

// Limite anual e alerta no cadastro: vazio usa o do regime; inválido é recusado.
func TestLimiteAnualNoCadastro(t *testing.T) {
	c := novoCenarioEmissao(t)
	id := c.clientePronto(t)
	d, _ := c.app.ObterCliente(id)
	if d.Form.LimiteAnual != "" || d.Form.AlertaLimite != "" {
		t.Fatalf("padrão vazio: %+v", d.Form)
	}
	if o := c.app.Opcoes(); o.LimitePorRegime["mei"] != "R$ 81.000,00" || o.AlertaPadrao != "80" {
		t.Fatalf("opções: %+v", o)
	}
	f := d.Form
	f.LimiteAnual, f.AlertaLimite = "abc", "150"
	if r := c.app.SalvarCliente(f); r.OK || r.Erros["limiteAnual"] == "" || r.Erros["alertaLimite"] == "" {
		t.Fatalf("inválidos: %+v", r)
	}
	f.LimiteAnual, f.AlertaLimite = "67.500,00", "75"
	if r := c.app.SalvarCliente(f); !r.OK {
		t.Fatalf("salvar: %+v", r)
	}
	d, _ = c.app.ObterCliente(id)
	if d.Form.LimiteAnual != "67.500,00" || d.Form.AlertaLimite != "75" {
		t.Fatalf("volta do banco: %+v", d.Form)
	}
	rev, err := c.app.Revisao(id)
	if err != nil || rev.AcumuladoAno == "" || !strings.Contains(rev.AcumuladoAno, "do limite anual de R$ 67.500,00") {
		t.Fatalf("acumulado na revisão: %q %v", rev.AcumuladoAno, err)
	}
}

// ISS retido: só ME/EPP, com alíquota de 2,00 a 5,00; a revisão avisa a retenção.
func TestISSRetidoNoCadastro(t *testing.T) {
	c := novoCenarioEmissao(t)
	id := c.clientePronto(t) // MEI
	d, _ := c.app.ObterCliente(id)
	f := d.Form
	f.IssRetido, f.AliquotaISS = true, "3,00"
	if r := c.app.SalvarCliente(f); !r.OK {
		t.Fatalf("MEI: a opção é ignorada (não se aplica): %+v", r)
	}
	if d, _ = c.app.ObterCliente(id); d.Form.IssRetido {
		t.Fatal("MEI não fica com ISS retido")
	}
	f = d.Form
	f.Regime, f.Apuracao, f.PercentualTributosSN = "meepp", "1", "6,00"
	f.IssRetido, f.AliquotaISS = true, "7,00"
	if r := c.app.SalvarCliente(f); r.OK || r.Erros["aliquotaISS"] == "" {
		t.Fatalf("alíquota fora do limite: %+v", r)
	}
	f.AliquotaISS = "2,50"
	if r := c.app.SalvarCliente(f); !r.OK {
		t.Fatalf("salvar: %+v", r)
	}
	if d, _ = c.app.ObterCliente(id); !d.Form.IssRetido || d.Form.AliquotaISS != "2,50" {
		t.Fatalf("volta do banco: %+v", d.Form)
	}
	_ = c.app.SalvarNota(id, NotaLinha{DataServico: hoje(), Valor: "85,00", ServicoID: "0", TomadorDoc: "45.997.418/0001-53", TomadorNome: "Hotel X"})
	rev, _ := c.app.Revisao(id)
	var achou bool
	for _, it := range rev.Itens {
		for _, p := range it.Perguntas {
			if strings.Contains(p.Texto, "o ISS vai RETIDO por ele, com alíquota de 2,50%") {
				achou = true
			}
		}
	}
	if !achou {
		t.Fatalf("revisão avisa a retenção: %+v", rev.Itens)
	}
}
