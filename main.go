package main

import (
	"context"
	"embed"
	"os"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/leandrodaf/nfse-emissor/internal/aplicacao"
)

// Versao do aplicativo; também vai no campo verAplic da DPS.
const Versao = "0.2.0"

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	// NFSE_EMISSOR_PERFIL=dev separa banco e cofre do uso real (desenvolvimento).
	perfil := os.Getenv("NFSE_EMISSOR_PERFIL")
	if !aplicacao.PerfilValido(perfil) {
		println("NFSE_EMISSOR_PERFIL inválido: use letras minúsculas, números e hífen")
		os.Exit(2)
	}
	var ctxJanela context.Context
	app := aplicacao.Nova(aplicacao.Config{
		Versao: Versao,
		Perfil: perfil,
		// Avisos em tempo real para a tela (ex.: andamento da fila).
		Eventos: func(nome string, dados any) {
			if ctxJanela != nil {
				runtime.EventsEmit(ctxJanela, nome, dados)
			}
		},
		// "Salvar como" nativo de cada sistema.
		SalvarArquivo: func(nome string, conteudo []byte) (string, error) {
			caminho, err := runtime.SaveFileDialog(ctxJanela, runtime.SaveDialogOptions{DefaultFilename: nome})
			if err != nil || caminho == "" {
				return "", err
			}
			return caminho, os.WriteFile(caminho, conteudo, 0o644)
		},
	})

	err := wails.Run(&options.App{
		Title:     "Emissor NFS-e",
		Width:     1180,
		Height:    780,
		MinWidth:  900,
		MinHeight: 600,
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		BackgroundColour: &options.RGBA{R: 255, G: 255, B: 255, A: 1},
		// Uma janela só: duas instâncias teriam duas filas e poderiam duplicar
		// numeração (risco nº 1 da spec). A segunda só traz a primeira para frente.
		SingleInstanceLock: &options.SingleInstanceLock{
			UniqueId: "br.nfse-emissor.app",
			OnSecondInstanceLaunch: func(options.SecondInstanceData) {
				if ctxJanela != nil {
					runtime.WindowUnminimise(ctxJanela)
					runtime.Show(ctxJanela)
				}
			},
		},
		OnStartup: func(ctx context.Context) {
			ctxJanela = ctx
			aplicacao.Iniciar(app, ctx)
		},
		OnShutdown: func(context.Context) {
			aplicacao.Encerrar(app)
		},
		Bind: []interface{}{app},
	})
	if err != nil {
		println("Erro:", err.Error())
	}
}
