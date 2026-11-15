// Package biometria pede a digital (Touch ID) ao sistema para destravar o app.
// Só existe no macOS; nos outros sistemas Disponivel devolve false.
package biometria

import "errors"

// Erros.
var (
	ErrIndisponivel = errors.New("Touch ID não está disponível neste computador")
	ErrCancelado    = errors.New("a digital não foi confirmada")
)
