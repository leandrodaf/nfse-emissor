package fila

import (
	"strings"

	"github.com/leandrodaf/nfse-emissor/internal/sefin"
)

// oQueFazer explica em português o que fazer com as rejeições mais comuns
// (códigos do Anexo I, aba "RN DPS_NFS-e 1.01").
var oQueFazer = map[string]string{
	"E0008": "O relógio deste computador parece adiantado. Acerte a data e a hora e emita de novo.",
	"E0014": "Esta DPS já virou nota (o app vai buscar a chave).",
	"E0015": "A data do serviço é posterior à emissão. Corrija a data.",
	"E0037": "O município emissor não tem convênio. Confira o código IBGE no cadastro do cliente.",
	"E0038": "O convênio do município não está ativo.",
	"E0039": "O município não usa o emissor nacional para este regime. Confira o regime de apuração do cliente.",
	"E0041": "Para MEI, o município emissor tem de ser o do endereço no CNPJ. Confira o município no cadastro.",
	"E0121": "Erro interno do app (nome do prestador). Avise o suporte.",
	"E0160": "A situação no Simples informada não bate com o cadastro do Simples Nacional na data. Confira o regime do cliente.",
	"E0162": "MEI não informa regime de apuração. Confira o regime do cliente.",
	"E0166": "ME/EPP precisa do regime de apuração. Confira o cadastro do cliente.",
	"E0206": "O CPF do tomador é inválido. Corrija o CPF.",
	"E0207": "O CPF do tomador não existe na Receita. Confira o CPF.",
	"E0233": "Faltou o nome do tomador.",
	"E0316": "O código NBS não existe. Corrija o NBS do serviço.",
	"E0600": "MEI não pode informar alíquota.",
	"E0625": "Sem retenção, ME/EPP no Simples não informa alíquota.",
	"E0710": "MEI não informa o % aproximado de tributos do Simples. Confira o regime do cliente.",
	"E0712": "ME/EPP não usa o indicador de tributos. Confira o regime do cliente.",
	"E0714": "A assinatura foi recusada. Avise o suporte (pode ser o padrão de assinatura).",
	"E0715": "O certificado da assinatura foi recusado (vencido, revogado ou cadeia inválida). Troque o certificado.",
	"E1235": "O XML não passou no esquema do governo. Avise o suporte.",
	"E0840": "O prazo de cancelamento do município passou. Fale com a prefeitura ou emita nota de substituição.",
}

// TemExplicacao diz se o app já sabe explicar o código (os outros são
// candidatos a regra: viram explicação ou bloqueio na revisão).
func TemExplicacao(codigo string) bool {
	_, ok := oQueFazer[codigo]
	return ok
}

// Explicar monta a mensagem da rejeição para a tela: código, descrição do
// governo e o que fazer.
func Explicar(rej *sefin.Rejeicao) string {
	var partes []string
	for _, m := range rej.Mensagens {
		texto := m.String()
		if dica, ok := oQueFazer[m.Codigo]; ok {
			texto += " → " + dica
		}
		partes = append(partes, texto)
	}
	if len(partes) == 0 {
		return rej.Error()
	}
	return "Rejeitada pelo governo: " + strings.Join(partes, " | ")
}
