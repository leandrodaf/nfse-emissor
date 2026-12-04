package aplicacao

import (
	"bytes"
	"encoding/base64"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Revisão: a nota como vai sair (prévia PDF), só para rascunho do cliente.
func TestPreviaDaNota(t *testing.T) {
	c := novoCenarioEmissao(t)
	id := c.clientePronto(t)
	if r := c.app.SalvarNota(id, NotaLinha{DataServico: hoje(), Valor: "85,00", ServicoID: "0", TomadorNome: "Maria Souza", TomadorDoc: "529.982.247-25"}); !r.OK {
		t.Fatal(r)
	}
	tela, _ := c.app.Lancamento(id)
	nota := tela.Rascunhos[0].ID
	p := c.app.PreviaDaNota(id, nota)
	if !p.OK {
		t.Fatalf("prévia: %+v", p)
	}
	pdf, _ := base64.StdEncoding.DecodeString(p.Base64)
	if !bytes.HasPrefix(pdf, []byte("%PDF-")) {
		t.Fatal("não é PDF")
	}
	if bin, err := exec.LookPath("pdftotext"); err == nil {
		arq := filepath.Join(t.TempDir(), "p.pdf")
		_ = os.WriteFile(arq, pdf, 0o600)
		out, _ := exec.Command(bin, "-enc", "UTF-8", arq, "-").Output()
		for _, tr := range []string{"ainda não é nota fiscal", "Maria Souza", "85,00", "Salão da Ana"} {
			if !strings.Contains(string(out), tr) {
				t.Errorf("prévia sem %q", tr)
			}
		}
	}
	if r := c.app.PreviaDaNota(id+99, nota); r.OK {
		t.Fatal("nota de outro cliente")
	}
	emitida := c.emitir(t, id, "90,00")
	for _, it := range emitida {
		if r := c.app.PreviaDaNota(id, it.NotaID); r.OK {
			t.Fatal("nota emitida não tem prévia")
		}
	}
}

func TestISSDaDPS(t *testing.T) {
	if r, a := issDaDPS([]byte("<tribMun><tribISSQN>1</tribISSQN><tpRetISSQN>2</tpRetISSQN><pAliq>2.50</pAliq></tribMun>")); !r || a != 250 {
		t.Fatalf("retido: %v %d", r, a)
	}
	if r, _ := issDaDPS([]byte("<tribMun><tribISSQN>1</tribISSQN><tpRetISSQN>1</tpRetISSQN></tribMun>")); r {
		t.Fatal("não retido")
	}
}
