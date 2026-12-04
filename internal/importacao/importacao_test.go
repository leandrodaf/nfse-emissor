package importacao

import (
	"strings"
	"testing"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/dps"
)

var agora = time.Date(2026, 11, 15, 12, 0, 0, 0, dps.FusoBrasilia)

func TestLerValor(t *testing.T) {
	casos := []struct {
		entrada string
		valor   dps.Centavos
		alerta  bool
		erro    bool
	}{
		{"85", 8500, false, false},
		{"85,5", 8550, false, false},
		{"R$ 1.234,56", 123456, false, false},
		{"85.50", 8550, false, false},
		{"1,234.56", 123456, false, false},
		{"1.200", 120000, true, false},
		{"1.200.000", 120000000, true, false},
		{"-5", 0, false, true},
		{"abc", 0, false, true},
		{"1,234", 0, false, true},
		{"", 0, false, true},
	}
	for _, c := range casos {
		v, alerta, err := LerValor(c.entrada)
		if (err != nil) != c.erro || v != c.valor || (alerta != "") != c.alerta {
			t.Errorf("%q: valor=%d alerta=%q err=%v", c.entrada, v, alerta, err)
		}
	}
	if _, alerta, _ := LerValor("1.200"); !strings.Contains(alerta, "R$ 1.200,00") || !strings.Contains(alerta, "R$ 1,200") {
		t.Errorf("alerta do 1.200: %q", alerta)
	}
}

func TestCSVExcelBrasileiro(t *testing.T) {
	// Windows-1252 (como o Excel salva), ponto e vírgula, cabeçalho com acento.
	csvTexto := "Data do Serviço;Valor;Serviço;Descrição;CPF;Nome;E-mail\r\n" +
		"03/11/2026;85,00;Corte;;529.982.247-25;José Conceição;jose@example.com\r\n" +
		"04/11/26;1.200;;;;;\r\n" +
		";;;;;;\r\n" +
		"05/11/2026;abc;;;;;\r\n"
	dados := []byte{}
	for _, r := range csvTexto {
		switch r {
		case 'ç':
			dados = append(dados, 0xE7)
		case 'ã':
			dados = append(dados, 0xE3)
		case 'é':
			dados = append(dados, 0xE9)
		default:
			dados = append(dados, byte(r))
		}
	}
	r, err := LerCSV(dados, agora)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Linhas) != 3 || r.Hash == "" || r.VariosClientes {
		t.Fatalf("resultado: %+v", r)
	}
	l1 := r.Linhas[0]
	if l1.Numero != 2 || l1.Nota.Valor != 8500 || l1.Servico != "Corte" || l1.Nota.TomadorNome != "José Conceição" ||
		l1.Nota.TomadorDoc != "52998224725" || len(l1.Erros) != 0 {
		t.Fatalf("linha 1: %+v", l1)
	}
	l2 := r.Linhas[1]
	if l2.Nota.Valor != 120000 || l2.Nota.DataServico.Year() != 2026 || len(l2.Nota.AlertasImportacao) != 1 ||
		!strings.HasPrefix(l2.Nota.AlertasImportacao[0], "Na linha 3,") {
		t.Fatalf("linha 2 (ambígua): %+v", l2)
	}
	if l3 := r.Linhas[2]; l3.Numero != 5 || len(l3.Erros) == 0 {
		t.Fatalf("linha com valor inválido: %+v", l3)
	}
}

func TestCSVComVirgulaEVariosClientes(t *testing.T) {
	csvTexto := "\ufeffdata_servico,valor,cnpj_prestador\n2026-11-03,85.00,11.222.333/0001-81\n2026-11-04,90,12.ABC.345/01DE-35\n"
	r, err := LerCSV([]byte(csvTexto), agora)
	if err != nil {
		t.Fatal(err)
	}
	if !r.VariosClientes || r.Linhas[0].CNPJPrestador != "11222333000181" || r.Linhas[1].CNPJPrestador != "12ABC34501DE35" {
		t.Fatalf("vários clientes: %+v", r)
	}
}

func TestCSVProblemas(t *testing.T) {
	if _, err := LerCSV([]byte("nome;cpf\nx;y\n"), agora); err == nil || !strings.Contains(err.Error(), "data_servico, valor") {
		t.Fatalf("sem colunas obrigatórias: %v", err)
	}
	if _, err := LerCSV([]byte("   "), agora); err == nil {
		t.Fatal("arquivo vazio")
	}
	// Formato americano: 11/25/2026.
	r, _ := LerCSV([]byte("data;valor\n11/25/2026;10\n11/03/2026;10\n"), agora)
	if len(r.Linhas[0].Erros) == 0 || !strings.Contains(r.Linhas[0].Erros[0], "americano") {
		t.Fatalf("mês/dia: %+v", r.Linhas[0])
	}
	// Data futura, CPF inválido e CNPJ do profissional (salão-parceiro) inválido.
	r, _ = LerCSV([]byte("data;valor;cpf;nome;profissional_cnpj\n20/12/2026;10;;;\n01/11/2026;10;111.111.111-11;Ana;\n01/11/2026;10;;;11222333000180\n01/11/2026;10;;;11.222.333/0001-81\n"), agora)
	if l := r.Linhas[3]; len(l.Erros) != 0 || l.Nota.ProfissionalCNPJ != "11222333000181" {
		t.Errorf("profissional válido é aceito e normalizado: %+v", l)
	}
	for i, trecho := range []string{"futura", "CPF", "profissional"} {
		if len(r.Linhas[i].Erros) == 0 || !strings.Contains(strings.Join(r.Linhas[i].Erros, " "), trecho) {
			t.Errorf("linha %d deveria acusar %q: %+v", i+2, trecho, r.Linhas[i])
		}
	}
}

func TestColagemDoExcel(t *testing.T) {
	dataPadrao := time.Date(2026, 11, 10, 0, 0, 0, 0, dps.FusoBrasilia)
	// Só uma coluna de valores: usa a data padrão.
	r, err := LerColagem("85,00\n120\n\n90,5\n", dataPadrao, agora)
	if err != nil || len(r.Linhas) != 3 || r.Linhas[2].Nota.Valor != 9050 || r.Linhas[0].Nota.DataServico.Day() != 10 {
		t.Fatalf("coluna de valores: %+v %v", r, err)
	}
	// Várias colunas sem cabeçalho: data, valor, CPF, nome.
	r, _ = LerColagem("03/11/2026\t85,00\t529.982.247-25\tMaria", dataPadrao, agora)
	if l := r.Linhas[0]; l.Nota.TomadorNome != "Maria" || l.Nota.Valor != 8500 || len(l.Erros) != 0 {
		t.Fatalf("sem cabeçalho: %+v", l)
	}
	// Com cabeçalho.
	r, _ = LerColagem("valor\tdata\n85\t03/11/2026", dataPadrao, agora)
	if l := r.Linhas[0]; l.Numero != 2 || l.Nota.Valor != 8500 || l.Nota.DataServico.Day() != 3 {
		t.Fatalf("com cabeçalho: %+v", l)
	}
	// "03/11" sem ano vira pergunta.
	r, _ = LerColagem("03/11\t10", dataPadrao, agora)
	if len(r.Linhas[0].Nota.AlertasImportacao) != 1 {
		t.Fatalf("data sem ano: %+v", r.Linhas[0])
	}
}

func TestModeloLidoSemErros(t *testing.T) {
	r, err := LerCSV(Modelo(), agora)
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range r.Linhas {
		if len(l.Erros) > 0 {
			t.Fatalf("o modelo tem que importar limpo: %+v", l)
		}
	}
}
