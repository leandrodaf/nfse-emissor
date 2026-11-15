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

// LerCentesimos lê "85", "85,5", "85,50", "85.50" ou "R$ 85,00" como inteiro
// em centésimos (8550). Não aceita separador de milhar, para não haver
// ambiguidade entre "1.200" (mil e duzentos) e "1,200".
func LerCentesimos(s string) (int64, error) {
	s = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(s), "R$"))
	s = strings.TrimSuffix(s, "%")
	s = strings.TrimSpace(strings.ReplaceAll(s, ",", "."))
	inteiro, frac, temFrac := strings.Cut(s, ".")
	if inteiro == "" || strings.Contains(frac, ".") || len(frac) > 2 || (temFrac && frac == "") {
		return 0, fmt.Errorf("valor inválido %q (use 85,00, sem separador de milhar)", s)
	}
	for len(frac) < 2 {
		frac += "0"
	}
	n, err := strconv.ParseInt(inteiro+frac, 10, 64)
	if err != nil || n < 0 {
		return 0, fmt.Errorf("valor inválido %q", s)
	}
	return n, nil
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
