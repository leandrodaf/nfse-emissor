package aplicacao

import (
	"archive/zip"
	"bytes"
	"strings"
	"testing"
)

// Tela 4: baixar todos os PDFs e XMLs do lote num zip.
func TestBaixarLote(t *testing.T) {
	c := novoCenarioEmissao(t)
	id := c.clientePronto(t)
	if r := c.app.BaixarLote(id); r.OK || !strings.Contains(r.Erro, "nenhuma nota emitida") {
		t.Fatalf("sem notas: %+v", r)
	}
	c.emitir(t, id, "85,00", "90,00")
	if r := c.app.BaixarLote(id); !r.OK {
		t.Fatalf("baixar: %+v", r)
	}
	z, err := zip.NewReader(bytes.NewReader(c.salvo), int64(len(c.salvo)))
	if err != nil {
		t.Fatal(err)
	}
	var pdfs, xmls int
	for _, f := range z.File {
		switch {
		case strings.HasSuffix(f.Name, ".pdf"):
			pdfs++
		case strings.HasPrefix(f.Name, "NFSe-") && strings.HasSuffix(f.Name, ".xml"):
			xmls++
		}
	}
	if pdfs != 2 || xmls != 2 {
		t.Fatalf("2 PDFs e 2 XMLs: %d e %d (%d arquivos)", pdfs, xmls, len(z.File))
	}
}
