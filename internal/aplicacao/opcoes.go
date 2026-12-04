package aplicacao

import (
	"strconv"

	"github.com/leandrodaf/nfse-emissor/internal/clientes"
	"github.com/leandrodaf/nfse-emissor/internal/formato"
)

// Opcao de um seletor na tela.
type Opcao struct {
	Valor  string `json:"valor"`
	Rotulo string `json:"rotulo"`
}

// OpcoesCadastro traz as opções dos seletores e quais campos da aba
// Tributação valem em cada regime. A tela só obedece: a regra fica aqui.
type OpcoesCadastro struct {
	Regimes   []Opcao `json:"regimes"`
	Apuracoes []Opcao `json:"apuracoes"`
	// CamposPorRegime: campos da aba Tributação que aparecem em cada regime.
	CamposPorRegime map[string][]string `json:"camposPorRegime"`
	// LimitePorRegime: o limite anual padrão de cada regime (o campo vazio usa este).
	LimitePorRegime map[string]string `json:"limitePorRegime"`
	AlertaPadrao    string            `json:"alertaPadrao"`
}

// Opcoes do formulário de cliente.
func (a *App) Opcoes() OpcoesCadastro {
	return OpcoesCadastro{
		Regimes: []Opcao{
			{Valor: "mei", Rotulo: "MEI — Microempreendedor Individual"},
			{Valor: "meepp", Rotulo: "ME/EPP — Microempresa ou Empresa de Pequeno Porte"},
		},
		Apuracoes: []Opcao{
			{Valor: "1", Rotulo: "1 — Tudo pelo Simples Nacional"},
			{Valor: "2", Rotulo: "2 — Federais pelo Simples, ISS por fora"},
			{Valor: "3", Rotulo: "3 — Federais e ISS por fora do Simples"},
		},
		CamposPorRegime: map[string][]string{
			// MEI não informa apuração (E0162) nem % do Simples (E0710).
			"mei": {"serie", "proximoNumero", "limiteAnual", "alertaLimite", "salaoParceiro"},
			// ISS retido pelo tomador empresa: só ME/EPP (MEI não tem retenção, E0600).
			"meepp": {"apuracao", "percentualTributosSN", "issRetido", "aliquotaISS", "serie", "proximoNumero", "limiteAnual", "alertaLimite", "salaoParceiro"},
		},
		LimitePorRegime: map[string]string{
			"mei":   formato.Reais(int64(clientes.LimiteMEI)),
			"meepp": formato.Reais(int64(clientes.LimiteMEEPP)),
		},
		AlertaPadrao: strconv.Itoa(clientes.AlertaLimitePadrao),
	}
}
