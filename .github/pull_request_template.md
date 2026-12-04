## O que muda

<!-- Em poucas linhas: o que muda para quem usa o app ou para quem mantém o código. -->

Fecha #

## Como testei

<!-- Testes novos, o que conferiu no app (perfil dev + NFSE_EMISSOR_SIMULAR=1), em quais sistemas. -->

## Conferências

- [ ] `go test -race ./...` passa (no Linux, com `-tags webkit2_41`) e `gofmt -l .` sai vazio
- [ ] Regra de negócio no Go, não no frontend
- [ ] Método novo exposto à tela está em `internal/aplicacao/permissoes.go`
- [ ] Textos, nomes e commits em português
- [ ] Nenhum certificado, senha ou dado de cliente no PR (nem em teste ou print)
