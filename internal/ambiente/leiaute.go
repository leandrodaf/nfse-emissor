package ambiente

import "time"

// Leiaute da DPS que a Sefin Nacional aceita. Muda por ambiente e por data:
// o governo implanta cada nota técnica primeiro na produção restrita e só
// depois, numa data publicada no portal gov.br/nfse, na produção.
type Leiaute int

const (
	// LeiauteNT004 é o da NT 004 v2.0 + NT 007, esquemas
	// NFSe-ESQUEMAS_XSD-v1.01-20260209 ("Documentação atual"): sem finNFSe em
	// infDPS, cNBS depois de xDescServ e o grupo IBSCBS com finNFSe, indDest e
	// CST/cClassTrib dentro de valores/trib/gIBSCBS.
	LeiauteNT004 Leiaute = iota + 1
	// LeiauteNT009 é o das releases 1 e 2 da NT 009 (SE/CGNFS-e), esquemas
	// PRODREST-v1.01-20261124: finNFSe e indDest em infDPS (itens 2.2 e
	// 2.11), cNBS antes de xDescServ e CST/cClassTrib direto em
	// IBSCBS/valores/trib (item 2.16).
	LeiauteNT009
)

// NT009NaProducao é a entrada em produção das releases 1, 2 e 3 da NT 009,
// conforme o cronograma da SE/CGNFS-e (notícia "disponibilizado no ambiente de
// testes o Release 2 das evoluções da Nota Técnica 009", gov.br/nfse). A hora
// da implantação não foi publicada: vale o início do dia em Brasília.
var NT009NaProducao = time.Date(2026, 12, 7, 0, 0, 0, 0, time.FixedZone("BRT", -3*60*60))

// Leiaute devolve o leiaute aceito pela Sefin do ambiente no instante t (a
// hora da emissão). A produção restrita já roda a NT 009; a produção passa a
// rodá-la em NT009NaProducao.
func (a Ambiente) Leiaute(t time.Time) Leiaute {
	if a == Producao && t.Before(NT009NaProducao) {
		return LeiauteNT004
	}
	return LeiauteNT009
}

func (l Leiaute) String() string {
	switch l {
	case LeiauteNT004:
		return "NT 004"
	case LeiauteNT009:
		return "NT 009"
	default:
		return "leiaute desconhecido"
	}
}
