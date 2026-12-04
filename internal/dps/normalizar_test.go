package dps

import (
	"strings"
	"testing"
	"time"
)

// Campos de cabeçalho inválidos aparecem todos na mesma mensagem.
func TestNormalizarCabecalho(t *testing.T) {
	d := dpsMEI()
	d.Competencia = time.Time{}
	d.MunicipioEmissor = "35138A1"
	d.Prestador.IM = strings.Repeat("9", 16)
	d.Prestador.Apuracao = ApuracaoTudoPeloSN
	_, err := Montar(d)
	if err == nil {
		t.Fatal("DPS inválida montada")
	}
	for _, trecho := range []string{"competência não informada", "município emissor", "inscrição municipal", "E0162"} {
		if !strings.Contains(err.Error(), trecho) {
			t.Errorf("faltou %q em: %s", trecho, err)
		}
	}

	d = dpsMEI()
	d.Emissao = time.Time{}
	if _, err := Montar(d); err == nil || !strings.Contains(err.Error(), "data e hora de emissão") {
		t.Fatalf("emissão zerada: %v", err)
	}
	if soDigitos("123456", 7) || soDigitos("12345a7", 7) || !soDigitos("3513801", 7) {
		t.Fatal("soDigitos")
	}
}
