package aplicacao

import (
	"bytes"
	"encoding/base64"
	"strings"
	"testing"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/rtc"
)

func TestSugerirIBSCBS(t *testing.T) {
	tb := rtc.Oficiais()
	dia := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)

	s := sugerirIBSCBS(tb, "060101", "126021000", dia)
	if s.Aviso != "" || len(s.Opcoes) != 2 || s.DescricaoNBS == "" || !strings.Contains(s.Fonte, "Receita Federal") {
		t.Fatalf("cabeleireiro: %+v", s)
	}
	o := s.Opcoes[0]
	if o.CIndOp != "030101" || o.CST != "000" || o.CClassTrib != "000001" ||
		!strings.Contains(o.Titulo, "Prestador") || !strings.Contains(o.Detalhe, "cClassTrib 000001") {
		t.Fatalf("primeira opção: %+v", o)
	}

	// Antes da troca de tabela, as opções dizem até quando valem.
	if s := sugerirIBSCBS(tb, "060101", "126021000", time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)); len(s.Opcoes) != 4 || s.Opcoes[2].ValeAte != "06/12/2026" {
		t.Fatalf("vigência nas opções: %+v", s.Opcoes)
	}

	for nome, c := range map[string]struct{ ctrib, nbs, aviso string }{
		"sem código":      {"", "126021000", "código de tributação"},
		"sem NBS":         {"060101", "", "Informe o código NBS"},
		"NBS inexistente": {"060101", "999999999", "não existe"},
		"NBS de outro":    {"060101", "113022100", "Anexo VIII"},
	} {
		t.Run(nome, func(t *testing.T) {
			s := sugerirIBSCBS(tb, c.ctrib, c.nbs, dia)
			if len(s.Opcoes) != 0 || !strings.Contains(s.Aviso, c.aviso) {
				t.Fatalf("%+v", s)
			}
		})
	}
}

// Do cadastro à nota: o serviço com IBS/CBS vai para a DPS enviada, e o PDF
// sai no leiaute oficial a partir da NFS-e devolvida.
func TestEmissaoComIBSCBS(t *testing.T) {
	c := novoCenarioEmissao(t)
	id := c.clientePronto(t)
	d, _ := c.app.ObterCliente(id)
	sv := d.Servicos[0]

	// Códigos que não batem: erro no campo, nada salvo.
	sv.CodigoNBS, sv.CIndOp, sv.CST, sv.CClassTrib = "126021000", "030101", "200", "000001"
	if r := c.app.SalvarServico(id, sv); r.OK || !strings.Contains(r.Erros["cst"], "exige o CST 000") {
		t.Fatalf("CST errado: %+v", r)
	}
	sv.CST = "000"
	if r := c.app.SalvarServico(id, sv); !r.OK {
		t.Fatalf("serviço com IBS/CBS: %+v", r)
	}
	if d, _ = c.app.ObterCliente(id); d.Servicos[0].CIndOp != "030101" || d.Servicos[0].CClassTrib != "000001" {
		t.Fatalf("IBS/CBS não voltou para a tela: %+v", d.Servicos[0])
	}

	itens := c.emitir(t, id, "85,00")
	recebidos, _, _, _, _, _ := c.gov.Copia()
	if len(recebidos) != 1 || !bytes.Contains(recebidos[0], []byte("<IBSCBS><cIndOp>030101</cIndOp>")) {
		t.Fatalf("DPS enviada sem o grupo IBSCBS:\n%s", recebidos)
	}

	// PDF: gerador oficial (DANFSe v2.0), bem maior que o PDF simples antigo.
	p := c.app.VerPDF(itens[0].NotaID)
	pdf, _ := base64.StdEncoding.DecodeString(p.Base64)
	// O PDF oficial embute o logo da NFS-e (dezenas de KB); o simples, não.
	if !p.OK || !bytes.HasPrefix(pdf, []byte("%PDF-")) || len(pdf) < 40000 {
		t.Fatalf("PDF: ok=%v erro=%q %d bytes", p.OK, p.Erro, len(pdf))
	}
}
