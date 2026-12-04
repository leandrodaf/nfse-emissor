package main

import (
	"context"
	"os"
	"os/exec"
	"os/signal"
	goruntime "runtime"

	"github.com/leandrodaf/nfse-emissor/internal/aplicacao"
	"github.com/leandrodaf/nfse-emissor/internal/assistente"
	"github.com/leandrodaf/nfse-emissor/internal/edicao"
)

// rodarPonteMCP liga o assistente (stdin/stdout) ao Notefy aberto. Com o app
// fechado, abre o app e espera o assistente ligar. Mensagens só no stderr:
// o stdout é do protocolo.
func rodarPonteMCP(perfil string) int {
	pasta, err := aplicacao.PastaDados(perfil)
	if err != nil {
		println("Notefy:", err.Error())
		return 1
	}
	ctx, parar := signal.NotifyContext(context.Background(), os.Interrupt)
	defer parar()
	op := assistente.OpcoesPonte{Pasta: pasta, AbrirApp: abrirApp}
	// Mac App Store: a ponte roda dentro do App Sandbox e um processo do
	// sandbox não pode iniciar de novo o executável do app (que também pede o
	// sandbox). Ela só avisa que é preciso abrir o Notefy.
	if edicao.Loja && goruntime.GOOS == "darwin" {
		op.AbrirApp = nil
	}
	err = assistente.Ponte(ctx, op)
	if err != nil {
		println("Notefy:", err.Error())
		return 1
	}
	return 0
}

// abrirApp abre o próprio Notefy (sem argumentos), desligado deste processo.
func abrirApp() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.Command(exe)
	cmd.Env = os.Environ()
	cmd.Stdin, cmd.Stdout, cmd.Stderr = nil, nil, nil
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}
