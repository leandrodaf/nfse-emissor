package emissao

import (
	"testing"

	"github.com/leandrodaf/nfse-emissor/internal/ambiente"
	"github.com/leandrodaf/nfse-emissor/internal/cert"
	"github.com/leandrodaf/nfse-emissor/internal/cert/certteste"
	"github.com/leandrodaf/nfse-emissor/internal/dps"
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
