#!/usr/bin/env bash
# Atualiza os certificados públicos das ACs da ICP-Brasil embutidos no app.
# Fonte oficial: ITI (https://acraiz.icpbrasil.gov.br). São certificados públicos,
# sem nenhum dado de cliente; por isso ficam versionados.
set -euo pipefail

destino="$(cd "$(dirname "$0")/.." && pwd)/internal/cert/icpbrasil"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

curl -fsSL -o "$tmp/ac.zip" \
  https://acraiz.icpbrasil.gov.br/credenciadas/CertificadosAC-ICP-Brasil/ACcompactado.zip
mkdir "$tmp/x"
unzip -q "$tmp/ac.zip" -d "$tmp/x"

: >"$tmp/raizes.pem"
: >"$tmp/intermediarias.pem"
for f in "$tmp"/x/*; do
  pem="$(openssl x509 -in "$f" 2>/dev/null || openssl x509 -inform der -in "$f")"
  sujeito="$(echo "$pem" | openssl x509 -noout -subject -nameopt RFC2253 | sed 's/^subject=//')"
  emissor="$(echo "$pem" | openssl x509 -noout -issuer -nameopt RFC2253 | sed 's/^issuer=//')"
  if [[ "$sujeito" == "$emissor" ]]; then
    alvo="$tmp/raizes.pem"
  else
    alvo="$tmp/intermediarias.pem"
  fi
  { echo "# $sujeito"; echo "$pem"; } >>"$alvo"
done

cp "$tmp/raizes.pem" "$tmp/intermediarias.pem" "$destino/"
echo "Raízes: $(grep -c 'BEGIN CERTIFICATE' "$destino/raizes.pem")"
echo "Intermediárias: $(grep -c 'BEGIN CERTIFICATE' "$destino/intermediarias.pem")"
