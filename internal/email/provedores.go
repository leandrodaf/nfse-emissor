package email

import (
	"context"
	"net"
	"strings"
)

// Passo do assistente de configuração (com link opcional).
type Passo struct {
	Texto      string `json:"texto"`
	Link       string `json:"link,omitempty"`
	RotuloLink string `json:"rotuloLink,omitempty"`
}

// Provedor de e-mail conhecido: servidor, porta e como gerar a senha de app.
type Provedor struct {
	Nome      string  `json:"nome"`
	Servidor  string  `json:"servidor"`
	Porta     int     `json:"porta"`
	Seguranca string  `json:"seguranca"`
	Passos    []Passo `json:"passos"`
	// Espacos: a senha de app aparece em grupos ("abcd efgh ijkl mnop") e os espaços saem.
	SemEspacos bool `json:"-"`
}

var (
	google = Provedor{Nome: "Gmail", Servidor: "smtp.gmail.com", Porta: 465, Seguranca: SSL, SemEspacos: true,
		Passos: []Passo{
			{Texto: "Ative a verificação em duas etapas da conta Google (se ainda não estiver ativa).",
				Link: "https://myaccount.google.com/signinoptions/twosv", RotuloLink: "Abrir verificação em duas etapas"},
			{Texto: "Abra a página de senhas de app, digite o nome \"Emissor NFS-e\" e clique em Criar.",
				Link: "https://myaccount.google.com/apppasswords", RotuloLink: "Abrir senhas de app do Google"},
			{Texto: "Copie a senha de 16 letras que o Google mostrar e cole no campo abaixo. Ela só aparece uma vez."},
		}}
	microsoft = Provedor{Nome: "Outlook / Hotmail", Servidor: "smtp-mail.outlook.com", Porta: 587, Seguranca: STARTTLS,
		Passos: []Passo{
			{Texto: "Ative a verificação em duas etapas da conta Microsoft.",
				Link: "https://account.microsoft.com/security", RotuloLink: "Abrir segurança da conta Microsoft"},
			{Texto: "Crie uma senha de app em \"Opções de segurança avançadas\" e cole no campo abaixo."},
		}}
	microsoft365 = Provedor{Nome: "Microsoft 365", Servidor: "smtp.office365.com", Porta: 587, Seguranca: STARTTLS,
		Passos: []Passo{
			{Texto: "Peça ao responsável pela conta da empresa para liberar o envio por SMTP (\"SMTP autenticado\") para este e-mail."},
			{Texto: "Use a senha do e-mail ou uma senha de app, se a empresa exigir verificação em duas etapas."},
		}}
	yahoo = Provedor{Nome: "Yahoo", Servidor: "smtp.mail.yahoo.com", Porta: 465, Seguranca: SSL, SemEspacos: true,
		Passos: []Passo{
			{Texto: "Gere uma senha de app na segurança da conta Yahoo e cole no campo abaixo.",
				Link: "https://login.yahoo.com/account/security", RotuloLink: "Abrir segurança da conta Yahoo"},
		}}
	icloud = Provedor{Nome: "iCloud", Servidor: "smtp.mail.me.com", Porta: 587, Seguranca: STARTTLS,
		Passos: []Passo{
			{Texto: "Gere uma senha específica de app na conta Apple (Entrar e segurança) e cole no campo abaixo.",
				Link: "https://account.apple.com", RotuloLink: "Abrir conta Apple"},
		}}
)

var porDominio = map[string]Provedor{
	"gmail.com": google, "googlemail.com": google,
	"outlook.com": microsoft, "outlook.com.br": microsoft, "hotmail.com": microsoft, "hotmail.com.br": microsoft,
	"live.com": microsoft, "msn.com": microsoft,
	"yahoo.com": yahoo, "yahoo.com.br": yahoo, "ymail.com": yahoo,
	"icloud.com": icloud, "me.com": icloud, "mac.com": icloud,
}

// BuscaMX consulta o servidor de e-mail do domínio (os testes trocam).
var BuscaMX = func(ctx context.Context, dominio string) ([]*net.MX, error) {
	return net.DefaultResolver.LookupMX(ctx, dominio)
}

// ProvedorDe reconhece o provedor pelo endereço: primeiro pelo domínio
// conhecido; depois pelo MX (domínio próprio no Google Workspace ou no
// Microsoft 365).
func ProvedorDe(ctx context.Context, endereco string) (*Provedor, bool) {
	i := strings.LastIndex(endereco, "@")
	if i < 0 {
		return nil, false
	}
	dominio := strings.ToLower(strings.TrimSpace(endereco[i+1:]))
	if p, ok := porDominio[dominio]; ok {
		return &p, true
	}
	mx, err := BuscaMX(ctx, dominio)
	if err != nil {
		return nil, false
	}
	for _, m := range mx {
		h := strings.ToLower(strings.TrimSuffix(m.Host, "."))
		switch {
		case strings.HasSuffix(h, "google.com") || strings.HasSuffix(h, "googlemail.com"):
			p := google
			p.Nome = "Google Workspace (Gmail da empresa)"
			return &p, true
		case strings.HasSuffix(h, "outlook.com"):
			p := microsoft365
			return &p, true
		}
	}
	return nil, false
}

// LimparSenha tira os espaços da senha de app quando o provedor mostra em grupos.
func (p Provedor) LimparSenha(s string) string {
	s = strings.TrimSpace(s)
	if p.SemEspacos {
		s = strings.ReplaceAll(s, " ", "")
	}
	return s
}
