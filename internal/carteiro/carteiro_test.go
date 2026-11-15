package carteiro

import (
	"context"
	"errors"
	"fmt"
	"net/textproto"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/clientes"
	"github.com/leandrodaf/nfse-emissor/internal/dps"
	"github.com/leandrodaf/nfse-emissor/internal/email"
	"github.com/leandrodaf/nfse-emissor/internal/store"
)

type fakeEnvio struct {
	mu       sync.Mutex
	enviados []string
	falhas   []error // consumidas em ordem
}

func (f *fakeEnvio) enviar(_ context.Context, _ email.Conta, m email.Mensagem) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.falhas) > 0 {
		e := f.falhas[0]
		f.falhas = f.falhas[1:]
		return e
	}
	f.enviados = append(f.enviados, m.Chave)
	return nil
}

func preparar(t *testing.T, falhas ...error) (*store.Store, *Carteiro, *fakeEnvio, int64) {
	t.Helper()
	ctx := context.Background()
	s, err := store.Abrir(ctx, filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Fechar() })
	cli := clienteDeTeste(t, s)
	f := &fakeEnvio{falhas: falhas}
	c := Novo(Config{Banco: s, Enviar: f.enviar, Esperas: []time.Duration{10 * time.Millisecond, 10 * time.Millisecond},
		Ocioso: 20 * time.Millisecond,
		Montar: func(_ context.Context, e *store.Email) (email.Conta, email.Mensagem, error) {
			return email.Conta{}, email.Mensagem{Para: []string{e.Para}, Chave: e.Chave}, nil
		}})
	return s, c, f, cli
}

func clienteDeTeste(t *testing.T, s *store.Store) int64 {
	t.Helper()
	c := &clientes.Cliente{CNPJ: "11222333000181", RazaoSocial: "Salão da Ana", Regime: dps.MEI}
	if e := c.Normalizar(); e != nil {
		t.Fatal(e)
	}
	if err := s.SalvarCliente(context.Background(), c); err != nil {
		t.Fatal(err)
	}
	return c.ID
}

func emFila(t *testing.T, s *store.Store, cli int64, chave string) int64 {
	t.Helper()
	ctx := context.Background()
	e := &store.Email{Chave: chave, ClienteID: cli, Tipo: "lote", Referencia: chave, Estado: store.EmailNaFila, Para: "dono@x.com", Assunto: "a", Corpo: "b"}
	if err := s.CriarEmail(ctx, e); err != nil {
		t.Fatal(err)
	}
	return e.ID
}

func esperarEstado(t *testing.T, s *store.Store, id int64, quer store.EstadoEmail) *store.Email {
	t.Helper()
	limite := time.Now().Add(3 * time.Second)
	for time.Now().Before(limite) {
		e, _ := s.BuscarEmail(context.Background(), id)
		if e.Estado == quer {
			return e
		}
		time.Sleep(5 * time.Millisecond)
	}
	e, _ := s.BuscarEmail(context.Background(), id)
	t.Fatalf("e-mail %d: estado %s, queria %s (%s)", id, e.Estado, quer, e.Mensagem)
	return nil
}

func TestEnviaEmOrdemComNovasTentativas(t *testing.T) {
	temporaria := &textproto.Error{Code: 451, Msg: "tente mais tarde"}
	s, c, f, cli := preparar(t, temporaria)
	a := emFila(t, s, cli, "lote:a")
	b := emFila(t, s, cli, "lote:b")
	if err := c.Iniciar(context.Background()); err != nil {
		t.Fatal(err)
	}
	defer c.Parar()
	ea := esperarEstado(t, s, a, store.EmailEnviado)
	esperarEstado(t, s, b, store.EmailEnviado)
	if ea.Tentativas != 2 {
		t.Fatalf("a primeira falhou e foi de novo: %+v", ea)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.enviados) != 2 {
		t.Fatalf("enviados: %v", f.enviados)
	}
}

func TestFalhaPermanenteETentativasEsgotadas(t *testing.T) {
	senha := fmt.Errorf("login: %w", &textproto.Error{Code: 535, Msg: "credenciais"})
	tmp := errors.New("conexão caiu")
	s, c, _, cli := preparar(t, senha, tmp, tmp, tmp)
	a := emFila(t, s, cli, "lote:a")
	if err := c.Iniciar(context.Background()); err != nil {
		t.Fatal(err)
	}
	ea := esperarEstado(t, s, a, store.EmailFalhou)
	if ea.Tentativas != 1 || ea.Mensagem == "" {
		t.Fatalf("senha errada não insiste: %+v", ea)
	}
	b := emFila(t, s, cli, "lote:b")
	c.Acordar()
	eb := esperarEstado(t, s, b, store.EmailFalhou)
	c.Parar()
	if eb.Tentativas != 3 {
		t.Fatalf("temporária: 1 + 2 novas tentativas, depois pendência: %+v", eb)
	}
}

func TestQuedaNoMeioViraIncerto(t *testing.T) {
	s, c, f, cli := preparar(t)
	a := emFila(t, s, cli, "lote:a")
	// Simula o app caindo depois de pegar o e-mail.
	if e, _ := s.PegarProximoEmail(context.Background(), time.Now()); e == nil {
		t.Fatal("deveria pegar")
	}
	if err := c.Iniciar(context.Background()); err != nil {
		t.Fatal(err)
	}
	defer c.Parar()
	esperarEstado(t, s, a, store.EmailIncerto)
	time.Sleep(60 * time.Millisecond)
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.enviados) != 0 {
		t.Fatal("incerto não é reenviado sozinho")
	}
}
