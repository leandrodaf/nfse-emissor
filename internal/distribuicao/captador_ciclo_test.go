package distribuicao

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/ambiente"
)

func TestRotulos(t *testing.T) {
	papeis := map[Papel]string{Prestador: "Prestador", Tomador: "Tomador", Intermediario: "Intermediário", SemPapel: "—"}
	for p, quer := range papeis {
		if p.Rotulo() != quer {
			t.Errorf("%q: %q", p, p.Rotulo())
		}
	}
	situacoes := map[Situacao]string{Valida: "Válida", Cancelada: "Cancelada", Substituida: "Substituída", "": "Válida"}
	for s, quer := range situacoes {
		if s.Rotulo() != quer {
			t.Errorf("%q: %q", s, s.Rotulo())
		}
	}
}

type conexaoFalsa struct{ online atomic.Bool }

func (c *conexaoFalsa) Online() bool                            { return c.online.Load() }
func (c *conexaoFalsa) SemInternet(context.Context, error) bool { return !c.online.Load() }

// Sem internet ou com erro ao listar os clientes, a rodada só espera.
func TestRodadaSemInternetOuSemAlvos(t *testing.T) {
	fonte := &fonteFalsa{docs: []Documento{{NSU: 1, Tipo: DocNFSe, XML: []byte(nfseExemplo)}}}
	repo := &repositorioFalso{docs: map[int64]Recebido{}}
	con := &conexaoFalsa{}
	var falhar atomic.Bool
	falhar.Store(true)
	alvos := func(context.Context) ([]Alvo, error) {
		if falhar.Load() {
			return nil, errors.New("banco fechado")
		}
		return []Alvo{{ClienteID: 1, Ambiente: ambiente.ProducaoRestrita, Abrir: func(context.Context) (Fonte, error) { return fonte, nil }}}, nil
	}
	c := Novo(Config{Repositorio: repo, Alvos: alvos, Conexao: con, Ocioso: 7 * time.Second})
	if espera := c.rodada(context.Background()); espera != 7*time.Second || fonte.chamadas != 0 {
		t.Fatalf("sem internet: espera %v, chamadas %d", espera, fonte.chamadas)
	}
	con.online.Store(true)
	if espera := c.rodada(context.Background()); espera != 7*time.Second || fonte.chamadas != 0 {
		t.Fatalf("erro nos alvos: espera %v, chamadas %d", espera, fonte.chamadas)
	}
	falhar.Store(false)
	c.rodada(context.Background())
	if fonte.chamadas == 0 || len(repo.docs) != 1 {
		t.Fatalf("com internet e alvos: chamadas %d, docs %d", fonte.chamadas, len(repo.docs))
	}
}

// Iniciar roda em segundo plano, Acordar antecipa a rodada e Parar espera terminar.
func TestIniciarAcordarParar(t *testing.T) {
	fonte := &fonteFalsa{docs: []Documento{{NSU: 1, Tipo: DocNFSe, XML: []byte(nfseExemplo)}}}
	repo := &repositorioFalso{docs: map[int64]Recebido{}}
	alvos := func(context.Context) ([]Alvo, error) {
		return []Alvo{{ClienteID: 1, Ambiente: ambiente.ProducaoRestrita, Abrir: func(context.Context) (Fonte, error) { return fonte, nil }}}, nil
	}
	c := Novo(Config{Repositorio: repo, Alvos: alvos, Inicio: time.Hour})
	c.Parar() // parar sem iniciar não trava
	c.Iniciar(context.Background())
	c.Iniciar(context.Background()) // segunda chamada não cria outro laço
	c.Acordar()
	c.Acordar() // aviso repetido não trava
	limite := time.Now().Add(5 * time.Second)
	for {
		repo.mu.Lock()
		n := len(repo.docs)
		repo.mu.Unlock()
		if n == 1 {
			break
		}
		if time.Now().After(limite) {
			t.Fatal("Acordar não fez a rodada")
		}
		time.Sleep(10 * time.Millisecond)
	}
	c.Parar()
	c.Parar()
}
