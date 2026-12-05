package sefin

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/distribuicao"
	"github.com/leandrodaf/nfse-emissor/internal/documento"
)

// Distribuição de DF-e do ADN para contribuintes (Manual dos Contribuintes,
// APIs do ADN, v1.1 de 03/11/2026):
//
//	GET {ADN}/contribuintes/DFe/{NSU}
//
// Sem cnpjConsulta, devolve os documentos do titular do certificado. Com
// cnpjConsulta de outra raiz de CNPJ, o ADN exige procuração do consultado ao
// titular do certificado (sem ela: E2245). A resposta traz LoteDFe (até 50
// documentos com NSU, ChaveAcesso, TipoDocumento, TipoEvento, ArquivoXml em
// gzip+base64 e DataHoraGeracao), StatusProcessamento, Alertas e Erros.
//
// O parâmetro lote (vários documentos a partir do NSU × só o do NSU) vem da
// documentação da comunidade, não do manual: um parâmetro desconhecido é
// ignorado pelo servidor, então mandá-lo não atrapalha.

// ErrSemCNPJConsulta: a consulta precisa dizer de quem são as notas.
var ErrSemCNPJConsulta = errors.New("consulta de notas recebidas sem o CNPJ consultado (o ADN exige cnpjConsulta)")

// ErrConsultaRecusada: o ADN recusou a consulta de notas recebidas sem dizer o motivo.
var ErrConsultaRecusada = errors.New("o Ambiente Nacional (ADN) recusou a consulta de notas recebidas")

// caminhoDistribuicao: o ADN publica as APIs dos contribuintes em /contribuintes.
const caminhoDistribuicao = "/contribuintes/DFe/"

// FonteADN liga o cliente HTTP à porta distribuicao.Fonte.
type FonteADN struct {
	c            *Cliente
	cnpjConsulta string
}

// Distribuicao devolve a fonte de DF-e do ator: cnpjConsulta é o CNPJ (ou
// CPF) consultado, o próprio titular do certificado ou o cliente
// representado (procuração ou mesma raiz de CNPJ). Desde 03/11/2026 o ADN
// recusa a consulta sem cnpjConsulta (HTTP 400, REJEICAO, TipoConsulta
// InscricaoCertificado e nenhum erro), então ele é obrigatório.
func (c *Cliente) Distribuicao(cnpjConsulta string) *FonteADN {
	return &FonteADN{c: c, cnpjConsulta: documento.Limpar(cnpjConsulta)}
}

var _ distribuicao.Fonte = (*FonteADN)(nil)

// Buscar devolve os documentos depois de ultimoNSU (até 50).
func (f *FonteADN) Buscar(ctx context.Context, ultimoNSU int64) (distribuicao.Lote, error) {
	docs, err := f.dfe(ctx, ultimoNSU, true)
	if errors.Is(err, distribuicao.ErrNaoEncontrado) {
		return distribuicao.Lote{}, nil
	}
	return distribuicao.Lote{Documentos: docs}, err
}

// Consultar devolve o documento de um NSU.
func (f *FonteADN) Consultar(ctx context.Context, nsu int64) (*distribuicao.Documento, error) {
	docs, err := f.dfe(ctx, nsu, false)
	if err != nil {
		return nil, err
	}
	for i := range docs {
		if docs[i].NSU == nsu {
			return &docs[i], nil
		}
	}
	if len(docs) == 1 {
		return &docs[0], nil
	}
	return nil, distribuicao.ErrNaoEncontrado
}

// respostaDFe: os nomes como o manual cita (o decodificador ignora maiúsculas).
type respostaDFe struct {
	StatusProcessamento string     `json:"StatusProcessamento"`
	TipoConsulta        string     `json:"TipoConsulta"`
	LoteDFe             []itemDFe  `json:"LoteDFe"`
	Erros               []Mensagem `json:"Erros"`
	Alertas             []Mensagem `json:"Alertas"`
}

type itemDFe struct {
	NSU             numeroOuTexto `json:"NSU"`
	ChaveAcesso     string        `json:"ChaveAcesso"`
	TipoDocumento   string        `json:"TipoDocumento"`
	TipoEvento      numeroOuTexto `json:"TipoEvento"`
	ArquivoXml      string        `json:"ArquivoXml"`
	DataHoraGeracao string        `json:"DataHoraGeracao"`
}

// numeroOuTexto aceita 123 ou "123" (o formato exato não está no manual).
type numeroOuTexto string

func (n *numeroOuTexto) UnmarshalJSON(b []byte) error {
	s := strings.Trim(strings.TrimSpace(string(b)), `"`)
	if s == "null" {
		s = ""
	}
	*n = numeroOuTexto(s)
	return nil
}

func (f *FonteADN) dfe(ctx context.Context, nsu int64, lote bool) ([]distribuicao.Documento, error) {
	if nsu < 0 {
		return nil, fmt.Errorf("NSU inválido: %d", nsu)
	}
	if f.cnpjConsulta == "" {
		return nil, ErrSemCNPJConsulta
	}
	q := url.Values{}
	q.Set("lote", strconv.FormatBool(lote))
	q.Set("cnpjConsulta", f.cnpjConsulta)
	endereco := f.c.baseADN + caminhoDistribuicao + strconv.FormatInt(nsu, 10) + "?" + q.Encode()
	resp, dados, err := f.c.chamarURL(ctx, http.MethodGet, endereco, nil)
	if err != nil {
		return nil, err
	}
	var r respostaDFe
	legivel := json.Unmarshal(dados, &r) == nil
	switch {
	case resp.StatusCode == http.StatusOK && legivel:
		return documentosDoLote(r.LoteDFe)
	case resp.StatusCode == http.StatusOK:
		return nil, fmt.Errorf("resposta da distribuição ilegível: %s", resumo(dados))
	case resp.StatusCode == http.StatusNotFound:
		// E2220 (nada a partir do NSU), E2230 (nada com o NSU) ou NENHUM_DOCUMENTO_LOCALIZADO.
		return nil, distribuicao.ErrNaoEncontrado
	case acessoNegado(resp.StatusCode):
		return nil, fmt.Errorf("%w (HTTP %d: %s)", ErrAcessoNegado, resp.StatusCode, resumo(dados))
	case resp.StatusCode >= 500:
		return nil, erroServidor(resp.StatusCode, dados)
	}
	if legivel && strings.EqualFold(r.StatusProcessamento, "REJEICAO") && len(r.Erros) == 0 {
		// Recusa sem código: o ADN não diz o motivo. A causa conhecida é a
		// falta do cnpjConsulta (já enviado); fica registrado como veio.
		return nil, fmt.Errorf("%w (HTTP %d, %s, sem código de erro): %s", ErrConsultaRecusada, resp.StatusCode,
			r.TipoConsulta, resumo(dados))
	}
	rej := rejeicao(resp.StatusCode, dados)
	if rj, ok := errors.AsType[*Rejeicao](rej); ok {
		switch {
		case rj.Tem("E2245"):
			return nil, fmt.Errorf("%w (%s)", distribuicao.ErrSemProcuracao, rj.Error())
		case rj.Tem("E2220"), rj.Tem("E2230"):
			return nil, distribuicao.ErrNaoEncontrado
		case rj.Tem("E2210"), rj.Tem("E2211"), rj.Tem("E2212"), rj.Tem("E2213"), rj.Tem("E2214"):
			return nil, fmt.Errorf("%w (%s)", ErrAcessoNegado, rj.Error())
		}
	}
	return nil, rej
}

func documentosDoLote(itens []itemDFe) ([]distribuicao.Documento, error) {
	docs := make([]distribuicao.Documento, 0, len(itens))
	for _, it := range itens {
		nsu, err := strconv.ParseInt(string(it.NSU), 10, 64)
		if err != nil || nsu < 1 {
			return nil, fmt.Errorf("documento da distribuição com NSU inválido: %q", it.NSU)
		}
		xml, err := descompactar(it.ArquivoXml)
		if err != nil {
			// Sem gzip: alguns exemplos trazem só o base64.
			bruto, err2 := base64.StdEncoding.DecodeString(it.ArquivoXml)
			if err2 != nil {
				return nil, fmt.Errorf("XML do NSU %d ilegível: %v", nsu, err)
			}
			xml = bruto
		}
		d := distribuicao.Documento{NSU: nsu, ChaveAcesso: strings.TrimSpace(it.ChaveAcesso), XML: xml,
			Tipo: distribuicao.DocNFSe, TipoEvento: string(it.TipoEvento), GeradoEm: lerDataHora(it.DataHoraGeracao)}
		if t := strings.ToUpper(it.TipoDocumento); strings.Contains(t, "EVENTO") {
			d.Tipo = distribuicao.DocEvento
		}
		docs = append(docs, d)
	}
	return docs, nil
}

func lerDataHora(s string) time.Time {
	for _, f := range []string{time.RFC3339Nano, "2006-01-02T15:04:05.999999999", "2006-01-02T15:04:05"} {
		if t, err := time.Parse(f, s); err == nil {
			return t
		}
	}
	return time.Time{}
}
