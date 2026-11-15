// Command gerarcertdev gera um certificado e-CNPJ FALSO para testar o app no
// perfil de desenvolvimento (NFSE_EMISSOR_PERFIL=dev). Não serve para emitir
// nada de verdade: só o perfil dev confia na AC de teste.
//
//	go run ./cmd/gerarcertdev --cnpj 11.222.333/0001-81 --razao "SALAO DA ANA" --saida /tmp/teste.pfx
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/leandrodaf/nfse-emissor/internal/aplicacao"
	"github.com/leandrodaf/nfse-emissor/internal/certdev"
	"github.com/leandrodaf/nfse-emissor/internal/documento"
)

func main() {
	cnpj := flag.String("cnpj", "", "CNPJ da empresa de teste")
	razao := flag.String("razao", "EMPRESA DE TESTE", "razão social que vai no certificado")
	senha := flag.String("senha", "1234", "senha do .pfx")
	saida := flag.String("saida", "certificado-teste.pfx", "arquivo .pfx a gerar")
	flag.Parse()

	c, err := documento.NormalizarCNPJ(*cnpj)
	if err != nil {
		sair("--cnpj: %v", err)
	}
	pasta, err := aplicacao.PastaDados("dev")
	if err != nil {
		sair("%v", err)
	}
	ac, err := certdev.CarregarOuCriar(pasta)
	if err != nil {
		sair("AC de teste: %v", err)
	}
	pfx, err := ac.EmitirPFX(c, *razao, *senha)
	if err != nil {
		sair("gerar certificado: %v", err)
	}
	if err := os.WriteFile(*saida, pfx, 0o600); err != nil {
		sair("%v", err)
	}
	fmt.Printf("Certificado de TESTE gerado em %s (senha %q).\n", *saida, *senha)
	fmt.Println("Ele só é aceito pelo app no perfil dev (NFSE_EMISSOR_PERFIL=dev).")
}

func sair(formato string, a ...any) {
	fmt.Fprintf(os.Stderr, "erro: "+formato+"\n", a...)
	os.Exit(1)
}
