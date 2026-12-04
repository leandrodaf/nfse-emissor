// Package documentos gera os arquivos que a contadora entrega ou guarda:
// o PDF da nota (DANFSe, documento auxiliar), a planilha do mês e o ZIP de XMLs.
//
// O PDF é gerado no próprio app a partir dos dados da nota autorizada, porque
// há relatos de 404 no endereço de PDF do governo (spec). O documento fiscal
// é sempre o XML.
package documentos

import (
	"bytes"
	"fmt"
	"time"

	"github.com/go-pdf/fpdf"
	"github.com/skip2/go-qrcode"

	"github.com/leandrodaf/nfse-emissor/internal/dps"
	"github.com/leandrodaf/nfse-emissor/internal/formato"
)

// URLConsultaPublica é o endereço de consulta pública da NFS-e pela chave.
const URLConsultaPublica = "https://www.nfse.gov.br/ConsultaPublica/?tpc=1&chave="

// Nota com tudo o que vai no PDF.
type Nota struct {
	ChaveAcesso string
	NumeroDPS   int64
	Serie       int
	EmitidaEm   time.Time
	Competencia time.Time
	// SemValorFiscal: emitida na produção restrita (ou no simulador).
	SemValorFiscal bool
	Cancelada      bool
	// Substituida: cancelada por substituição (evento 105102); a marca é
	// "SUBSTITUÍDA". Só vale junto com Cancelada.
	Substituida bool
	// Previa: a nota como vai sair, antes de emitir (sem chave, sem número
	// definitivo, marca "PRÉVIA"). Não é documento fiscal.
	Previa bool
	// ISSRetido: o tomador (empresa) reteve o ISS, com a alíquota AliquotaISS.
	ISSRetido   bool
	AliquotaISS dps.Percentual

	PrestadorRazao     string
	PrestadorCNPJ      string
	PrestadorIM        string
	PrestadorMunicipio string
	Regime             string

	TomadorNome  string
	TomadorDoc   string
	TomadorEmail string

	CodigoTributacao string
	CodigoNBS        string
	Descricao        string
	Valor            dps.Centavos
}

// DANFSe gera o PDF (A4) da nota.
func DANFSe(n Nota) ([]byte, error) {
	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.SetMargins(15, 15, 15)
	pdf.SetAutoPageBreak(true, 15)
	pdf.SetTitle("DANFSe "+n.ChaveAcesso, true)
	pdf.SetCreator("nfse-emissor", true)
	pdf.AddPage()
	tr := pdf.UnicodeTranslatorFromDescriptor("") // UTF-8 → cp1252 das fontes padrão

	// Cabeçalho
	pdf.SetFont("Helvetica", "B", 14)
	pdf.CellFormat(130, 8, tr("DANFSe — Documento Auxiliar da NFS-e"), "", 1, "L", false, 0, "")
	pdf.SetFont("Helvetica", "", 8)
	pdf.CellFormat(130, 4, tr("Nota Fiscal de Serviço eletrônica — Sistema Nacional NFS-e"), "", 1, "L", false, 0, "")

	// QR code de consulta (a prévia ainda não tem chave)
	if n.Previa {
		pdf.SetFont("Helvetica", "B", 9)
		pdf.SetTextColor(200, 40, 40)
		pdf.CellFormat(130, 6, tr("PRÉVIA — ainda não é nota fiscal: confira e emita pelo app"), "", 1, "L", false, 0, "")
		pdf.SetTextColor(0, 0, 0)
	} else if png, err := qrcode.Encode(URLConsultaPublica+n.ChaveAcesso, qrcode.Medium, 256); err == nil {
		opt := fpdf.ImageOptions{ImageType: "PNG", ReadDpi: false}
		pdf.RegisterImageOptionsReader("qr", opt, bytes.NewReader(png))
		pdf.ImageOptions("qr", 163, 12, 32, 32, false, opt, 0, "")
		pdf.SetFont("Helvetica", "", 6)
		pdf.SetXY(160, 44)
		pdf.CellFormat(38, 3, tr("Consulte pelo QR code"), "", 0, "C", false, 0, "")
	}
	// As seções começam abaixo do QR code (a faixa cinza pintaria por cima dele).
	pdf.SetXY(15, 49)

	secao := func(titulo string) {
		pdf.Ln(2)
		pdf.SetFillColor(235, 235, 235)
		pdf.SetFont("Helvetica", "B", 9)
		pdf.CellFormat(180, 6, tr(titulo), "", 1, "L", true, 0, "")
		pdf.SetFont("Helvetica", "", 9)
	}
	campo := func(rotulo, valor string, largura float64, fim bool) {
		x, y := pdf.GetXY()
		pdf.SetFont("Helvetica", "", 7)
		pdf.SetTextColor(100, 100, 100)
		pdf.CellFormat(largura, 4, tr(rotulo), "", 2, "L", false, 0, "")
		pdf.SetFont("Helvetica", "", 9)
		pdf.SetTextColor(0, 0, 0)
		pdf.CellFormat(largura, 5, tr(valor), "", 0, "L", false, 0, "")
		if fim {
			pdf.SetXY(15, y+10)
		} else {
			pdf.SetXY(x+largura, y)
		}
	}

	secao("Identificação")
	if n.Previa {
		campo("Chave de acesso", "gerada pelo governo ao emitir", 140, true)
		campo("Nº da DPS", "ao emitir", 30, false)
		campo("Série", fmt.Sprint(n.Serie), 25, false)
		campo("Emissão", "ao emitir", 45, false)
	} else {
		campo("Chave de acesso", agruparChave(n.ChaveAcesso), 140, true)
		campo("Nº da DPS", fmt.Sprint(n.NumeroDPS), 30, false)
		campo("Série", fmt.Sprint(n.Serie), 25, false)
		campo("Emissão", dataHora(n.EmitidaEm), 45, false)
	}
	campo("Competência", n.Competencia.Format("01/2006"), 40, true)

	secao("Prestador do serviço")
	campo("Nome / razão social", n.PrestadorRazao, 180, true)
	campo("CNPJ", formato.CNPJ(n.PrestadorCNPJ), 60, false)
	campo("Inscrição municipal", vazio(n.PrestadorIM), 50, false)
	campo("Município (IBGE)", n.PrestadorMunicipio, 35, false)
	campo("Simples Nacional", n.Regime, 35, true)

	secao("Tomador do serviço")
	if n.TomadorDoc == "" && n.TomadorNome == "" {
		campo("Tomador", "Não identificado", 180, true)
	} else {
		campo("Nome / razão social", vazio(n.TomadorNome), 110, false)
		campo("CPF / CNPJ", vazio(n.TomadorDoc), 70, true)
		if n.TomadorEmail != "" {
			campo("E-mail", n.TomadorEmail, 180, true)
		}
	}

	secao("Serviço")
	campo("Código de tributação nacional", n.CodigoTributacao, 90, false)
	campo("Código NBS", vazio(n.CodigoNBS), 90, true)
	pdf.SetFont("Helvetica", "", 7)
	pdf.SetTextColor(100, 100, 100)
	pdf.CellFormat(180, 4, tr("Descrição"), "", 1, "L", false, 0, "")
	pdf.SetTextColor(0, 0, 0)
	pdf.SetFont("Helvetica", "", 9)
	pdf.MultiCell(180, 5, tr(n.Descricao), "", "L", false)

	secao("Valores")
	pdf.SetFont("Helvetica", "B", 12)
	pdf.CellFormat(180, 9, tr("Valor do serviço: "+formato.Reais(int64(n.Valor))), "", 1, "L", false, 0, "")
	pdf.SetFont("Helvetica", "", 8)
	iss := "ISS não retido pelo tomador."
	if n.ISSRetido {
		iss = fmt.Sprintf("ISS retido pelo tomador, alíquota de %s%%.", formato.Decimal(int64(n.AliquotaISS)))
	}
	pdf.MultiCell(180, 4, tr("Tributos apurados conforme o regime do Simples Nacional informado na nota. "+iss), "", "L", false)

	pdf.Ln(4)
	pdf.SetFont("Helvetica", "", 7)
	pdf.SetTextColor(90, 90, 90)
	if n.Previa {
		pdf.MultiCell(180, 3.5, tr("Prévia gerada pelo emissor antes da emissão. Não tem valor fiscal: a nota só existe depois de autorizada pelo Sistema Nacional."), "", "L", false)
	} else {
		pdf.MultiCell(180, 3.5, tr("Consulte a autenticidade em "+URLConsultaPublica+n.ChaveAcesso+
			". Este PDF é um documento auxiliar gerado pelo emissor a partir da nota autorizada; o documento fiscal é o XML."), "", "L", false)
	}

	// Marcas d'água
	marca := ""
	switch {
	case n.Previa:
		marca = "PRÉVIA"
	case n.Cancelada && n.Substituida:
		marca = "SUBSTITUÍDA"
	case n.Cancelada:
		marca = "CANCELADA"
	case n.SemValorFiscal:
		marca = "SEM VALOR FISCAL"
	}
	if marca != "" {
		pdf.SetFont("Helvetica", "B", 48)
		pdf.SetTextColor(220, 40, 40)
		pdf.SetAlpha(0.25, "Normal")
		pdf.TransformBegin()
		pdf.TransformRotate(35, 105, 160)
		pdf.Text(30, 175, tr(marca))
		pdf.TransformEnd()
		pdf.SetAlpha(1, "Normal")
	}

	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		return nil, fmt.Errorf("gerar PDF: %w", err)
	}
	return buf.Bytes(), nil
}

func agruparChave(c string) string {
	var b []byte
	for i := 0; i < len(c); i++ {
		if i > 0 && i%4 == 0 {
			b = append(b, ' ')
		}
		b = append(b, c[i])
	}
	return string(b)
}

func dataHora(t time.Time) string {
	if t.IsZero() {
		return "—"
	}
	return t.In(dps.FusoBrasilia).Format("02/01/2006 15:04")
}

func vazio(s string) string {
	if s == "" {
		return "—"
	}
	return s
}
