//go:build dev

package main

import "github.com/wailsapp/wails/v2/pkg/options"

// travaDeInstancia: no wails dev (build com a tag dev) a trava fica desligada.
// Com ela, o binário recompilado achava o antigo aberto, se fechava como
// "segunda instância" e o app continuava com o código velho.
func travaDeInstancia(func()) *options.SingleInstanceLock { return nil }
