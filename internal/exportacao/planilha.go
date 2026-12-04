package exportacao

import (
	"encoding/csv"
	"io"
	"strconv"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/dps"
	"github.com/leandrodaf/nfse-emissor/internal/formato"
)

// PlanilhaCompleta: CSV com ponto e vírgula, UTF-8 com BOM (o Excel abre com
// acentos) e números no formato brasileiro sem milhar ("1234,56"). Uma linha
// por nota, sem linha de total, para servir também à importação de planilha
// dos sistemas contábeis.
type PlanilhaCompleta struct{}

// Codigo do leiaute.
func (PlanilhaCompleta) Codigo() string { return "planilha-completa" }

// Nome na tela.
func (PlanilhaCompleta) Nome() string { return "Planilha contábil completa (CSV)" }

// Extensao do arquivo.
func (PlanilhaCompleta) Extensao() string { return ".csv" }

// Descricao na tela.
func (PlanilhaCompleta) Descricao() string {
	return "Uma linha por nota com tudo o que a contabilidade lança: números, chave, datas, situação e " +
		"cancelamento, tomador, códigos, valores e retenção do ISS, IBS/CBS e cotas do salão-parceiro. " +
		"Abre no Excel e serve para sistemas que importam planilha."
}

// colunasPlanilha na ordem do arquivo.
var colunasPlanilha = []string{
	"registro",
	"prestador_cnpj", "prestador_razao_social", "prestador_inscricao_municipal",
	"serie_dps", "numero_dps", "numero_nfse", "chave_acesso",
	"data_emissao", "data_competencia",
	"situacao", "data_cancelamento", "cancelada_apos_fechamento",
	"tomador_documento", "tomador_nome", "tomador_municipio", "tomador_uf",
	"codigo_tributacao_nacional", "codigo_nbs", "municipio_prestacao",
	"valor_servico", "deducoes", "base_calculo_iss", "aliquota_iss", "valor_iss", "iss_retido", "valor_liquido",
	"municipio_incidencia_codigo", "municipio_incidencia",
	"ibscbs_cind_op", "ibscbs_cst", "ibscbs_cclasstrib", "ibscbs_base_calculo",
	"ibs_uf_aliquota", "ibs_mun_aliquota", "cbs_aliquota", "ibs_uf_valor", "ibs_mun_valor", "ibs_valor", "cbs_valor",
	"total_nf_com_ibscbs",
	"salao_cota_parte", "profissional_parceiro_nome", "profissional_parceiro_cnpj", "profissional_parceiro_cota_parte",
	"descricao",
}

// Escrever o CSV.
func (PlanilhaCompleta) Escrever(w io.Writer, notas []Nota) error {
	if _, err := io.WriteString(w, "\ufeff"); err != nil {
		return err
	}
	c := csv.NewWriter(w)
	c.Comma = ';'
	c.UseCRLF = true // o Excel e os importadores do Windows esperam CRLF
	if err := c.Write(colunasPlanilha); err != nil {
		return err
	}
	for _, n := range notas {
		if err := c.Write(linhaPlanilha(n)); err != nil {
			return err
		}
	}
	c.Flush()
	return c.Error()
}

func linhaPlanilha(n Nota) []string {
	registro := "nota do mês"
	if n.DeMesAnterior {
		registro = "cancelamento de nota de mês anterior"
	}
	cancelamento, aposFechamento := "", ""
	if n.Situacao == Cancelada {
		cancelamento = dataHora(n.CanceladaEm)
		aposFechamento = simNao(n.CanceladaAposFechamento)
	}
	var tomadorDoc string
	if n.TomadorDoc != "" {
		tomadorDoc = documentoFormatado(n.TomadorDoc)
	}
	l := []string{
		registro,
		formato.CNPJ(n.PrestadorCNPJ), n.PrestadorRazao, n.PrestadorIM,
		inteiro(int64(n.Serie)), inteiro(n.NumeroDPS), n.NumeroNFSe, n.ChaveAcesso,
		dataHora(n.EmitidaEm), data(n.Competencia),
		string(n.Situacao), cancelamento, aposFechamento,
		tomadorDoc, n.TomadorNome, n.TomadorMunicipio, n.TomadorUF,
		n.CodigoTributacao, n.CodigoNBS, n.MunicipioPrestacao,
		formato.Decimal(int64(n.Valor)), dinheiro(n.Deducoes), dinheiro(n.BaseCalculo), pct(n.AliquotaISS),
		dinheiro(n.ValorISS), simNao(n.ISSRetido), dinheiro(n.ValorLiquido),
		n.MunicipioIncidencia, n.MunicipioIncidenciaNome,
	}
	if x := n.IBSCBS; x != nil {
		l = append(l, x.CIndOp, x.CST, x.CClassTrib, dinheiro(x.BaseCalculo),
			pct(x.AliquotaUF), pct(x.AliquotaMun), pct(x.AliquotaCBS),
			dinheiro(x.ValorIBSUF), dinheiro(x.ValorIBSMun), dinheiro(x.ValorIBS), dinheiro(x.ValorCBS),
			dinheiro(x.ValorTotalNF))
	} else {
		l = append(l, "", "", "", "", "", "", "", "", "", "", "", "")
	}
	if c := n.Cotas; c != nil {
		l = append(l, formato.Decimal(int64(c.CotaSalao)), c.ProfissionalNome, formato.CNPJ(c.ProfissionalCNPJ),
			formato.Decimal(int64(c.CotaProfissional)))
	} else {
		l = append(l, "", "", "", "")
	}
	return append(l, n.Descricao)
}

func inteiro(v int64) string {
	if v == 0 {
		return ""
	}
	return strconv.FormatInt(v, 10)
}

func dinheiro(v *dps.Centavos) string {
	if v == nil {
		return ""
	}
	return formato.Decimal(int64(*v))
}

func pct(v *dps.Percentual) string {
	if v == nil {
		return ""
	}
	return formato.Decimal(int64(*v))
}

func simNao(b bool) string {
	if b {
		return "sim"
	}
	return "não"
}

// data no formato dd/mm/aaaa (fuso de Brasília); vazio se não houver.
func data(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.In(dps.FusoBrasilia).Format("02/01/2006")
}

// dataHora no formato dd/mm/aaaa hh:mm (fuso de Brasília); vazio se não houver.
func dataHora(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.In(dps.FusoBrasilia).Format("02/01/2006 15:04")
}

// documentoFormatado: CPF ou CNPJ com a pontuação (outros como vieram).
func documentoFormatado(d string) string {
	switch len(d) {
	case 14:
		return formato.CNPJ(d)
	case 11:
		return d[:3] + "." + d[3:6] + "." + d[6:9] + "-" + d[9:]
	default:
		return d
	}
}
