package ambiente

import (
	"strings"
	"testing"
)

func TestAmbientes(t *testing.T) {
	casos := []struct {
		a             Ambiente
		valido        bool
		tpAmb, codigo string
		rotuloContem  string
		sefin, adn    string
	}{
		{Producao, true, "1", "producao", "PRODUÇÃO", URLSefinProducao, URLADNProducao},
		{ProducaoRestrita, true, "2", "producao_restrita", "TESTES", URLSefinProducaoRestrita, URLADNProducaoRestrita},
		// Desconhecido nunca cai em produção: as URLs são as de testes.
		{0, false, "0", "desconhecido", "DESCONHECIDO", URLSefinProducaoRestrita, URLADNProducaoRestrita},
		{3, false, "3", "desconhecido", "DESCONHECIDO", URLSefinProducaoRestrita, URLADNProducaoRestrita},
	}
	for _, c := range casos {
		if c.a.Valido() != c.valido || c.a.TpAmb() != c.tpAmb || c.a.Codigo() != c.codigo || c.a.String() != c.codigo ||
			!strings.Contains(c.a.Rotulo(), c.rotuloContem) || c.a.URLSefin() != c.sefin || c.a.URLADN() != c.adn {
			t.Errorf("ambiente %d: %v %s %s %q %s %s", int(c.a), c.a.Valido(), c.a.TpAmb(), c.a.Codigo(), c.a.Rotulo(), c.a.URLSefin(), c.a.URLADN())
		}
	}
	if Padrao != ProducaoRestrita {
		t.Fatal("o padrão tem de ser testes (produção restrita)")
	}
	for _, u := range []string{URLSefinProducao, URLSefinProducaoRestrita, URLADNProducao, URLADNProducaoRestrita} {
		if !strings.HasPrefix(u, "https://") || !strings.HasSuffix(strings.Split(u, "/")[2], ".nfse.gov.br") {
			t.Errorf("URL oficial fora do domínio do governo: %s", u)
		}
	}
}

func TestPorCodigo(t *testing.T) {
	for _, a := range []Ambiente{Producao, ProducaoRestrita} {
		if got, err := PorCodigo(a.Codigo()); err != nil || got != a {
			t.Errorf("ida e volta de %s: %v %v", a.Codigo(), got, err)
		}
	}
	if got, err := PorCodigo("producao-restrita"); err != nil || got != ProducaoRestrita {
		t.Errorf("com hífen: %v %v", got, err)
	}
	for _, ruim := range []string{"", "PRODUCAO", "homologacao", "1"} {
		if _, err := PorCodigo(ruim); err == nil {
			t.Errorf("aceitou %q", ruim)
		}
	}
}

func TestLeiauteString(t *testing.T) {
	if LeiauteNT004.String() != "NT 004" || LeiauteNT009.String() != "NT 009" || Leiaute(0).String() != "leiaute desconhecido" {
		t.Fatal("nomes dos leiautes")
	}
}
