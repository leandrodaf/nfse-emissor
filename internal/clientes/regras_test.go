package clientes

import (
	"strings"
	"testing"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/dps"
)

func TestLimiteEAlerta(t *testing.T) {
	casos := []struct {
		c      Cliente
		limite dps.Centavos
		alerta int
	}{
		{Cliente{Regime: dps.MEI}, LimiteMEI, AlertaLimitePadrao},
		{Cliente{Regime: dps.MEEPP}, LimiteMEEPP, AlertaLimitePadrao},
		{Cliente{Regime: dps.MEI, LimiteAnual: 50_000_00, AlertaLimite: 70}, 50_000_00, 70},
	}
	for _, c := range casos {
		if c.c.Limite() != c.limite || c.c.Alerta() != c.alerta {
			t.Errorf("%+v: %d %d", c.c, c.c.Limite(), c.c.Alerta())
		}
	}
}

func TestAcessoGoverno(t *testing.T) {
	a := AcessoGoverno{}
	if e := a.Normalizar(); e != nil || a.Modo != AcessoProprio || a.ProcuracaoNaDistribuicao() || a.ProcuracaoNaEmissao() {
		t.Fatalf("padrão: certificado do próprio cliente: %+v %v", a, e)
	}
	a = AcessoGoverno{Modo: AcessoProprio, EmitirPorProcuracao: true}
	if _ = a.Normalizar(); a.EmitirPorProcuracao || a.ProcuracaoNaEmissao() {
		t.Fatal("com o certificado próprio não se emite por procuração")
	}
	a = AcessoGoverno{Modo: AcessoProcuracao}
	if e := a.Normalizar(); e != nil || !a.ProcuracaoNaDistribuicao() || a.ProcuracaoNaEmissao() {
		t.Fatal("procuração só para consultar")
	}
	a.EmitirPorProcuracao = true
	if !a.ProcuracaoNaEmissao() {
		t.Fatal("procuração também para emitir")
	}
	if e := (&AcessoGoverno{Modo: "outro"}).Normalizar(); e["modo"] == "" {
		t.Fatal("modo desconhecido")
	}
}

func TestErrosCampoEmOrdem(t *testing.T) {
	e := ErrosCampo{"serie": "x", "cnpj": "y"}
	if e.Error() != "cadastro inválido: cnpj: y; serie: x" {
		t.Fatalf("mensagem: %s", e.Error())
	}
}

func TestPendenciasTodas(t *testing.T) {
	agora := time.Now()
	pct := dps.Percentual(600)
	cli := Cliente{CNPJ: "11222333000181", Regime: dps.MEEPP, PercentualTributosSN: &pct}
	valido := &Certificado{CNPJ: "11222333000181", ValidoDe: agora.AddDate(-1, 0, 0), ValidoAte: agora.AddDate(1, 0, 0)}
	sv := []Servico{{Padrao: true, CodigoNBS: "126011100"}}
	if p := Pendencias(cli, sv, valido, agora); len(p) != 0 {
		t.Fatalf("pronto: %v", p)
	}
	vencido := *valido
	vencido.ValidoAte = agora.AddDate(0, 0, -1)
	procVencida := vencido
	procVencida.Procuracao = true
	outro := *valido
	outro.CNPJ = "45997418000153"
	semPct := cli
	semPct.PercentualTributosSN = nil
	for nome, c := range map[string]struct {
		cli   Cliente
		sv    []Servico
		cert  *Certificado
		texto string
	}{
		"sem certificado":        {cli, sv, nil, "falta o certificado"},
		"vencido":                {cli, sv, &vencido, "certificado vencido"},
		"procuração vencida":     {cli, sv, &procVencida, "certificado do escritório vencido"},
		"outro CNPJ":             {cli, sv, &outro, "certificado de outro CNPJ"},
		"sem % do Simples":       {semPct, sv, valido, "% aproximado de tributos"},
		"sem serviço":            {cli, nil, valido, "falta cadastrar um serviço"},
		"sem serviço padrão":     {cli, []Servico{{CodigoNBS: "1"}}, valido, "falta escolher o serviço padrão"},
		"serviço padrão sem NBS": {cli, []Servico{{Padrao: true}}, valido, "falta código NBS"},
	} {
		if p := strings.Join(Pendencias(c.cli, c.sv, c.cert, agora), " | "); !strings.Contains(p, c.texto) {
			t.Errorf("%s: %q", nome, p)
		}
	}
}
