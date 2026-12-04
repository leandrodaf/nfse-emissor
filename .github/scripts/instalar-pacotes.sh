#!/usr/bin/env bash
# Instala pacotes do Ubuntu no CI: .github/scripts/instalar-pacotes.sh pacote...
#
# apt direto: o cache de pacotes (cache-apt-pkgs-action) restaurava sem os .pc
# do GTK/WebKit e o build do app quebrava. O espelho do Ubuntu às vezes trava:
# limite curto por tentativa e tenta de novo (3x).
set -euo pipefail

opcoes=(-o Acquire::Retries=3 -o Acquire::http::Timeout=30)

for tentativa in 1 2 3; do
  if timeout 240 sudo apt-get "${opcoes[@]}" update -qq &&
     timeout 360 sudo apt-get "${opcoes[@]}" install -y -qq --no-install-recommends "$@"; then
    exit 0
  fi
  echo "::warning::apt falhou (tentativa $tentativa); tentando de novo"
  sleep 15
done
exit 1
