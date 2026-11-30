#!/usr/bin/env bash
# Traz (ou atualiza) o gerador oficial do DANFSe da Receita Federal para
# internal/danfse/rfb. Fonte: https://github.com/ReceitaFederal/calculadora-rtc-gerador-danfse
# (licença MIT; o aviso fica em internal/danfse/rfb/LICENSE).
#
# Copiamos só o núcleo (domínio, preparação, apresentação e renderização do PDF):
# o servidor HTTP, a telemetria e o WASM do projeto original não entram no app.
# Os arquivos copiados não devem ser editados à mão: a integração com o app fica
# em internal/danfse (fora de rfb/), para que esta cópia possa ser refeita.
#
# Uso: scripts/atualizar-danfse-rfb.sh [ref]   (padrão: main)
set -euo pipefail

ref="${1:-main}"
raiz="$(cd "$(dirname "$0")/.." && pwd)"
destino="$raiz/internal/danfse/rfb"
modulo="github.com/leandrodaf/nfse-emissor/internal/danfse/rfb"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

git clone -q --depth 1 --branch "$ref" https://github.com/ReceitaFederal/calculadora-rtc-gerador-danfse.git "$tmp/rfb" 2>/dev/null ||
  { git clone -q https://github.com/ReceitaFederal/calculadora-rtc-gerador-danfse.git "$tmp/rfb" && git -C "$tmp/rfb" checkout -q "$ref"; }
commit="$(git -C "$tmp/rfb" rev-parse HEAD)"

rm -rf "$destino"
mkdir -p "$destino"
for pacote in domain renderer service; do
  cp -R "$tmp/rfb/internal/$pacote" "$destino/$pacote"
done
cp "$tmp/rfb/LICENSE" "$destino/LICENSE"
cp "$tmp/rfb/docs/nt-008-se-cgnfse-danfse-"*.pdf "$destino/" 2>/dev/null || true

# Imports do módulo original → caminho dentro deste repositório.
find "$destino" -name '*.go' -print0 |
  xargs -0 perl -pi -e "s#\"danfse-service/internal/#\"$modulo/#g"

cat >"$destino/ORIGEM.md" <<EOF
# Origem

Cópia do núcleo de [ReceitaFederal/calculadora-rtc-gerador-danfse](https://github.com/ReceitaFederal/calculadora-rtc-gerador-danfse)
(licença MIT, ver \`LICENSE\`), commit \`$commit\`.

Gerada por \`scripts/atualizar-danfse-rfb.sh\`. **Não edite à mão**: rode o script
de novo para atualizar. A integração com o app fica em \`internal/danfse\`.
EOF

cd "$raiz"
gofmt -w "$destino" # o caminho novo dos imports muda a ordem deles
go build ./internal/danfse/...
echo "DANFSe da RFB atualizado para $commit"
