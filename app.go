package main

import (
	"context"

	"github.com/leandrodaf/nfse-emissor/internal/ambiente"
)

// Versao do aplicativo; também vai no campo verAplic da DPS.
const Versao = "0.1.0"

// App é a ponte entre o frontend (React) e o backend em Go.
//
// Regra: o frontend só mostra o que recebe daqui. Toda decisão de negócio
// (validação, regime, ambiente, numeração) fica no Go.
type App struct {
	ctx context.Context
}

// InfoAmbiente é o que a tela precisa para desenhar a faixa de ambiente.
type InfoAmbiente struct {
	Codigo   string `json:"codigo"`
	Rotulo   string `json:"rotulo"`
	Producao bool   `json:"producao"`
}

// NewApp cria a estrutura do app.
func NewApp() *App {
	return &App{}
}

// startup é chamado pelo Wails quando o app abre.
func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
}

// Versao devolve a versão do aplicativo.
func (a *App) Versao() string {
	return Versao
}

// Ambiente devolve o ambiente de emissão ativo (por enquanto, sempre o padrão).
func (a *App) Ambiente() InfoAmbiente {
	amb := ambiente.Padrao
	return InfoAmbiente{Codigo: amb.Codigo(), Rotulo: amb.Rotulo(), Producao: amb == ambiente.Producao}
}
