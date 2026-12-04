package aplicacao

import (
	"context"
	"strings"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/atualizacao"
	"github.com/leandrodaf/nfse-emissor/internal/dps"
)

const (
	cfgAtualizacaoDia  = "atualizacao_verificada" // dia da última consulta (AAAA-MM-DD)
	cfgAtualizacaoNova = "atualizacao_nova"       // "versão|url" da última release vista
)

// InfoAtualizacao para Configurações → Sobre e para o aviso do dia.
type InfoAtualizacao struct {
	Atual string `json:"atual"`
	Nova  string `json:"nova,omitempty"` // vazio = está em dia (ou não deu para saber)
	URL   string `json:"url,omitempty"`
}

// verificarAtualizacao consulta a última release no máximo uma vez por dia
// (o resultado fica gravado) e diz se há versão mais nova que a instalada.
func (a *App) verificarAtualizacao(ctx context.Context) InfoAtualizacao {
	info := InfoAtualizacao{Atual: a.cfg.Versao}
	if a.cfg.UltimaVersao == nil {
		return info
	}
	hoje := a.cfg.Agora().In(dps.FusoBrasilia).Format("2006-01-02")
	if dia, _ := a.banco.Configuracao(ctx, cfgAtualizacaoDia); dia != hoje {
		c, cancelar := context.WithTimeout(ctx, 20*time.Second)
		r, err := a.cfg.UltimaVersao(c)
		cancelar()
		if err == nil {
			_ = a.banco.DefinirConfiguracao(ctx, cfgAtualizacaoNova, r.Versao+"|"+r.URL)
			_ = a.banco.DefinirConfiguracao(ctx, cfgAtualizacaoDia, hoje)
		}
	}
	gravado, _ := a.banco.Configuracao(ctx, cfgAtualizacaoNova)
	versao, url, _ := strings.Cut(gravado, "|")
	if atualizacao.MaisNova(versao, a.cfg.Versao) {
		info.Nova, info.URL = versao, url
	}
	return info
}
