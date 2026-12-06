package documento

import (
	"regexp"
	"strings"
)

// Máscaras para relatórios: o dado aparece reconhecível ("529.***.***-25",
// "m***@exemplo.com") sem ficar inteiro. CNPJ é de empresa e é público, então
// nunca é mascarado.

// MascararCPF mascara um CPF (com ou sem pontuação) como "529.***.***-25".
// Qualquer outra coisa (CNPJ, vazio, texto) volta sem mudança.
func MascararCPF(s string) string {
	c := Limpar(s)
	if len(c) != 11 || strings.ContainsFunc(c, func(r rune) bool { return r < '0' || r > '9' }) {
		return s
	}
	return c[:3] + ".***.***-" + c[9:]
}

// cpfNoTexto: CPF formatado (000.000.000-00) solto num texto. O CNPJ
// formatado (00.000.000/0000-00) não casa por causa da barra.
var cpfNoTexto = regexp.MustCompile(`\d{3}\.\d{3}\.\d{3}-\d{2}`)

// MascararCPFsNoTexto mascara os CPFs formatados que aparecem num texto
// (ex.: "Maria Souza · 529.982.247-25").
func MascararCPFsNoTexto(s string) string {
	idx := cpfNoTexto.FindAllStringIndex(s, -1)
	if idx == nil {
		return s
	}
	var b strings.Builder
	ini := 0
	for _, m := range idx {
		// Colado em outro dígito ou ponto, é parte de outro número: fica.
		if (m[0] > 0 && (isDigito(s[m[0]-1]) || s[m[0]-1] == '.')) || (m[1] < len(s) && isDigito(s[m[1]])) {
			continue
		}
		b.WriteString(s[ini:m[0]])
		b.WriteString(MascararCPF(s[m[0]:m[1]]))
		ini = m[1]
	}
	b.WriteString(s[ini:])
	return b.String()
}

func isDigito(c byte) bool { return c >= '0' && c <= '9' }

// emailNoTexto: endereço de e-mail solto num texto.
var emailNoTexto = regexp.MustCompile(`([A-Za-z0-9._%+\-])[A-Za-z0-9._%+\-]*@([A-Za-z0-9.\-]+\.[A-Za-z]{2,})`)

// MascararEmail mascara cada e-mail do texto como "m***@exemplo.com"
// (aceita uma lista separada por vírgula).
func MascararEmail(s string) string {
	return emailNoTexto.ReplaceAllString(s, "$1***@$2")
}
