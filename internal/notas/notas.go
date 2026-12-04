// Package notas tem a nota lançada pela contadora (antes de virar DPS) e as
// regras do rascunho. Não acessa banco nem rede.
package notas

import (
	"strings"
	"time"
	"unicode/utf8"

	"github.com/leandrodaf/nfse-emissor/internal/clientes"
	"github.com/leandrodaf/nfse-emissor/internal/documento"
	"github.com/leandrodaf/nfse-emissor/internal/dps"
)

// Estado da nota do ponto de vista da contadora.
type Estado string

const (
	// Rascunho: lançada, pode ser editada. Uma nota rejeitada volta para cá
	// (mantendo a DPS e o número, que serão reaproveitados na correção).
	Rascunho Estado = "rascunho"
	// NaFila: confirmada na revisão; o trabalhador vai enviar. Só leitura.
	NaFila Estado = "na_fila"
	// Emitida: virou NFS-e.
	Emitida Estado = "emitida"
	// Atencao: a fila parou nesta nota (tentativas esgotadas, certificado
	// recusado...). Precisa de alguém olhar; pode voltar para a fila.
	Atencao Estado = "atencao"
)

// Origem do lançamento.
const (
	OrigemManual  = "manual"
	OrigemCSV     = "csv"
	OrigemColagem = "colagem"
)

// Nota lançada.
type Nota struct {
	ID        int64
	ClienteID int64
	// DataServico é a data do serviço; vira a data de competência (dCompet).
	DataServico time.Time
	Valor       dps.Centavos
	// ServicoID 0 = serviço padrão do cliente.
	ServicoID int64
	// Descricao vazia = descrição padrão do serviço.
	Descricao    string
	TomadorDoc   string
	TomadorNome  string
	TomadorEmail string
	// ProfissionalCNPJ: salão-parceiro, o profissional da nota (vazio = nenhum).
	ProfissionalCNPJ string
	Origem           string
	ImportacaoID     int64
	// Linha do arquivo importado (0 se não veio de arquivo).
	Linha int
	// AlertasImportacao: o que a importação interpretou com dúvida (vira pergunta na revisão).
	AlertasImportacao []string
	Estado            Estado
	// DPSID é o Id da DPS, quando a nota já foi numerada (nunca muda depois).
	DPSID string
	// Mensagem é o último retorno do governo ou da fila, explicado.
	Mensagem string
	CriadoEm time.Time

	// Substituição: esta nota substitui a nota emitida SubstituiNotaID (0 =
	// nota comum). Quando ela é emitida, o governo cancela a anterior.
	SubstituiNotaID int64
	// SubstMotivo é o código do motivo (dps.MotivoSubstituicao).
	SubstMotivo        string
	SubstJustificativa string
	// SubstOrigem: quem originou (cliente | escritorio), como no cancelamento.
	SubstOrigem string
}

// Editavel diz se a nota ainda pode ser alterada ou apagada.
func (n Nota) Editavel() bool { return n.Estado == Rascunho }

// Normalizar limpa e valida a nota. Os nomes dos campos são os da tela.
func (n *Nota) Normalizar(agora time.Time) clientes.ErrosCampo {
	erros := clientes.ErrosCampo{}
	if n.DataServico.IsZero() {
		erros["dataServico"] = "informe a data do serviço"
	} else {
		n.DataServico = Dia(n.DataServico)
		if n.DataServico.After(Dia(agora)) {
			erros["dataServico"] = "a data do serviço não pode ser futura"
		}
	}
	if n.Valor <= 0 {
		erros["valor"] = "informe o valor da nota"
	}
	n.Descricao = strings.TrimSpace(n.Descricao)
	if utf8.RuneCountInString(n.Descricao) > 2000 {
		erros["descricao"] = "a descrição tem até 2000 caracteres"
	}
	if p := strings.TrimSpace(n.ProfissionalCNPJ); p != "" {
		if cnpj, err := documento.NormalizarCNPJ(p); err != nil {
			erros["profissionalCnpj"] = "CNPJ do profissional: " + err.Error()
		} else {
			n.ProfissionalCNPJ = cnpj
		}
	} else {
		n.ProfissionalCNPJ = ""
	}
	n.TomadorNome = strings.Join(strings.Fields(n.TomadorNome), " ")
	n.TomadorEmail = strings.TrimSpace(n.TomadorEmail)
	doc := documento.Limpar(n.TomadorDoc)
	switch len(doc) {
	case 0:
		n.TomadorDoc = ""
	case 11:
		if v, err := documento.NormalizarCPF(doc); err != nil {
			erros["tomadorDoc"] = err.Error()
		} else {
			n.TomadorDoc = v
		}
	case 14:
		if v, err := documento.NormalizarCNPJ(doc); err != nil {
			erros["tomadorDoc"] = err.Error()
		} else {
			n.TomadorDoc = v
		}
	default:
		erros["tomadorDoc"] = "informe CPF (11 dígitos) ou CNPJ (14)"
	}
	if n.TomadorDoc != "" && n.TomadorNome == "" {
		erros["tomadorNome"] = "o nome é obrigatório quando há CPF/CNPJ"
	}
	if utf8.RuneCountInString(n.TomadorNome) > 300 {
		erros["tomadorNome"] = "o nome tem até 300 caracteres"
	}
	if n.TomadorEmail != "" && (!strings.Contains(n.TomadorEmail, "@") || strings.ContainsAny(n.TomadorEmail, " ,;")) {
		erros["tomadorEmail"] = "e-mail inválido"
	}
	if len(erros) > 0 {
		return erros
	}
	return nil
}

// Dia devolve só a data (meia-noite) no fuso de Brasília.
func Dia(t time.Time) time.Time {
	l := t.In(dps.FusoBrasilia)
	return time.Date(l.Year(), l.Month(), l.Day(), 0, 0, 0, 0, dps.FusoBrasilia)
}

// Competencia é o mês de competência (primeiro dia do mês da data do serviço).
func Competencia(t time.Time) time.Time {
	d := Dia(t)
	return time.Date(d.Year(), d.Month(), 1, 0, 0, 0, 0, dps.FusoBrasilia)
}
