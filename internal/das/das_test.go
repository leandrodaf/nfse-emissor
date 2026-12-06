package das

import (
	"slices"
	"strings"
	"testing"

	"github.com/leandrodaf/nfse-emissor/internal/dps"
)

// doze meses iguais que somam rbt12 (o último leva a sobra dos centavos).
func doze(rbt12 dps.Centavos) []dps.Centavos {
	m := make([]dps.Centavos, 12)
	for i := range m {
		m[i] = rbt12 / 12
	}
	m[11] += rbt12 - (rbt12/12)*12
	return m
}

func TestSimplesFaixasELimites(t *testing.T) {
	const receita = dps.Centavos(10_000_00)
	casos := []struct {
		nome      string
		anexo     Anexo
		rbt12     dps.Centavos
		faixa     int
		nominal   dps.Percentual
		deduzir   dps.Centavos
		efetiva   dps.Percentual
		valor     dps.Centavos
		acimaTeto bool
	}{
		// Anexo III.
		{"III faixa 1", AnexoIII, 120_000_00, 1, 6_00, 0, 6_00, 600_00, false},
		{"III limite da faixa 1", AnexoIII, 180_000_00, 1, 6_00, 0, 6_00, 600_00, false},
		{"III um centavo acima da faixa 1", AnexoIII, 180_000_01, 2, 11_20, 9_360_00, 6_00, 600_00, false},
		{"III faixa 2", AnexoIII, 300_000_00, 2, 11_20, 9_360_00, 8_08, 808_00, false},
		{"III limite da faixa 2", AnexoIII, 360_000_00, 2, 11_20, 9_360_00, 8_60, 860_00, false},
		{"III um centavo acima da faixa 2", AnexoIII, 360_000_01, 3, 13_50, 17_640_00, 8_60, 860_00, false},
		{"III faixa 3", AnexoIII, 600_000_00, 3, 13_50, 17_640_00, 10_56, 1_056_00, false},
		{"III faixa 4", AnexoIII, 1_200_000_00, 4, 16_00, 35_640_00, 13_03, 1_303_00, false},
		{"III faixa 5 (meio ponto arredonda para cima)", AnexoIII, 2_400_000_00, 5, 21_00, 125_640_00, 15_77, 1_576_50, false},
		{"III faixa 6", AnexoIII, 4_200_000_00, 6, 33_00, 648_000_00, 17_57, 1_757_14, false},
		{"III no teto", AnexoIII, 4_800_000_00, 6, 33_00, 648_000_00, 19_50, 1_950_00, false},
		{"III um centavo acima do teto", AnexoIII, 4_800_000_01, 0, 0, 0, 0, 0, true},
		// Anexo V.
		{"V faixa 1", AnexoV, 120_000_00, 1, 15_50, 0, 15_50, 1_550_00, false},
		{"V limite da faixa 1", AnexoV, 180_000_00, 1, 15_50, 0, 15_50, 1_550_00, false},
		{"V um centavo acima da faixa 1", AnexoV, 180_000_01, 2, 18_00, 4_500_00, 15_50, 1_550_00, false},
		{"V faixa 2", AnexoV, 300_000_00, 2, 18_00, 4_500_00, 16_50, 1_650_00, false},
		{"V faixa 3", AnexoV, 600_000_00, 3, 19_50, 9_900_00, 17_85, 1_785_00, false},
		{"V faixa 4", AnexoV, 1_200_000_00, 4, 20_50, 17_100_00, 19_08, 1_907_50, false},
		{"V faixa 5", AnexoV, 2_400_000_00, 5, 23_00, 62_100_00, 20_41, 2_041_25, false},
		{"V faixa 6", AnexoV, 4_200_000_00, 6, 30_50, 540_000_00, 17_64, 1_764_29, false},
		{"V acima do teto", AnexoV, 5_000_000_00, 0, 0, 0, 0, 0, true},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			r := Simples(Entrada{Anexo: c.anexo, ReceitaMes: receita, Anteriores: doze(c.rbt12)})
			if r.RBT12 != c.rbt12 || r.RBT12Proporcional || r.AcimaDoTeto != c.acimaTeto || r.Faixa != c.faixa ||
				r.AliquotaNominal != c.nominal || r.ParcelaDeduzir != c.deduzir || r.AliquotaEfetiva != c.efetiva || r.Valor != c.valor {
				t.Fatalf("resultado: %+v", r)
			}
			if r.MEI || r.Anexo != c.anexo || r.ReceitaMes != receita || len(r.Observacoes) == 0 {
				t.Fatalf("resultado: %+v", r)
			}
			if c.acimaTeto != strings.Contains(strings.Join(r.Observacoes, " "), "passou do limite do Simples") {
				t.Fatalf("observações: %v", r.Observacoes)
			}
		})
	}
}

func TestSimplesInicioDeAtividade(t *testing.T) {
	// Primeiro mês: receita do mês × 12.
	r := Simples(Entrada{Anexo: AnexoIII, ReceitaMes: 5_000_00})
	if r.RBT12 != 60_000_00 || !r.RBT12Proporcional || r.Faixa != 1 || r.Valor != 300_00 ||
		!strings.Contains(r.Observacoes[0], "Primeiro mês de atividade") {
		t.Fatalf("primeiro mês: %+v", r)
	}
	// Três meses anteriores: média × 12 = 240.000,00 (faixa 2, 7,30%).
	r = Simples(Entrada{Anexo: AnexoIII, ReceitaMes: 10_000_00, Anteriores: []dps.Centavos{10_000_00, 20_000_00, 30_000_00}})
	if r.RBT12 != 240_000_00 || !r.RBT12Proporcional || r.Faixa != 2 || r.AliquotaEfetiva != 7_30 || r.Valor != 730_00 ||
		!strings.Contains(r.Observacoes[0], "média dos 3 meses anteriores") {
		t.Fatalf("três meses: %+v", r)
	}
	r = Simples(Entrada{Anexo: AnexoIII, ReceitaMes: 1_00, Anteriores: []dps.Centavos{1_00}})
	if r.RBT12 != 12_00 || !strings.Contains(r.Observacoes[0], "único mês anterior (R$ 1,00) × 12") {
		t.Fatalf("um mês: %v", r.Observacoes)
	}
	// Média que não é inteira: RBT12 = 12.000.000,00 ÷ 7 (a conta usa o valor exato).
	// Efetiva = 16% − 35.640 × 7 ÷ 12.000.000 = 13,921% (exata); DAS = 1.392,10.
	sete := []dps.Centavos{100_000_00, 100_000_00, 100_000_00, 100_000_00, 200_000_00, 200_000_00, 200_000_00}
	r = Simples(Entrada{Anexo: AnexoIII, ReceitaMes: 10_000_00, Anteriores: sete})
	if r.RBT12 != 1_714_285_71 || r.Faixa != 4 || r.AliquotaEfetiva != 13_92 || r.Valor != 1_392_10 {
		t.Fatalf("média não inteira: %+v", r)
	}
	// Proporcional acima do teto.
	r = Simples(Entrada{Anexo: AnexoIII, ReceitaMes: 1_00, Anteriores: []dps.Centavos{400_001_00}})
	if !r.AcimaDoTeto || r.Valor != 0 || r.RBT12 != 4_800_012_00 {
		t.Fatalf("proporcional acima do teto: %+v", r)
	}
	// Sem receita nenhuma: DAS zero, alíquota nominal da 1ª faixa.
	r = Simples(Entrada{Anexo: AnexoV})
	if r.Valor != 0 || r.Faixa != 1 || r.AliquotaEfetiva != 15_50 {
		t.Fatalf("sem receita: %+v", r)
	}
	// Mais de 12 meses: só os 12 últimos contam (o primeiro é ignorado).
	treze := append([]dps.Centavos{999_999_00}, doze(120_000_00)...)
	r = Simples(Entrada{Anexo: AnexoIII, ReceitaMes: 10_000_00, Anteriores: treze})
	if r.RBT12 != 120_000_00 || r.RBT12Proporcional || r.Valor != 600_00 {
		t.Fatalf("treze meses: %+v", r)
	}
	// Anexo inválido vira o III (padrão).
	if r := Simples(Entrada{Anexo: "IV", ReceitaMes: 10_000_00}); r.Anexo != AnexoIII {
		t.Fatalf("anexo padrão: %+v", r)
	}
}

func TestSimplesArredondamento(t *testing.T) {
	casos := []struct {
		receita, valor dps.Centavos
	}{
		{25, 2},                   // 25 × 6% = 1,5 centavo → 2 (meio para cima)
		{24, 1},                   // 1,44 → 1
		{8, 0},                    // 0,48 → 0
		{9, 1},                    // 0,54 → 1
		{1_234_567_89, 74_074_07}, // 1.234.567,89 × 6% = 74.074,0734
	}
	for _, c := range casos {
		r := Simples(Entrada{Anexo: AnexoIII, ReceitaMes: c.receita, Anteriores: doze(120_000_00)})
		if r.Valor != c.valor {
			t.Errorf("receita %d: DAS %d, queria %d", c.receita, r.Valor, c.valor)
		}
	}
}

func TestMEI(t *testing.T) {
	casos := []struct {
		ano, usado int
		valor      dps.Centavos
		aviso      bool
	}{
		{2025, 2025, 80_90, false}, // 75,90 + 5,00
		{2026, 2026, 86_05, false}, // 81,05 + 5,00
		{2027, 2026, 86_05, true},
		{2024, 2025, 80_90, true},
	}
	for _, c := range casos {
		r := MEI(c.ano)
		if !r.MEI || r.Valor != c.valor || r.AnoSalario != c.usado || r.Faixa != 0 {
			t.Fatalf("MEI %d: %+v", c.ano, r)
		}
		obs := strings.Join(r.Observacoes, " ")
		if !strings.Contains(obs, "5% do salário mínimo") || !strings.Contains(obs, "R$ 5,00 de ISS") {
			t.Fatalf("MEI %d: %v", c.ano, r.Observacoes)
		}
		temAviso := slices.ContainsFunc(r.Observacoes, func(s string) bool { return strings.Contains(s, "— confira o de") })
		if temAviso != c.aviso {
			t.Fatalf("MEI %d: aviso de ano = %v: %v", c.ano, temAviso, r.Observacoes)
		}
	}
	if obs := MEI(2027).Observacoes; !slices.Contains(obs, "Valor do salário mínimo de 2026 — confira o de 2027.") {
		t.Fatalf("aviso: %v", obs)
	}
	if obs := MEI(2026).Observacoes[0]; !strings.Contains(obs, "R$ 1.621,00") || !strings.Contains(obs, "R$ 81,05 de INSS") {
		t.Fatalf("2026: %s", obs)
	}
}

func TestNomeFaixa(t *testing.T) {
	if s := NomeFaixa(AnexoIII, 1); s != "1ª faixa (até R$ 180.000,00)" {
		t.Fatal(s)
	}
	if s := NomeFaixa(AnexoV, 2); s != "2ª faixa (de R$ 180.000,01 até R$ 360.000,00)" {
		t.Fatal(s)
	}
	if NomeFaixa(AnexoIII, 7) != "" || NomeFaixa("X", 1) != "" {
		t.Fatal("faixa inexistente")
	}
	if !AnexoIII.Valido() || !AnexoV.Valido() || Anexo("").Valido() {
		t.Fatal("Valido")
	}
}
