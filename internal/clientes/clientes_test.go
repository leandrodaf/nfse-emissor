package clientes

import (
	"strings"
	"testing"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/ambiente"
	"github.com/leandrodaf/nfse-emissor/internal/das"
	"github.com/leandrodaf/nfse-emissor/internal/dps"
)

func pct(v int) *dps.Percentual { p := dps.Percentual(v); return &p }

func TestNormalizarClienteMEI(t *testing.T) {
	c := Cliente{CNPJ: "11.222.333/0001-81", RazaoSocial: "  Salão   da  Ana  ", Regime: dps.MEI,
		Apuracao: dps.ApuracaoTudoPeloSN, PercentualTributosSN: pct(600)}
	if erros := c.Normalizar(); erros != nil {
		t.Fatal(erros)
	}
	if c.CNPJ != "11222333000181" || c.RazaoSocial != "Salão da Ana" {
		t.Fatalf("normalização: %+v", c)
	}
	if c.Apuracao != 0 || c.PercentualTributosSN != nil {
		t.Fatal("MEI não guarda apuração nem % do Simples")
	}
	if c.Municipio != MunicipioPadrao || c.Serie != 1 || c.Ambiente != ambiente.ProducaoRestrita {
		t.Fatalf("padrões: %+v", c)
	}
}

func TestNormalizarClienteErrosPorCampo(t *testing.T) {
	c := Cliente{CNPJ: "123", Regime: dps.MEEPP, Email: "sem-arroba", Serie: 60000, Municipio: "35"}
	erros := c.Normalizar()
	for _, campo := range []string{"cnpj", "razaoSocial", "apuracao", "email", "serie", "municipio"} {
		if erros[campo] == "" {
			t.Errorf("esperava erro no campo %s; erros: %v", campo, erros)
		}
	}
	c2 := Cliente{CNPJ: "11222333000181", RazaoSocial: "X LTDA"}
	if erros := c2.Normalizar(); erros["regime"] == "" {
		t.Fatalf("regime é obrigatório: %v", erros)
	}
}

func TestNormalizarServico(t *testing.T) {
	v := dps.Centavos(8500)
	s := Servico{Apelido: " Corte ", CodigoTributacaoNacional: "06.01.01", CodigoNBS: "1.2601.11-00", Descricao: "Corte", ValorPadrao: &v}
	if erros := s.Normalizar(); erros != nil {
		t.Fatal(erros)
	}
	if s.Apelido != "Corte" || s.CodigoTributacaoNacional != "060101" || s.CodigoNBS != "126011100" {
		t.Fatalf("normalização: %+v", s)
	}
	zero := dps.Centavos(0)
	ruim := Servico{CodigoTributacaoNacional: "0601", CodigoNBS: "12", ValorPadrao: &zero}
	erros := ruim.Normalizar()
	for _, campo := range []string{"apelido", "codigoTributacaoNacional", "codigoNBS", "descricao", "valorPadrao"} {
		if erros[campo] == "" {
			t.Errorf("esperava erro em %s: %v", campo, erros)
		}
	}
}

func TestSituacaoCertificado(t *testing.T) {
	agora := time.Date(2026, 11, 15, 12, 0, 0, 0, time.UTC)
	cert := func(dias int) *Certificado {
		return &Certificado{CNPJ: "11222333000181", ValidoDe: agora.AddDate(-1, 0, 0), ValidoAte: agora.AddDate(0, 0, dias)}
	}
	casos := map[string]struct {
		cert *Certificado
		cnpj string
		want SituacaoCertificado
	}{
		"sem certificado":  {nil, "11222333000181", CertificadoAusente},
		"válido":           {cert(200), "11222333000181", CertificadoOK},
		"vence em 30 dias": {cert(30), "11222333000181", CertificadoVenceEmBreve},
		"venceu ontem":     {cert(-1), "11222333000181", CertificadoVencido},
		"outro CNPJ":       {cert(200), "12ABC34501DE35", CertificadoOutroCNPJ},
	}
	for nome, c := range casos {
		if got := Situacao(c.cert, c.cnpj, agora); got != c.want {
			t.Errorf("%s: %s, esperado %s", nome, got, c.want)
		}
	}
}

func TestPendencias(t *testing.T) {
	agora := time.Now()
	cert := &Certificado{CNPJ: "11222333000181", ValidoDe: agora.AddDate(-1, 0, 0), ValidoAte: agora.AddDate(1, 0, 0)}
	c := Cliente{CNPJ: "11222333000181", Regime: dps.MEEPP, Apuracao: dps.ApuracaoTudoPeloSN}

	p := Pendencias(c, nil, nil, agora)
	quer := []string{"falta o certificado", "falta o % aproximado de tributos do Simples", "falta cadastrar um serviço"}
	if len(p) != len(quer) {
		t.Fatalf("pendências: %v", p)
	}

	c.PercentualTributosSN = pct(600)
	servicos := []Servico{{Apelido: "Corte", Padrao: false}}
	if p := Pendencias(c, servicos, cert, agora); len(p) != 1 || p[0] != "falta escolher o serviço padrão" {
		t.Fatalf("sem padrão: %v", p)
	}
	servicos[0].Padrao = true
	if p := Pendencias(c, servicos, cert, agora); len(p) != 1 || p[0] != "falta código NBS no serviço padrão" {
		t.Fatalf("sem NBS: %v", p)
	}
	servicos[0].CodigoNBS = "126011100"
	if p := Pendencias(c, servicos, cert, agora); len(p) != 0 {
		t.Fatalf("deveria estar pronto: %v", p)
	}
}

func TestNormalizarServicoIBSCBS(t *testing.T) {
	hoje := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	base := func() Servico {
		return Servico{Apelido: "Corte", CodigoTributacaoNacional: "060101", CodigoNBS: "126021000", Descricao: "Corte"}
	}

	s := base()
	s.CIndOp, s.CST, s.CClassTrib = "03.01.01", "000", "000.001"
	if erros := s.normalizar(hoje); erros != nil {
		t.Fatal(erros)
	}
	if !s.TemIBSCBS() || s.CIndOp != "030101" || s.CClassTrib != "000001" {
		t.Fatalf("normalização: %+v", s)
	}
	if sem := base(); sem.normalizar(hoje) != nil || sem.TemIBSCBS() {
		t.Fatal("sem IBS/CBS continua valendo")
	}

	casos := map[string]struct {
		mudar  func(*Servico)
		campo  string
		trecho string
	}{
		"só um preenchido":     {func(s *Servico) { s.CClassTrib = "000001" }, "cIndOp", "preencha os três"},
		"sem NBS":              {func(s *Servico) { s.CodigoNBS, s.CIndOp, s.CST, s.CClassTrib = "", "030101", "000", "000001" }, "codigoNBS", "NBS"},
		"cIndOp encerrado":     {func(s *Servico) { s.CIndOp, s.CST, s.CClassTrib = "030103", "000", "000001" }, "cIndOp", "valeu até 06/12/2026"},
		"CST incompatível":     {func(s *Servico) { s.CIndOp, s.CST, s.CClassTrib = "030101", "200", "000001" }, "cst", "exige o CST 000"},
		"classificação errada": {func(s *Servico) { s.CIndOp, s.CST, s.CClassTrib = "030101", "000", "999999" }, "cClassTrib", "inexistente"},
	}
	for nome, c := range casos {
		t.Run(nome, func(t *testing.T) {
			s := base()
			c.mudar(&s)
			erros := s.normalizar(hoje)
			if !strings.Contains(erros[c.campo], c.trecho) {
				t.Fatalf("esperava %q em %s: %v", c.trecho, c.campo, erros)
			}
		})
	}
}

// Anexo do Simples: III por padrão; V só para ME/EPP; MEI volta ao padrão.
func TestNormalizarAnexoSimples(t *testing.T) {
	me := Cliente{CNPJ: "11.222.333/0001-81", RazaoSocial: "Salão da Ana", Regime: dps.MEEPP, Apuracao: dps.ApuracaoTudoPeloSN}
	if erros := me.Normalizar(); erros != nil || me.AnexoSimples != das.AnexoIII {
		t.Fatalf("padrão: %q %v", me.AnexoSimples, erros)
	}
	me.AnexoSimples = das.AnexoV
	if erros := me.Normalizar(); erros != nil || me.AnexoSimples != das.AnexoV {
		t.Fatalf("anexo V: %q %v", me.AnexoSimples, erros)
	}
	me.AnexoSimples = "IV"
	if erros := me.Normalizar(); erros["anexoSimples"] == "" {
		t.Fatalf("anexo inválido: %v", erros)
	}
	mei := Cliente{CNPJ: "11.222.333/0001-81", RazaoSocial: "Salão da Ana", Regime: dps.MEI, AnexoSimples: das.AnexoV}
	if erros := mei.Normalizar(); erros != nil || mei.AnexoSimples != das.AnexoIII {
		t.Fatalf("MEI: %q %v", mei.AnexoSimples, erros)
	}
}
