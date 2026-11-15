package sefin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
)

// ErrSemConvenio indica que o município não tem convênio com o Sistema Nacional.
var ErrSemConvenio = errors.New("o município não tem convênio com o Sistema Nacional NFS-e")

// SimNao do ADN: 1 = sim, 0 = não, -1 = indefinido.
type SimNao int

func (s SimNao) String() string {
	switch s {
	case 1:
		return "sim"
	case 0:
		return "não"
	default:
		return "indefinido"
	}
}

// Convenio do município com o Sistema Nacional (ADN /parametrizacao).
// Campos conforme a especificação OpenAPI da API de parametrização
// (ResultadoConsultaConfiguracoesConvenio), inclusive os nomes como estão lá.
type Convenio struct {
	Municipio string
	Mensagem  string
	// TipoConvenio: 1 = pleno, 2 = simplificado.
	TipoConvenio                  int
	AderenteAmbienteNacional      SimNao
	AderenteEmissorNacional       SimNao
	AderenteMAN                   SimNao
	SituacaoEmissaoPadraoRFB      SimNao
	PermiteAproveitamentoCreditos *bool
}

// TipoConvenioTexto é o tipo de convênio por extenso.
func (c Convenio) TipoConvenioTexto() string {
	switch c.TipoConvenio {
	case 1:
		return "pleno"
	case 2:
		return "simplificado"
	default:
		return "não informado"
	}
}

var padraoMunicipio = regexp.MustCompile(`^[0-9]{7}$`)

// ConsultarConvenio busca os parâmetros do convênio do município (código IBGE).
// Não emite nada: serve para testar a conexão com o certificado do cliente.
func (c *Cliente) ConsultarConvenio(ctx context.Context, municipio string) (*Convenio, error) {
	if !padraoMunicipio.MatchString(municipio) {
		return nil, fmt.Errorf("código IBGE do município inválido: %q", municipio)
	}
	resp, dados, err := c.chamarURL(ctx, http.MethodGet, c.baseADN+"/parametrizacao/"+municipio+"/convenio", nil)
	if err != nil {
		return nil, err
	}
	switch {
	case resp.StatusCode == http.StatusOK:
		var r struct {
			Mensagem   string `json:"mensagem"`
			Parametros *struct {
				TipoConvenio                  int    `json:"tipoConvenioDeserializationSetter"`
				AderenteAmbienteNacional      SimNao `json:"aderenteAmbienteNacional"`
				AderenteEmissorNacional       SimNao `json:"aderenteEmissorNacional"`
				SituacaoEmissaoPadraoRFB      SimNao `json:"situacaoEmissaoPadraoContribuintesRFB"`
				AderenteMAN                   SimNao `json:"aderenteMAN"`
				PermiteAproveitamentoCreditos *bool  `json:"permiteAproveitametoDeCreditos"`
			} `json:"parametrosConvenio"`
		}
		if err := json.Unmarshal(dados, &r); err != nil {
			return nil, fmt.Errorf("resposta do convênio ilegível: %v (%s)", err, resumo(dados))
		}
		if r.Parametros == nil {
			return nil, fmt.Errorf("%w: %s", ErrSemConvenio, r.Mensagem)
		}
		p := r.Parametros
		return &Convenio{
			Municipio: municipio, Mensagem: r.Mensagem, TipoConvenio: p.TipoConvenio,
			AderenteAmbienteNacional: p.AderenteAmbienteNacional, AderenteEmissorNacional: p.AderenteEmissorNacional,
			AderenteMAN: p.AderenteMAN, SituacaoEmissaoPadraoRFB: p.SituacaoEmissaoPadraoRFB,
			PermiteAproveitamentoCreditos: p.PermiteAproveitamentoCreditos,
		}, nil
	case resp.StatusCode == http.StatusNotFound:
		var r struct {
			Mensagem string `json:"mensagem"`
		}
		_ = json.Unmarshal(dados, &r)
		return nil, fmt.Errorf("%w: %s", ErrSemConvenio, r.Mensagem)
	case acessoNegado(resp.StatusCode):
		return nil, fmt.Errorf("%w (HTTP %d: %s)", ErrAcessoNegado, resp.StatusCode, resumo(dados))
	case resp.StatusCode >= 500:
		return nil, erroServidor(resp.StatusCode, dados)
	default:
		return nil, rejeicao(resp.StatusCode, dados)
	}
}
