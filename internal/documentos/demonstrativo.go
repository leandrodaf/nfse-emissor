package documentos

import (
	"bytes"
	"fmt"

	"github.com/go-pdf/fpdf"
)

// Demonstrativo do honorário de um cliente num mês, com os textos já prontos.
type Demonstrativo struct {
	Cliente string
	CNPJ    string
	Mes     string // "outubro/2026"
	// Previa: o mês ainda não foi fechado (os números podem mudar).
	Previa bool
	Status string
	Plano  []string
	Linhas []LinhaDemonstrativo
	Total  string
	Notas  []NotaDemonstrativo
	Notas2 string // resumo das notas (ex.: "32 notas · 30 contam")
	Obs    []string
}

// LinhaDemonstrativo é uma linha do cálculo.
type LinhaDemonstrativo struct{ Descricao, Valor string }

// NotaDemonstrativo é uma nota listada no demonstrativo.
type NotaDemonstrativo struct{ Numero, Emitida, Tomador, Valor, Situacao, Conta string }

// DemonstrativoPDF gera o PDF (A4) do demonstrativo do honorário.
func DemonstrativoPDF(d Demonstrativo) ([]byte, error) {
	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.SetMargins(15, 15, 15)
	pdf.SetAutoPageBreak(true, 15)
	pdf.SetTitle("Demonstrativo de honorário "+d.Mes, true)
	pdf.SetCreator("nfse-emissor", true)
	tr := pdf.UnicodeTranslatorFromDescriptor("")
	pdf.SetFooterFunc(func() {
		pdf.SetY(-12)
		pdf.SetFont("Helvetica", "", 7)
		pdf.SetTextColor(120, 120, 120)
		pdf.CellFormat(0, 4, tr(fmt.Sprintf("%s · %s · página %d", d.Cliente, d.Mes, pdf.PageNo())), "", 0, "R", false, 0, "")
	})
	pdf.AddPage()

	pdf.SetFont("Helvetica", "B", 14)
	pdf.CellFormat(180, 8, tr("Demonstrativo de honorário — "+d.Mes), "", 1, "L", false, 0, "")
	pdf.SetFont("Helvetica", "", 10)
	pdf.CellFormat(180, 5, tr(d.Cliente+" · CNPJ "+d.CNPJ), "", 1, "L", false, 0, "")
	pdf.SetFont("Helvetica", "", 8)
	pdf.SetTextColor(90, 90, 90)
	situacao := "Mês fechado · " + d.Status
	if d.Previa {
		situacao = "Prévia: o mês ainda não foi fechado e os números podem mudar"
	}
	pdf.CellFormat(180, 5, tr(situacao), "", 1, "L", false, 0, "")
	pdf.SetTextColor(0, 0, 0)

	secao := func(t string) {
		pdf.Ln(3)
		pdf.SetFillColor(235, 235, 235)
		pdf.SetFont("Helvetica", "B", 9)
		pdf.CellFormat(180, 6, tr(t), "", 1, "L", true, 0, "")
		pdf.SetFont("Helvetica", "", 9)
	}

	secao("Plano")
	for _, l := range d.Plano {
		pdf.CellFormat(180, 5, tr(l), "", 1, "L", false, 0, "")
	}

	secao("Cálculo")
	for _, l := range d.Linhas {
		pdf.CellFormat(140, 6, tr(l.Descricao), "B", 0, "L", false, 0, "")
		pdf.CellFormat(40, 6, tr(l.Valor), "B", 1, "R", false, 0, "")
	}
	pdf.SetFont("Helvetica", "B", 11)
	pdf.CellFormat(140, 8, tr("Honorário do mês"), "", 0, "L", false, 0, "")
	pdf.CellFormat(40, 8, tr(d.Total), "", 1, "R", false, 0, "")

	secao("Notas do mês" + sufixo(d.Notas2))
	if len(d.Notas) == 0 {
		pdf.CellFormat(180, 6, tr("Nenhuma nota emitida no mês."), "", 1, "L", false, 0, "")
	} else {
		larg := []float64{18, 32, 66, 26, 24, 14}
		cab := []string{"Nº", "Emitida em", "Tomador", "Valor", "Situação", "Conta"}
		pdf.SetFont("Helvetica", "B", 8)
		for i, c := range cab {
			alin := "L"
			if i == 3 {
				alin = "R"
			}
			pdf.CellFormat(larg[i], 6, tr(c), "B", 0, alin, false, 0, "")
		}
		pdf.Ln(-1)
		pdf.SetFont("Helvetica", "", 8)
		for _, n := range d.Notas {
			cols := []string{n.Numero, n.Emitida, cortar(n.Tomador, 40), n.Valor, n.Situacao, n.Conta}
			for i, c := range cols {
				alin := "L"
				if i == 3 {
					alin = "R"
				}
				pdf.CellFormat(larg[i], 5, tr(c), "", 0, alin, false, 0, "")
			}
			pdf.Ln(-1)
		}
	}

	if len(d.Obs) > 0 {
		pdf.Ln(3)
		pdf.SetFont("Helvetica", "", 7)
		pdf.SetTextColor(90, 90, 90)
		for _, o := range d.Obs {
			pdf.MultiCell(180, 3.5, tr(o), "", "L", false)
		}
		pdf.SetTextColor(0, 0, 0)
	}

	if d.Previa {
		pdf.SetFont("Helvetica", "B", 60)
		pdf.SetTextColor(200, 160, 40)
		pdf.SetAlpha(0.2, "Normal")
		pdf.TransformBegin()
		pdf.TransformRotate(35, 105, 160)
		pdf.Text(55, 175, tr("PRÉVIA"))
		pdf.TransformEnd()
		pdf.SetAlpha(1, "Normal")
	}

	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		return nil, fmt.Errorf("gerar PDF: %w", err)
	}
	return buf.Bytes(), nil
}

func sufixo(s string) string {
	if s == "" {
		return ""
	}
	return " (" + s + ")"
}

func cortar(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}
