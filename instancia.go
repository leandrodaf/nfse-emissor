//go:build !dev

package main

import "github.com/wailsapp/wails/v2/pkg/options"

// travaDeInstancia: no app de verdade, uma janela só.
func travaDeInstancia(aoAbrirDeNovo func()) *options.SingleInstanceLock {
	return &options.SingleInstanceLock{
		UniqueId:               "br.nfse-emissor.app",
		OnSecondInstanceLaunch: func(options.SecondInstanceData) { aoAbrirDeNovo() },
	}
}
