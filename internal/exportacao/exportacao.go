// Package exportacao leva as notas emitidas do mês para o sistema contábil
// ou fiscal do escritório (Domínio, Questor, Alterdata, SCI, Contmatic,
// Fortes…).
//
// É o núcleo da exportação: a nota neutra (Nota), lida do XML como foi
// autorizado, e a porta Leiaute, que escreve o arquivo de um sistema. Cada
// formato é um adaptador registrado em Leiautes; a aplicação (desktop hoje,
// web amanhã) só escolhe o leiaute, junta as notas e salva o arquivo.
//
// Leiaute próprio de um sistema contábil só entra com especificação pública
// do fornecedor e exemplos para os testes. Até aqui nenhum foi incluído: os
// principais sistemas importam o XML da NFS-e do padrão nacional direto (ver
// AjudaImportacao), e a planilha completa cobre quem importa planilha.
package exportacao

import (
	"io"
	"slices"
	"strings"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/dps"
)

// Situacao da nota no momento da exportação.
type Situacao string

const (
	// Emitida: nota válida.
	Emitida Situacao = "emitida"
	// Cancelada: o evento de cancelamento (e101101) foi registrado no governo.
	Cancelada Situacao = "cancelada"
	// CancelamentoEmAndamento: o pedido foi enviado e o governo ainda não
	// confirmou; para a contabilidade a nota continua valendo.
	CancelamentoEmAndamento Situacao = "cancelamento em andamento"
)

// Nota é a nota emitida num formato neutro, que todo leiaute entende.
// Os campos fiscais vêm do XML autorizado (CompletarDoXML); o que o XML não
// tem (razão social do cadastro, situação, datas do app) vem do banco.
type Nota struct {
	// DeMesAnterior: nota de competência anterior que entrou na exportação
	// porque foi cancelada no mês exportado (o mês dela já pode ter ido para
	// a contabilidade como emitida).
	DeMesAnterior bool

	PrestadorCNPJ  string
	PrestadorRazao string
	PrestadorIM    string

	Serie      int
	NumeroDPS  int64
	IDDPS      string
	NumeroNFSe string
	// ChaveAcesso: os 50 caracteres da chave (sem o prefixo "NFS").
	ChaveAcesso string
	// EmitidaEm: dhProc da NFS-e (sem o XML, a hora em que o app registrou).
	EmitidaEm   time.Time
	Competencia time.Time

	Situacao    Situacao
	CanceladaEm time.Time
	// CanceladaAposFechamento: o cancelamento veio depois do fechamento do
	// mês da nota (o mês já tinha sido cobrado com ela).
	CanceladaAposFechamento bool

	TomadorDoc       string // só dígitos (ou letras do CNPJ alfanumérico); vazio = não identificado
	TomadorNome      string
	TomadorMunicipio string
	TomadorUF        string

	CodigoTributacao   string // cTribNac
	CodigoNBS          string
	MunicipioPrestacao string // código IBGE

	Valor dps.Centavos // vServ
	// Os valores abaixo só existem quando o XML os traz (nil = não informado).
	Deducoes     *dps.Centavos   // vCalcDR (ou vDR da DPS)
	BaseCalculo  *dps.Centavos   // vBC do ISSQN
	AliquotaISS  *dps.Percentual // pAliqAplic (ou pAliq da DPS)
	ValorISS     *dps.Centavos   // vISSQN
	ValorLiquido *dps.Centavos   // vLiq
	ISSRetido    bool            // tpRetISSQN 2 (tomador) ou 3 (intermediário)

	MunicipioIncidencia     string // cLocIncid
	MunicipioIncidenciaNome string // xLocIncid

	IBSCBS *IBSCBS
	Cotas  *CotasSalao

	// Descricao do serviço como foi na nota, sem o trecho das cotas do
	// salão-parceiro (que vai em Cotas).
	Descricao string

	XMLNFSe         []byte // vazio se o governo não devolveu
	XMLDPS          []byte
	XMLCancelamento []byte // evento registrado; vazio se não houver
}

// IBSCBS: os códigos declarados na DPS e, quando a NFS-e traz, as bases,
// alíquotas efetivas e valores calculados pela Sefin.
type IBSCBS struct {
	CIndOp     string
	CST        string
	CClassTrib string

	BaseCalculo  *dps.Centavos
	AliquotaUF   *dps.Percentual // pAliqEfetUF
	AliquotaMun  *dps.Percentual // pAliqEfetMun
	AliquotaCBS  *dps.Percentual // pAliqEfetCBS
	ValorIBSUF   *dps.Centavos
	ValorIBSMun  *dps.Centavos
	ValorIBS     *dps.Centavos // vIBSTot
	ValorCBS     *dps.Centavos
	ValorTotalNF *dps.Centavos // vTotNF
}

// CotasSalao do salão-parceiro (Lei 13.352/2016), como saíram na
// discriminação do serviço.
type CotasSalao struct {
	CotaSalao        dps.Centavos
	ProfissionalNome string
	ProfissionalCNPJ string
	CotaProfissional dps.Centavos
}

// Leiaute é a porta da exportação: um formato de arquivo que algum sistema
// contábil ou fiscal importa.
type Leiaute interface {
	// Codigo estável (vai da tela ao backend e não muda).
	Codigo() string
	// Nome curto para a lista.
	Nome() string
	// Descricao de uma ou duas frases: para quem é e o que leva.
	Descricao() string
	// Extensao do arquivo, com o ponto (".csv", ".zip").
	Extensao() string
	// Escrever grava o arquivo das notas (já ordenadas).
	Escrever(w io.Writer, notas []Nota) error
}

// registro dos leiautes, na ordem em que aparecem na tela.
var registro = []Leiaute{PlanilhaCompleta{}, XMLsZIP{}}

// Leiautes registrados, na ordem da tela.
func Leiautes() []Leiaute { return slices.Clone(registro) }

// Buscar o leiaute pelo código.
func Buscar(codigo string) (Leiaute, bool) {
	for _, l := range registro {
		if l.Codigo() == codigo {
			return l, true
		}
	}
	return nil, false
}

// AjudaImportacao: o que dizer na tela sobre os sistemas contábeis.
// Fontes (páginas de suporte dos fornecedores, consultadas em 12/2026):
//   - Domínio (Thomson Reuters), "Leiaute: Importação de NFS-e Padrão Nacional":
//     https://suporte.dominioatendimento.com/central/faces/solucao.html?codigo=10103
//     e "Como configurar importação NFS-e Padrão Nacional?":
//     https://suporte.dominioatendimento.com/central/faces/solucao.html?codigo=10162
//   - Alterdata, "Importação de NFS-e cancelada — Portal Nacional" (o XML do
//     cancelamento vai junto, na mesma pasta):
//     https://ajuda.alterdata.com.br/prosoftanalisadorfiscal/f2010-importacao-de-nfs-e-cancelada-portal-nacional-382075474.html
//
// O Domínio também publica um leiaute TXT próprio ("Domínio Sistemas com
// Separador", solucao.html?codigo=672), mas os registros de serviço (3000 em
// diante) pedem o código do acumulador configurado em cada empresa no Domínio
// e não puderam ser conferidos campo a campo com exemplos: não foi
// implementado (o XML nacional cobre o Domínio).
const AjudaImportacao = "Domínio e Alterdata importam o XML da NFS-e do padrão nacional direto " +
	"(no Domínio: NFS-e Arquivo XML – Padrão Nacional; na Alterdata: NFS-e Nacional – Serviços Prestados). " +
	"O ZIP leva o XML do cancelamento junto da nota, na mesma pasta, como a Alterdata pede. Para os outros sistemas, " +
	"confira no suporte deles se importam o XML nacional; senão, use a planilha."

// Ordenar: por prestador, competência e número da DPS; as notas de mês
// anterior (canceladas neste mês) vão no fim.
func Ordenar(notas []Nota) {
	slices.SortStableFunc(notas, func(a, b Nota) int {
		if a.DeMesAnterior != b.DeMesAnterior {
			if a.DeMesAnterior {
				return 1
			}
			return -1
		}
		if c := strings.Compare(a.PrestadorCNPJ, b.PrestadorCNPJ); c != 0 {
			return c
		}
		if c := a.Competencia.Compare(b.Competencia); c != 0 {
			return c
		}
		if a.Serie != b.Serie {
			return a.Serie - b.Serie
		}
		switch {
		case a.NumeroDPS < b.NumeroDPS:
			return -1
		case a.NumeroDPS > b.NumeroDPS:
			return 1
		}
		return 0
	})
}
