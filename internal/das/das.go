// Package das estima o DAS (Documento de Arrecadação do Simples Nacional) a
// partir do faturamento: o valor fixo do MEI e, para ME/EPP, a alíquota
// efetiva dos Anexos III e V da LC 123/2006 (redação da LC 155/2016).
//
// É sempre uma ESTIMATIVA: o valor oficial sai do PGDAS-D (ou do PGMEI), que
// conhece a receita de todas as fontes, as retenções e as particularidades do
// cliente. Não acessa banco nem rede; dinheiro em centavos inteiros e conta
// exata (math/big), com um único arredondamento no fim (meio para cima).
package das

import (
	"fmt"
	"math/big"

	"github.com/leandrodaf/nfse-emissor/internal/dps"
	"github.com/leandrodaf/nfse-emissor/internal/formato"
)

// Anexo do Simples Nacional em que a receita de serviço é tributada.
type Anexo string

const (
	// AnexoIII é o padrão dos serviços de cabeleireiro e afins (fator R ≥ 28%).
	AnexoIII Anexo = "III"
	// AnexoV vale quando o fator R (folha ÷ receita dos 12 meses) fica abaixo de 28%.
	AnexoV Anexo = "V"
)

// Valido diz se o anexo é um dos que o app estima.
func (a Anexo) Valido() bool { return a == AnexoIII || a == AnexoV }

// TetoSimples é o limite de receita bruta (RBT12) do Simples Nacional.
const TetoSimples dps.Centavos = 4_800_000_00

// ISSMEI é a parcela fixa de ISS do MEI prestador de serviço.
const ISSMEI dps.Centavos = 5_00

// Aviso que acompanha toda estimativa de ME/EPP.
const Aviso = "Estimativa a partir das notas emitidas pelo Notefy: confira o valor no PGDAS-D (portal do Simples Nacional) antes de gerar a guia."

// AvisoMEI acompanha o DAS do MEI.
const AvisoMEI = "Estimativa: confira o valor no PGMEI (portal do Simples Nacional) antes de gerar a guia."

// faixa de receita bruta em 12 meses: até "ate" (inclusive), alíquota nominal e parcela a deduzir.
type faixa struct {
	ate     dps.Centavos
	nominal dps.Percentual
	deduzir dps.Centavos
}

// Tabelas dos Anexos III e V (LC 123/2006, com a redação da LC 155/2016).
var tabelas = map[Anexo][6]faixa{
	AnexoIII: {
		{180_000_00, 6_00, 0},
		{360_000_00, 11_20, 9_360_00},
		{720_000_00, 13_50, 17_640_00},
		{1_800_000_00, 16_00, 35_640_00},
		{3_600_000_00, 21_00, 125_640_00},
		{4_800_000_00, 33_00, 648_000_00},
	},
	AnexoV: {
		{180_000_00, 15_50, 0},
		{360_000_00, 18_00, 4_500_00},
		{720_000_00, 19_50, 9_900_00},
		{1_800_000_00, 20_50, 17_100_00},
		{3_600_000_00, 23_00, 62_100_00},
		{4_800_000_00, 30_50, 540_000_00},
	},
}

// salarioMinimo nacional de cada ano (base do INSS do MEI: 5%).
var salarioMinimo = map[int]dps.Centavos{
	2025: 1_518_00,
	2026: 1_621_00,
}

// Resultado da estimativa, com os números usados e as observações em texto.
type Resultado struct {
	// MEI: DAS fixo (não depende do faturamento).
	MEI bool
	// Valor do DAS do mês (zero quando AcimaDoTeto).
	Valor dps.Centavos

	// Só ME/EPP.
	Anexo           Anexo
	Faixa           int // 1 a 6; 0 quando AcimaDoTeto ou MEI
	AliquotaNominal dps.Percentual
	ParcelaDeduzir  dps.Centavos
	AliquotaEfetiva dps.Percentual // arredondada para mostrar; a conta usa a exata
	RBT12           dps.Centavos   // arredondado para mostrar; a conta usa o exato
	// RBT12Proporcional: início de atividade (menos de 12 meses anteriores).
	RBT12Proporcional bool
	ReceitaMes        dps.Centavos
	// AcimaDoTeto: o RBT12 passou de TetoSimples; o DAS não é estimado.
	AcimaDoTeto bool

	// Só MEI: o ano do salário mínimo usado (pode ser outro, se o pedido não está na tabela).
	AnoSalario int

	Observacoes []string
}

// MEI devolve o DAS mensal do MEI prestador de serviço no ano: 5% do
// salário mínimo (INSS) + R$ 5,00 de ISS. Ano fora da tabela usa o ano
// conhecido mais próximo e avisa.
func MEI(ano int) Resultado {
	usado := anoConhecido(ano)
	sm := salarioMinimo[usado]
	inss := dps.Centavos(formato.DividirArredondado(int64(sm)*5, 100))
	r := Resultado{MEI: true, Valor: inss + ISSMEI, AnoSalario: usado}
	r.Observacoes = append(r.Observacoes,
		fmt.Sprintf("DAS fixo do MEI prestador de serviço: 5%% do salário mínimo de %d (%s) = %s de INSS + %s de ISS.",
			usado, formato.Reais(int64(sm)), formato.Reais(int64(inss)), formato.Reais(int64(ISSMEI))),
		"O valor do MEI não depende do faturamento do mês.")
	if usado != ano {
		r.Observacoes = append(r.Observacoes, fmt.Sprintf("Valor do salário mínimo de %d — confira o de %d.", usado, ano))
	}
	return r
}

// anoConhecido: o próprio ano, se estiver na tabela; senão o mais próximo.
func anoConhecido(ano int) int {
	melhor, distancia := 0, -1
	for a := range salarioMinimo {
		d := a - ano
		if d < 0 {
			d = -d
		}
		if distancia < 0 || d < distancia || (d == distancia && a > melhor) {
			melhor, distancia = a, d
		}
	}
	return melhor
}

// Entrada da estimativa de ME/EPP.
type Entrada struct {
	Anexo Anexo
	// ReceitaMes: receita do mês de apuração.
	ReceitaMes dps.Centavos
	// Anteriores: receita de cada mês anterior ao de apuração, do mais antigo
	// ao mais recente, desde o início da atividade (no máximo os 12 últimos
	// contam). Com menos de 12, é início de atividade: o RBT12 é proporcional
	// (média dos meses anteriores × 12); sem nenhum, receita do mês × 12.
	Anteriores []dps.Centavos
}

// Simples estima o DAS de ME/EPP: alíquota efetiva = (RBT12 × nominal −
// parcela a deduzir) ÷ RBT12; DAS = receita do mês × alíquota efetiva.
func Simples(e Entrada) Resultado {
	if !e.Anexo.Valido() {
		e.Anexo = AnexoIII
	}
	anteriores := e.Anteriores
	if len(anteriores) > 12 {
		anteriores = anteriores[len(anteriores)-12:]
	}
	var soma int64
	for _, v := range anteriores {
		soma += int64(v)
	}
	// RBT12 exato = num ÷ den (no início de atividade, a média pode não ser inteira).
	num, den := big.NewInt(soma), big.NewInt(1)
	n := len(anteriores)
	switch {
	case n == 0:
		num = big.NewInt(int64(e.ReceitaMes) * 12)
	case n < 12:
		num = big.NewInt(soma * 12)
		den = big.NewInt(int64(n))
	}

	r := Resultado{Anexo: e.Anexo, ReceitaMes: e.ReceitaMes, RBT12Proporcional: n < 12,
		RBT12: dps.Centavos(arredondar(num, den).Int64())}
	switch {
	case n == 0:
		r.Observacoes = append(r.Observacoes, fmt.Sprintf(
			"Primeiro mês de atividade: RBT12 = receita do mês × 12 = %s.", formato.Reais(int64(r.RBT12))))
	case n == 1:
		r.Observacoes = append(r.Observacoes, fmt.Sprintf(
			"Início de atividade: RBT12 proporcional = receita do único mês anterior (%s) × 12 = %s.",
			formato.Reais(soma), formato.Reais(int64(r.RBT12))))
	case n < 12:
		r.Observacoes = append(r.Observacoes, fmt.Sprintf(
			"Início de atividade: RBT12 proporcional = média dos %d meses anteriores (%s no total) × 12 = %s.",
			n, formato.Reais(soma), formato.Reais(int64(r.RBT12))))
	default:
		r.Observacoes = append(r.Observacoes, fmt.Sprintf(
			"RBT12 (receita dos 12 meses anteriores ao mês de apuração): %s.", formato.Reais(int64(r.RBT12))))
	}

	tabela := tabelas[e.Anexo]
	escolhida := -1
	for i, f := range tabela {
		limite := new(big.Int).Mul(big.NewInt(int64(f.ate)), den)
		if num.Cmp(limite) <= 0 {
			escolhida = i
			break
		}
	}
	if escolhida < 0 {
		r.AcimaDoTeto = true
		r.Observacoes = append(r.Observacoes, fmt.Sprintf(
			"A receita dos 12 meses (%s) passou do limite do Simples Nacional (%s): o DAS não é estimado. Confira o desenquadramento com o cliente.",
			formato.Reais(int64(r.RBT12)), formato.Reais(int64(TetoSimples))))
		return r
	}
	f := tabela[escolhida]
	r.Faixa, r.AliquotaNominal, r.ParcelaDeduzir = escolhida+1, f.nominal, f.deduzir

	// Em centésimos de ponto percentual (6,00% = 600):
	// efetiva = (RBT12 × nominal − deduzir × 10000) ÷ RBT12
	//         = (num × nominal − deduzir × 10000 × den) ÷ num.
	// Com RBT12 zero (sem receita), vale a nominal (a 1ª faixa não deduz nada).
	efNum := new(big.Int).Mul(num, big.NewInt(int64(f.nominal)))
	efNum.Sub(efNum, new(big.Int).Mul(big.NewInt(int64(f.deduzir)*10000), den))
	efDen := new(big.Int).Set(num)
	if num.Sign() == 0 {
		efNum, efDen = big.NewInt(int64(f.nominal)), big.NewInt(1)
	}
	r.AliquotaEfetiva = dps.Percentual(arredondar(efNum, efDen).Int64())
	// DAS = receita × efetiva ÷ 10000 (um único arredondamento, aqui).
	valor := new(big.Int).Mul(big.NewInt(int64(e.ReceitaMes)), efNum)
	r.Valor = dps.Centavos(arredondar(valor, new(big.Int).Mul(efDen, big.NewInt(10000))).Int64())

	r.Observacoes = append(r.Observacoes, fmt.Sprintf(
		"Anexo %s, %s: alíquota nominal %s%% e parcela a deduzir %s.",
		e.Anexo, NomeFaixa(e.Anexo, r.Faixa), formato.Decimal(int64(f.nominal)), formato.Reais(int64(f.deduzir))))
	r.Observacoes = append(r.Observacoes, fmt.Sprintf(
		"Alíquota efetiva = (RBT12 × %s%% − %s) ÷ RBT12 ≈ %s%%; DAS = receita do mês (%s) × alíquota efetiva.",
		formato.Decimal(int64(f.nominal)), formato.Reais(int64(f.deduzir)), formato.Decimal(int64(r.AliquotaEfetiva)),
		formato.Reais(int64(e.ReceitaMes))))
	return r
}

// NomeFaixa descreve a faixa ("2ª faixa (de R$ 180.000,01 até R$ 360.000,00)").
func NomeFaixa(a Anexo, n int) string {
	tabela, ok := tabelas[a]
	if !ok || n < 1 || n > len(tabela) {
		return ""
	}
	ate := formato.Reais(int64(tabela[n-1].ate))
	if n == 1 {
		return fmt.Sprintf("1ª faixa (até %s)", ate)
	}
	return fmt.Sprintf("%dª faixa (de %s até %s)", n, formato.Reais(int64(tabela[n-2].ate)+1), ate)
}

// arredondar divide a÷b (b > 0) para o inteiro mais próximo, meio para cima.
func arredondar(a, b *big.Int) *big.Int {
	if b.Sign() == 0 {
		return big.NewInt(0)
	}
	dobro := new(big.Int).Mul(a, big.NewInt(2))
	dobro.Add(dobro, b)
	q := new(big.Int).Mul(b, big.NewInt(2))
	// Div do math/big arredonda para baixo (euclidiana com divisor positivo).
	return new(big.Int).Div(dobro, q)
}
