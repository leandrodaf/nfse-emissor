package sefin_test

import (
	"context"
	"errors"
	"testing"

	"github.com/leandrodaf/nfse-emissor/internal/ambiente"
	"github.com/leandrodaf/nfse-emissor/internal/cert"
	"github.com/leandrodaf/nfse-emissor/internal/cert/certteste"
	"github.com/leandrodaf/nfse-emissor/internal/sefin"
	"github.com/leandrodaf/nfse-emissor/internal/simulador"
)

func TestRegistrarEConsultarEvento(t *testing.T) {
	gov := simulador.Novo()
	t.Cleanup(gov.Fechar)
	cad := certteste.Nova(t, certteste.Opcoes{})
	c, _ := cert.Abrir(cad.PFX, certteste.Senha)
	cli, err := sefin.Novo(c.TLS(), gov.Opcoes(ambiente.ProducaoRestrita))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	id := "DPS351380121122233300018100001000000000000001"
	gov.MarcarEmitida(id)
	chave := simulador.ChaveDe(id)
	if len(chave) != 50 {
		t.Fatalf("chave do simulador: %q", chave)
	}

	if _, err := cli.ConsultarEvento(ctx, chave, "101101", 1); !errors.Is(err, sefin.ErrEventoNaoEncontrado) {
		t.Fatalf("antes de cancelar: %v", err)
	}
	ev, err := cli.RegistrarEvento(ctx, chave, []byte("<pedRegEvento/>"))
	if err != nil || len(ev.XML) == 0 {
		t.Fatalf("registrar: %+v %v", ev, err)
	}
	if x, err := cli.ConsultarEvento(ctx, chave, "101101", 1); err != nil || string(x) != "<pedRegEvento/>" {
		t.Fatalf("consultar: %q %v", x, err)
	}
	_, err = cli.RegistrarEvento(ctx, chave, []byte("<pedRegEvento/>"))
	var rej *sefin.Rejeicao
	if !errors.As(err, &rej) || !rej.Tem("E0830") {
		t.Fatalf("segundo cancelamento: %v", err)
	}
	gov.RoteiroEventos = []simulador.Comportamento{simulador.Falhar}
	outra := simulador.ChaveDe("DPS351380121122233300018100001000000000000002")
	gov.MarcarEmitida("DPS351380121122233300018100001000000000000002")
	if _, err := cli.RegistrarEvento(ctx, outra, []byte("<x/>")); !errors.As(err, new(*sefin.ErroServidor)) {
		t.Fatalf("503: %v", err)
	}
	if _, err := cli.RegistrarEvento(ctx, "CHAVE", []byte("<x/>")); err == nil {
		t.Fatal("chave inválida deveria ser recusada antes da rede")
	}
}
