// Package resumo escreve os e-mails para o dono da empresa (spec, "E-mails
// para o dono da empresa"): modelos editáveis com campos como {cliente},
// {mes} e {total}, e a tabela das notas em texto.
package resumo

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// Tipos de e-mail.
const (
	Lote       = "lote"       // a cada lote emitido
	Diario     = "diario"     // uma vez por dia
	Fechamento = "fechamento" // no fechamento do mês
)

// Modelo de e-mail (assunto e corpo com campos).
type Modelo struct {
	Assunto string `json:"assunto"`
	Corpo   string `json:"corpo"`
}

// Padrao devolve o modelo de fábrica de cada tipo.
func Padrao(tipo string) Modelo {
	switch tipo {
	case Fechamento:
		return Modelo{
			Assunto: "Fechamento de {mes} — {cliente}",
			Corpo: "Olá,\n\n" +
				"Segue o fechamento de {mes} de {cliente}.\n\n" +
				"Faturamento do mês: {total} ({quantidade}; {canceladas})\n" +
				"Acumulado do ano: {acumulado}\n" +
				"{das}\n\n" +
				"Honorário do escritório: {honorario}\n{demonstrativo}\n" +
				"{pix}\n" +
				"O demonstrativo e a planilha das notas vão em anexo.\n\n" +
				"{escritorio}\n",
		}
	case Diario:
		return Modelo{
			Assunto: "Notas emitidas — {cliente} — {dia} ({quantidade}, {total})",
			Corpo: "Olá,\n\n" +
				"Estas são as notas emitidas para {cliente} em {dia}: {quantidade}, total {total}.\n\n" +
				"{tabela}\n{pendencias}\n" +
				"Qualquer dúvida, é só responder este e-mail.\n\n{escritorio}\n",
		}
	default:
		return Modelo{
			Assunto: "Notas emitidas — {cliente} — {mes} ({quantidade}, {total})",
			Corpo: "Olá,\n\n" +
				"Estas são as notas emitidas para {cliente}, competência {mes}: {quantidade}, total {total}.\n\n" +
				"{tabela}\n{pendencias}\n" +
				"Qualquer dúvida, é só responder este e-mail.\n\n{escritorio}\n",
		}
	}
}

// Campos que cada tipo aceita (para conferir o modelo editado). {quantidade}
// e {canceladas} já vêm com a palavra no singular ou plural ("1 nota", "30 notas").
// {das} (fechamento) é a estimativa do DAS do mês, já com o aviso de que é
// estimativa ("DAS estimado: R$ 600,00 (alíquota efetiva 6,00%) — estimativa,
// confira no PGDAS-D"; para MEI, "DAS do MEI: R$ 86,05").
func Campos(tipo string) []string {
	comuns := []string{"cliente", "mes", "quantidade", "total", "escritorio"}
	switch tipo {
	case Fechamento:
		return append(comuns, "canceladas", "acumulado", "das", "honorario", "demonstrativo", "pix")
	case Diario:
		return append(comuns, "dia", "tabela", "pendencias")
	default:
		return append(comuns, "tabela", "pendencias")
	}
}

var reCampo = regexp.MustCompile(`\{([a-z]+)\}`)

// Conferir devolve os campos do modelo que o tipo não conhece.
func Conferir(tipo string, m Modelo) []string {
	validos := Campos(tipo)
	var ruins []string
	for _, x := range reCampo.FindAllStringSubmatch(m.Assunto+"\n"+m.Corpo, -1) {
		if !slices.Contains(validos, x[1]) && !slices.Contains(ruins, x[1]) {
			ruins = append(ruins, x[1])
		}
	}
	return ruins
}

// Preencher troca os campos pelos valores. Campo sem valor fica vazio.
func Preencher(modelo string, valores map[string]string) string {
	s := reCampo.ReplaceAllStringFunc(modelo, func(c string) string {
		return valores[c[1:len(c)-1]]
	})
	// Linhas que ficaram vazias em sequência viram uma só.
	for strings.Contains(s, "\n\n\n") {
		s = strings.ReplaceAll(s, "\n\n\n", "\n\n")
	}
	return s
}

// LinhaNota é uma nota na tabela do e-mail.
type LinhaNota struct {
	Numero  string
	Data    string
	Tomador string
	Servico string
	Valor   string
}

// Tabela escreve as notas em colunas de largura fixa (texto puro).
func Tabela(linhas []LinhaNota) string {
	if len(linhas) == 0 {
		return ""
	}
	cab := LinhaNota{"Nº", "Data", "Cliente final", "Serviço", "Valor"}
	todas := append([]LinhaNota{cab}, linhas...)
	larg := [5]int{}
	for _, l := range todas {
		for i, c := range []string{l.Numero, l.Data, cortar(l.Tomador, 28), cortar(l.Servico, 20), l.Valor} {
			larg[i] = max(larg[i], utf8.RuneCountInString(c))
		}
	}
	var b strings.Builder
	for i, l := range todas {
		cols := []string{l.Numero, l.Data, cortar(l.Tomador, 28), cortar(l.Servico, 20), l.Valor}
		for j, c := range cols {
			pad := strings.Repeat(" ", larg[j]-utf8.RuneCountInString(c))
			if j == 0 || j == 4 {
				b.WriteString(pad + c) // números à direita
			} else {
				b.WriteString(c + pad)
			}
			if j < 4 {
				b.WriteString("  ")
			}
		}
		b.WriteString("\n")
		if i == 0 {
			total := larg[0] + larg[1] + larg[2] + larg[3] + larg[4] + 8
			b.WriteString(strings.Repeat("-", total) + "\n")
		}
	}
	return b.String()
}

// Pendencia é uma nota do lote que não foi emitida.
type Pendencia struct {
	Valor   string
	Tomador string
	Motivo  string
}

// Pendencias escreve as notas não emitidas, à parte, com o motivo.
func Pendencias(l []Pendencia) string {
	if len(l) == 0 {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Notas que ainda não foram emitidas (%d):\n", len(l))
	for _, p := range l {
		t := p.Tomador
		if t == "" {
			t = "sem tomador"
		}
		fmt.Fprintf(&b, "- %s · %s — %s\n", p.Valor, t, p.Motivo)
	}
	return b.String()
}

func cortar(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return strings.TrimRight(string(r[:n-1]), " ") + "…"
}
