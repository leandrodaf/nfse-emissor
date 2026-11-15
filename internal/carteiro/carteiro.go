// Package carteiro envia a fila de e-mails em segundo plano (spec: "Fila
// própria de e-mails, com novas tentativas e aviso de pendência").
//
// Sequência segura: o e-mail é marcado "enviando" no banco antes de ir ao
// servidor. Se o app cair depois do servidor aceitar e antes de marcar
// "enviado", ao abrir ele vira "incerto" e não é reenviado sozinho: a tela
// pergunta "pode ter sido enviado, reenviar?".
package carteiro

import (
	"context"
	"errors"
	"net/textproto"
	"sync"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/email"
	"github.com/leandrodaf/nfse-emissor/internal/store"
)

// EsperasPadrao entre tentativas depois de falha temporária.
var EsperasPadrao = []time.Duration{time.Minute, 5 * time.Minute, 15 * time.Minute, time.Hour}

// Evento avisado à tela quando um e-mail muda.
type Evento struct {
	EmailID   int64  `json:"emailId"`
	ClienteID int64  `json:"clienteId"`
	Estado    string `json:"estado"`
	Mensagem  string `json:"mensagem"`
}

// ErrPermanente marca falhas em que tentar de novo não adianta (conta não
// configurada, senha errada, destinatário recusado).
var ErrPermanente = errors.New("falha permanente")

// Config do carteiro.
type Config struct {
	Banco *store.Store
	// Montar prepara conta e mensagem (com anexos gerados na hora).
	Montar    func(ctx context.Context, e *store.Email) (email.Conta, email.Mensagem, error)
	Enviar    func(ctx context.Context, c email.Conta, m email.Mensagem) error
	Agora     func() time.Time
	Esperas   []time.Duration
	Notificar func(Evento)
	// Ocioso: de quanto em quanto tempo confere a fila sem ser acordado.
	Ocioso time.Duration
	// Conexao (opcional): sem internet os e-mails esperam, sem gastar tentativas.
	Conexao interface {
		Online() bool
		SemInternet(ctx context.Context, err error) bool
	}
}

// Carteiro é o trabalhador da fila de e-mails.
type Carteiro struct {
	cfg     Config
	acordar chan struct{}
	parar   context.CancelFunc
	feito   chan struct{}
	mu      sync.Mutex
}

// Novo cria o carteiro (ainda parado).
func Novo(cfg Config) *Carteiro {
	if cfg.Agora == nil {
		cfg.Agora = time.Now
	}
	if len(cfg.Esperas) == 0 {
		cfg.Esperas = EsperasPadrao
	}
	if cfg.Notificar == nil {
		cfg.Notificar = func(Evento) {}
	}
	if cfg.Ocioso == 0 {
		cfg.Ocioso = 30 * time.Second
	}
	return &Carteiro{cfg: cfg, acordar: make(chan struct{}, 1)}
}

// Iniciar recupera os e-mails interrompidos e começa a enviar.
func (c *Carteiro) Iniciar(ctx context.Context) error {
	if err := c.cfg.Banco.RecuperarEmails(ctx); err != nil {
		return err
	}
	ctx, c.parar = context.WithCancel(ctx)
	c.feito = make(chan struct{})
	go c.laco(ctx)
	return nil
}

// Parar espera o envio em curso terminar.
func (c *Carteiro) Parar() {
	if c.parar != nil {
		c.parar()
		<-c.feito
	}
}

// Acordar avisa que há e-mail novo na fila.
func (c *Carteiro) Acordar() {
	select {
	case c.acordar <- struct{}{}:
	default:
	}
}

func (c *Carteiro) laco(ctx context.Context) {
	defer close(c.feito)
	for {
		espera := c.rodada(ctx)
		select {
		case <-ctx.Done():
			return
		case <-c.acordar:
		case <-time.After(espera):
		}
	}
}

// rodada envia tudo o que está vencido e diz quanto esperar.
func (c *Carteiro) rodada(ctx context.Context) time.Duration {
	if c.cfg.Conexao != nil && !c.cfg.Conexao.Online() {
		return c.cfg.Ocioso
	}
	for ctx.Err() == nil {
		e, err := c.cfg.Banco.PegarProximoEmail(ctx, c.cfg.Agora())
		if err != nil || e == nil {
			break
		}
		c.enviar(ctx, e)
	}
	espera := c.cfg.Ocioso
	if prox, err := c.cfg.Banco.ProximaHoraEmail(ctx); err == nil && !prox.IsZero() {
		if d := prox.Sub(c.cfg.Agora()); d < espera {
			espera = max(d, 10*time.Millisecond)
		}
	}
	return espera
}

func (c *Carteiro) enviar(ctx context.Context, e *store.Email) {
	// O envio não é cortado no meio por Parar: termina (ou falha) e grava.
	envCtx, cancelar := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Minute)
	defer cancelar()
	conta, msg, err := c.cfg.Montar(envCtx, e)
	if err == nil {
		err = c.cfg.Enviar(envCtx, conta, msg)
	}
	gravar := context.WithoutCancel(ctx)
	switch {
	case err == nil:
		_ = c.cfg.Banco.ConcluirEmail(gravar, e.ID, store.EmailEnviado, "", time.Time{})
		c.cfg.Notificar(Evento{EmailID: e.ID, ClienteID: e.ClienteID, Estado: string(store.EmailEnviado)})
	case c.cfg.Conexao != nil && c.cfg.Conexao.SemInternet(gravar, err):
		_ = c.cfg.Banco.DevolverEmail(gravar, e.ID, "sem internet: sai sozinho quando a conexão voltar")
		c.cfg.Notificar(Evento{EmailID: e.ID, ClienteID: e.ClienteID, Estado: string(store.EmailNaFila), Mensagem: "sem internet"})
	case permanente(err) || e.Tentativas > len(c.cfg.Esperas):
		_ = c.cfg.Banco.ConcluirEmail(gravar, e.ID, store.EmailFalhou, err.Error(), time.Time{})
		c.cfg.Notificar(Evento{EmailID: e.ID, ClienteID: e.ClienteID, Estado: string(store.EmailFalhou), Mensagem: err.Error()})
	default:
		prox := c.cfg.Agora().Add(c.cfg.Esperas[e.Tentativas-1])
		_ = c.cfg.Banco.ConcluirEmail(gravar, e.ID, store.EmailNaFila, err.Error(), prox)
		c.cfg.Notificar(Evento{EmailID: e.ID, ClienteID: e.ClienteID, Estado: string(store.EmailNaFila), Mensagem: err.Error()})
	}
}

// permanente: erro marcado ou resposta 5xx do servidor de e-mail.
func permanente(err error) bool {
	if errors.Is(err, ErrPermanente) {
		return true
	}
	var te *textproto.Error
	return errors.As(err, &te) && te.Code >= 500
}
