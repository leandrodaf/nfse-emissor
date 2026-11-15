package evento

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/ambiente"
	"github.com/leandrodaf/nfse-emissor/internal/cert"
	"github.com/leandrodaf/nfse-emissor/internal/cert/certteste"
	"github.com/leandrodaf/nfse-emissor/internal/xmlsig"
)

const chave = "35138012211222333000181000000000000126110123456789"

func certificado(t *testing.T) *cert.Certificado {
	t.Helper()
	cad := certteste.Nova(t, certteste.Opcoes{})
	c, err := cert.Abrir(cad.PFX, certteste.Senha)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestPrepararCancelamentoNosDoisAmbientes(t *testing.T) {
	c := certificado(t)
	for _, amb := range []ambiente.Ambiente{ambiente.ProducaoRestrita, ambiente.Producao} {
		m, err := PrepararCancelamento(Cancelamento{
			Ambiente: amb, CNPJAutor: "11222333000181", ChaveAcesso: chave, Motivo: ErroNaEmissao,
			Justificativa: "  Valor   digitado errado na emissão ", Agora: time.Now(), VersaoAplic: "teste",
		}, c)
		if err != nil {
			t.Fatalf("%s: %v", amb, err)
		}
		if m.ID != "PRE"+chave+"101101" || len(m.ID) != 59 {
			t.Fatalf("Id: %s", m.ID)
		}
		x := string(m.XML)
		for _, trecho := range []string{`<pedRegEvento xmlns="http://www.sped.fazenda.gov.br/nfse" versao="1.01">`,
			"<CNPJAutor>11222333000181</CNPJAutor>", "<chNFSe>" + chave + "</chNFSe>",
			"<e101101><xDesc>Cancelamento de NFS-e</xDesc><cMotivo>1</cMotivo><xMotivo>Valor digitado errado na emissão</xMotivo></e101101>",
			"</infPedReg><Signature"} {
			if !strings.Contains(x, trecho) {
				t.Errorf("%s: pedido sem %s\n%s", amb, trecho, x)
			}
		}
		if _, err := xmlsig.Verificar(m.XML); err != nil {
			t.Fatal(err)
		}
	}
}

func TestCancelamentoInvalido(t *testing.T) {
	_, err := PrepararCancelamento(Cancelamento{Ambiente: ambiente.ProducaoRestrita, CNPJAutor: "1", ChaveAcesso: "CHAVE",
		Motivo: "7", Justificativa: "curta", Agora: time.Now()}, certificado(t))
	var ev *ErroValidacao
	if !errors.As(err, &ev) || len(ev.Itens) != 4 {
		t.Fatalf("esperava 4 problemas: %v", err)
	}
	if Motivo("2").Texto() != "Serviço não prestado" || Outros.Texto() != "Outros" {
		t.Fatal("textos dos motivos")
	}
}
