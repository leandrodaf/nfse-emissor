package documentos

import (
	"archive/zip"
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/dps"
)

func nota() Nota {
	return Nota{
		ChaveAcesso: "35138012211222333000181000000000000126110123456789", NumeroDPS: 42, Serie: 1,
		EmitidaEm: time.Date(2026, 11, 15, 10, 30, 0, 0, dps.FusoBrasilia), Competencia: time.Date(2026, 11, 14, 0, 0, 0, 0, dps.FusoBrasilia),
		PrestadorRazao: "Salão da Ana — Cabelo & Estética", PrestadorCNPJ: "11222333000181", PrestadorMunicipio: "3513801",
		Regime: "MEI", TomadorNome: "José Conceição", TomadorDoc: "529.982.247-25",
		CodigoTributacao: "060101", CodigoNBS: "126011100", Descricao: "Corte e escova — atendimento das 14h", Valor: 8500,
	}
}

func TestDANFSe(t *testing.T) {
	for nome, n := range map[string]Nota{"normal": nota(), "cancelada": func() Nota { x := nota(); x.Cancelada = true; return x }(),
		"substituida": func() Nota { x := nota(); x.Cancelada, x.Substituida = true, true; return x }(),
		"teste":       func() Nota { x := nota(); x.SemValorFiscal = true; x.TomadorNome, x.TomadorDoc = "", ""; return x }()} {
		t.Run(nome, func(t *testing.T) {
			pdf, err := DANFSe(n)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.HasPrefix(pdf, []byte("%PDF-")) || len(pdf) < 2000 {
				t.Fatalf("não parece um PDF: %d bytes", len(pdf))
			}
			// Conferência do texto com o pdftotext, quando instalado.
			bin, err := exec.LookPath("pdftotext")
			if err != nil {
				return
			}
			arq := filepath.Join(t.TempDir(), "n.pdf")
			_ = os.WriteFile(arq, pdf, 0o600)
			out, err := exec.Command(bin, "-enc", "UTF-8", "-layout", arq, "-").Output()
			if err != nil {
				t.Fatal(err)
			}
			cru, _ := exec.Command(bin, "-enc", "UTF-8", "-raw", arq, "-").Output() // texto girado (marca d'água)
			texto := string(out) + string(cru)
			semEspaco := strings.Join(strings.Fields(string(cru)), "")
			for _, trecho := range []string{"DANFSe", "Salão da Ana", "11.222.333/0001-81", "R$ 85,00", "060101", "3513 8012"} {
				if !strings.Contains(texto, trecho) {
					t.Errorf("PDF sem %q:\n%s", trecho, texto)
				}
			}
			if nome == "normal" && !strings.Contains(texto, "José Conceição") {
				t.Error("acentos do tomador")
			}
			if nome == "cancelada" && !strings.Contains(semEspaco, "CANCELADA") {
				t.Error("marca CANCELADA")
			}
			if nome == "substituida" && (!strings.Contains(semEspaco, "SUBSTITUÍDA") || strings.Contains(semEspaco, "CANCELADA")) {
				t.Error("marca SUBSTITUÍDA")
			}
			if nome == "teste" && (!strings.Contains(semEspaco, "SEMVALORFISCAL") || !strings.Contains(texto, "Não identificado")) {
				t.Error("marca de teste ou tomador não identificado")
			}
		})
	}
}

func TestPlanilhaEZip(t *testing.T) {
	csv := string(PlanilhaCSV([]LinhaPlanilha{
		{Cliente: "Salão", CNPJ: "11222333000181", DataServico: time.Date(2026, 11, 3, 0, 0, 0, 0, dps.FusoBrasilia), NumeroDPS: 1, Valor: 8500, Situacao: "Emitida"},
		{Cliente: "Salão", CNPJ: "11222333000181", DataServico: time.Date(2026, 11, 4, 0, 0, 0, 0, dps.FusoBrasilia), NumeroDPS: 2, Valor: 1000, Situacao: "Cancelada"},
	}))
	if !strings.HasPrefix(csv, "\ufeffcliente;cnpj;") || !strings.Contains(csv, "11.222.333/0001-81;03/11/2026") ||
		!strings.Contains(csv, "total emitido (sem canceladas);;;;;;;;;85,00") || !strings.Contains(csv, "total cancelado;;;;;;;;;10,00") {
		t.Fatalf("planilha:\n%s", csv)
	}
	z, err := ZIP(map[string][]byte{"b.xml": []byte("<b/>"), "a.xml": []byte("<a/>")})
	if err != nil {
		t.Fatal(err)
	}
	r, _ := zip.NewReader(bytes.NewReader(z), int64(len(z)))
	if len(r.File) != 2 || r.File[0].Name != "a.xml" {
		t.Fatalf("zip: %+v", r.File)
	}
}
