// Package email monta e envia e-mails pela conta SMTP do escritório
// (spec: "Envio pela conta de e-mail dela (SMTP; Gmail com senha de app),
// então o e-mail sai no nome dela").
//
// A mensagem leva um Message-ID estável, derivado da chave de idempotência do
// e-mail: se a mesma mensagem for reenviada, o leitor de e-mail do destinatário
// consegue reconhecer a duplicata.
package email

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"net/textproto"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Segurança da conexão.
const (
	SSL      = "ssl"      // TLS desde o início (porta 465)
	STARTTLS = "starttls" // começa aberto e sobe para TLS (porta 587)
	Nenhuma  = "nenhuma"  // só para servidor local de testes
)

// Conta SMTP.
type Conta struct {
	Servidor  string `json:"servidor"`
	Porta     int    `json:"porta"`
	Seguranca string `json:"seguranca"`
	Usuario   string `json:"usuario"`
	Senha     string `json:"-"`
	Remetente string `json:"remetente"` // e-mail que aparece no "De"
	Nome      string `json:"nome"`      // nome que aparece no "De"
	// Via: "" = SMTP; "google" = Gmail API com o login do Google (sem senha de app).
	Via string `json:"via,omitempty"`
}

// ViaGoogle é o envio pela Gmail API.
const ViaGoogle = "google"

// Configurada diz se a conta tem o mínimo para enviar.
func (c Conta) Configurada() bool {
	if c.Via == ViaGoogle {
		return c.Remetente != ""
	}
	return c.Servidor != "" && c.Remetente != ""
}

// Validar devolve os erros por campo (nome do campo na tela).
func (c Conta) Validar() map[string]string {
	e := map[string]string{}
	if strings.TrimSpace(c.Servidor) == "" || strings.ContainsAny(c.Servidor, " /:") {
		e["servidor"] = "informe o servidor SMTP (ex.: smtp.gmail.com)"
	}
	if c.Porta < 1 || c.Porta > 65535 {
		e["porta"] = "porta inválida (Gmail: 465 com SSL ou 587 com STARTTLS)"
	}
	switch c.Seguranca {
	case SSL, STARTTLS, Nenhuma:
	default:
		e["seguranca"] = "escolha a segurança da conexão"
	}
	if _, err := mail.ParseAddress(c.Remetente); err != nil || !strings.Contains(c.Remetente, "@") {
		e["remetente"] = "e-mail do remetente inválido"
	}
	if len(e) == 0 {
		return nil
	}
	return e
}

// Anexo de um e-mail.
type Anexo struct {
	Nome  string
	Tipo  string // ex.: application/pdf
	Dados []byte
}

// Mensagem a enviar.
type Mensagem struct {
	Para    []string
	Assunto string
	Texto   string
	// HTML: a mesma mensagem formatada (opcional). Com ele, o e-mail leva as
	// duas versões (multipart/alternative) e o programa mostra a melhor.
	HTML   string
	Anexos []Anexo
	// Chave de idempotência (tipo + cliente + lote ou mês); vira o Message-ID.
	Chave string
}

// EnderecosValidos separa e confere uma lista de e-mails ("a@x.com, b@y.com").
func EnderecosValidos(lista string) ([]string, error) {
	var out []string
	for _, p := range strings.FieldsFunc(lista, func(r rune) bool { return r == ',' || r == ';' || r == '\n' || r == ' ' }) {
		a, err := mail.ParseAddress(p)
		if err != nil || !strings.Contains(a.Address, "@") {
			return nil, fmt.Errorf("e-mail inválido: %q", p)
		}
		out = append(out, a.Address)
	}
	return out, nil
}

// Montar escreve a mensagem no formato da internet (MIME, UTF-8).
func Montar(c Conta, m Mensagem, agora time.Time) ([]byte, error) {
	if len(m.Para) == 0 {
		return nil, errors.New("sem destinatário")
	}
	var b bytes.Buffer
	de := (&mail.Address{Name: c.Nome, Address: c.Remetente}).String()
	cab := [][2]string{
		{"From", de},
		{"To", strings.Join(m.Para, ", ")},
		{"Subject", mime.QEncoding.Encode("utf-8", m.Assunto)},
		{"Date", agora.Format(time.RFC1123Z)},
		{"Message-ID", messageID(m.Chave, c.Remetente)},
		{"MIME-Version", "1.0"},
	}
	for _, h := range cab {
		fmt.Fprintf(&b, "%s: %s\r\n", h[0], h[1])
	}
	mp := multipart.NewWriter(&b)
	fmt.Fprintf(&b, "Content-Type: multipart/mixed; boundary=%q\r\n\r\n", mp.Boundary())

	if m.HTML == "" {
		if err := parteTexto(mp, "text/plain", m.Texto); err != nil {
			return nil, err
		}
	} else {
		// Texto e HTML como alternativas (o texto primeiro, o HTML por último:
		// o programa de e-mail mostra a última que entende).
		var corpo bytes.Buffer
		alt := multipart.NewWriter(&corpo)
		if err := parteTexto(alt, "text/plain", m.Texto); err != nil {
			return nil, err
		}
		if err := parteTexto(alt, "text/html", m.HTML); err != nil {
			return nil, err
		}
		if err := alt.Close(); err != nil {
			return nil, err
		}
		w, err := mp.CreatePart(textproto.MIMEHeader{
			"Content-Type": {fmt.Sprintf("multipart/alternative; boundary=%q", alt.Boundary())},
		})
		if err != nil {
			return nil, err
		}
		if _, err := w.Write(corpo.Bytes()); err != nil {
			return nil, err
		}
	}
	for _, a := range m.Anexos {
		tipo := a.Tipo
		if tipo == "" {
			tipo = "application/octet-stream"
		}
		nome := mime.QEncoding.Encode("utf-8", a.Nome)
		w, err := mp.CreatePart(textproto.MIMEHeader{
			"Content-Type":              {fmt.Sprintf("%s; name=%q", tipo, nome)},
			"Content-Disposition":       {fmt.Sprintf("attachment; filename=%q", nome)},
			"Content-Transfer-Encoding": {"base64"},
		})
		if err != nil {
			return nil, err
		}
		enc := base64.StdEncoding.EncodeToString(a.Dados)
		for len(enc) > 76 {
			fmt.Fprintf(w, "%s\r\n", enc[:76])
			enc = enc[76:]
		}
		fmt.Fprintf(w, "%s\r\n", enc)
	}
	if err := mp.Close(); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// parteTexto escreve uma parte de texto (UTF-8, quoted-printable, CRLF).
func parteTexto(mp *multipart.Writer, tipo, conteudo string) error {
	w, err := mp.CreatePart(textproto.MIMEHeader{
		"Content-Type":              {tipo + "; charset=utf-8"},
		"Content-Transfer-Encoding": {"quoted-printable"},
	})
	if err != nil {
		return err
	}
	qp := quotedprintable.NewWriter(w)
	if _, err := qp.Write([]byte(strings.ReplaceAll(strings.ReplaceAll(conteudo, "\r\n", "\n"), "\n", "\r\n"))); err != nil {
		return err
	}
	return qp.Close()
}

// Enviar entrega a mensagem pelo servidor SMTP da conta. tlsCfg nil usa as
// autoridades do sistema (os testes passam a sua).
func Enviar(ctx context.Context, c Conta, m Mensagem, tlsCfg *tls.Config) error {
	if e := c.Validar(); e != nil {
		return errors.New("a conta de e-mail não está configurada nas Configurações")
	}
	corpo, err := Montar(c, m, time.Now())
	if err != nil {
		return err
	}
	if tlsCfg == nil {
		tlsCfg = &tls.Config{MinVersion: tls.VersionTLS12}
	}
	tlsCfg = tlsCfg.Clone()
	tlsCfg.ServerName = c.Servidor

	endereco := net.JoinHostPort(c.Servidor, strconv.Itoa(c.Porta))
	d := &net.Dialer{Timeout: 20 * time.Second}
	var conn net.Conn
	if c.Seguranca == SSL {
		conn, err = (&tls.Dialer{NetDialer: d, Config: tlsCfg}).DialContext(ctx, "tcp", endereco)
	} else {
		conn, err = d.DialContext(ctx, "tcp", endereco)
	}
	if err != nil {
		return explicar(fmt.Errorf("conectar em %s: %w", endereco, err))
	}
	if prazo, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(prazo)
	} else {
		_ = conn.SetDeadline(time.Now().Add(2 * time.Minute))
	}
	cli, err := smtp.NewClient(conn, c.Servidor)
	if err != nil {
		conn.Close()
		return explicar(err)
	}
	defer cli.Close()
	if err := cli.Hello("nfse-emissor"); err != nil {
		return explicar(err)
	}
	if c.Seguranca == STARTTLS {
		if ok, _ := cli.Extension("STARTTLS"); !ok {
			return errors.New("o servidor não oferece STARTTLS; tente SSL na porta 465")
		}
		if err := cli.StartTLS(tlsCfg); err != nil {
			return explicar(err)
		}
	}
	if c.Usuario != "" {
		if ok, _ := cli.Extension("AUTH"); ok {
			if err := cli.Auth(smtp.PlainAuth("", c.Usuario, c.Senha, c.Servidor)); err != nil {
				return explicar(fmt.Errorf("login no e-mail: %w", err))
			}
		}
	}
	if err := cli.Mail(c.Remetente); err != nil {
		return explicar(err)
	}
	for _, p := range m.Para {
		if err := cli.Rcpt(p); err != nil {
			return explicar(fmt.Errorf("destinatário %s: %w", p, err))
		}
	}
	w, err := cli.Data()
	if err != nil {
		return explicar(err)
	}
	if _, err := w.Write(corpo); err != nil {
		return explicar(err)
	}
	if err := w.Close(); err != nil {
		return explicar(err)
	}
	return cli.Quit()
}

// explicar traduz falhas comuns para quem configura a conta.
func explicar(err error) error {
	s := err.Error()
	switch {
	case strings.Contains(s, "535"), strings.Contains(s, "534"):
		return fmt.Errorf("%w — confira usuário e senha; no Gmail, use uma senha de app (não a senha normal da conta)", err)
	case strings.Contains(s, "certificate"):
		return fmt.Errorf("%w — o certificado do servidor de e-mail não foi aceito; confira o endereço do servidor", err)
	case strings.Contains(s, "timeout"), strings.Contains(s, "connection refused"), strings.Contains(s, "no such host"):
		return fmt.Errorf("%w — confira servidor, porta e a conexão com a internet", err)
	}
	return err
}

func messageID(chave, remetente string) string {
	dominio := "nfse-emissor.local"
	if i := strings.LastIndex(remetente, "@"); i >= 0 && i < len(remetente)-1 {
		dominio = remetente[i+1:]
	}
	var id string
	if chave != "" {
		h := sha256.Sum256([]byte(chave))
		id = hex.EncodeToString(h[:12])
	} else {
		b := make([]byte, 12)
		_, _ = rand.Read(b)
		id = hex.EncodeToString(b)
	}
	return "<" + id + "@" + dominio + ">"
}

// GravarEmPasta devolve um "enviar" que só grava o e-mail (.eml) na pasta:
// a caixa de saída simulada do perfil de desenvolvimento.
func GravarEmPasta(pasta string) func(ctx context.Context, c Conta, m Mensagem) error {
	return func(_ context.Context, c Conta, m Mensagem) error {
		corpo, err := Montar(c, m, time.Now())
		if err != nil {
			return err
		}
		if err := os.MkdirAll(pasta, 0o700); err != nil {
			return err
		}
		chave := m.Chave
		if chave == "" {
			chave = "avulso"
		}
		nome := time.Now().Format("20060102-150405.000") + "-" + strings.Map(func(r rune) rune {
			if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' {
				return r
			}
			return '-'
		}, strings.ToLower(chave)) + ".eml"
		return os.WriteFile(filepath.Join(pasta, nome), corpo, 0o600)
	}
}
