// Package honorario calcula o honorário do escritório por cliente e mês
// (Tela 6 da spec): valor X por nota até Y notas, valor Z por nota a partir
// daí, mais mensalidade fixa, com valor mínimo no mês.
//
// Regras (spec, "Plano por cliente" e "Consistência e idempotência"):
//   - dinheiro sempre em centavos inteiros;
//   - o honorário é calculado contando as notas, nunca por um contador guardado;
//   - notas de teste (produção restrita) nunca contam;
//   - nota cancelada só conta se o plano disser que sim E o cancelamento foi
//     pedido pelo cliente; erro do escritório nunca conta;
//   - o mês do honorário é o da data de emissão no fuso de São Paulo;
//   - reajuste do plano não altera meses já fechados (vigência);
//   - cancelamento depois do fechamento vira ajuste no mês seguinte.
package honorario

import (
	"fmt"
	"slices"
	"time"
)

// Plano de honorário de um cliente, válido a partir de Vigencia ("AAAA-MM").
type Plano struct {
	Vigencia         string `json:"vigencia"`
	ValorAte         int64  `json:"valorAte"`   // X: centavos por nota até o limite
	Limite           int    `json:"limite"`     // Y: notas na primeira faixa
	ValorAcima       int64  `json:"valorAcima"` // Z: centavos por nota acima do limite
	Mensalidade      int64  `json:"mensalidade"`
	Minimo           int64  `json:"minimo"`
	CanceladasContam bool   `json:"canceladasContam"`
	// UsaPadrao (só no cliente): a partir desta vigência, segue o plano padrão do escritório.
	UsaPadrao bool `json:"usaPadrao,omitempty"`
	// DoPadrao: o plano aplicado veio do padrão do escritório (informativo).
	DoPadrao bool `json:"doPadrao,omitempty"`
}

// Validar devolve os erros por campo (nome do campo na tela).
func (p Plano) Validar() map[string]string {
	e := map[string]string{}
	if _, err := time.Parse("2006-01", p.Vigencia); err != nil {
		e["vigencia"] = "escolha o mês em que o plano começa a valer"
	}
	if p.UsaPadrao {
		if len(e) == 0 {
			return nil
		}
		return e
	}
	if p.ValorAte < 0 {
		e["valorAte"] = "o valor não pode ser negativo"
	}
	if p.ValorAcima < 0 {
		e["valorAcima"] = "o valor não pode ser negativo"
	}
	if p.Limite < 0 {
		e["limite"] = "o limite não pode ser negativo"
	}
	if p.Mensalidade < 0 {
		e["mensalidade"] = "o valor não pode ser negativo"
	}
	if p.Minimo < 0 {
		e["minimo"] = "o valor não pode ser negativo"
	}
	if p.ValorAte == 0 && p.ValorAcima == 0 && p.Mensalidade == 0 && p.Minimo == 0 {
		e["valorAte"] = "informe ao menos um valor (por nota, mensalidade ou mínimo)"
	}
	if len(e) == 0 {
		return nil
	}
	return e
}

// PlanoDoMes escolhe, entre os planos do cliente, o que vale no mês
// ("AAAA-MM"): o de vigência mais recente que já começou. nil = sem plano.
func PlanoDoMes(planos []Plano, mes string) *Plano {
	var melhor *Plano
	for i := range planos {
		p := &planos[i]
		if p.Vigencia <= mes && (melhor == nil || p.Vigencia > melhor.Vigencia) {
			melhor = p
		}
	}
	return melhor
}

// PlanoEfetivo resolve o plano que vale no mês para um cliente: o próprio
// (vigência mais recente que já começou) ou, se não houver ou se ele disser
// "usar o padrão", o plano padrão do escritório. nil = sem plano.
func PlanoEfetivo(doCliente, padrao []Plano, mes string) *Plano {
	if p := PlanoDoMes(doCliente, mes); p != nil && !p.UsaPadrao {
		c := *p
		return &c
	}
	if p := PlanoDoMes(padrao, mes); p != nil {
		c := *p
		c.DoPadrao = true
		return &c
	}
	return nil
}

// Origem de um cancelamento.
const (
	OrigemCliente    = "cliente"
	OrigemEscritorio = "escritorio"
)

// Nota emitida, com o que importa para contar.
type Nota struct {
	ID        int64     `json:"id"`
	Numero    int64     `json:"numero"`
	EmitidaEm time.Time `json:"emitidaEm"`
	Tomador   string    `json:"tomador"`
	Valor     int64     `json:"valor"`
	Producao  bool      `json:"producao"` // false = nota de teste
	Cancelada bool      `json:"cancelada"`
	// OrigemCancelamento: "cliente" ou "escritorio" (só se cancelada).
	OrigemCancelamento string `json:"origemCancelamento,omitempty"`
}

// Conta diz se a nota entra no honorário pelo plano.
func Conta(p Plano, n Nota) bool {
	if !n.Producao {
		return false
	}
	if !n.Cancelada {
		return true
	}
	return p.CanceladasContam && n.OrigemCancelamento == OrigemCliente
}

// Calculo do honorário de um mês.
type Calculo struct {
	Notas             int   `json:"notas"`
	Faixa1            int   `json:"faixa1"`
	Faixa2            int   `json:"faixa2"`
	ValorFaixa1       int64 `json:"valorFaixa1"`
	ValorFaixa2       int64 `json:"valorFaixa2"`
	Mensalidade       int64 `json:"mensalidade"`
	ComplementoMinimo int64 `json:"complementoMinimo"`
	// Ajustes de meses já fechados (negativo = crédito do cliente).
	Ajustes int64 `json:"ajustes"`
	Total   int64 `json:"total"`
}

// Calcular aplica o plano a uma quantidade de notas que contam.
func Calcular(p Plano, notas int, ajustes int64) Calculo {
	if notas < 0 {
		notas = 0
	}
	c := Calculo{Notas: notas, Faixa1: min(notas, p.Limite), Mensalidade: p.Mensalidade, Ajustes: ajustes}
	c.Faixa2 = notas - c.Faixa1
	c.ValorFaixa1 = int64(c.Faixa1) * p.ValorAte
	c.ValorFaixa2 = int64(c.Faixa2) * p.ValorAcima
	mes := c.ValorFaixa1 + c.ValorFaixa2 + c.Mensalidade
	if mes < p.Minimo {
		c.ComplementoMinimo = p.Minimo - mes
		mes = p.Minimo
	}
	c.Total = mes + ajustes
	return c
}

// Contar separa as notas do mês: as que contam, as que não contam e as de teste.
func Contar(p Plano, lista []Nota) (contam, naoContam, teste []Nota) {
	for _, n := range lista {
		switch {
		case !n.Producao:
			teste = append(teste, n)
		case Conta(p, n):
			contam = append(contam, n)
		default:
			naoContam = append(naoContam, n)
		}
	}
	return contam, naoContam, teste
}

// AjusteDeCancelamento é quanto um mês já fechado (com 'contadas' notas no
// fechamento e 'jaAjustadas' notas já devolvidas em ajustes anteriores)
// muda quando mais uma nota deixa de contar. Negativo = crédito.
func AjusteDeCancelamento(p Plano, contadas, jaAjustadas int) int64 {
	antes := Calcular(p, contadas-jaAjustadas, 0).Total
	depois := Calcular(p, contadas-jaAjustadas-1, 0).Total
	return depois - antes
}

// Faixa descreve onde o cliente está no mês, para o contador da Tela 2.
func Faixa(p Plano, notas int) string {
	switch {
	case p.Limite == 0:
		return fmt.Sprintf("%d %s no mês", notas, plural(notas, "nota", "notas"))
	case notas <= p.Limite:
		return fmt.Sprintf("%d de %d notas na faixa 1", notas, p.Limite)
	default:
		return fmt.Sprintf("Faixa 2: %d notas no mês (%d acima do limite de %d)", notas, notas-p.Limite, p.Limite)
	}
}

// MesDe é o mês do honorário de um horário de emissão ("AAAA-MM", fuso de São Paulo).
func MesDe(t time.Time, fuso *time.Location) string { return t.In(fuso).Format("2006-01") }

// IntervaloDoMes devolve início (incluso) e fim (excluso) do mês no fuso, em UTC.
func IntervaloDoMes(mes string, fuso *time.Location) (time.Time, time.Time, error) {
	ini, err := time.ParseInLocation("2006-01", mes, fuso)
	if err != nil {
		return time.Time{}, time.Time{}, fmt.Errorf("mês inválido %q (use AAAA-MM)", mes)
	}
	return ini.UTC(), ini.AddDate(0, 1, 0).UTC(), nil
}

// MesesAte lista os n meses que terminam em 'ate' (inclusive), do mais recente ao mais antigo.
func MesesAte(ate string, n int) []string {
	t, err := time.Parse("2006-01", ate)
	if err != nil {
		return nil
	}
	l := make([]string, 0, n)
	for i := range n {
		l = append(l, t.AddDate(0, -i, 0).Format("2006-01"))
	}
	return l
}

// Status do fechamento.
const (
	Pendente = "pendente"
	Cobrado  = "cobrado"
	Pago     = "pago"
)

// StatusValido diz se o texto é um status conhecido.
func StatusValido(s string) bool { return slices.Contains([]string{Pendente, Cobrado, Pago}, s) }

func plural(n int, um, varios string) string {
	if n == 1 {
		return um
	}
	return varios
}
