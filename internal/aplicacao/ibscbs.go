package aplicacao

import (
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/documento"
	"github.com/leandrodaf/nfse-emissor/internal/rtc"
)

// OpcaoIBSCBS é uma combinação admitida pelas tabelas oficiais, pronta para a
// tela oferecer (o texto já vem montado).
type OpcaoIBSCBS struct {
	CIndOp     string `json:"cIndOp"`
	CST        string `json:"cst"`
	CClassTrib string `json:"cClassTrib"`
	// Titulo: local de incidência ("Estabelecimento do Prestador/Fornecedor").
	Titulo string `json:"titulo"`
	// Detalhe: CST e classificação por extenso.
	Detalhe string `json:"detalhe"`
	// ValeAte: "06/12/2026" quando a tabela oficial já tem data para a
	// combinação deixar de valer; vazio = sem fim previsto.
	ValeAte string `json:"valeAte,omitempty"`
}

// SugestaoIBSCBS responde à tela do serviço.
type SugestaoIBSCBS struct {
	Opcoes []OpcaoIBSCBS `json:"opcoes"`
	// DescricaoNBS ajuda a conferir se a NBS digitada é a do serviço.
	DescricaoNBS string `json:"descricaoNBS"`
	// Aviso quando não há o que sugerir (sem NBS, NBS de outro item etc.).
	Aviso string `json:"aviso,omitempty"`
	// Fonte: versão das tabelas oficiais embutidas no app.
	Fonte string `json:"fonte"`
}

// SugerirIBSCBS lista, pelas tabelas oficiais da Reforma Tributária (Anexo
// VIII da NFS-e), as combinações de indicador de operação, CST e
// classificação admitidas hoje para o código de tributação e a NBS.
func (a *App) SugerirIBSCBS(codigoTributacaoNacional, codigoNBS string) SugestaoIBSCBS {
	return sugerirIBSCBS(rtc.Oficiais(), documento.Limpar(codigoTributacaoNacional), documento.Limpar(codigoNBS), time.Now())
}

func sugerirIBSCBS(t *rtc.Tabelas, cTribNac, nbs string, agora time.Time) SugestaoIBSCBS {
	r := SugestaoIBSCBS{Opcoes: []OpcaoIBSCBS{}, Fonte: "Tabelas da Receita Federal, base " + t.Origem.VersaoBase}
	if len(cTribNac) != 6 {
		r.Aviso = "Informe o código de tributação nacional (6 dígitos) para ver as opções."
		return r
	}
	if nbs == "" {
		r.Aviso = "Informe o código NBS do serviço: o indicador de operação depende dela."
		return r
	}
	if n, ok := t.DescricaoNBS(nbs, agora); ok {
		r.DescricaoNBS = n.Descricao
	} else {
		r.Aviso = "NBS " + nbs + " não existe na tabela oficial vigente."
		return r
	}
	for _, s := range t.Sugerir(cTribNac, nbs, agora) {
		o := OpcaoIBSCBS{CIndOp: s.CIndOp, CST: s.CST, CClassTrib: s.CClassTrib,
			Titulo:  s.LocalIncidencia,
			Detalhe: "CST " + s.CST + " (" + s.DescricaoCST + ") · cClassTrib " + s.CClassTrib + " (" + s.DescricaoClass + ")"}
		if d, err := time.Parse("2006-01-02", s.ValeAte); err == nil {
			o.ValeAte = d.Format("02/01/2006")
		}
		r.Opcoes = append(r.Opcoes, o)
	}
	if len(r.Opcoes) == 0 {
		r.Aviso = "Esta NBS não aparece no Anexo VIII para o item " + rtc.ItemDoCodigoTributacao(cTribNac) +
			" da LC 116. Confira o código de tributação e a NBS."
	}
	return r
}
