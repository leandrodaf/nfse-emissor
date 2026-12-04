package revisao

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/dps"
	"github.com/leandrodaf/nfse-emissor/internal/notas"
)

// Simples Nacional: IBS/CBS obrigatório pela competência (Ato Conjunto
// RFB/CGIBS nº 7/2026): 01/01/2027 em geral; 01/03/2027 para 1.03, 1.05,
// 1.09 e 16.01. Antes disso, nada muda.
func TestIBSCBSObrigatorioNoSimples(t *testing.T) {
	c := contexto()
	c.Agora = time.Date(2027, 1, 10, 12, 0, 0, 0, dps.FusoBrasilia)
	c.Servicos[0].CodigoTributacaoNacional = "060101"
	n := nota(3, 30000)

	n.DataServico = time.Date(2026, 12, 31, 0, 0, 0, 0, dps.FusoBrasilia)
	if v := Verificar(n, c); slices.Contains(codigos(v, Bloqueia), "ibscbs_obrigatorio") || slices.Contains(codigos(v, Avisa), "ibscbs") {
		t.Fatalf("competência de 2026 não exige IBS/CBS do Simples: %+v", v)
	}
	n.DataServico = time.Date(2027, 1, 1, 0, 0, 0, 0, dps.FusoBrasilia)
	v := Verificar(n, c)
	if !slices.Contains(codigos(v, Bloqueia), "ibscbs_obrigatorio") {
		t.Fatalf("MEI em 01/01/2027 sem IBS/CBS deveria bloquear: %+v", v)
	}
	for _, x := range v {
		if x.Codigo == "ibscbs_obrigatorio" && (!strings.Contains(x.Mensagem, "01/01/2027") || !strings.Contains(x.Mensagem, "Corte")) {
			t.Fatalf("mensagem: %s", x.Mensagem)
		}
	}
	// ME/EPP também.
	p := dps.Percentual(600)
	c.Cliente.Regime, c.Cliente.Apuracao, c.Cliente.PercentualTributosSN = dps.MEEPP, dps.ApuracaoTudoPeloSN, &p
	if v := Verificar(n, c); !slices.Contains(codigos(v, Bloqueia), "ibscbs_obrigatorio") {
		t.Fatalf("ME/EPP em 01/01/2027 sem IBS/CBS deveria bloquear: %+v", v)
	}
	// Com o grupo preenchido, a regra some.
	c.Servicos[0].CIndOp, c.Servicos[0].CST, c.Servicos[0].CClassTrib = "030101", "000", "000001"
	if v := Verificar(n, c); slices.Contains(codigos(v, Bloqueia), "ibscbs_obrigatorio") {
		t.Fatalf("com IBS/CBS não bloqueia: %+v", v)
	}

	// Subitem 1.03: só avisa em janeiro e fevereiro; bloqueia a partir de março.
	c.Servicos[0].CIndOp, c.Servicos[0].CST, c.Servicos[0].CClassTrib = "", "", ""
	c.Servicos[0].CodigoTributacaoNacional = "010301"
	c.Agora = time.Date(2027, 3, 2, 12, 0, 0, 0, dps.FusoBrasilia)
	n.DataServico = time.Date(2027, 2, 28, 0, 0, 0, 0, dps.FusoBrasilia)
	v = Verificar(n, c)
	if slices.Contains(codigos(v, Bloqueia), "ibscbs_obrigatorio") || !slices.Contains(codigos(v, Avisa), "ibscbs") {
		t.Fatalf("1.03 em fevereiro: só aviso: %+v", v)
	}
	n.DataServico = time.Date(2027, 3, 1, 0, 0, 0, 0, dps.FusoBrasilia)
	if v := Verificar(n, c); !slices.Contains(codigos(v, Bloqueia), "ibscbs_obrigatorio") {
		t.Fatalf("1.03 em março deveria bloquear: %+v", v)
	}
}

// Release 4 da NT 009 (24/12/2026): a ME/EPP é avisada, uma vez por lote, de
// que a Sefin pede campos que o app ainda não envia. MEI não.
func TestAvisoDaRelease4DoSimples(t *testing.T) {
	c := contexto()
	p := dps.Percentual(600)
	c.Cliente.Regime, c.Cliente.Apuracao, c.Cliente.PercentualTributosSN = dps.MEEPP, dps.ApuracaoTudoPeloSN, &p
	n1, n2 := nota(3, 30000), nota(4, 30000)
	n1.DataServico = time.Date(2026, 12, 20, 0, 0, 0, 0, dps.FusoBrasilia)
	n2.DataServico = n1.DataServico
	c.Lote = []notas.Nota{n1, n2}

	c.Agora = time.Date(2026, 12, 23, 23, 0, 0, 0, dps.FusoBrasilia)
	if v := Verificar(n1, c); slices.Contains(codigos(v, Avisa), "nt009_simples") {
		t.Fatalf("antes de 24/12: %+v", v)
	}
	c.Agora = time.Date(2026, 12, 24, 9, 0, 0, 0, dps.FusoBrasilia)
	if v := Verificar(n1, c); !slices.Contains(codigos(v, Avisa), "nt009_simples") {
		t.Fatalf("ME/EPP a partir de 24/12: %+v", v)
	}
	if v := Verificar(n2, c); slices.Contains(codigos(v, Avisa), "nt009_simples") {
		t.Fatalf("só na primeira nota do lote: %+v", v)
	}
	c.Cliente.Regime, c.Cliente.Apuracao, c.Cliente.PercentualTributosSN = dps.MEI, 0, nil
	if v := Verificar(n1, c); slices.Contains(codigos(v, Avisa), "nt009_simples") {
		t.Fatalf("MEI não informa esses campos: %+v", v)
	}
}
