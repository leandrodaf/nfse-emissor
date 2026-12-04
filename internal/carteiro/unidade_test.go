package carteiro

import (
	"errors"
	"fmt"
	"net/textproto"
	"testing"
	"time"
)

func TestPermanente(t *testing.T) {
	casos := []struct {
		err  error
		quer bool
	}{
		{ErrPermanente, true},
		{fmt.Errorf("conta: %w", ErrPermanente), true},
		{&textproto.Error{Code: 550, Msg: "caixa não existe"}, true},
		{fmt.Errorf("smtp: %w", &textproto.Error{Code: 535, Msg: "senha"}), true},
		{&textproto.Error{Code: 451, Msg: "tente mais tarde"}, false},
		{errors.New("tempo esgotado"), false},
	}
	for _, c := range casos {
		if permanente(c.err) != c.quer {
			t.Errorf("permanente(%v) = %v", c.err, !c.quer)
		}
	}
}

func TestNovoPreencheOPadrao(t *testing.T) {
	c := Novo(Config{})
	if c.cfg.Agora == nil || c.cfg.Notificar == nil || c.cfg.Ocioso != 30*time.Second || len(c.cfg.Esperas) != len(EsperasPadrao) {
		t.Fatalf("padrões: %+v", c.cfg)
	}
	c.cfg.Notificar(Evento{}) // não faz nada, mas não pode quebrar
	c.Acordar()
	c.Acordar() // o segundo aviso não trava (canal de um lugar)
	c.Parar()   // parar sem iniciar não trava
}
