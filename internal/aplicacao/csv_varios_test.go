package aplicacao

import (
	"strings"
	"testing"
)

// Um CSV, vários clientes (spec): com a coluna cnpj_prestador, cada linha vai
// para o cliente daquele CNPJ; sem o CNPJ, fica com o cliente aberto; CNPJ
// que não é de nenhum cliente impede a importação.
func TestCSVComVariosClientes(t *testing.T) {
	c := novoCenarioEmissao(t)
	a := c.clientePronto(t) // 11.222.333/0001-81, Salão da Ana
	f := c.app.NovoCliente()
	f.CNPJ, f.RazaoSocial = "45.997.418/0001-53", "Barbearia do Zé"
	r := c.app.SalvarCliente(f)
	if !r.OK {
		t.Fatal(r)
	}
	b := r.ID

	comErro := "data;valor;cnpj_prestador\n" +
		hoje() + ";85,00;11.222.333/0001-81\n" +
		hoje() + ";40,00;99.999.999/0001-91\n"
	if p := c.app.PreverImportacao(a, b64([]byte(comErro))); p.OK || !strings.Contains(strings.Join(p.Erros, " "), "não é de nenhum cliente cadastrado") {
		t.Fatalf("CNPJ desconhecido: %+v", p)
	}

	csv := "data;valor;cnpj_prestador\n" +
		hoje() + ";85,00;11.222.333/0001-81\n" +
		hoje() + ";30,00;45.997.418/0001-53\n" +
		hoje() + ";35,00;45.997.418/0001-53\n" +
		hoje() + ";90,00;\n" // sem CNPJ: fica com o cliente aberto (Ana)
	p := c.app.PreverImportacao(a, b64([]byte(csv)))
	if !p.OK || len(p.PorCliente) != 2 || p.PorCliente[0] != "Salão da Ana: 2 notas · R$ 175,00" || p.PorCliente[1] != "Barbearia do Zé: 2 notas · R$ 65,00" {
		t.Fatalf("prévia separada: %+v", p)
	}
	res := c.app.ConfirmarImportacao(a, "varios.csv", b64([]byte(csv)))
	if !res.OK || res.Importadas != 4 || len(res.PorCliente) != 2 {
		t.Fatalf("importar: %+v", res)
	}
	ta, _ := c.app.Lancamento(a)
	tb, _ := c.app.Lancamento(b)
	if len(ta.Rascunhos) != 2 || len(tb.Rascunhos) != 2 {
		t.Fatalf("rascunhos: Ana %d, Zé %d", len(ta.Rascunhos), len(tb.Rascunhos))
	}
	// Arquivo de um cliente só continua igual (sem resumo por cliente).
	so := "data;valor\n" + hoje() + ";50,00\n"
	if p := c.app.PreverImportacao(a, b64([]byte(so))); !p.OK || len(p.PorCliente) != 0 {
		t.Fatalf("um cliente só: %+v", p)
	}
}
