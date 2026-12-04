package aplicacao

import (
	"fmt"

	"github.com/leandrodaf/nfse-emissor/internal/clientes"
	"github.com/leandrodaf/nfse-emissor/internal/dps"
	"github.com/leandrodaf/nfse-emissor/internal/formato"
)

const cfgAvisosDoDia = "avisos_do_dia"

// AvisoDoDia é um lembrete mostrado ao abrir o app (uma vez por dia).
type AvisoDoDia struct {
	ClienteID int64  `json:"clienteId"`
	Texto     string `json:"texto"`
	Grave     bool   `json:"grave"` // vencido: a nota não sai
}

// AvisosDoDia: certificados perto de vencer ou vencidos (spec: "ao abrir o app
// e uma vez por dia"). A tela chama ao abrir e de hora em hora; o backend só
// devolve na primeira chamada de cada dia.
func (a *App) AvisosDoDia() ([]AvisoDoDia, error) {
	if err := a.pronto(); err != nil {
		return nil, err
	}
	ctx := a.ctx
	agora := a.cfg.Agora()
	hoje := agora.In(dps.FusoBrasilia).Format("2006-01-02")
	if ultimo, err := a.banco.Configuracao(ctx, cfgAvisosDoDia); err != nil || ultimo == hoje {
		return []AvisoDoDia{}, err
	}
	lista, err := a.banco.ListarClientes(ctx)
	if err != nil {
		return nil, err
	}
	avisos := []AvisoDoDia{}
	for _, c := range lista {
		info, err := a.certificadoInfo(ctx, c.ID)
		if err != nil || info == nil {
			continue
		}
		switch clientes.Situacao(info, c.CNPJ, agora) {
		case clientes.CertificadoVenceEmBreve:
			dias := int(info.ValidoAte.Sub(agora).Hours() / 24)
			avisos = append(avisos, AvisoDoDia{ClienteID: c.ID, Texto: fmt.Sprintf("O certificado de %s vence em %d dias (%s). Peça o novo ao cliente.",
				c.RazaoSocial, dias, formato.Data(info.ValidoAte))})
		case clientes.CertificadoVencido:
			avisos = append(avisos, AvisoDoDia{ClienteID: c.ID, Grave: true, Texto: fmt.Sprintf("O certificado de %s venceu em %s: as notas dele não saem até trocar.",
				c.RazaoSocial, formato.Data(info.ValidoAte))})
		}
	}
	if err := a.banco.DefinirConfiguracao(ctx, cfgAvisosDoDia, hoje); err != nil {
		return nil, err
	}
	return avisos, nil
}
