package sefin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
)

// ErrEventoNaoEncontrado: a NFS-e não tem o evento consultado.
var ErrEventoNaoEncontrado = errors.New("o evento não existe para esta NFS-e")

var padraoChave = regexp.MustCompile(`^[0-9]{6}[0-9A-Z]{14}[0-9]{30}$`)

// EventoRegistrado é a resposta de sucesso do registro de evento.
type EventoRegistrado struct {
	DataHoraProcessamento string
	// XML do evento gerado pelo governo, já descompactado.
	XML []byte
}

// RegistrarEvento envia um pedido de registro de evento (ex.: cancelamento)
// assinado: POST /nfse/{chaveAcesso}/eventos (Manual da API, seção 1.5).
func (c *Cliente) RegistrarEvento(ctx context.Context, chave string, pedidoAssinado []byte) (*EventoRegistrado, error) {
	if !padraoChave.MatchString(chave) {
		return nil, fmt.Errorf("chave de acesso inválida: %q", chave)
	}
	compactado, err := compactar(pedidoAssinado)
	if err != nil {
		return nil, err
	}
	corpo, err := json.Marshal(map[string]string{"pedidoRegistroEventoXmlGZipB64": compactado})
	if err != nil {
		return nil, err
	}
	resp, dados, err := c.chamar(ctx, http.MethodPost, "/nfse/"+chave+"/eventos", corpo)
	if err != nil {
		return nil, err
	}
	switch {
	case resp.StatusCode >= 200 && resp.StatusCode < 300:
		ev := &EventoRegistrado{}
		var bruto map[string]any
		if err := json.Unmarshal(dados, &bruto); err != nil {
			return nil, fmt.Errorf("%w: resposta do evento ilegível (%v)", ErrSemResposta, err)
		}
		ev.DataHoraProcessamento, _ = bruto["dataHoraProcessamento"].(string)
		if b64 := campoXML(bruto); b64 != "" {
			if ev.XML, err = descompactar(b64); err != nil {
				return nil, fmt.Errorf("%w: XML do evento ilegível (%v)", ErrSemResposta, err)
			}
		}
		return ev, nil
	case acessoNegado(resp.StatusCode):
		return nil, fmt.Errorf("%w (HTTP %d: %s)", ErrAcessoNegado, resp.StatusCode, resumo(dados))
	case resp.StatusCode >= 500:
		return nil, erroServidor(resp.StatusCode, dados)
	default:
		return nil, rejeicao(resp.StatusCode, dados)
	}
}

// ConsultarEvento busca um evento da NFS-e:
// GET /nfse/{chaveAcesso}/eventos/{tipoEvento}/{numSeqEvento}.
func (c *Cliente) ConsultarEvento(ctx context.Context, chave, tipo string, sequencia int) ([]byte, error) {
	if !padraoChave.MatchString(chave) {
		return nil, fmt.Errorf("chave de acesso inválida: %q", chave)
	}
	resp, dados, err := c.chamar(ctx, http.MethodGet, fmt.Sprintf("/nfse/%s/eventos/%s/%d", chave, tipo, sequencia), nil)
	if err != nil {
		return nil, err
	}
	switch {
	case resp.StatusCode == http.StatusOK:
		var bruto map[string]any
		if err := json.Unmarshal(dados, &bruto); err != nil {
			return nil, fmt.Errorf("resposta da consulta de evento ilegível: %v", err)
		}
		b64 := campoXML(bruto)
		if b64 == "" {
			return nil, ErrEventoNaoEncontrado
		}
		return descompactar(b64)
	case resp.StatusCode == http.StatusNotFound:
		return nil, ErrEventoNaoEncontrado
	case acessoNegado(resp.StatusCode):
		return nil, fmt.Errorf("%w (HTTP %d)", ErrAcessoNegado, resp.StatusCode)
	case resp.StatusCode >= 500:
		return nil, erroServidor(resp.StatusCode, dados)
	default:
		return nil, rejeicao(resp.StatusCode, dados)
	}
}

// campoXML acha o XML compactado na resposta, tolerando o nome exato do campo
// (o Swagger oficial exige certificado; a comunidade usa eventoXmlGZipB64).
func campoXML(bruto map[string]any) string {
	for k, v := range bruto {
		if s, ok := v.(string); ok && strings.HasSuffix(strings.ToLower(k), "xmlgzipb64") {
			return s
		}
	}
	return ""
}
