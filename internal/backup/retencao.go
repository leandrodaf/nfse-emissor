package backup

import (
	"sort"
	"time"
)

// Copia é um backup guardado num destino.
type Copia struct {
	Nome    string    `json:"nome"`
	Criado  time.Time `json:"criado"`
	Tamanho int64     `json:"tamanho"`
}

// ParaApagar aplica a retenção da spec: mantém a cópia mais recente de cada
// um dos últimos 30 dias com backup e, para sempre, a primeira cópia de cada
// mês. O resto pode ser apagado. A mais recente nunca é apagada.
func ParaApagar(copias []Copia, fuso *time.Location) []Copia {
	l := append([]Copia(nil), copias...)
	sort.Slice(l, func(i, j int) bool { return l[i].Criado.After(l[j].Criado) })
	manter := map[string]bool{}
	dias := map[string]bool{}
	for _, c := range l {
		d := c.Criado.In(fuso).Format("2006-01-02")
		if !dias[d] && len(dias) < 30 {
			dias[d] = true
			manter[c.Nome] = true
		}
	}
	// Primeira de cada mês (a mais antiga), varrendo do mais antigo.
	meses := map[string]bool{}
	for i := len(l) - 1; i >= 0; i-- {
		m := l[i].Criado.In(fuso).Format("2006-01")
		if !meses[m] {
			meses[m] = true
			manter[l[i].Nome] = true
		}
	}
	if len(l) > 0 {
		manter[l[0].Nome] = true
	}
	var apagar []Copia
	for _, c := range l {
		if !manter[c.Nome] {
			apagar = append(apagar, c)
		}
	}
	return apagar
}
