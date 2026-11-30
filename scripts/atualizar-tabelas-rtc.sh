#!/usr/bin/env bash
# Atualiza as tabelas oficiais de IBS/CBS (CST, cClassTrib, cIndOp, Anexo VIII,
# LC 116 e NBS) embutidas em internal/rtc/tabelas.json.gz.
# Fonte: https://github.com/ReceitaFederal/calculadora-rtc-regime-regular (licença MIT).
# A Receita publica mudanças de tabela com frequência (vigências trocam às
# vésperas): rode este script a cada release dela e confira o diff dos testes.
#
# Uso: scripts/atualizar-tabelas-rtc.sh [ref]   (padrão: main)
set -euo pipefail

ref="${1:-main}"
raiz="$(cd "$(dirname "$0")/.." && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

git clone -q --depth 1 --branch "$ref" https://github.com/ReceitaFederal/calculadora-rtc-regime-regular.git "$tmp/rfb" 2>/dev/null ||
  { git clone -q https://github.com/ReceitaFederal/calculadora-rtc-regime-regular.git "$tmp/rfb" && git -C "$tmp/rfb" checkout -q "$ref"; }
commit="$(git -C "$tmp/rfb" rev-parse HEAD)"

cd "$raiz"
go run ./cmd/tabelasrtc --repo "$tmp/rfb" --commit "$commit" --saida internal/rtc/tabelas.json.gz
go test ./internal/rtc/
