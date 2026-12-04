#!/usr/bin/env bash
# Testes do Linux no CI, em partes que rodam em paralelo (ci.yml, job testes-linux):
#
#   aplicacao-1, aplicacao-2, aplicacao-3  internal/aplicacao com -race, um terço
#                                          dos testes cada (pela ordem do go test -list)
#   danfse-fila                            internal/danfse/... e internal/fila com -race
#   demais                                 o resto de internal/ e cmd/ com -race, e
#                                          tudo de novo com -tags loja (sem -race)
#
# Teste ou pacote novo entra sozinho em alguma parte. Só o que não depende do
# Wails (internal/ e cmd/): o pacote main é compilado no job "App Linux".
# Uso local: .github/scripts/testes-linux.sh aplicacao-2
set -euo pipefail

partes_aplicacao=3
parte="${1:?uso: testes-linux.sh <aplicacao-N|danfse-fila|demais>}"

case "$parte" in
  aplicacao-[0-9])
    n="${parte#aplicacao-}"
    # Nomes dos testes (e exemplos) na ordem do código; fica com um a cada 3.
    nomes=$(go test -list . ./internal/aplicacao | grep -E '^(Test|Example|Fuzz)' |
      awk -v n="$n" -v total="$partes_aplicacao" '(NR - 1) % total == n - 1')
    if [ -z "$nomes" ]; then
      echo "::error::nenhum teste na parte $parte"; exit 1
    fi
    echo "$(echo "$nomes" | wc -l) testes nesta parte"
    go test -race -run "^($(echo "$nomes" | paste -sd '|'))\$" ./internal/aplicacao
    ;;
  danfse-fila)
    go test -race ./internal/danfse/... ./internal/fila
    ;;
  demais)
    mapfile -t pacotes < <(go list ./internal/... ./cmd/... |
      grep -vE '/internal/(aplicacao|danfse|fila)(/|$)')
    go test -race "${pacotes[@]}"
    # Edição da loja: muda internal/edicao e internal/cofre; roda tudo sem -race.
    go test -tags loja ./internal/... ./cmd/...
    ;;
  *)
    echo "::error::parte desconhecida: $parte"; exit 1
    ;;
esac
