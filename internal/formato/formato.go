// Package formato converte valores entre o jeito brasileiro de escrever
// ("1.234,56", "11.222.333/0001-81", "15/11/2026") e os tipos do app.
// A tela nunca formata nem interpreta: manda e recebe texto daqui.
package formato

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// LerCentesimos lê um valor escrito do jeito brasileiro e devolve inteiro em
// centésimos (centavos ou centésimos de ponto percentual). Nunca passa por
// ponto flutuante. Aceita "85", "85,5", "85,50", "R$ 1.234,56", "6,00%" e
// "1.200" (mil e duzentos). Como nunca há mais de 2 casas decimais, o ponto
// só é separador de milhar quando vem seguido de grupos de 3 dígitos; "85.50"
// (2 casas) é decimal. Formas ambíguas ("1,234.56", "0.500", "12.34,56") são
// recusadas em vez de adivinhadas.
func LerCentesimos(s string) (int64, error) {
	orig := s
	s = strings.NewReplacer(" ", "", "\u00a0", "", "\t", "").Replace(s)
	s = strings.TrimSuffix(strings.TrimPrefix(s, "R$"), "%")
	invalido := func(motivo string) (int64, error) {
		return 0, fmt.Errorf("valor inválido %q: %s (exemplo: 1.234,56)", strings.TrimSpace(orig), motivo)
	}
	if s == "" {
		return invalido("vazio")
	}
	if strings.HasPrefix(s, "-") {
		return invalido("não pode ser negativo")
	}
	var inteiro, frac string
	temVirgula := false
	switch virgulas, pontos := strings.Count(s, ","), strings.Count(s, "."); {
	case virgulas > 1:
		return invalido("mais de uma vírgula")
	case virgulas == 1:
		temVirgula = true
		inteiro, frac, _ = strings.Cut(s, ",")
		if strings.Contains(frac, ".") {
			return invalido("ponto depois da vírgula")
		}
		if pontos > 0 {
			sem, ok := semMilhar(inteiro)
			if !ok {
				return invalido("separador de milhar fora do lugar")
			}
			inteiro = sem
		}
	case pontos == 1:
		a, b, _ := strings.Cut(s, ".")
		switch {
		case len(b) == 3:
			sem, ok := semMilhar(s)
			if !ok {
				return invalido("ambíguo")
			}
			inteiro = sem
		case len(b) == 1 || len(b) == 2:
			inteiro, frac, temVirgula = a, b, true
		default:
			return invalido("mais de 2 casas decimais")
		}
	case pontos > 1:
		sem, ok := semMilhar(s)
		if !ok {
			return invalido("separador de milhar fora do lugar")
		}
		inteiro = sem
	default:
		inteiro = s
	}
	if inteiro == "" || !soDigitos(inteiro) || !soDigitos(frac) {
		return invalido("use só números")
	}
	if temVirgula && frac == "" {
		return invalido("faltam os centavos depois da vírgula")
	}
	if len(frac) > 2 {
		return invalido("mais de 2 casas decimais")
	}
	inteiro = strings.TrimLeft(inteiro, "0")
	if len(inteiro) > 13 {
		return invalido("grande demais")
	}
	for len(frac) < 2 {
		frac += "0"
	}
	n, err := strconv.ParseInt(inteiro+frac, 10, 64)
	if err != nil {
		return invalido("use só números")
	}
	return n, nil
}

// semMilhar tira os pontos de milhar ("1.234.567" → "1234567") conferindo
// os grupos: o primeiro com 1 a 3 dígitos (sem zero à esquerda) e os demais
// com exatamente 3.
func semMilhar(s string) (string, bool) {
	grupos := strings.Split(s, ".")
	if len(grupos[0]) < 1 || len(grupos[0]) > 3 || grupos[0][0] == '0' {
		return "", false
	}
	for _, g := range grupos[1:] {
		if len(g) != 3 {
			return "", false
		}
	}
	return strings.Join(grupos, ""), true
}

func soDigitos(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// DividirArredondado divide inteiros arredondando para o mais próximo (meio
// para cima), sem ponto flutuante: média de centavos, valor por nota etc.
func DividirArredondado(a, b int64) int64 {
	if b == 0 {
		return 0
	}
	if (a < 0) != (b < 0) {
		return -DividirArredondado(-a, b)
	}
	if b < 0 {
		a, b = -a, -b
	}
	return (a + b/2) / b
}

// Decimal escreve centésimos com vírgula: 8550 → "85,50".
func Decimal(centesimos int64) string {
	sinal := ""
	if centesimos < 0 {
		sinal, centesimos = "-", -centesimos
	}
	return fmt.Sprintf("%s%d,%02d", sinal, centesimos/100, centesimos%100)
}

// Reais escreve centavos como dinheiro: 123456 → "R$ 1.234,56".
func Reais(centavos int64) string {
	sinal := ""
	if centavos < 0 {
		sinal, centavos = "-", -centavos
	}
	inteiro := strconv.FormatInt(centavos/100, 10)
	var b strings.Builder
	for i, r := range inteiro {
		if i > 0 && (len(inteiro)-i)%3 == 0 {
			b.WriteByte('.')
		}
		b.WriteRune(r)
	}
	return fmt.Sprintf("%sR$ %s,%02d", sinal, b.String(), centavos%100)
}

// CNPJ formata 14 caracteres como 11.222.333/0001-81 (outros tamanhos voltam como vieram).
func CNPJ(c string) string {
	if len(c) != 14 {
		return c
	}
	return c[:2] + "." + c[2:5] + "." + c[5:8] + "/" + c[8:12] + "-" + c[12:]
}

// Data no formato dd/mm/aaaa, no fuso de Brasília; data zero vira "—".
func Data(t time.Time) string {
	if t.IsZero() {
		return "—"
	}
	return t.In(time.FixedZone("BRT", -3*60*60)).Format("02/01/2006")
}
