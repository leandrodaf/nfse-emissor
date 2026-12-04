package danfse

import (
	"bytes"
	"compress/zlib"
	"context"
	"errors"
	"io"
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

// conteudoPDF junta os fluxos de conteúdo do PDF (descompactados). A marca
// d'água sai em diagonal, e o pdftotext descarta texto diagonal: ela é
// conferida aqui, no comando que a desenha.
func conteudoPDF(t *testing.T, pdf []byte) []byte {
	t.Helper()
	var tudo []byte
	for resto := pdf; ; {
		i := bytes.Index(resto, []byte("stream"))
		if i < 0 {
			return tudo
		}
		resto = bytes.TrimPrefix(bytes.TrimPrefix(resto[i+len("stream"):], []byte("\r")), []byte("\n"))
		fim := bytes.Index(resto, []byte("endstream"))
		if fim < 0 {
			return tudo
		}
		if r, err := zlib.NewReader(bytes.NewReader(resto[:fim])); err == nil {
			if b, err := io.ReadAll(r); err == nil {
				tudo = append(tudo, b...)
			}
		}
		resto = resto[fim+len("endstream"):]
	}
}

func TestGerarLeiauteOficial(t *testing.T) {
	casos := map[string]struct {
		op     Opcoes
		trecho []string
		marca  string // texto da marca d'água, em WinAnsi (como vai no PDF)
	}{
		"valida": {Opcoes{Canhoto: true}, []string{"SALÃO DA ANA LTDA", "José Conceição Eventos ME",
			"TRIBUTAÇÃO IBS / CBS", "NFS-e SEM VALIDADE JURÍDICA", "1.000,00", "06.01.01"}, ""},
		"cancelada":   {Opcoes{Situacao: Cancelada}, nil, "(CANCELADA) Tj"},
		"substituida": {Opcoes{Situacao: Substituida}, nil, "(SUBSTITU\xcdDA) Tj"},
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
			if c.marca != "" && !bytes.Contains(conteudoPDF(t, pdf), []byte(c.marca)) {
				t.Errorf("PDF sem a marca d'água %q", c.marca)
			}
			texto, ok := textoPDF(t, pdf)
			if !ok {
				t.Log("pdftotext ausente: conferido só o formato do PDF")
				return
			}
			for _, tr := range c.trecho {
				if !strings.Contains(texto, tr) {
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

// NFS-e cuja DPS está no leiaute da NT 009 (finNFSe e indDest em infDPS,
// CST/cClassTrib direto em trib) sai no DANFSe com o grupo IBS/CBS.
func TestGerarComDPSDaNT009(t *testing.T) {
	x := string(fixture(t))
	for _, tr := range [][2]string{
		// O grupo IBSCBS perde finNFSe e indDest...
		{"<finNFSe>0</finNFSe>\n          <cIndOp>", "<cIndOp>"},
		{"<cIndOp>100301</cIndOp>\n          <indDest>0</indDest>", "<cIndOp>100301</cIndOp>"},
		{"<trib><gIBSCBS><CST>000</CST><cClassTrib>000001</cClassTrib></gIBSCBS></trib>",
			"<trib><CST>000</CST><cClassTrib>000001</cClassTrib></trib>"},
		// ...que vão para infDPS.
		{"<tpEmit>1</tpEmit>", "<tpEmit>1</tpEmit><finNFSe>0</finNFSe>"},
		{"</toma>", "</toma><indDest>0</indDest>"},
	} {
		de, para := tr[0], tr[1]
		if !strings.Contains(x, de) {
			t.Fatalf("fixture mudou: sem %q", de)
		}
		x = strings.Replace(x, de, para, 1)
	}
	pdf, err := Gerar(context.Background(), []byte(x), Opcoes{})
	if err != nil {
		t.Fatal(err)
	}
	if texto, ok := textoPDF(t, pdf); ok && (!strings.Contains(texto, "TRIBUTAÇÃO IBS / CBS") || !strings.Contains(texto, "000001")) {
		t.Fatalf("DANFSe sem o IBS/CBS da NT 009:\n%s", texto)
	}
}

// O CST/cClassTrib do leiaute da NT 009 (direto em trib) chega ao desenho.
func TestLeiauteNT009DoIBSCBS(t *testing.T) {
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
