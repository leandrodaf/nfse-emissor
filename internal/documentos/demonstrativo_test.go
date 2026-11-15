package documentos

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestDemonstrativoPDF(t *testing.T) {
	d := Demonstrativo{
		Cliente: "Salão da Ana", CNPJ: "11.222.333/0001-81", Mes: "outubro/2026", Status: "Pago",
		Plano:  []string{"R$ 5,00 por nota até 30 notas; R$ 3,00 por nota acima"},
		Linhas: []LinhaDemonstrativo{{"Faixa 1: 30 notas × R$ 5,00", "R$ 150,00"}, {"Faixa 2: 10 notas × R$ 3,00", "R$ 30,00"}},
		Total:  "R$ 180,00",
		Notas:  []NotaDemonstrativo{{"1", "05/10/2026 09:00", "José Conceição", "R$ 85,00", "Emitida", "sim"}},
		Notas2: "40 notas · 40 contam",
		Obs:    []string{"Notas de teste nunca entram no honorário."},
	}
	for _, previa := range []bool{false, true} {
		d.Previa = previa
		pdf, err := DemonstrativoPDF(d)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.HasPrefix(pdf, []byte("%PDF-")) {
			t.Fatal("não é PDF")
		}
		bin, err := exec.LookPath("pdftotext")
		if err != nil {
			continue
		}
		arq := filepath.Join(t.TempDir(), "d.pdf")
		_ = os.WriteFile(arq, pdf, 0o600)
		out, _ := exec.Command(bin, "-enc", "UTF-8", "-raw", arq, "-").Output()
		texto := string(out)
		for _, s := range []string{"Demonstrativo de honorário — outubro/2026", "Salão da Ana", "R$ 180,00", "José Conceição", "Faixa 2: 10 notas"} {
			if !strings.Contains(texto, s) {
				t.Errorf("PDF sem %q:\n%s", s, texto)
			}
		}
		if semEspaco := strings.Join(strings.Fields(texto), ""); previa != strings.Contains(semEspaco, "PRÉVIA") {
			t.Errorf("marca PRÉVIA (prévia=%v):\n%s", previa, texto)
		}
	}
}
