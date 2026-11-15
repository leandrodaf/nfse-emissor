package conexao

import (
	"context"
	"errors"
	"fmt"
	"net"
	"sync/atomic"
	"testing"
	"time"
)

func TestMonitor(t *testing.T) {
	var rede atomic.Bool
	rede.Store(true)
	mudancas := make(chan bool, 10)
	m := Novo(Opcoes{
		Sondar: func(context.Context) error {
			if rede.Load() {
				return nil
			}
			return errors.New("sem rota")
		},
		AoMudar: func(o bool) { mudancas <- o },
		Normal:  20 * time.Millisecond, SemRede: 10 * time.Millisecond,
	})
	m.Iniciar(context.Background())
	defer m.Parar()
	if !m.Online() {
		t.Fatal("começa com internet")
	}
	rede.Store(false)
	if o := <-mudancas; o {
		t.Fatal("deveria perceber a queda")
	}
	if m.Online() {
		t.Fatal("offline")
	}
	rede.Store(true)
	if o := <-mudancas; !o {
		t.Fatal("deveria perceber a volta")
	}

	// Sinal passivo: erro de rede confere na hora; erro do servidor não.
	rede.Store(false)
	erroRede := &net.OpError{Op: "dial", Net: "tcp", Err: errors.New("connection refused")}
	if !m.SemInternet(context.Background(), fmt.Errorf("enviar: %w", erroRede)) {
		t.Fatal("erro de rede com a sonda falhando = sem internet")
	}
	if m.SemInternet(context.Background(), errors.New("HTTP 500")) {
		t.Fatal("erro do servidor não é falta de internet")
	}
	rede.Store(true)
	m.Funcionou()
	if !m.Online() {
		t.Fatal("chamada que funcionou = com internet")
	}
}

func TestErroDeRede(t *testing.T) {
	if !ErroDeRede(&net.DNSError{Err: "no such host", Name: "x"}) || !ErroDeRede(context.DeadlineExceeded) {
		t.Fatal("DNS e tempo esgotado são de rede")
	}
	if ErroDeRede(errors.New("E0014 DPS duplicada")) || ErroDeRede(nil) {
		t.Fatal("rejeição não é de rede")
	}
}
