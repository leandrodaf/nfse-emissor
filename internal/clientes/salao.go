package clientes

import (
	"strings"

	"github.com/leandrodaf/nfse-emissor/internal/documento"
	"github.com/leandrodaf/nfse-emissor/internal/dps"
)

// Profissional-parceiro do salão (Lei 13.352/2016).
type Profissional struct {
	ID        int64
	ClienteID int64
	Nome      string
	CNPJ      string
	// Cota: % do valor que é do profissional, em centésimos (60,00% = 6000).
	Cota dps.Percentual
}

// Normalizar confere o cadastro do profissional.
func (p *Profissional) Normalizar() ErrosCampo {
	erros := ErrosCampo{}
	p.Nome = strings.Join(strings.Fields(p.Nome), " ")
	if p.Nome == "" {
		erros["nome"] = "informe o nome do profissional"
	}
	if cnpj, err := documento.NormalizarCNPJ(p.CNPJ); err != nil {
		erros["cnpj"] = err.Error()
	} else {
		p.CNPJ = cnpj
	}
	if p.Cota < 1 || p.Cota > 9999 {
		erros["cota"] = "a cota do profissional vai de 0,01% a 99,99%"
	}
	if len(erros) == 0 {
		return nil
	}
	return erros
}

// DividirCotas reparte o valor: o profissional fica com a cota dele, arredondada
// para baixo no centavo; a sobra fica com o salão, e a soma sempre fecha.
func DividirCotas(valor dps.Centavos, cota dps.Percentual) (profissional, salao dps.Centavos) {
	profissional = dps.Centavos(int64(valor) * int64(cota) / 10000)
	return profissional, valor - profissional
}
