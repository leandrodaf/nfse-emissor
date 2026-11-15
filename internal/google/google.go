// Package google faz o "Entrar com Google" do app (OAuth 2.0 para app de
// computador: navegador do sistema, retorno em 127.0.0.1 e PKCE, RFC 8252) e
// usa o acesso para mandar e-mail pela Gmail API e guardar o backup no
// Google Drive. O escopo do Drive é drive.file: o app só enxerga os arquivos
// que ele mesmo criou, nada do resto do Drive.
package google

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Escopos pedidos.
const (
	EscopoGmail = "https://www.googleapis.com/auth/gmail.send"
	EscopoDrive = "https://www.googleapis.com/auth/drive.file"
)

// Credenciais do app no Google Cloud (tipo "App para computador"). Para app
// instalado a chave secreta não é segredo de verdade (o Google documenta isso);
// mesmo assim ela entra no build e não fica no repositório.
type Credenciais struct {
	ClientID     string
	ClientSecret string
}

// Disponivel diz se o build tem as credenciais.
func (c Credenciais) Disponivel() bool { return c.ClientID != "" }

// Endpoints do Google (os testes trocam por um servidor falso).
type Endpoints struct {
	Autorizar string
	Token     string
	Gmail     string // base da Gmail API
	Drive     string // base da Drive API
	Upload    string // base de upload do Drive
}

// Reais são os endereços do Google.
var Reais = Endpoints{
	Autorizar: "https://accounts.google.com/o/oauth2/v2/auth",
	Token:     "https://oauth2.googleapis.com/token",
	Gmail:     "https://gmail.googleapis.com/gmail/v1",
	Drive:     "https://www.googleapis.com/drive/v3",
	Upload:    "https://www.googleapis.com/upload/drive/v3",
}

// Erros.
var (
	ErrCancelado    = errors.New("o login com o Google foi cancelado")
	ErrDemorou      = errors.New("o login com o Google não terminou a tempo")
	ErrDesconectado = errors.New("a conta Google foi desconectada ou a permissão foi retirada: entre com o Google de novo")
)

// Conta conectada.
type Conta struct {
	Email     string   `json:"email"`
	Renovacao string   `json:"renovacao"` // refresh token (guardado cifrado pelo cofre)
	Escopos   []string `json:"escopos"`
}

// Tem diz se a conta concedeu o escopo.
func (c Conta) Tem(escopo string) bool {
	for _, e := range c.Escopos {
		if e == escopo {
			return true
		}
	}
	return false
}

// Google é o cliente: login, renovação do acesso e chamadas.
type Google struct {
	cred Credenciais
	end  Endpoints
	http *http.Client

	mu     sync.Mutex
	conta  *Conta
	acesso string
	expira time.Time
	agora  func() time.Time
}

// Novo cria o cliente. end zero = endereços reais.
func Novo(cred Credenciais, end Endpoints, hc *http.Client) *Google {
	if end.Autorizar == "" {
		end = Reais
	}
	if hc == nil {
		hc = &http.Client{Timeout: 2 * time.Minute}
	}
	return &Google{cred: cred, end: end, http: hc, agora: time.Now}
}

// Usar define a conta conectada (lida do cofre ao abrir o app).
func (g *Google) Usar(c *Conta) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.conta, g.acesso, g.expira = c, "", time.Time{}
}

// ContaAtual devolve a conta conectada (nil se nenhuma).
func (g *Google) ContaAtual() *Conta {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.conta
}

// Conectar faz o login: abre o navegador na página do Google e espera o
// retorno em 127.0.0.1. Devolve a conta com o refresh token.
func (g *Google) Conectar(ctx context.Context, abrir func(url string) error, escopos ...string) (*Conta, error) {
	if !g.cred.Disponivel() {
		return nil, errors.New("esta versão do app não tem o login do Google configurado")
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	defer ln.Close()
	redirect := fmt.Sprintf("http://127.0.0.1:%d/retorno", ln.Addr().(*net.TCPAddr).Port)
	verificador := aleatorio(48)
	estado := aleatorio(24)
	desafio := sha256.Sum256([]byte(verificador))

	q := url.Values{
		"client_id":             {g.cred.ClientID},
		"redirect_uri":          {redirect},
		"response_type":         {"code"},
		"scope":                 {strings.Join(append([]string{"openid", "email"}, escopos...), " ")},
		"code_challenge":        {base64.RawURLEncoding.EncodeToString(desafio[:])},
		"code_challenge_method": {"S256"},
		"state":                 {estado},
		"access_type":           {"offline"},
		"prompt":                {"consent"},
	}
	type resposta struct {
		codigo string
		err    error
	}
	ch := make(chan resposta, 1)
	srv := &http.Server{ReadHeaderTimeout: 10 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/retorno" {
			http.NotFound(w, r)
			return
		}
		v := r.URL.Query()
		var res resposta
		switch {
		case v.Get("state") != estado:
			res.err = errors.New("resposta do Google não confere (state)")
		case v.Get("error") != "":
			res.err = ErrCancelado
		default:
			res.codigo = v.Get("code")
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		msg := "Pronto! Pode fechar esta aba e voltar ao app."
		if res.err != nil {
			msg = "Não deu certo: " + res.err.Error() + ". Volte ao app e tente de novo."
		}
		fmt.Fprintf(w, `<!doctype html><meta charset="utf-8"><title>Emissor NFS-e</title>
<body style="font-family:system-ui;display:grid;place-items:center;height:90vh"><p style="font-size:1.2rem">%s</p></body>`, html.EscapeString(msg))
		select {
		case ch <- res:
		default:
		}
	})}
	go func() { _ = srv.Serve(ln) }()
	defer srv.Close()

	if err := abrir(g.end.Autorizar + "?" + q.Encode()); err != nil {
		return nil, err
	}
	var res resposta
	select {
	case res = <-ch:
	case <-ctx.Done():
		return nil, ErrDemorou
	}
	if res.err != nil {
		return nil, res.err
	}
	tok, err := g.token(ctx, url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {res.codigo},
		"code_verifier": {verificador},
		"redirect_uri":  {redirect},
	})
	if err != nil {
		return nil, err
	}
	if tok.RefreshToken == "" {
		return nil, errors.New("o Google não devolveu o acesso permanente; tente de novo")
	}
	c := &Conta{Email: emailDoIDToken(tok.IDToken), Renovacao: tok.RefreshToken, Escopos: strings.Fields(tok.Scope)}
	g.mu.Lock()
	g.conta, g.acesso, g.expira = c, tok.AccessToken, g.agora().Add(time.Duration(tok.ExpiresIn)*time.Second)
	g.mu.Unlock()
	return c, nil
}

type respostaToken struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int    `json:"expires_in"`
	Scope        string `json:"scope"`
	IDToken      string `json:"id_token"`
	Erro         string `json:"error"`
	Descricao    string `json:"error_description"`
}

func (g *Google) token(ctx context.Context, v url.Values) (*respostaToken, error) {
	v.Set("client_id", g.cred.ClientID)
	if g.cred.ClientSecret != "" {
		v.Set("client_secret", g.cred.ClientSecret)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, g.end.Token, strings.NewReader(v.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := g.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("falar com o Google: %w", err)
	}
	defer resp.Body.Close()
	var t respostaToken
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&t); err != nil {
		return nil, fmt.Errorf("resposta do Google ilegível (HTTP %d)", resp.StatusCode)
	}
	if t.Erro == "invalid_grant" {
		return nil, ErrDesconectado
	}
	if t.Erro != "" || resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Google recusou: %s %s", t.Erro, t.Descricao)
	}
	return &t, nil
}

// acessoValido devolve um access token, renovando quando precisa.
func (g *Google) acessoValido(ctx context.Context) (string, error) {
	g.mu.Lock()
	c, acesso, expira := g.conta, g.acesso, g.expira
	g.mu.Unlock()
	if c == nil {
		return "", errors.New("nenhuma conta Google conectada")
	}
	if acesso != "" && g.agora().Before(expira.Add(-time.Minute)) {
		return acesso, nil
	}
	t, err := g.token(ctx, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {c.Renovacao}})
	if err != nil {
		return "", err
	}
	g.mu.Lock()
	g.acesso, g.expira = t.AccessToken, g.agora().Add(time.Duration(t.ExpiresIn)*time.Second)
	g.mu.Unlock()
	return t.AccessToken, nil
}

// chamar faz uma chamada autenticada à API.
func (g *Google) chamar(ctx context.Context, metodo, endereco, tipo string, corpo io.Reader) ([]byte, error) {
	acesso, err := g.acessoValido(ctx)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, metodo, endereco, corpo)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+acesso)
	if tipo != "" {
		req.Header.Set("Content-Type", tipo)
	}
	resp, err := g.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("falar com o Google: %w", err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 512<<20))
	switch {
	case resp.StatusCode == http.StatusUnauthorized:
		g.mu.Lock()
		g.acesso = ""
		g.mu.Unlock()
		return nil, ErrDesconectado
	case resp.StatusCode >= 300:
		return nil, fmt.Errorf("Google respondeu HTTP %d: %s", resp.StatusCode, resumo(b))
	}
	return b, nil
}

// EnviarEmail manda a mensagem pronta (formato da internet) pela Gmail API.
func (g *Google) EnviarEmail(ctx context.Context, mensagem []byte) error {
	corpo, _ := json.Marshal(map[string]string{"raw": base64.RawURLEncoding.EncodeToString(mensagem)})
	_, err := g.chamar(ctx, http.MethodPost, g.end.Gmail+"/users/me/messages/send", "application/json", strings.NewReader(string(corpo)))
	return err
}

func emailDoIDToken(t string) string {
	partes := strings.Split(t, ".")
	if len(partes) < 2 {
		return ""
	}
	b, err := base64.RawURLEncoding.DecodeString(partes[1])
	if err != nil {
		return ""
	}
	var c struct {
		Email string `json:"email"`
	}
	_ = json.Unmarshal(b, &c)
	return c.Email
}

func aleatorio(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

func resumo(b []byte) string {
	s := strings.TrimSpace(string(b))
	if len(s) > 300 {
		s = s[:300] + "…"
	}
	return s
}
