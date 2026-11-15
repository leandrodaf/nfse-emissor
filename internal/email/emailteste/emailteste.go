// Package emailteste é um servidor SMTP mínimo para testes: aceita AUTH
// PLAIN, opcionalmente TLS (SSL ou STARTTLS), e guarda as mensagens recebidas.
package emailteste

import (
	"bufio"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"math/big"
	"net"
	"strings"
	"sync"
	"testing"
	"time"
)

// Recebida é uma mensagem entregue ao servidor.
type Recebida struct {
	De    string
	Para  []string
	Dados string
	Login string // usuário do AUTH
}

// Servidor SMTP de teste.
type Servidor struct {
	Porta int
	// Senha exigida no AUTH (vazio = qualquer uma).
	Senha string
	// Falhar faz o servidor recusar o DATA com este código/texto (ex.: "451 tente mais tarde").
	Falhar string

	ln     net.Listener
	tlsCfg *tls.Config
	ssl    bool
	mu     sync.Mutex
	caixa  []Recebida
}

// Opções do servidor.
type Opcoes struct {
	// TLS: certificado do servidor. Com SSL=true o TLS começa na conexão;
	// senão é oferecido por STARTTLS.
	TLS *tls.Config
	SSL bool
}

// Novo sobe o servidor em 127.0.0.1 numa porta livre.
func Novo(t testing.TB, o Opcoes) *Servidor {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	if o.SSL {
		ln = tls.NewListener(ln, o.TLS)
	}
	s := &Servidor{Porta: ln.Addr().(*net.TCPAddr).Port, ln: ln, tlsCfg: o.TLS, ssl: o.SSL}
	go s.aceitar()
	t.Cleanup(func() { ln.Close() })
	return s
}

// Caixa devolve as mensagens recebidas.
func (s *Servidor) Caixa() []Recebida {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Recebida(nil), s.caixa...)
}

func (s *Servidor) aceitar() {
	for {
		c, err := s.ln.Accept()
		if err != nil {
			return
		}
		go s.atender(c)
	}
}

func (s *Servidor) atender(c net.Conn) {
	defer c.Close()
	r, w := bufio.NewReader(c), bufio.NewWriter(c)
	diz := func(l string) { _, _ = w.WriteString(l + "\r\n"); _ = w.Flush() }
	diz("220 emailteste pronto")
	var atual Recebida
	emTLS := s.ssl
	for {
		linha, err := r.ReadString('\n')
		if err != nil {
			return
		}
		linha = strings.TrimRight(linha, "\r\n")
		cmd := strings.ToUpper(linha)
		switch {
		case strings.HasPrefix(cmd, "EHLO"), strings.HasPrefix(cmd, "HELO"):
			ext := []string{"250-emailteste", "250-AUTH PLAIN"}
			if s.tlsCfg != nil && !emTLS {
				ext = append(ext, "250-STARTTLS")
			}
			ext = append(ext, "250 8BITMIME")
			for _, e := range ext {
				_, _ = w.WriteString(e + "\r\n")
			}
			_ = w.Flush()
		case cmd == "STARTTLS":
			diz("220 vai")
			tc := tls.Server(c, s.tlsCfg)
			if err := tc.Handshake(); err != nil {
				return
			}
			c, emTLS = tc, true
			r, w = bufio.NewReader(c), bufio.NewWriter(c)
		case strings.HasPrefix(cmd, "AUTH PLAIN"):
			b64 := strings.TrimSpace(linha[len("AUTH PLAIN"):])
			if b64 == "" {
				diz("334 ")
				b64, _ = r.ReadString('\n')
				b64 = strings.TrimSpace(b64)
			}
			raw, _ := base64.StdEncoding.DecodeString(b64)
			partes := strings.Split(string(raw), "\x00")
			if len(partes) != 3 || (s.Senha != "" && partes[2] != s.Senha) {
				diz("535 5.7.8 credenciais inválidas")
				continue
			}
			atual.Login = partes[1]
			diz("235 ok")
		case strings.HasPrefix(cmd, "MAIL FROM:"):
			atual.De = endereco(linha[len("MAIL FROM:"):])
			diz("250 ok")
		case strings.HasPrefix(cmd, "RCPT TO:"):
			atual.Para = append(atual.Para, endereco(linha[len("RCPT TO:"):]))
			diz("250 ok")
		case cmd == "DATA":
			diz("354 manda")
			var b strings.Builder
			for {
				l, err := r.ReadString('\n')
				if err != nil {
					return
				}
				if l == ".\r\n" {
					break
				}
				b.WriteString(strings.TrimPrefix(l, "."))
			}
			if s.Falhar != "" {
				diz(s.Falhar)
				atual = Recebida{Login: atual.Login}
				continue
			}
			atual.Dados = b.String()
			s.mu.Lock()
			s.caixa = append(s.caixa, atual)
			s.mu.Unlock()
			atual = Recebida{Login: atual.Login}
			diz("250 entregue")
		case cmd == "QUIT":
			diz("221 tchau")
			return
		case cmd == "RSET", cmd == "NOOP":
			diz("250 ok")
		default:
			diz("502 não sei")
		}
	}
}

// endereco tira os <> e os parâmetros (ex.: "<a@b.com> BODY=8BITMIME").
func endereco(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.Index(s, ">"); i >= 0 {
		s = s[:i]
	}
	return strings.Trim(s, "<> ")
}

// TLS gera um certificado para 127.0.0.1 e devolve a configuração do
// servidor e a do cliente (que confia nele).
func TLS(t testing.TB) (servidor, cliente *tls.Config) {
	t.Helper()
	k, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	tpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "127.0.0.1"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		IPAddresses: []net.IP{net.ParseIP("127.0.0.1")}, KeyUsage: x509.KeyUsageDigitalSignature,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &k.PublicKey, k)
	if err != nil {
		t.Fatal(err)
	}
	c, _ := x509.ParseCertificate(der)
	pool := x509.NewCertPool()
	pool.AddCert(c)
	return &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: k}}},
		&tls.Config{RootCAs: pool}
}
