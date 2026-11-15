// Package conexao percebe quando o computador está sem internet, para o app
// continuar funcionando (lançar, revisar, mandar para a fila) e só integrar
// (notas, e-mails, backup) quando a conexão voltar, sem gastar tentativas.
package conexao

import (
	"context"
	"errors"
	"net"
	"net/url"
	"os"
	"sync"
	"syscall"
	"time"
)

// Monitor acompanha a conexão: sonda de tempos em tempos (mais rápido quando
// está sem internet) e também ouve os erros de rede do resto do app.
type Monitor struct {
	sondar  func(ctx context.Context) error
	aoMudar func(online bool)
	normal  time.Duration
	semRede time.Duration
	acordar chan struct{}
	parar   context.CancelFunc
	feito   chan struct{}
	mu      sync.Mutex
	online  bool
	desde   time.Time
	agora   func() time.Time
}

// Opcoes do monitor.
type Opcoes struct {
	Sondar  func(ctx context.Context) error // nil = SondarTCP nos endereços padrão
	AoMudar func(online bool)
	Normal  time.Duration // intervalo com internet (padrão 1 min)
	SemRede time.Duration // intervalo sem internet (padrão 10 s)
}

// EnderecosPadrao para a sonda: o próprio Sistema Nacional e dois servidores
// muito estáveis; basta um responder.
var EnderecosPadrao = []string{"sefin.nfse.gov.br:443", "www.google.com:443", "1.1.1.1:443"}

// Novo cria o monitor (otimista: começa "com internet").
func Novo(o Opcoes) *Monitor {
	if o.Sondar == nil {
		o.Sondar = SondarTCP(EnderecosPadrao...)
	}
	if o.Normal == 0 {
		o.Normal = time.Minute
	}
	if o.SemRede == 0 {
		o.SemRede = 10 * time.Second
	}
	if o.AoMudar == nil {
		o.AoMudar = func(bool) {}
	}
	return &Monitor{sondar: o.Sondar, aoMudar: o.AoMudar, normal: o.Normal, semRede: o.SemRede,
		acordar: make(chan struct{}, 1), online: true, desde: time.Now(), agora: time.Now}
}

// Iniciar começa a sondar em segundo plano.
func (m *Monitor) Iniciar(ctx context.Context) {
	ctx, m.parar = context.WithCancel(ctx)
	m.feito = make(chan struct{})
	go func() {
		defer close(m.feito)
		for {
			m.Sondar(ctx)
			espera := m.normal
			if !m.Online() {
				espera = m.semRede
			}
			select {
			case <-ctx.Done():
				return
			case <-m.acordar:
			case <-time.After(espera):
			}
		}
	}()
}

// Parar a sonda.
func (m *Monitor) Parar() {
	if m.parar != nil {
		m.parar()
		<-m.feito
	}
}

// Online diz se há internet (pela última informação).
func (m *Monitor) Online() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.online
}

// Desde quando está no estado atual.
func (m *Monitor) Desde() time.Time {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.desde
}

// Sondar confere agora e atualiza o estado.
func (m *Monitor) Sondar(ctx context.Context) bool {
	c, cancelar := context.WithTimeout(ctx, 6*time.Second)
	defer cancelar()
	ok := m.sondar(c) == nil
	if ctx.Err() == nil {
		m.marcar(ok)
	}
	return ok
}

// Funcionou: alguma chamada de rede deu certo (há internet).
func (m *Monitor) Funcionou() { m.marcar(true) }

// SemInternet diz se o erro é falta de conexão. Se parecer erro de rede,
// confere na hora (a resposta já atualiza o estado).
func (m *Monitor) SemInternet(ctx context.Context, err error) bool {
	if err == nil || !ErroDeRede(err) {
		return false
	}
	return !m.Sondar(ctx)
}

func (m *Monitor) marcar(online bool) {
	m.mu.Lock()
	mudou := m.online != online
	if mudou {
		m.online, m.desde = online, m.agora()
	}
	m.mu.Unlock()
	if mudou {
		m.aoMudar(online)
	}
}

// SondarTCP devolve uma sonda que abre conexão TCP com os endereços; basta um.
func SondarTCP(enderecos ...string) func(ctx context.Context) error {
	return func(ctx context.Context) error {
		var ultimo error
		d := net.Dialer{}
		for _, e := range enderecos {
			c, err := d.DialContext(ctx, "tcp", e)
			if err == nil {
				c.Close()
				return nil
			}
			ultimo = err
		}
		return ultimo
	}
}

// ErroDeRede diz se o erro é de conexão (sem rota, DNS, recusa, tempo esgotado),
// e não uma resposta do servidor.
func ErroDeRede(err error) bool {
	if err == nil {
		return false
	}
	var dns *net.DNSError
	var op *net.OpError
	var ue *url.Error
	switch {
	case errors.As(err, &dns), errors.Is(err, context.DeadlineExceeded), errors.Is(err, os.ErrDeadlineExceeded):
		return true
	case errors.Is(err, syscall.ECONNREFUSED), errors.Is(err, syscall.ENETUNREACH), errors.Is(err, syscall.EHOSTUNREACH),
		errors.Is(err, syscall.ECONNRESET):
		return true
	case errors.As(err, &op) && op.Op == "dial":
		return true
	case errors.As(err, &ue) && ue.Timeout():
		return true
	}
	var ne net.Error
	return errors.As(err, &ne) && ne.Timeout()
}
