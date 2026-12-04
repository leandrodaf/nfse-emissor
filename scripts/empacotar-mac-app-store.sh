#!/usr/bin/env bash
# Empacota a edição da loja para a Mac App Store (passo a passo em docs/lojas.md).
#
# 1. Compila o app universal (Apple Silicon + Intel) com -tags loja.
# 2. Ajusta o Info.plist (identificador, categoria, sistema mínimo, build).
# 3. Só se as identidades vierem nas variáveis abaixo: embute o perfil de
#    provisionamento, assina com as permissões de build/darwin/loja e gera o
#    .pkg para enviar ao App Store Connect. Sem elas, para antes de assinar.
#
# Variáveis (todas opcionais para só compilar):
#   BUNDLE_ID               identificador do app na App Store (ex.: br.com.notefy).
#                           Escolha uma vez: a pasta de dados do Mac
#                           (~/Library/Containers/<BUNDLE_ID>) depende dele.
#   TEAM_ID                 Team ID da conta Apple Developer (10 caracteres).
#   PERFIL_PROVISIONAMENTO  caminho do perfil "Mac App Store Connect" (.provisionprofile).
#   IDENTIDADE_APP          certificado de assinatura do app, como aparece em
#                           `security find-identity -v -p codesigning`
#                           (ex.: "Apple Distribution: Nome (TEAMID)" ou
#                           "3rd Party Mac Developer Application: Nome (TEAMID)").
#   IDENTIDADE_INSTALADOR   certificado do instalador
#                           (ex.: "3rd Party Mac Developer Installer: Nome (TEAMID)").
#   NUMERO_BUILD            CFBundleVersion; precisa subir a cada envio da mesma
#                           versão (padrão: a versão do wails.json).
#   GOOGLE_CLIENT_ID, GOOGLE_CLIENT_SECRET   "Entrar com Google" (opcional).
#
# Saída: build/loja/mac/Notefy.app e, assinado, build/loja/mac/Notefy-mac-app-store.pkg.
set -euo pipefail

if [ "$(uname -s)" != "Darwin" ]; then
	echo "Rode no macOS, com as Command Line Tools da Apple (xcode-select --install) e o Wails." >&2
	exit 1
fi

raiz="$(cd "$(dirname "$0")/.." && pwd)"
cd "$raiz"

versao="$(sed -n 's/.*"productVersion": *"\([^"]*\)".*/\1/p' wails.json)"
[ -n "$versao" ] || { echo "Não achei productVersion no wails.json." >&2; exit 1; }
numero_build="${NUMERO_BUILD:-$versao}"
saida="build/loja/mac"
app="$saida/Notefy.app"
plist="$app/Contents/Info.plist"
exe="$app/Contents/MacOS/nfse-emissor"

echo "==> Compilando o Notefy $versao (edição da loja, universal)"
ldflags="-X main.googleClientID=${GOOGLE_CLIENT_ID:-} -X main.googleClientSecret=${GOOGLE_CLIENT_SECRET:-}"
# 10.15: as Chaves com proteção de dados (internal/cofre) existem a partir dele.
MACOSX_DEPLOYMENT_TARGET=10.15 wails build -platform darwin/universal -clean -trimpath -tags loja -ldflags "$ldflags"

rm -rf "$saida"
mkdir -p "$saida"
ditto build/bin/nfse-emissor.app "$app"

echo "==> Conferindo as bibliotecas (só as do sistema)"
otool -L "$exe" | tee "$saida/bibliotecas.txt"
grep -q "/usr/lib/libxml2" "$saida/bibliotecas.txt" || { echo "Não ligou na libxml2 do sistema." >&2; exit 1; }
if grep -E "/opt/homebrew|/usr/local/opt" "$saida/bibliotecas.txt"; then
	echo "O binário depende do Homebrew: a App Store recusa." >&2
	exit 1
fi

echo "==> Ajustando o Info.plist"
pb=/usr/libexec/PlistBuddy
definir() { # chave tipo valor
	"$pb" -c "Set :$1 $3" "$plist" 2>/dev/null || "$pb" -c "Add :$1 $2 $3" "$plist"
}
if [ -n "${BUNDLE_ID:-}" ]; then
	definir CFBundleIdentifier string "$BUNDLE_ID"
fi
definir CFBundleVersion string "$numero_build"
definir CFBundleShortVersionString string "$versao"
definir LSApplicationCategoryType string "public.app-category.business"
definir LSMinimumSystemVersion string "10.15.0"
plutil -lint "$plist"

faltando=()
for v in BUNDLE_ID TEAM_ID PERFIL_PROVISIONAMENTO IDENTIDADE_APP IDENTIDADE_INSTALADOR; do
	[ -n "${!v:-}" ] || faltando+=("$v")
done
if [ "${#faltando[@]}" -gt 0 ]; then
	echo
	echo "Parei antes de assinar: faltam ${faltando[*]}."
	echo "O app sem assinatura está em $app (serve para conferir o build; o"
	echo "sandbox e as Chaves só funcionam com o app assinado). Ver docs/lojas.md."
	exit 0
fi

[ -f "$PERFIL_PROVISIONAMENTO" ] || { echo "Perfil não encontrado: $PERFIL_PROVISIONAMENTO" >&2; exit 1; }

echo "==> Conferindo o perfil de provisionamento"
security cms -D -i "$PERFIL_PROVISIONAMENTO" > "$saida/perfil.plist"
id_perfil="$("$pb" -c "Print :Entitlements:com.apple.application-identifier" "$saida/perfil.plist" 2>/dev/null || true)"
if [ "$id_perfil" != "$TEAM_ID.$BUNDLE_ID" ]; then
	echo "O perfil é de \"$id_perfil\", mas o app é \"$TEAM_ID.$BUNDLE_ID\"." >&2
	exit 1
fi
cp "$PERFIL_PROVISIONAMENTO" "$app/Contents/embedded.provisionprofile"

echo "==> Permissões (build/darwin/loja/entitlements.plist)"
sed -e "s/__TEAM_ID__/$TEAM_ID/g" -e "s/__BUNDLE_ID__/$BUNDLE_ID/g" build/darwin/loja/entitlements.plist > "$saida/entitlements.plist"
plutil -lint "$saida/entitlements.plist"

echo "==> Assinando com \"$IDENTIDADE_APP\""
codesign --force --timestamp --options runtime \
	--entitlements "$saida/entitlements.plist" \
	--sign "$IDENTIDADE_APP" "$app"
codesign --verify --strict --verbose=2 "$app"
codesign -d --entitlements - "$app"

echo "==> Gerando o instalador com \"$IDENTIDADE_INSTALADOR\""
productbuild --component "$app" /Applications --sign "$IDENTIDADE_INSTALADOR" "$saida/Notefy-mac-app-store.pkg"
pkgutil --check-signature "$saida/Notefy-mac-app-store.pkg"

echo
echo "Pronto: $saida/Notefy-mac-app-store.pkg"
echo "Envie pelo app Transporter (ou: xcrun altool --upload-app -t macos -f <pkg> --apiKey … --apiIssuer …)."
