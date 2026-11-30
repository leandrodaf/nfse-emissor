package aplicacao

import (
	"errors"
	"strings"
	"testing"
)

type digitalFalsa struct {
	tem     bool
	aceita  bool
	pedidos []string
}

func (d *digitalFalsa) Disponivel() bool { return d.tem }
func (d *digitalFalsa) Autenticar(motivo string) error {
	d.pedidos = append(d.pedidos, motivo)
	if !d.aceita {
		return errors.New("a digital não foi confirmada")
	}
	return nil
}

func TestTouchID(t *testing.T) {
	d := &digitalFalsa{tem: true, aceita: true}
	c := novoCenarioEmissao(t, func(cfg *Config) { cfg.Biometria = d })
	t.Cleanup(func() { c.app.cfg.Cofre.ApagarSenhaBiometria() })

	if e := c.app.Estado(); !e.TouchIDDisponivel || e.TouchID {
		t.Fatalf("disponível e ainda desligado: %+v", e)
	}
	if r := c.app.AtivarTouchID("senha errada!!"); r.OK || r.Erros["senha"] == "" {
		t.Fatalf("senha errada: %+v", r)
	}
	if r := c.app.AtivarTouchID("senha mestra boa"); !r.OK {
		t.Fatalf("ligar: %+v", r)
	}
	if !strings.Contains(d.pedidos[0], "ligar o destravar com Touch ID") {
		t.Fatalf("motivo: %v", d.pedidos)
	}

	// Bloqueado: destrava com a digital.
	c.app.Bloquear()
	if e := c.app.Estado(); e.CofreAberto || !e.TouchID {
		t.Fatalf("bloqueado com Touch ID: %+v", e)
	}
	d.aceita = false
	if r := c.app.DestravarComTouchID(); r.OK {
		t.Fatal("digital recusada não abre")
	}
	d.aceita = true
	if r := c.app.DestravarComTouchID(); !r.OK || !c.app.Estado().CofreAberto {
		t.Fatalf("destravar: %+v", r)
	}

	// Trocar a senha mestra atualiza a senha guardada.
	if r := c.app.TrocarSenhaMestra("senha mestra boa", "outra senha mestra", "outra senha mestra"); !r.OK {
		t.Fatal(r)
	}
	c.app.Bloquear()
	if r := c.app.DestravarComTouchID(); !r.OK {
		t.Fatalf("depois de trocar a senha: %+v", r)
	}

	if r := c.app.DesativarTouchID(); !r.OK {
		t.Fatal(r)
	}
	if e := c.app.Estado(); e.TouchID {
		t.Fatal("desligado")
	}
	if r := c.app.DestravarComTouchID(); r.OK {
		t.Fatal("desligado não destrava")
	}
}

func TestSemTouchID(t *testing.T) {
	c := novoCenarioEmissao(t, func(cfg *Config) { cfg.Biometria = &digitalFalsa{} })
	if e := c.app.Estado(); e.TouchIDDisponivel {
		t.Fatal("sem Touch ID")
	}
	if r := c.app.AtivarTouchID("senha mestra boa"); r.OK {
		t.Fatal("não liga sem Touch ID")
	}
}
