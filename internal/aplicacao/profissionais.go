package aplicacao

import (
	"errors"
	"github.com/leandrodaf/nfse-emissor/internal/acesso"

	"github.com/leandrodaf/nfse-emissor/internal/clientes"
	"github.com/leandrodaf/nfse-emissor/internal/dps"
	"github.com/leandrodaf/nfse-emissor/internal/formato"
	"github.com/leandrodaf/nfse-emissor/internal/store"
)

// ProfissionalForm: um profissional-parceiro na aba Tributação.
type ProfissionalForm struct {
	ID   int64  `json:"id"`
	Nome string `json:"nome"`
	CNPJ string `json:"cnpj"`
	Cota string `json:"cota"` // % do profissional ("60,00")
}

// ProfissionaisDoCliente lista os profissionais do salão-parceiro.
func (a *App) ProfissionaisDoCliente(clienteID int64) ([]ProfissionalForm, error) {
	if err := a.pronto(); err != nil {
		return nil, err
	}
	l, err := a.banco.Profissionais(a.ctx, clienteID)
	if err != nil {
		return nil, err
	}
	out := make([]ProfissionalForm, 0, len(l))
	for _, p := range l {
		out = append(out, ProfissionalForm{ID: p.ID, Nome: p.Nome, CNPJ: formato.CNPJ(p.CNPJ), Cota: formato.Decimal(int64(p.Cota))})
	}
	return out, nil
}

// SalvarProfissional inclui ou altera um profissional do salão.
func (a *App) SalvarProfissional(clienteID int64, f ProfissionalForm) ResultadoSalvar {
	if err := a.exigir(acesso.Clientes); err != nil {
		return ResultadoSalvar{Resultado: falha(err)}
	}
	if err := a.pronto(); err != nil {
		return ResultadoSalvar{Resultado: falha(err)}
	}
	p := &clientes.Profissional{ID: f.ID, ClienteID: clienteID, Nome: f.Nome, CNPJ: f.CNPJ}
	erros := map[string]string{}
	if n, err := formato.LerCentesimos(f.Cota); err != nil {
		erros["cota"] = "a cota do profissional em %, ex.: 60,00"
	} else {
		p.Cota = dps.Percentual(n)
	}
	if e := p.Normalizar(); e != nil {
		for k, v := range e {
			if _, ja := erros[k]; !ja {
				erros[k] = v
			}
		}
	}
	if len(erros) > 0 {
		return ResultadoSalvar{Resultado: errosCampo(erros)}
	}
	if err := a.banco.SalvarProfissional(a.ctx, p); err != nil {
		if errors.Is(err, store.ErrProfissionalDuplicado) {
			return ResultadoSalvar{Resultado: errosCampo(map[string]string{"cnpj": err.Error()})}
		}
		return ResultadoSalvar{Resultado: falha(err)}
	}
	return ResultadoSalvar{Resultado: Resultado{OK: true}, ID: p.ID}
}

// RemoverProfissional tira o profissional do cadastro do salão.
func (a *App) RemoverProfissional(clienteID, id int64) Resultado {
	if err := a.exigir(acesso.Clientes); err != nil {
		return falha(err)
	}
	if err := a.pronto(); err != nil {
		return falha(err)
	}
	if err := a.banco.RemoverProfissional(a.ctx, clienteID, id); err != nil {
		return falha(err)
	}
	return Resultado{OK: true}
}
