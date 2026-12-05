// Package sefin é o cliente HTTP da API Sefin Nacional (Emissor Público
// Nacional da NFS-e), com autenticação mútua TLS usando o certificado A1.
//
// Endpoints usados (Manual da API do Emissor Público Nacional, seções 1.3 e 1.4):
//
//	POST /nfse        recebe a DPS e devolve a NFS-e gerada ou a rejeição
//	GET  /dps/{id}    devolve a chave de acesso da NFS-e gerada a partir da DPS
//	HEAD /dps/{id}    diz só se a DPS já virou NFS-e
//
// O formato JSON das respostas ainda não foi conferido no Swagger oficial (ele
// exige certificado). Os nomes seguem o que a comunidade documenta e o
// decodificador do Go ignora maiúsculas e minúsculas nos nomes dos campos.
package sefin

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"regexp"
	"strings"
	"sync/atomic"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/ambiente"
)

// ErrInacessivel: o servidor do governo não atendeu a conexão (recusada,
// sem rota, nome não resolvido). Nada chegou a ser enviado; com a internet
// funcionando, é o governo fora do ar. Vem junto com ErrSemResposta.
var ErrInacessivel = errors.New("o servidor do governo não atende")

// TimeoutPadrao de cada chamada. Passado o tempo, a nota fica "incerta".
const TimeoutPadrao = 60 * time.Second

// limiteResposta evita ler respostas absurdas para a memória.
const limiteResposta = 10 << 20

// ErrSemResposta indica que o envio pode ou não ter chegado ao governo
// (timeout, conexão caída). A nota fica "incerta": antes de reenviar é
// obrigatório consultar a DPS pelo Id. Nunca gerar número novo.
var ErrSemResposta = errors.New("sem resposta da Sefin Nacional")

// ErrAcessoNegado indica que a Sefin recusou a conexão (HTTP 401/403): o
// certificado não foi aceito ou não tem permissão. Nada foi processado; não
// é uma rejeição da DPS.
var ErrAcessoNegado = errors.New("a Sefin Nacional recusou o acesso: confira se o certificado é e-CNPJ ICP-Brasil válido e do prestador")

// ErrDPSNaoEncontrada indica que nenhuma NFS-e foi gerada a partir da DPS.
var ErrDPSNaoEncontrada = errors.New("nenhuma NFS-e gerada para esta DPS")

var padraoID = regexp.MustCompile(`^DPS[0-9]{7}[12][0-9A-Z]{14}[0-9]{20}$`)

// Mensagem de erro ou alerta devolvida pela Sefin.
type Mensagem struct {
	Codigo      string `json:"codigo"`
	Descricao   string `json:"descricao"`
	Complemento string `json:"complemento,omitempty"`
}

func (m Mensagem) String() string {
	s := m.Codigo + " " + m.Descricao
	if m.Complemento != "" {
		s += " (" + m.Complemento + ")"
	}
	return strings.TrimSpace(s)
}

// Rejeicao é a recusa da DPS por regra de negócio ou de esquema (E0xxx, E1xxx).
// Não adianta reenviar sem corrigir; o mesmo número pode ser usado na correção,
// porque nenhuma NFS-e foi gerada.
type Rejeicao struct {
	Status    int
	Mensagens []Mensagem
	// Corpo da resposta do governo, como veio (para o registro da tentativa).
	Corpo []byte
}

func (r *Rejeicao) Error() string {
	partes := make([]string, len(r.Mensagens))
	for i, m := range r.Mensagens {
		partes[i] = m.String()
	}
	if len(partes) == 0 {
		return fmt.Sprintf("DPS rejeitada (HTTP %d)", r.Status)
	}
	return "DPS rejeitada: " + strings.Join(partes, "; ")
}

// Tem diz se a rejeição contém o código (ex.: "E0014", DPS já convertida em NFS-e).
func (r *Rejeicao) Tem(codigo string) bool {
	for _, m := range r.Mensagens {
		if m.Codigo == codigo {
			return true
		}
	}
	return false
}

// ErroServidor é falha do lado do governo (HTTP 5xx, E999). Vale tentar de
// novo mais tarde, sempre com a mesma DPS.
type ErroServidor struct {
	Status int
	Corpo  string
}

func (e *ErroServidor) Error() string {
	return fmt.Sprintf("erro no servidor da Sefin Nacional (HTTP %d): %s", e.Status, e.Corpo)
}

// Emissao é a resposta de sucesso do POST /nfse.
type Emissao struct {
	TipoAmbiente          int        `json:"tipoAmbiente"`
	VersaoAplicativo      string     `json:"versaoAplicativo"`
	DataHoraProcessamento string     `json:"dataHoraProcessamento"`
	IDDPS                 string     `json:"idDps"`
	ChaveAcesso           string     `json:"chaveAcesso"`
	NFSeXMLGZipB64        string     `json:"nfseXmlGZipB64"`
	Alertas               []Mensagem `json:"alertas"`
	// NFSeXML é o XML da NFS-e autorizada, já descompactado.
	NFSeXML []byte `json:"-"`
}

// Opcoes do cliente.
type Opcoes struct {
	// BaseURL substitui a URL da Sefin do ambiente (sem barra no fim).
	BaseURL string
	// BaseURLADN substitui a URL do ADN do ambiente (sem barra no fim).
	BaseURLADN string
	// Ambiente decide a URL padrão; zero = produção restrita.
	Ambiente ambiente.Ambiente
	// Timeout de cada chamada; zero = TimeoutPadrao.
	Timeout time.Duration
	// RaizesServidor substitui as raízes usadas para confiar no servidor
	// (zero = raízes do sistema operacional). Usado nos testes.
	RaizesServidor *x509.CertPool
	// UserAgent enviado nas chamadas.
	UserAgent string
}

// Cliente da Sefin Nacional. Seguro para uso por várias goroutines.
type Cliente struct {
	base      string
	baseADN   string
	http      *http.Client
	userAgent string

	// Diferença do relógio deste computador para o do governo, medida pelo
	// cabeçalho Date de cada resposta (nanossegundos; ver DiferencaRelogio).
	diferenca atomic.Int64
	medido    atomic.Bool
}

// LimiteRelogio: acima disso a diferença do relógio merece aviso (o governo
// recusa DPS com data de emissão fora do horário dele).
const LimiteRelogio = time.Minute

// DiferencaRelogio diz quanto o relógio deste computador está adiantado
// (positivo) ou atrasado (negativo) em relação ao servidor do governo, pela
// última resposta. A precisão é de cerca de um segundo (o Date vem em
// segundos). ok=false se nenhuma resposta trouxe o horário ainda.
func (c *Cliente) DiferencaRelogio() (d time.Duration, ok bool) {
	return time.Duration(c.diferenca.Load()), c.medido.Load()
}

func (c *Cliente) medirRelogio(enviado, recebido time.Time, resp *http.Response) {
	servidor, err := http.ParseTime(resp.Header.Get("Date"))
	if err != nil {
		return
	}
	// O servidor carimbou a resposta entre o envio e a chegada: usa o meio.
	// O Date é truncado no segundo; meio segundo a mais centra o erro.
	meio := enviado.Add(recebido.Sub(enviado) / 2)
	c.diferenca.Store(int64(meio.Sub(servidor.Add(500 * time.Millisecond))))
	c.medido.Store(true)
}

// Novo cria o cliente com o certificado do prestador para o mTLS.
func Novo(certificado tls.Certificate, op Opcoes) (*Cliente, error) {
	if len(certificado.Certificate) == 0 || certificado.PrivateKey == nil {
		return nil, errors.New("certificado de cliente sem chave para a conexão mTLS")
	}
	amb := op.Ambiente
	if amb == 0 {
		amb = ambiente.Padrao
	}
	base := strings.TrimRight(op.BaseURL, "/")
	if base == "" {
		base = amb.URLSefin()
	}
	baseADN := strings.TrimRight(op.BaseURLADN, "/")
	if baseADN == "" {
		baseADN = amb.URLADN()
	}
	for _, u := range []string{base, baseADN} {
		if !strings.HasPrefix(u, "https://") {
			return nil, fmt.Errorf("a URL da API precisa ser https: %s", u)
		}
	}
	timeout := op.Timeout
	if timeout == 0 {
		timeout = TimeoutPadrao
	}
	ua := op.UserAgent
	if ua == "" {
		ua = "nfse-emissor"
	}
	transporte := &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		// A Sefin de produção pede o certificado do cliente por rota, com
		// renegociação TLS 1.2: o HTTP/2 cai com HTTP_1_1_REQUIRED e, sem
		// aceitar a renegociação, a conexão cai com "no renegotiation".
		TLSClientConfig: &tls.Config{
			MinVersion:    tls.VersionTLS12,
			Certificates:  []tls.Certificate{certificado},
			RootCAs:       op.RaizesServidor,
			NextProtos:    []string{"http/1.1"},
			Renegotiation: tls.RenegotiateOnceAsClient,
		},
		TLSHandshakeTimeout:   15 * time.Second,
		ResponseHeaderTimeout: timeout,
		IdleConnTimeout:       90 * time.Second,
		MaxIdleConnsPerHost:   4,
		ForceAttemptHTTP2:     false,
	}
	return &Cliente{
		base:      base,
		baseADN:   baseADN,
		http:      &http.Client{Transport: transporte, Timeout: timeout},
		userAgent: ua,
	}, nil
}

// Emitir envia a DPS assinada. O XML enviado deve ser exatamente o gravado
// no banco antes do envio (o mesmo Id em qualquer reenvio).
func (c *Cliente) Emitir(ctx context.Context, dpsAssinada []byte) (*Emissao, error) {
	compactado, err := compactar(dpsAssinada)
	if err != nil {
		return nil, err
	}
	corpo, err := json.Marshal(map[string]string{"dpsXmlGZipB64": compactado})
	if err != nil {
		return nil, err
	}
	resp, dados, err := c.chamar(ctx, http.MethodPost, "/nfse", corpo)
	if err != nil {
		return nil, err
	}
	switch {
	case resp.StatusCode >= 200 && resp.StatusCode < 300:
		var e Emissao
		if err := json.Unmarshal(dados, &e); err != nil {
			// Chegou 2xx: a nota provavelmente existe. Tratar como incerta.
			return nil, fmt.Errorf("%w: resposta de sucesso ilegível (%v)", ErrSemResposta, err)
		}
		if e.NFSeXMLGZipB64 != "" {
			if e.NFSeXML, err = descompactar(e.NFSeXMLGZipB64); err != nil {
				return nil, fmt.Errorf("%w: XML da NFS-e ilegível (%v)", ErrSemResposta, err)
			}
		}
		return &e, nil
	case acessoNegado(resp.StatusCode):
		return nil, fmt.Errorf("%w (HTTP %d: %s)", ErrAcessoNegado, resp.StatusCode, resumo(dados))
	case resp.StatusCode >= 500:
		return nil, erroServidor(resp.StatusCode, dados)
	default:
		return nil, rejeicao(resp.StatusCode, dados)
	}
}

// ConsultarDPS devolve a chave de acesso da NFS-e gerada a partir da DPS.
// Só funciona se o certificado da conexão for de um dos atores da nota.
func (c *Cliente) ConsultarDPS(ctx context.Context, id string) (string, error) {
	if !padraoID.MatchString(id) {
		return "", fmt.Errorf("identificador de DPS inválido: %q", id)
	}
	resp, dados, err := c.chamar(ctx, http.MethodGet, "/dps/"+id, nil)
	if err != nil {
		return "", err
	}
	switch {
	case resp.StatusCode == http.StatusOK:
		var r struct {
			ChaveAcesso string `json:"chaveAcesso"`
		}
		if err := json.Unmarshal(dados, &r); err != nil || r.ChaveAcesso == "" {
			return "", fmt.Errorf("resposta da consulta de DPS sem chave de acesso: %s", resumo(dados))
		}
		return r.ChaveAcesso, nil
	case resp.StatusCode == http.StatusNotFound:
		return "", ErrDPSNaoEncontrada
	case acessoNegado(resp.StatusCode):
		return "", fmt.Errorf("%w (HTTP %d: %s)", ErrAcessoNegado, resp.StatusCode, resumo(dados))
	case resp.StatusCode >= 500:
		return "", erroServidor(resp.StatusCode, dados)
	default:
		return "", rejeicao(resp.StatusCode, dados)
	}
}

// DPSExiste pergunta (HEAD) se a DPS já virou NFS-e, sem devolver a chave.
func (c *Cliente) DPSExiste(ctx context.Context, id string) (bool, error) {
	if !padraoID.MatchString(id) {
		return false, fmt.Errorf("identificador de DPS inválido: %q", id)
	}
	resp, _, err := c.chamar(ctx, http.MethodHead, "/dps/"+id, nil)
	if err != nil {
		return false, err
	}
	switch {
	case resp.StatusCode == http.StatusOK:
		return true, nil
	case resp.StatusCode == http.StatusNotFound:
		return false, nil
	case acessoNegado(resp.StatusCode):
		return false, fmt.Errorf("%w (HTTP %d)", ErrAcessoNegado, resp.StatusCode)
	case resp.StatusCode >= 500:
		return false, &ErroServidor{Status: resp.StatusCode}
	default:
		return false, &Rejeicao{Status: resp.StatusCode}
	}
}

func (c *Cliente) chamar(ctx context.Context, metodo, caminho string, corpo []byte) (*http.Response, []byte, error) {
	return c.chamarURL(ctx, metodo, c.base+caminho, corpo)
}

func (c *Cliente) chamarURL(ctx context.Context, metodo, url string, corpo []byte) (*http.Response, []byte, error) {
	var leitor io.Reader
	if corpo != nil {
		leitor = bytes.NewReader(corpo)
	}
	req, err := http.NewRequestWithContext(ctx, metodo, url, leitor)
	if err != nil {
		return nil, nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", c.userAgent)
	if corpo != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	enviado := time.Now()
	resp, err := c.http.Do(req)
	if err == nil {
		c.medirRelogio(enviado, time.Now(), resp)
	}
	if err != nil {
		// O servidor recusou o certificado no handshake TLS: nada foi enviado.
		if recusadoNoHandshake(err) {
			return nil, nil, fmt.Errorf("%w (recusado na conexão TLS: %v)", ErrAcessoNegado, err)
		}
		if _, ok := errors.AsType[*tls.CertificateVerificationError](err); ok {
			return nil, nil, fmt.Errorf("o certificado do servidor do governo não é confiável neste computador: %w", err)
		}
		if naoConectou(err) {
			return nil, nil, fmt.Errorf("%w: %w (%v)", ErrSemResposta, ErrInacessivel, err)
		}
		// Outra falha de transporte: não dá para saber se o governo recebeu.
		return nil, nil, fmt.Errorf("%w: %v", ErrSemResposta, err)
	}
	defer resp.Body.Close()
	dados, err := io.ReadAll(io.LimitReader(resp.Body, limiteResposta))
	if err != nil {
		return nil, nil, fmt.Errorf("%w: resposta interrompida (%v)", ErrSemResposta, err)
	}
	return resp, dados, nil
}

func compactar(xml []byte) (string, error) {
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	if _, err := gz.Write(xml); err != nil {
		return "", err
	}
	if err := gz.Close(); err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(buf.Bytes()), nil
}

func descompactar(b64 string) ([]byte, error) {
	dados, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		return nil, err
	}
	gz, err := gzip.NewReader(bytes.NewReader(dados))
	if err != nil {
		return nil, err
	}
	defer gz.Close()
	return io.ReadAll(io.LimitReader(gz, limiteResposta))
}

// rejeicao lê o corpo de erro. Aceita "erros" (lista) e "erro" (objeto ou lista).
func rejeicao(status int, dados []byte) error {
	var corpo struct {
		Erros []Mensagem      `json:"erros"`
		Erro  json.RawMessage `json:"erro"`
	}
	r := &Rejeicao{Status: status, Corpo: dados}
	if err := json.Unmarshal(dados, &corpo); err == nil {
		r.Mensagens = corpo.Erros
		if len(r.Mensagens) == 0 && len(corpo.Erro) > 0 {
			var lista []Mensagem
			var uma Mensagem
			if json.Unmarshal(corpo.Erro, &lista) == nil {
				r.Mensagens = lista
			} else if json.Unmarshal(corpo.Erro, &uma) == nil && uma.Codigo != "" {
				r.Mensagens = []Mensagem{uma}
			}
		}
	}
	if len(r.Mensagens) == 0 && len(dados) > 0 {
		r.Mensagens = []Mensagem{{Descricao: resumo(dados)}}
	}
	// E999 é "erro não catalogado": falha do servidor, não da DPS.
	if r.Tem("E999") {
		return &ErroServidor{Status: status, Corpo: resumo(dados)}
	}
	return r
}

func erroServidor(status int, dados []byte) error {
	return &ErroServidor{Status: status, Corpo: resumo(dados)}
}

// recusadoNoHandshake diz se o servidor mandou um alerta TLS (ex.: "bad
// certificate", "unknown certificate authority"). No TCP o crypto/tls
// devolve isso como *net.OpError com Op "remote error"; no QUIC, como tls.AlertError.
func recusadoNoHandshake(err error) bool {
	if op, ok := errors.AsType[*net.OpError](err); ok && op.Op == "remote error" {
		return true
	}
	_, ok := errors.AsType[tls.AlertError](err)
	return ok
}

func acessoNegado(status int) bool {
	return status == http.StatusUnauthorized || status == http.StatusForbidden
}

var tituloHTML = regexp.MustCompile(`(?is)<title>\s*(.*?)\s*</title>`)

// resumo encurta o corpo para mensagens; de páginas HTML (IIS) fica só o título.
func resumo(dados []byte) string {
	if m := tituloHTML.FindSubmatch(dados); m != nil {
		return string(m[1])
	}
	s := strings.TrimSpace(string(dados))
	if len(s) > 500 {
		s = s[:500] + "…"
	}
	return s
}

// naoConectou: a conexão nem abriu (recusada, sem rota, DNS). Nada foi enviado.
func naoConectou(err error) bool {
	if _, ok := errors.AsType[*net.DNSError](err); ok {
		return true
	}
	op, ok := errors.AsType[*net.OpError](err)
	return ok && op.Op == "dial"
}

// ConsultarNFSe baixa o XML da NFS-e pela chave de acesso (GET /nfse/{chave}).
// Usado para trazer ao histórico as notas emitidas depois de um backup restaurado.
func (c *Cliente) ConsultarNFSe(ctx context.Context, chave string) ([]byte, error) {
	if !padraoChave.MatchString(chave) {
		return nil, fmt.Errorf("chave de acesso inválida: %q", chave)
	}
	resp, dados, err := c.chamar(ctx, http.MethodGet, "/nfse/"+chave, nil)
	if err != nil {
		return nil, err
	}
	switch {
	case resp.StatusCode == http.StatusOK:
		var r struct {
			NFSeXMLGZipB64 string `json:"nfseXmlGZipB64"`
		}
		if err := json.Unmarshal(dados, &r); err != nil || r.NFSeXMLGZipB64 == "" {
			return nil, fmt.Errorf("resposta da consulta de NFS-e sem o XML: %s", resumo(dados))
		}
		return descompactar(r.NFSeXMLGZipB64)
	case resp.StatusCode == http.StatusNotFound:
		return nil, ErrDPSNaoEncontrada
	case acessoNegado(resp.StatusCode):
		return nil, fmt.Errorf("%w (HTTP %d: %s)", ErrAcessoNegado, resp.StatusCode, resumo(dados))
	case resp.StatusCode >= 500:
		return nil, erroServidor(resp.StatusCode, dados)
	default:
		return nil, rejeicao(resp.StatusCode, dados)
	}
}
