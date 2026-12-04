package fila

import (
	"strings"
	"testing"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/dps"
	"github.com/leandrodaf/nfse-emissor/internal/notas"
	"github.com/leandrodaf/nfse-emissor/internal/store"
)

func TestDuracao(t *testing.T) {
	for d, s := range map[time.Duration]string{5 * time.Minute: "5 min", 90 * time.Second: "1 min", 30 * time.Second: "30 s", 20 * time.Millisecond: "20ms"} {
		if got := duracao(d); got != s {
			t.Errorf("%v = %q", d, got)
		}
	}
}

func TestTemExplicacao(t *testing.T) {
	if !TemExplicacao("E0206") || TemExplicacao("E9999") || TemExplicacao("") {
		t.Fatal("catálogo de explicações")
	}
}

// diferencaDaNFSe: a mesma nota não acusa nada; cada campo diferente aparece; XML ilegível não acusa.
func TestDiferencaDaNFSe(t *testing.T) {
	const id = "DPS351380121122233300018100001000000000000012"
	nfse := func(idDPS, valor, dCompet, toma string) []byte {
		return []byte(`<NFSe xmlns="http://www.sped.fazenda.gov.br/nfse"><infNFSe Id="NFS1"><DPS><infDPS Id="` + idDPS + `">` +
			`<tpAmb>2</tpAmb><serie>1</serie><nDPS>12</nDPS><dCompet>` + dCompet + `</dCompet><cLocEmi>3513801</cLocEmi>` +
			`<prest><CNPJ>11222333000181</CNPJ></prest>` + toma +
			`<valores><vServPrest><vServ>` + valor + `</vServ></vServPrest></valores></infDPS></DPS></infNFSe></NFSe>`)
	}
	dia := time.Date(2026, 11, 3, 0, 0, 0, 0, dps.FusoBrasilia)
	n := store.NotaComDPS{Nota: notas.Nota{Valor: 8500, DataServico: dia, TomadorDoc: "52998224725"}}
	reg := &store.Registro{ID: id}
	toma := "<toma><CPF>52998224725</CPF></toma>"
	if d := diferencaDaNFSe(n, reg, nfse(id, "85.00", "2026-11-03", toma)); d != "" {
		t.Fatalf("mesma nota: %q", d)
	}
	d := diferencaDaNFSe(n, reg, nfse("DPS351380121122233300018100001000000000000099", "10.00", "2026-11-04", ""))
	for _, trecho := range []string{"outra DPS", "valor R$ 10,00 em vez de R$ 85,00", "data 04/11/2026 em vez de 03/11/2026", "tomador — em vez de 52998224725"} {
		if !strings.Contains(d, trecho) {
			t.Errorf("sem %q em %q", trecho, d)
		}
	}
	if d := diferencaDaNFSe(n, reg, []byte("<lixo/>")); d != "" {
		t.Fatalf("ilegível não acusa: %q", d)
	}
}
