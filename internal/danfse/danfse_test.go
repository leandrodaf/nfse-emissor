package danfse

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func fixture(t *testing.T) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "nfse-meepp-ibscbs.xml"))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// textoPDF extrai o texto com o pdftotext quando instalado; sem ele, "" e ok=false.
func textoPDF(t *testing.T, pdf []byte) (string, bool) {
	t.Helper()
	bin, err := exec.LookPath("pdftotext")
	if err != nil {
		return "", false
	}
	arq := filepath.Join(t.TempDir(), "d.pdf")
	if err := os.WriteFile(arq, pdf, 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(bin, "-enc", "UTF-8", "-raw", arq, "-").Output()
	if err != nil {
		t.Fatal(err)
	}
	return string(out), true
}

func TestGerarLeiauteOficial(t *testing.T) {
	casos := map[string]struct {
		op     Opcoes
		trecho []string
	}{
		"valida": {Opcoes{Canhoto: true}, []string{"SALÃO DA ANA LTDA", "José Conceição Eventos ME",
			"TRIBUTAÇÃO IBS / CBS", "NFS-e SEM VALIDADE JURÍDICA", "1.000,00", "06.01.01"}},
		"cancelada":   {Opcoes{Situacao: Cancelada}, []string{"CANCELADA"}},
		"substituida": {Opcoes{Situacao: Substituida}, []string{"SUBSTITUÍDA"}},
	}
	for nome, c := range casos {
		t.Run(nome, func(t *testing.T) {
			pdf, err := Gerar(context.Background(), fixture(t), c.op)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.HasPrefix(pdf, []byte("%PDF-")) || len(pdf) < 5000 {
				t.Fatalf("não parece um PDF: %d bytes", len(pdf))
			}
			texto, ok := textoPDF(t, pdf)
			if !ok {
				t.Log("pdftotext ausente: conferido só o formato do PDF")
				return
			}
			// A marca d'água (CANCELADA, SUBSTITUÍDA) é desenhada letra a letra na
			// diagonal e sai do pdftotext uma letra por linha: compara também sem
			// espaços e quebras.
			corrido := strings.Join(strings.Fields(texto), "")
			for _, tr := range c.trecho {
				if !strings.Contains(texto, tr) && !strings.Contains(corrido, strings.Join(strings.Fields(tr), "")) {
					t.Errorf("PDF sem %q:\n%s", tr, texto)
				}
			}
		})
	}
}

func TestGerarRecusaXMLQueNaoEhNFSe(t *testing.T) {
	dpsSo := []byte(`<DPS xmlns="http://www.sped.fazenda.gov.br/nfse" versao="1.01"><infDPS Id="DPS1"/></DPS>`)
	for nome, x := range map[string][]byte{
		"vazio":        nil,
		"só a DPS":     dpsSo,
		"corrompido":   []byte("<NFSe><infNFSe"),
		"sem Id":       []byte(`<NFSe versao="1.01"><infNFSe/></NFSe>`),
		"antigo (sim)": []byte("<NFSe>DPS351380121122233300018100001000000000000002</NFSe>"),
		"com DTD":      []byte(`<!DOCTYPE x [<!ENTITY e "x">]><NFSe versao="1.01"><infNFSe Id="NFS1"/></NFSe>`),
	} {
		t.Run(nome, func(t *testing.T) {
			if _, err := Gerar(context.Background(), x, Opcoes{}); !errors.Is(err, ErrXMLInvalido) {
				t.Fatalf("esperava ErrXMLInvalido, veio %v", err)
			}
		})
	}
}

// A fila de e-mails e a tela podem pedir PDFs ao mesmo tempo (rodar com -race).
func TestGerarEmParalelo(t *testing.T) {
	x := fixture(t)
	var wg sync.WaitGroup
	erros := make(chan error, 8)
	for range 8 {
		wg.Go(func() {
			if _, err := Gerar(context.Background(), x, Opcoes{Canhoto: true}); err != nil {
				erros <- err
			}
		})
	}
	wg.Wait()
	close(erros)
	for err := range erros {
		t.Error(err)
	}
}

// O CST/cClassTrib do leiaute PRODREST (direto em trib) chega ao desenho.
func TestLeiautePRODRESTDoIBSCBS(t *testing.T) {
	prod := string(fixture(t))
	restrita := strings.Replace(prod, "<trib><gIBSCBS><CST>000</CST><cClassTrib>000001</cClassTrib></gIBSCBS></trib>",
		"<trib><CST>000</CST><cClassTrib>000001</cClassTrib></trib>", 1)
	if restrita == prod {
		t.Fatal("fixture mudou: ajuste o teste")
	}
	if got := string(paraLeiauteDoGerador([]byte(restrita))); got != prod {
		t.Fatalf("normalização:\n%s", got)
	}
	// O trib do ISSQN e o XML de produção ficam como estão.
	if got := paraLeiauteDoGerador([]byte(prod)); string(got) != prod {
		t.Fatal("mexeu no leiaute de produção")
	}
}

func TestMunicipio(t *testing.T) {
	if nome, uf, ok := Municipio("3516200"); !ok || nome != "Franca" || uf != "SP" {
		t.Fatalf("3516200 = %q/%q/%v", nome, uf, ok)
	}
	if _, _, ok := Municipio("1234567"); ok {
		t.Fatal("código inexistente")
	}
}
