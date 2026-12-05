package resumo

import (
	"fmt"
	"html"
	"strings"
)

// Marcadores dos blocos que, na versão HTML, viram tabela e lista. O modelo
// é o mesmo do texto: os campos {tabela} e {pendencias} recebem o marcador e
// o resto do texto vira parágrafos.
const (
	MarcaTabela     = "\x00tabela\x00"
	MarcaPendencias = "\x00pendencias\x00"
)

// SemTomador é o que aparece no lugar do tomador quando a nota saiu sem CPF/CNPJ.
const SemTomador = "Consumidor não identificado"

// Cabecalho do e-mail HTML.
type Cabecalho struct {
	Titulo    string // ex.: "Notas emitidas"
	Subtitulo string // ex.: "CLINICA MENDES LTDA · competência novembro/2026"
	Total     string // ex.: "R$ 7.095,00" (vazio = sem destaque)
	Detalhe   string // ex.: "22 notas"
	Rodape    string // nome do escritório
	Teste     bool   // notas sem valor fiscal
}

// HTML monta o e-mail em HTML a partir do corpo já preenchido (com os
// marcadores) e dos blocos. Estilos inline e tabela de layout: é o que os
// programas de e-mail (Gmail, Outlook, Apple Mail) mostram igual.
func HTML(cab Cabecalho, corpo string, linhas []LinhaNota, total string, pend []Pendencia) string {
	var b strings.Builder
	b.WriteString(`<!DOCTYPE html><html lang="pt-BR"><head><meta charset="utf-8">` +
		`<meta name="viewport" content="width=device-width, initial-scale=1"><title>` + html.EscapeString(cab.Titulo) + `</title></head>` +
		`<body style="margin:0;padding:0;background:#f4f5f7;">` +
		`<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="background:#f4f5f7;padding:24px 12px;">` +
		`<tr><td align="center">` +
		`<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="max-width:640px;background:#ffffff;border:1px solid #e4e7eb;border-radius:8px;` +
		`font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,Helvetica,Arial,sans-serif;color:#1f2933;font-size:15px;line-height:1.5;">`)
	if cab.Teste {
		b.WriteString(`<tr><td style="background:#fff4e5;color:#8a4b00;padding:10px 28px;font-size:13px;border-radius:8px 8px 0 0;">` +
			`<strong>Teste:</strong> estas notas foram emitidas no ambiente de testes e não têm valor fiscal.</td></tr>`)
	}
	b.WriteString(`<tr><td style="padding:24px 28px 8px 28px;">`)
	fmt.Fprintf(&b, `<div style="font-size:20px;font-weight:600;color:#111827;">%s</div>`, html.EscapeString(cab.Titulo))
	if cab.Subtitulo != "" {
		fmt.Fprintf(&b, `<div style="font-size:14px;color:#52606d;margin-top:2px;">%s</div>`, html.EscapeString(cab.Subtitulo))
	}
	if cab.Total != "" {
		fmt.Fprintf(&b, `<div style="margin-top:16px;padding:14px 16px;background:#f0f7f4;border-radius:6px;">`+
			`<span style="font-size:13px;color:#52606d;">Total</span><br>`+
			`<span style="font-size:22px;font-weight:600;color:#0b6e4f;">%s</span>`, html.EscapeString(cab.Total))
		if cab.Detalhe != "" {
			fmt.Fprintf(&b, `<span style="font-size:14px;color:#52606d;"> &nbsp;·&nbsp; %s</span>`, html.EscapeString(cab.Detalhe))
		}
		b.WriteString(`</div>`)
	}
	b.WriteString(`</td></tr><tr><td style="padding:8px 28px 24px 28px;">`)

	for _, par := range strings.Split(strings.TrimSpace(corpo), "\n\n") {
		par = strings.TrimSpace(par)
		switch {
		case par == "":
		case strings.Contains(par, MarcaTabela) || strings.Contains(par, MarcaPendencias):
			for _, pedaco := range dividirMarcas(par) {
				switch pedaco {
				case MarcaTabela:
					b.WriteString(TabelaHTML(linhas, total))
				case MarcaPendencias:
					b.WriteString(PendenciasHTML(pend))
				default:
					paragrafo(&b, pedaco)
				}
			}
		default:
			paragrafo(&b, par)
		}
	}
	b.WriteString(`</td></tr>`)
	if cab.Rodape != "" {
		fmt.Fprintf(&b, `<tr><td style="padding:16px 28px;border-top:1px solid #e4e7eb;font-size:13px;color:#7b8794;">%s</td></tr>`,
			html.EscapeString(cab.Rodape))
	}
	b.WriteString(`</table></td></tr></table></body></html>`)
	return b.String()
}

// dividirMarcas separa o texto em pedaços, mantendo os marcadores sozinhos.
func dividirMarcas(s string) []string {
	var out []string
	for s != "" {
		i := strings.Index(s, "\x00")
		if i < 0 {
			out = append(out, strings.TrimSpace(s))
			break
		}
		if t := strings.TrimSpace(s[:i]); t != "" {
			out = append(out, t)
		}
		j := strings.Index(s[i+1:], "\x00")
		if j < 0 {
			out = append(out, strings.TrimSpace(s[i:]))
			break
		}
		out = append(out, s[i:i+j+2])
		s = s[i+j+2:]
	}
	return out
}

func paragrafo(b *strings.Builder, s string) {
	s = strings.TrimSpace(s)
	if s == "" {
		return
	}
	linhas := strings.Split(s, "\n")
	for i := range linhas {
		linhas[i] = html.EscapeString(strings.TrimSpace(linhas[i]))
	}
	fmt.Fprintf(b, `<p style="margin:0 0 14px 0;">%s</p>`, strings.Join(linhas, "<br>"))
}

// TabelaHTML escreve as notas numa tabela com cabeçalho, linhas alternadas e
// o total no rodapé.
func TabelaHTML(linhas []LinhaNota, total string) string {
	if len(linhas) == 0 {
		return ""
	}
	th := `style="text-align:%s;padding:8px 10px;font-size:12px;font-weight:600;color:#52606d;text-transform:uppercase;letter-spacing:.03em;border-bottom:2px solid #e4e7eb;"`
	var b strings.Builder
	b.WriteString(`<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="border-collapse:collapse;margin:4px 0 18px 0;font-size:14px;">`)
	fmt.Fprintf(&b, `<tr><th `+th+`>Nº</th><th `+th+`>Data</th><th `+th+`>Cliente final</th><th `+th+`>Serviço</th><th `+th+`>Valor</th></tr>`,
		"left", "left", "left", "left", "right")
	for i, l := range linhas {
		fundo := "#ffffff"
		if i%2 == 1 {
			fundo = "#f8f9fb"
		}
		tomador := html.EscapeString(l.Tomador)
		if l.Tomador == "" || l.Tomador == SemTomador {
			tomador = `<span style="color:#7b8794;font-style:italic;">` + SemTomador + `</span>`
		}
		td := `style="padding:8px 10px;border-bottom:1px solid #eef0f3;background:` + fundo + `;`
		fmt.Fprintf(&b, `<tr><td %swhite-space:nowrap;color:#52606d;">%s</td><td %swhite-space:nowrap;">%s</td><td %s">%s</td>`+
			`<td %s">%s</td><td %stext-align:right;white-space:nowrap;font-variant-numeric:tabular-nums;">%s</td></tr>`,
			td, html.EscapeString(l.Numero), td, html.EscapeString(l.Data), td, tomador, td, html.EscapeString(l.Servico),
			td, html.EscapeString(l.Valor))
	}
	if total != "" {
		fmt.Fprintf(&b, `<tr><td colspan="4" style="padding:10px;font-weight:600;border-top:2px solid #e4e7eb;">Total</td>`+
			`<td style="padding:10px;text-align:right;font-weight:600;white-space:nowrap;border-top:2px solid #e4e7eb;">%s</td></tr>`,
			html.EscapeString(total))
	}
	b.WriteString(`</table>`)
	return b.String()
}

// PendenciasHTML lista as notas que não foram emitidas, em destaque.
func PendenciasHTML(l []Pendencia) string {
	if len(l) == 0 {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, `<div style="margin:4px 0 18px 0;padding:12px 16px;background:#fff4e5;border-radius:6px;">`+
		`<div style="font-weight:600;color:#8a4b00;margin-bottom:6px;">Notas que ainda não foram emitidas (%d)</div><ul style="margin:0;padding-left:18px;">`, len(l))
	for _, p := range l {
		t := p.Tomador
		if t == "" {
			t = "sem tomador"
		}
		fmt.Fprintf(&b, `<li>%s · %s — %s</li>`, html.EscapeString(p.Valor), html.EscapeString(t), html.EscapeString(p.Motivo))
	}
	b.WriteString(`</ul></div>`)
	return b.String()
}
