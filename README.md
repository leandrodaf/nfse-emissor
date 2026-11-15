# nfse-emissor

Aplicativo desktop (Wails + Go) para escritório de contabilidade emitir NFS-e de vários clientes pela API do Emissor Nacional da NFS-e.

## O que faz

- Cadastro de clientes (prestadores) com certificado A1 guardado em cofre criptografado
- Importação de CSV ou lançamento rápido, revisão e emissão em lote
- Proteções contra erro (bloqueios, perguntas de confirmação) e emissão idempotente: nunca duplica nota
- Histórico, cancelamento, honorários por faixa de notas e e-mail de resumo ao dono da empresa
- Backup automático criptografado no Google Drive

## Especificação

A especificação completa (telas, regras, fila, consistência) está em:
https://claude.ai/artifact/MweCgH4P6tWbpPyoKHkxTP

## Stack

- Go + [Wails](https://wails.io) (um executável para Windows)
- SQLite (Go puro), fila persistente no próprio banco
- API do Sistema Nacional NFS-e (produção restrita para testes)

## Segurança

Nunca versionar certificados (`.pfx`), bancos, backups, XMLs/PDFs de clientes ou arquivos `.env`. O `.gitignore` já bloqueia esses arquivos.

## Status

Em desenvolvimento. Primeira etapa: provar assinatura e emissão de uma nota no ambiente de homologação.
