package evento

import (
	"strings"
	"testing"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/ambiente"
)

func TestTextoDoMotivo(t *testing.T) {
	casos := map[Motivo]string{
		ErroNaEmissao:      "Erro na emissão",
		ServicoNaoPrestado: "Serviço não prestado",
		Outros:             "Outros",
		Motivo("5"):        "Motivo desconhecido",
	}
	for m, quer := range casos {
		if m.Texto() != quer {
			t.Errorf("%q: %q", m, m.Texto())
		}
	}
	if Motivo("5").Valido() {
		t.Fatal("motivo 5 não existe")
	}
}

// Todos os problemas aparecem juntos na mensagem, e a justificativa tem os espaços limpos.
func TestValidacaoListaTudo(t *testing.T) {
	c := Cancelamento{Justificativa: "  curta   demais  "}
	err := c.Validar()
	ev, ok := err.(*ErroValidacao)
	if !ok || len(ev.Itens) != 5 {
		t.Fatalf("erro: %#v", err)
	}
	if !strings.HasPrefix(err.Error(), "pedido de cancelamento inválido: ") || !strings.Contains(err.Error(), "; ") {
		t.Fatalf("mensagem: %s", err)
	}
	if c.Justificativa != "curta demais" {
		t.Fatalf("justificativa: %q", c.Justificativa)
	}
	if _, err := PrepararCancelamento(c, nil); err == nil {
		t.Fatal("pedido inválido não é montado")
	}

	longa := Cancelamento{Ambiente: ambiente.ProducaoRestrita, CNPJAutor: "11222333000181", ChaveAcesso: chave,
		Motivo: Outros, Justificativa: strings.Repeat("a", JustificativaMaxima+1), Agora: time.Now()}
	if err := longa.Validar(); err == nil {
		t.Fatal("justificativa acima do limite")
	}
	longa.Justificativa = strings.Repeat("ã", JustificativaMaxima)
	if err := longa.Validar(); err != nil {
		t.Fatalf("255 caracteres acentuados cabem: %v", err)
	}
	if IDPedido(chave, TipoCancelamento) != "PRE"+chave+TipoCancelamento {
		t.Fatal("Id do pedido")
	}
}
