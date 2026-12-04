// Package ambiente define os ambientes do Sistema Nacional NFS-e.
//
// O ambiente decide o tpAmb da DPS, a URL da Sefin Nacional e, com a data da
// emissão, o leiaute e o pacote de esquemas XSD que valem (Leiaute). O padrão
// é sempre a produção restrita (testes).
package ambiente

import "fmt"

// Ambiente do Sistema Nacional NFS-e. Os valores são os do campo tpAmb.
type Ambiente int

const (
	// Producao emite notas com valor fiscal (tpAmb = 1).
	Producao Ambiente = 1
	// ProducaoRestrita é o ambiente de testes do governo (tpAmb = 2).
	ProducaoRestrita Ambiente = 2
)

// Padrao é o ambiente usado quando nada for escolhido.
const Padrao = ProducaoRestrita

// URLs base das APIs (Manual da API e página "APIs" do gov.br/nfse).
// Sefin Nacional: emissão e consulta de DPS/NFS-e.
// ADN: Ambiente de Dados Nacional (parametrização dos municípios, entre outros).
const (
	URLSefinProducao         = "https://sefin.nfse.gov.br/SefinNacional"
	URLSefinProducaoRestrita = "https://sefin.producaorestrita.nfse.gov.br/SefinNacional"
	URLADNProducao           = "https://adn.nfse.gov.br"
	URLADNProducaoRestrita   = "https://adn.producaorestrita.nfse.gov.br"
)

// Valido diz se o ambiente é um dos conhecidos.
func (a Ambiente) Valido() bool {
	return a == Producao || a == ProducaoRestrita
}

// TpAmb devolve o valor do campo tpAmb da DPS.
func (a Ambiente) TpAmb() string {
	return fmt.Sprintf("%d", int(a))
}

// Codigo é o identificador estável usado em configuração e no frontend.
func (a Ambiente) Codigo() string {
	switch a {
	case Producao:
		return "producao"
	case ProducaoRestrita:
		return "producao_restrita"
	default:
		return "desconhecido"
	}
}

// Rotulo é o texto mostrado ao usuário na faixa de ambiente.
func (a Ambiente) Rotulo() string {
	switch a {
	case Producao:
		return "PRODUÇÃO"
	case ProducaoRestrita:
		return "TESTES — produção restrita"
	default:
		return "AMBIENTE DESCONHECIDO"
	}
}

// URLSefin devolve a URL base da API Sefin Nacional do ambiente.
func (a Ambiente) URLSefin() string {
	if a == Producao {
		return URLSefinProducao
	}
	return URLSefinProducaoRestrita
}

// URLADN devolve a URL base do Ambiente de Dados Nacional.
func (a Ambiente) URLADN() string {
	if a == Producao {
		return URLADNProducao
	}
	return URLADNProducaoRestrita
}

func (a Ambiente) String() string { return a.Codigo() }

// PorCodigo converte o código de configuração ("producao", "producao_restrita"
// ou "producao-restrita") no ambiente.
func PorCodigo(codigo string) (Ambiente, error) {
	switch codigo {
	case "producao":
		return Producao, nil
	case "producao_restrita", "producao-restrita":
		return ProducaoRestrita, nil
	default:
		return 0, fmt.Errorf("ambiente desconhecido %q: use producao_restrita ou producao", codigo)
	}
}
