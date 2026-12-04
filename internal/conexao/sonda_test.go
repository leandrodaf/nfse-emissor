package conexao

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"
)

// A sonda TCP: basta um endereço atender; nenhum atendendo é erro.
func TestSondarTCP(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			c.Close()
		}
	}()
	ctx, cancelar := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelar()
	if err := SondarTCP("127.0.0.1:1", l.Addr().String())(ctx); err != nil {
		t.Fatalf("um atende: %v", err)
	}
	if err := SondarTCP("127.0.0.1:1")(ctx); err == nil {
		t.Fatal("porta fechada deveria falhar")
	}
}

// Desde muda só quando o estado muda; os padrões do monitor valem.
func TestDesdeEPadroes(t *testing.T) {
	falha := errors.New("sem rede")
	var resposta error
	m := Novo(Opcoes{Sondar: func(context.Context) error { return resposta }})
	if m.normal != time.Minute || m.semRede != 10*time.Second || !m.Online() {
		t.Fatalf("padrões: %v %v %v", m.normal, m.semRede, m.Online())
	}
	inicio := m.Desde()
	time.Sleep(5 * time.Millisecond)
	m.Funcionou() // já estava online: não muda
	if !m.Desde().Equal(inicio) {
		t.Fatal("sem mudança de estado, Desde não muda")
	}
	resposta = falha
	if m.Sondar(context.Background()) || m.Online() || !m.Desde().After(inicio) {
		t.Fatal("caiu: offline e Desde atualizado")
	}
}
