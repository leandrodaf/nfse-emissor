package aplicacao

import (
	"fmt"

	"github.com/leandrodaf/nfse-emissor/internal/clientes"
	"github.com/leandrodaf/nfse-emissor/internal/dps"
	"github.com/leandrodaf/nfse-emissor/internal/formato"
	"github.com/leandrodaf/nfse-emissor/internal/honorario"
)

const cfgAvisosDoDia = "avisos_do_dia"

// AvisoDoDia é um lembrete mostrado ao abrir o app (uma vez por dia).
type AvisoDoDia struct {
	ClienteID int64  `json:"clienteId"`
	Texto     string `json:"texto"`
	Grave     bool   `json:"grave"` // vencido: a nota não sai
	// Tela que o botão abre: "cliente" (cadastro do ClienteID), "honorarios",
	// "configuracoes" ou "atualizacao" (URL, a página da versão nova).
	Tela string `json:"tela"`
	URL  string `json:"url,omitempty"`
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
		if err != nil || info == nil || info.Procuracao {
			continue // o do escritório tem aviso próprio (abaixo)
		}
		switch clientes.Situacao(info, c.CNPJ, agora) {
		case clientes.CertificadoVenceEmBreve:
			dias := int(info.ValidoAte.Sub(agora).Hours() / 24)
			avisos = append(avisos, AvisoDoDia{ClienteID: c.ID, Tela: "cliente", Texto: fmt.Sprintf("O certificado de %s vence em %d dias (%s). Peça o novo ao cliente.",
				c.RazaoSocial, dias, formato.Data(info.ValidoAte))})
		case clientes.CertificadoVencido:
			avisos = append(avisos, AvisoDoDia{ClienteID: c.ID, Tela: "cliente", Grave: true, Texto: fmt.Sprintf("O certificado de %s venceu em %s: as notas dele não saem até trocar.",
				c.RazaoSocial, formato.Data(info.ValidoAte))})
		}
	}
	// Notas recorrentes vencidas e não geradas (ou geradas sozinhas, sem emitir).
	avisos = append(avisos, a.avisosRecorrentes(ctx, lista)...)
	avisos = append(avisos, a.avisoCertificadoEscritorio(ctx, agora)...)
	// Lembrete de fechamento (spec: "dia 1"): mês passado ainda aberto para
	// clientes com plano. Avisa todo dia até ela fechar.
	anterior := honorario.MesesAte(a.mesAtual(), 2)[1]
	if abertos, err := a.clientesAbertos(ctx, lista, anterior); err == nil && abertos > 0 {
		avisos = append(avisos, AvisoDoDia{Tela: "honorarios", Texto: fmt.Sprintf("%s ainda não foi fechado (%s). Feche o mês em Honorários.",
			primeiraMaiuscula(rotuloMes(anterior)), plural(abertos, "cliente", "clientes"))})
	}
	// Versão nova do app (Configurações → Atualizações: "aviso quando sair versão nova").
	if at := a.verificarAtualizacao(ctx); at.Nova != "" {
		avisos = append(avisos, AvisoDoDia{Tela: "atualizacao", URL: at.URL,
			Texto: fmt.Sprintf("Saiu o %s %s (você usa a %s). Baixe e instale por cima: seus dados continuam.", NomeApp, at.Nova, at.Atual)})
	}
	if err := a.banco.DefinirConfiguracao(ctx, cfgAvisosDoDia, hoje); err != nil {
		return nil, err
	}
	return avisos, nil
}
