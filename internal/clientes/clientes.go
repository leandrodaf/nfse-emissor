// Package clientes tem as regras do cadastro de clientes (prestadores):
// validação campo a campo, situação do certificado e o que falta para o
// cliente ficar "pronto para emitir". Não acessa banco nem rede.
package clientes

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/leandrodaf/nfse-emissor/internal/ambiente"
	"github.com/leandrodaf/nfse-emissor/internal/das"
	"github.com/leandrodaf/nfse-emissor/internal/documento"
	"github.com/leandrodaf/nfse-emissor/internal/dps"
	"github.com/leandrodaf/nfse-emissor/internal/rtc"
)

// MunicipioPadrao é Diadema/SP (código IBGE conferido na API do IBGE).
const MunicipioPadrao = "3513801"

// DiasAvisoVencimento: a partir de quantos dias antes do vencimento o selo fica amarelo.
const DiasAvisoVencimento = 30

// Cliente é o prestador de serviço que emite as notas.
type Cliente struct {
	ID                 int64
	CNPJ               string
	RazaoSocial        string
	InscricaoMunicipal string
	Email              string
	Telefone           string
	// Municipio é o código IBGE do município emissor (cLocEmi).
	Municipio string
	Regime    dps.Regime
	// Apuracao e PercentualTributosSN só valem para ME/EPP.
	Apuracao             dps.RegimeApuracao
	PercentualTributosSN *dps.Percentual
	// Serie da DPS usada por este computador (1 a 49999).
	Serie    int
	Ambiente ambiente.Ambiente
	// LimiteAnual de faturamento (0 = o do regime) e AlertaLimite, o
	// percentual em que a revisão pergunta (0 = AlertaLimitePadrao).
	LimiteAnual  dps.Centavos
	AlertaLimite int
	// ISSRetido: quando o tomador é empresa (CNPJ), ele retém o ISS e a nota
	// leva a alíquota AliquotaISS (só ME/EPP; pessoa física segue sem retenção).
	ISSRetido   bool
	AliquotaISS dps.Percentual
	// SalaoParceiro: o cliente é salão-parceiro (as notas dividem o valor em cotas).
	SalaoParceiro bool
	// AnexoSimples (III ou V) só vale para ME/EPP: é a tabela da estimativa do DAS.
	AnexoSimples das.Anexo
}

// Limites anuais de faturamento do Simples Nacional.
const (
	LimiteMEI          dps.Centavos = 81_000_00
	LimiteMEEPP        dps.Centavos = 4_800_000_00
	AlertaLimitePadrao              = 80
)

// Limite anual que vale para o cliente (o dele ou o do regime).
func (c Cliente) Limite() dps.Centavos {
	switch {
	case c.LimiteAnual > 0:
		return c.LimiteAnual
	case c.Regime == dps.MEEPP:
		return LimiteMEEPP
	default:
		return LimiteMEI
	}
}

// Alerta: o percentual do limite em que a revisão pergunta.
func (c Cliente) Alerta() int {
	if c.AlertaLimite > 0 {
		return c.AlertaLimite
	}
	return AlertaLimitePadrao
}

// Servico prestado pelo cliente, usado como padrão ao lançar notas.
type Servico struct {
	ID        int64
	ClienteID int64
	// Apelido é como o CSV e a tela se referem ao serviço ("Corte").
	Apelido                  string
	CodigoTributacaoNacional string
	CodigoNBS                string
	Descricao                string
	ValorPadrao              *dps.Centavos
	Padrao                   bool
	// IBS/CBS (Reforma Tributária): os três juntos ou nenhum. Com eles, a DPS
	// leva o grupo IBSCBS; os códigos são conferidos nas tabelas oficiais (rtc).
	CIndOp     string
	CST        string
	CClassTrib string
}

// TemIBSCBS diz se o serviço declara o grupo IBS/CBS.
func (s Servico) TemIBSCBS() bool { return s.CIndOp != "" || s.CST != "" || s.CClassTrib != "" }

// Certificado é o resumo do A1 guardado no cofre (sem a chave).
type Certificado struct {
	Titular   string
	Emissor   string
	CNPJ      string
	ValidoDe  time.Time
	ValidoAte time.Time
	// Procuracao: é o certificado do escritório, que representa o cliente por
	// procuração eletrônica (o CNPJ dele não precisa ser o do cliente).
	Procuracao bool
}

// ErrosCampo liga o nome do campo (o mesmo usado na tela) à mensagem.
type ErrosCampo map[string]string

func (e ErrosCampo) Error() string {
	partes := make([]string, 0, len(e))
	for _, campo := range slices.Sorted(maps.Keys(e)) {
		partes = append(partes, campo+": "+e[campo])
	}
	return "cadastro inválido: " + strings.Join(partes, "; ")
}

// Normalizar limpa e valida o cliente. Campos que não se aplicam ao regime
// são zerados (MEI não tem apuração nem % do Simples). Devolve nil se estiver tudo certo.
func (c *Cliente) Normalizar() ErrosCampo {
	erros := ErrosCampo{}

	if cnpj, err := documento.NormalizarCNPJ(c.CNPJ); err != nil {
		erros["cnpj"] = err.Error()
	} else {
		c.CNPJ = cnpj
	}

	c.RazaoSocial = strings.Join(strings.Fields(c.RazaoSocial), " ")
	if n := utf8.RuneCountInString(c.RazaoSocial); n < 2 || n > 300 {
		erros["razaoSocial"] = "informe a razão social (até 300 caracteres)"
	}

	c.InscricaoMunicipal = strings.TrimSpace(c.InscricaoMunicipal)
	if utf8.RuneCountInString(c.InscricaoMunicipal) > 15 {
		erros["inscricaoMunicipal"] = "a inscrição municipal tem até 15 caracteres"
	}

	c.Email = strings.TrimSpace(c.Email)
	if c.Email != "" && (!strings.Contains(c.Email, "@") || strings.ContainsAny(c.Email, " ,;") || utf8.RuneCountInString(c.Email) > 80) {
		erros["email"] = "e-mail inválido"
	}
	c.Telefone = strings.TrimSpace(c.Telefone)

	if c.Municipio == "" {
		c.Municipio = MunicipioPadrao
	}
	if !soDigitos(c.Municipio, 7) {
		erros["municipio"] = "código IBGE do município tem 7 dígitos"
	}

	if c.AnexoSimples == "" || c.Regime != dps.MEEPP {
		c.AnexoSimples = das.AnexoIII
	}
	switch c.Regime {
	case dps.MEI:
		c.Apuracao = 0
		c.PercentualTributosSN = nil
	case dps.MEEPP:
		if !c.AnexoSimples.Valido() {
			erros["anexoSimples"] = "escolha o Anexo III ou o Anexo V"
		}
		switch c.Apuracao {
		case dps.ApuracaoTudoPeloSN, dps.ApuracaoISSForaDoSN, dps.ApuracaoTudoForaDoSN:
		default:
			erros["apuracao"] = "ME/EPP precisa do regime de apuração do Simples"
		}
		if p := c.PercentualTributosSN; p != nil && (*p < 0 || *p > 9999) {
			erros["percentualTributosSN"] = "o percentual vai de 0,00% a 99,99%"
		}
	default:
		erros["regime"] = "escolha MEI ou ME/EPP"
	}

	if c.Serie == 0 {
		c.Serie = 1
	}
	if c.Serie < dps.SerieMinima || c.Serie > dps.SerieMaxima {
		erros["serie"] = fmt.Sprintf("a série vai de %d a %d", dps.SerieMinima, dps.SerieMaxima)
	}

	if c.ISSRetido {
		if c.Regime != dps.MEEPP {
			erros["issRetido"] = "MEI não tem ISS retido"
		} else if c.AliquotaISS < dps.AliquotaISSMinima || c.AliquotaISS > dps.AliquotaISSMaxima {
			erros["aliquotaISS"] = "informe a alíquota do ISS, de 2,00 a 5,00"
		}
	} else {
		c.AliquotaISS = 0
	}
	if c.Ambiente == 0 {
		c.Ambiente = ambiente.Padrao
	}
	if !c.Ambiente.Valido() {
		erros["ambiente"] = "ambiente inválido"
	}

	if len(erros) > 0 {
		return erros
	}
	return nil
}

// Normalizar limpa e valida o serviço (códigos de IBS/CBS conferidos na data de hoje).
func (s *Servico) Normalizar() ErrosCampo { return s.normalizar(time.Now()) }

func (s *Servico) normalizar(agora time.Time) ErrosCampo {
	erros := ErrosCampo{}
	s.Apelido = strings.Join(strings.Fields(s.Apelido), " ")
	if n := utf8.RuneCountInString(s.Apelido); n < 1 || n > 40 {
		erros["apelido"] = "dê um apelido curto ao serviço (até 40 caracteres), ex.: Corte"
	}
	s.CodigoTributacaoNacional = documento.Limpar(s.CodigoTributacaoNacional)
	if !soDigitos(s.CodigoTributacaoNacional, 6) {
		erros["codigoTributacaoNacional"] = "o código de tributação nacional tem 6 dígitos (cabeleireiro: 060101)"
	}
	s.CodigoNBS = documento.Limpar(s.CodigoNBS)
	if s.CodigoNBS != "" && !soDigitos(s.CodigoNBS, 9) {
		erros["codigoNBS"] = "o código NBS tem 9 dígitos"
	}
	s.Descricao = strings.TrimSpace(s.Descricao)
	if n := utf8.RuneCountInString(s.Descricao); n < 1 || n > 2000 {
		erros["descricao"] = "informe a descrição padrão (até 2000 caracteres)"
	}
	if v := s.ValorPadrao; v != nil && *v <= 0 {
		erros["valorPadrao"] = "o valor padrão deve ser maior que zero (ou deixe em branco)"
	}
	s.normalizarIBSCBS(agora, erros)
	if len(erros) > 0 {
		return erros
	}
	return nil
}

// SituacaoCertificado é a cor do selo na lista de clientes.
type SituacaoCertificado string

const (
	CertificadoOK           SituacaoCertificado = "ok"             // verde
	CertificadoVenceEmBreve SituacaoCertificado = "vence_em_breve" // amarelo
	CertificadoVencido      SituacaoCertificado = "vencido"        // vermelho
	CertificadoOutroCNPJ    SituacaoCertificado = "outro_cnpj"     // vermelho
	CertificadoAusente      SituacaoCertificado = "ausente"        // vermelho
)

// Situacao do certificado do cliente na data agora.
func Situacao(cert *Certificado, cnpjCliente string, agora time.Time) SituacaoCertificado {
	switch {
	case cert == nil:
		return CertificadoAusente
	case !cert.Procuracao && cert.CNPJ != cnpjCliente:
		return CertificadoOutroCNPJ
	case !agora.Before(cert.ValidoAte) || agora.Before(cert.ValidoDe):
		return CertificadoVencido
	case cert.ValidoAte.Sub(agora) <= DiasAvisoVencimento*24*time.Hour:
		return CertificadoVenceEmBreve
	default:
		return CertificadoOK
	}
}

// Pendencias lista o que falta para o cliente poder emitir, em frases curtas
// para a tela ("falta código NBS"). Lista vazia = pronto para emitir.
func Pendencias(c Cliente, servicos []Servico, cert *Certificado, agora time.Time) []string {
	var p []string
	switch Situacao(cert, c.CNPJ, agora) {
	case CertificadoAusente:
		p = append(p, "falta o certificado")
	case CertificadoVencido:
		if cert.Procuracao {
			p = append(p, "certificado do escritório vencido (emissão por procuração)")
		} else {
			p = append(p, "certificado vencido")
		}
	case CertificadoOutroCNPJ:
		p = append(p, "certificado de outro CNPJ")
	}
	if c.Regime == dps.MEEPP && c.PercentualTributosSN == nil {
		p = append(p, "falta o % aproximado de tributos do Simples")
	}
	var padrao *Servico
	for i := range servicos {
		if servicos[i].Padrao {
			padrao = &servicos[i]
		}
	}
	switch {
	case len(servicos) == 0:
		p = append(p, "falta cadastrar um serviço")
	case padrao == nil:
		p = append(p, "falta escolher o serviço padrão")
	case padrao.CodigoNBS == "":
		p = append(p, "falta código NBS no serviço padrão")
	}
	return p
}

func soDigitos(s string, tamanho int) bool {
	if len(s) != tamanho {
		return false
	}
	for i := range len(s) {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// normalizarIBSCBS confere o grupo IBS/CBS: formato, todos ou nenhum, NBS
// presente e códigos existentes e compatíveis nas tabelas oficiais em agora.
// Combinação fora do Anexo VIII não impede salvar (a revisão avisa).
func (s *Servico) normalizarIBSCBS(agora time.Time, erros ErrosCampo) {
	s.CIndOp = documento.Limpar(s.CIndOp)
	s.CST = documento.Limpar(s.CST)
	s.CClassTrib = documento.Limpar(s.CClassTrib)
	if !s.TemIBSCBS() {
		return
	}
	formato := map[string]struct {
		valor   *string
		tamanho int
		msg     string
	}{
		"cIndOp":     {&s.CIndOp, 6, "o indicador de operação (cIndOp) tem 6 dígitos"},
		"cst":        {&s.CST, 3, "o CST do IBS/CBS tem 3 dígitos"},
		"cClassTrib": {&s.CClassTrib, 6, "a classificação tributária (cClassTrib) tem 6 dígitos"},
	}
	ok := true
	for campo, f := range formato {
		if !soDigitos(*f.valor, f.tamanho) {
			erros[campo] = f.msg + " (preencha os três ou deixe os três em branco)"
			ok = false
		}
	}
	if s.CodigoNBS == "" {
		erros["codigoNBS"] = "para declarar IBS/CBS, informe o código NBS (o indicador de operação depende dela)"
	}
	if !ok {
		return
	}
	for _, p := range rtc.Oficiais().ConferirServico(s.CodigoTributacaoNacional, s.CodigoNBS, s.CIndOp, s.CST, s.CClassTrib, agora) {
		if _, ja := erros[p.Campo]; p.Grave && !ja {
			erros[p.Campo] = p.Mensagem
		}
	}
}
