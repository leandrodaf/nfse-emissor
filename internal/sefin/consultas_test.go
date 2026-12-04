package sefin_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/leandrodaf/nfse-emissor/internal/sefin"
)

const (
	chaveComXML = "35138012211222333000181000000000000126110000000017"
	chaveSemXML = "35138012211222333000181000000000000226110000000018"
)

// GET /nfse/{chave}: o XML descompactado; sem XML é erro; não achou é ErrDPSNaoEncontrada.
func TestConsultarNFSe(t *testing.T) {
	_, cli := novoAmbiente(t)
	ctx := context.Background()
	x, err := cli.ConsultarNFSe(ctx, chaveComXML)
	if err != nil || string(x) != "<NFSe>ok</NFSe>" {
		t.Fatalf("com XML: %q %v", x, err)
	}
	if _, err := cli.ConsultarNFSe(ctx, chaveSemXML); err == nil || !strings.Contains(err.Error(), "sem o XML") {
		t.Fatalf("resposta sem XML: %v", err)
	}
	if _, err := cli.ConsultarNFSe(ctx, "35138012211222333000181000000000000926110000000099"); !errors.Is(err, sefin.ErrDPSNaoEncontrada) {
		t.Fatalf("não encontrada: %v", err)
	}
	if _, err := cli.ConsultarNFSe(ctx, "chave-errada"); err == nil {
		t.Fatal("chave inválida é recusada antes da rede")
	}
}

// GET /dps/{id} de DPS que não virou nota: ErrDPSNaoEncontrada; Id inválido nem vai à rede.
func TestConsultarDPSNaoEncontrada(t *testing.T) {
	_, cli := novoAmbiente(t)
	if _, err := cli.ConsultarDPS(context.Background(), idDPS); !errors.Is(err, sefin.ErrDPSNaoEncontrada) {
		t.Fatalf("não encontrada: %v", err)
	}
	if _, err := cli.ConsultarDPS(context.Background(), "DPS123"); err == nil {
		t.Fatal("Id inválido")
	}
}

func TestTextosDoConvenioEErros(t *testing.T) {
	if sefin.SimNao(1).String() != "sim" || sefin.SimNao(0).String() != "não" || sefin.SimNao(9).String() != "indefinido" {
		t.Error("SimNao")
	}
	for tipo, txt := range map[int]string{1: "pleno", 2: "simplificado", 0: "não informado", 7: "não informado"} {
		if got := (sefin.Convenio{TipoConvenio: tipo}).TipoConvenioTexto(); got != txt {
			t.Errorf("convênio %d: %q", tipo, got)
		}
	}
	e := &sefin.ErroServidor{Status: 503, Corpo: "indisponível"}
	if e.Error() != "erro no servidor da Sefin Nacional (HTTP 503): indisponível" {
		t.Errorf("ErroServidor: %s", e.Error())
	}
}
