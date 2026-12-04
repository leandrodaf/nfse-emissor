package rtc

import "testing"

// Ato Conjunto RFB/CGIBS nº 7/2026: Simples em 01/01/2027, exceto os
// subitens 1.03, 1.05, 1.09 e 16.01 (01/03/2027).
func TestObrigatorioSimplesDesde(t *testing.T) {
	casos := map[string]string{
		"060101": "2027-01-01", // cabeleireiro
		"170101": "2027-01-01",
		"990501": "2027-01-01", // condomínio
		"010301": "2027-03-01",
		"010501": "2027-03-01",
		"010901": "2027-03-01",
		"160101": "2027-03-01",
		"010401": "2027-01-01", // 1.04 não está na lista de março
		"":       "2027-01-01",
	}
	for cod, quer := range casos {
		if got := ObrigatorioSimplesDesde(cod).Format("2006-01-02"); got != quer {
			t.Errorf("%q: %s, esperado %s", cod, got, quer)
		}
	}
	// A obrigação vale do primeiro instante do dia em Brasília.
	if ObrigatorioSimplesDesde("060101").After(dia("2027-01-01")) || !ObrigatorioSimplesDesde("060101").After(dia("2026-12-31")) {
		t.Error("data geral fora do dia 01/01/2027")
	}
}
