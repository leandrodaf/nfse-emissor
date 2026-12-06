package emissao

import (
	"strings"
	"testing"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/ambiente"
	"github.com/leandrodaf/nfse-emissor/internal/cert"
	"github.com/leandrodaf/nfse-emissor/internal/cert/certteste"
	"github.com/leandrodaf/nfse-emissor/internal/clientes"
	"github.com/leandrodaf/nfse-emissor/internal/dps"
	"github.com/leandrodaf/nfse-emissor/internal/notas"
)

// DPS incompleta não chega a ser assinada; XML de outro certificado não passa na conferência.
func TestPrepararRecusa(t *testing.T) {
	cad := certteste.Nova(t, certteste.Opcoes{})
	c, err := cert.Abrir(cad.PFX, certteste.Senha)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := Preparar(dps.DPS{}, c); err == nil {
		t.Fatal("DPS vazia não pode ser preparada")
	}
	outro := certteste.Nova(t, certteste.Opcoes{})
	c2, err := cert.Abrir(outro.PFX, certteste.Senha)
	if err != nil {
		t.Fatal(err)
	}
	if err := Conferir([]byte("<DPS/>"), ambiente.ProducaoRestrita, c2); err == nil {
		t.Fatal("XML sem assinatura não passa")
	}
}

// DPS assinada com um certificado não passa na conferência com outro.
func TestConferirRecusaOutroCertificado(t *testing.T) {
	abrir := func() *cert.Certificado {
		cad := certteste.Nova(t, certteste.Opcoes{})
		c, err := cert.Abrir(cad.PFX, certteste.Senha)
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	c1, c2 := abrir(), abrir()
	p := dps.Percentual(600)
	cli := clientes.Cliente{CNPJ: "11222333000181", RazaoSocial: "Studio", Municipio: "3513801", Regime: dps.MEEPP,
		Apuracao: dps.ApuracaoTudoPeloSN, PercentualTributosSN: &p, Serie: 3, Ambiente: ambiente.ProducaoRestrita}
	sv := clientes.Servico{CodigoTributacaoNacional: "060101", CodigoNBS: "126011100", Descricao: "Corte de cabelo"}
	agora := time.Now()
	n := notas.Nota{DataServico: notas.Dia(agora), Valor: 8500}
	_, xml, err := Preparar(DPS(Entrada{Cliente: cli, Servico: sv, Nota: n, Numero: 1, Agora: agora, VersaoAplicativo: "teste"}), c1)
	if err != nil {
		t.Fatal(err)
	}
	if err := Conferir(xml, ambiente.ProducaoRestrita, c1); err != nil {
		t.Fatalf("mesmo certificado: %v", err)
	}
	if err := Conferir(xml, ambiente.ProducaoRestrita, c2); err == nil || !strings.Contains(err.Error(), "outro certificado") {
		t.Fatalf("outro certificado: %v", err)
	}
}
