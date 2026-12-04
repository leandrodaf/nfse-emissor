package aplicacao

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/leandrodaf/nfse-emissor/internal/acesso"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/backup"
	"github.com/leandrodaf/nfse-emissor/internal/carteiro"
	"github.com/leandrodaf/nfse-emissor/internal/email"
	"github.com/leandrodaf/nfse-emissor/internal/google"
)

const (
	cfgGoogleConta = "google.conta" // conta (refresh token) cifrada pelo cofre
	ctxGoogleConta = "config:google:conta"
	cfgBackupVia   = "backup.destino" // "pasta" | "drive"
)

// InfoGoogle é o cartão "Conta Google" das Configurações.
type InfoGoogle struct {
	// Disponivel: este build tem o login do Google configurado.
	Disponivel bool   `json:"disponivel"`
	Conectado  bool   `json:"conectado"`
	Email      string `json:"email"`
	UsaEmail   bool   `json:"usaEmail"`
	UsaDrive   bool   `json:"usaDrive"`
}

// ContaGoogle diz se há conta conectada e para que ela é usada.
func (a *App) ContaGoogle() InfoGoogle {
	i := InfoGoogle{Disponivel: a.google != nil}
	if a.google == nil || a.pronto() != nil {
		return i
	}
	if c := a.google.ContaAtual(); c != nil {
		i.Conectado, i.Email = true, c.Email
		conta, _, _ := a.contaEmail(a.ctx)
		i.UsaEmail = conta.Via == email.ViaGoogle
		via, _ := a.banco.Configuracao(a.ctx, cfgBackupVia)
		i.UsaDrive = via == "drive"
	}
	return i
}

// EntrarComGoogle abre o navegador para ela entrar e autorizar. Depois de
// conectado, os e-mails passam a sair pela conta Google (sem senha de app) e
// o Google Drive fica disponível para o backup.
func (a *App) EntrarComGoogle() ResultadoConexao {
	if err := a.exigir(acesso.Configurar); err != nil {
		return ResultadoConexao{Titulo: "Não deu para entrar", Detalhes: []string{err.Error()}}
	}
	c, err := a.conectarGoogle()
	if err != nil {
		return ResultadoConexao{Titulo: "Não deu para entrar com o Google", Detalhes: []string{err.Error()}}
	}
	if err := a.guardarContaGoogle(a.ctx, c); err != nil {
		return ResultadoConexao{Titulo: "Não deu para guardar a conta", Detalhes: []string{err.Error()}}
	}
	// E-mail pela conta Google, no nome dela.
	atual, _, _ := a.contaEmail(a.ctx)
	conta := email.Conta{Via: email.ViaGoogle, Remetente: c.Email, Usuario: c.Email, Nome: atual.Nome}
	if err := a.gravarConta(a.ctx, conta, ""); err != nil {
		return ResultadoConexao{Titulo: "Não deu para guardar a conta", Detalhes: []string{err.Error()}}
	}
	// Backup no Drive se ainda não havia destino.
	if via, _ := a.banco.Configuracao(a.ctx, cfgBackupVia); via == "" {
		if p, _ := a.banco.Configuracao(a.ctx, cfgBackupPasta); p == "" {
			_ = a.banco.DefinirConfiguracao(a.ctx, cfgBackupVia, "drive")
		}
	}
	_ = a.auditar(a.ctx, a.nomeDeQuem(), "Conta Google conectada", 0, 0, c.Email)
	r := a.TestarEmail()
	if r.OK {
		r.Titulo = "Pronto! Conectado como " + c.Email
		r.Detalhes = append([]string{"Os e-mails saem pela sua conta Google e o backup pode ir para o seu Google Drive."}, r.Detalhes...)
	}
	return r
}

func (a *App) conectarGoogle() (*google.Conta, error) {
	if a.google == nil {
		return nil, errors.New("esta versão do app não tem o login do Google")
	}
	if a.cfg.AbrirNavegador == nil {
		return nil, errors.New("não dá para abrir o navegador aqui")
	}
	ctx, cancelar := context.WithTimeout(a.ctx, 5*time.Minute)
	defer cancelar()
	return a.google.Conectar(ctx, a.cfg.AbrirNavegador, google.EscopoGmail, google.EscopoDrive)
}

// DesconectarGoogle esquece a conta Google (e-mail volta a precisar de senha
// de app e o backup volta para a pasta).
func (a *App) DesconectarGoogle() Resultado {
	if err := a.exigir(acesso.Configurar); err != nil {
		return falha(err)
	}
	if err := a.pronto(); err != nil {
		return falha(err)
	}
	ctx := a.ctx
	_ = a.banco.DefinirConfiguracao(ctx, cfgGoogleConta, "")
	if c, _, _ := a.contaEmail(ctx); c.Via == email.ViaGoogle {
		_ = a.banco.DefinirConfiguracao(ctx, cfgEmailConta, "")
	}
	if via, _ := a.banco.Configuracao(ctx, cfgBackupVia); via == "drive" {
		_ = a.banco.DefinirConfiguracao(ctx, cfgBackupVia, "pasta")
	}
	if a.google != nil {
		a.google.Usar(nil)
	}
	_ = a.auditar(ctx, a.nomeDeQuem(), "Conta Google desconectada", 0, 0, "")
	return Resultado{OK: true}
}

func (a *App) guardarContaGoogle(ctx context.Context, c *google.Conta) error {
	j, _ := json.Marshal(c)
	cif, err := a.cfg.Cofre.Cifrar(j, ctxGoogleConta)
	if err != nil {
		return err
	}
	return a.banco.DefinirConfiguracao(ctx, cfgGoogleConta, base64.StdEncoding.EncodeToString(cif))
}

// carregarGoogle lê a conta guardada (ao abrir o cofre).
func (a *App) carregarGoogle(ctx context.Context) {
	if a.google == nil {
		return
	}
	s, err := a.banco.Configuracao(ctx, cfgGoogleConta)
	if err != nil || s == "" {
		a.google.Usar(nil)
		return
	}
	cif, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		return
	}
	j, err := a.cfg.Cofre.Decifrar(cif, ctxGoogleConta)
	if err != nil {
		return
	}
	var c google.Conta
	if json.Unmarshal(j, &c) == nil {
		a.google.Usar(&c)
	}
}

// despachar manda um e-mail pelo caminho da conta: Gmail API (Google) ou SMTP.
// teste=true é o e-mail de teste (vai só para o próprio remetente).
func (a *App) despachar(ctx context.Context, c email.Conta, m email.Mensagem, teste bool) error {
	if c.Via == email.ViaGoogle {
		if a.google == nil || a.google.ContaAtual() == nil {
			return fmt.Errorf("%w: entre com o Google de novo nas Configurações", carteiro.ErrPermanente)
		}
		// No simulador só o teste sai de verdade; os resumos ficam na pasta simulada.
		if !teste && a.cfg.RotuloAmbiente != "" {
			return a.cfg.EnviarEmail(ctx, c, m)
		}
		raw, err := email.Montar(c, m, time.Now())
		if err != nil {
			return err
		}
		if err := a.google.EnviarEmail(ctx, raw); err != nil {
			if errors.Is(err, google.ErrDesconectado) {
				return fmt.Errorf("%w: %v", carteiro.ErrPermanente, err)
			}
			return err
		}
		return nil
	}
	if teste && a.cfg.EnviarEmailTeste != nil {
		return a.cfg.EnviarEmailTeste(ctx, c, m)
	}
	return a.cfg.EnviarEmail(ctx, c, m)
}

func (a *App) despacharResumo(ctx context.Context, c email.Conta, m email.Mensagem) error {
	return a.despachar(ctx, c, m, false)
}

// ---------- Restaurar do Google Drive (computador novo) ----------

// CopiasNoGoogle entra com o Google (se preciso) e lista as cópias do Drive.
func (a *App) CopiasNoGoogle() ([]CopiaLinha, error) {
	// Com o app aberto, só quem configura; bloqueado, é a restauração num computador novo.
	if a.cfg.Cofre.Aberto() {
		if err := a.exigir(acesso.Configurar); err != nil {
			return nil, err
		}
	}
	if a.erroBanco != nil {
		return nil, a.erroBanco
	}
	if a.google == nil {
		return nil, errors.New("esta versão do app não tem o login do Google")
	}
	if a.google.ContaAtual() == nil {
		if _, err := a.conectarGoogle(); err != nil {
			return nil, err
		}
	}
	l, err := (&google.Drive{G: a.google}).Listar(a.ctx)
	if err != nil {
		return nil, err
	}
	out := make([]CopiaLinha, 0, len(l))
	for i := len(l) - 1; i >= 0; i-- {
		out = append(out, CopiaLinha{Nome: l[i].Nome, Quando: dataHora(l[i].Criado), Tamanho: tamanho(l[i].Tamanho)})
	}
	ordenarCopias(out, l)
	return out, nil
}

// RestaurarDoGoogle baixa a cópia escolhida do Drive e restaura.
func (a *App) RestaurarDoGoogle(nome, senhaBackup, senhaMestra string) Resultado {
	if a.google == nil || a.google.ContaAtual() == nil {
		return falha(errors.New("entre com o Google primeiro"))
	}
	conta := a.google.ContaAtual()
	b, err := (&google.Drive{G: a.google}).Baixar(a.ctx, nome)
	if err != nil {
		return falha(err)
	}
	r := a.RestaurarBackup(base64.StdEncoding.EncodeToString(b), senhaBackup, senhaMestra)
	if r.OK {
		// O app restaurado continua ligado à conta Google e ao Drive.
		_ = a.guardarContaGoogle(a.ctx, conta)
		_ = a.banco.DefinirConfiguracao(a.ctx, cfgBackupVia, "drive")
	}
	return r
}

// ordenarCopias põe a mais recente primeiro (o Drive não garante ordem).
func ordenarCopias(out []CopiaLinha, l []backup.Copia) {
	idx := make([]int, len(l))
	for i := range idx {
		idx[i] = i
	}
	for i := 1; i < len(idx); i++ {
		for j := i; j > 0 && l[idx[j]].Criado.After(l[idx[j-1]].Criado); j-- {
			idx[j], idx[j-1] = idx[j-1], idx[j]
		}
	}
	for k, i := range idx {
		out[k] = CopiaLinha{Nome: l[i].Nome, Quando: dataHora(l[i].Criado), Tamanho: tamanho(l[i].Tamanho)}
	}
}
