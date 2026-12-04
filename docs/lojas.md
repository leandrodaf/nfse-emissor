# Notefy nas lojas (Mac App Store e Microsoft Store)

O código já tem a **edição da loja** (build com `-tags loja`) e os arquivos de
empacotamento. Falta só o que depende das contas do dono: certificados,
assinatura, envio e a revisão de cada loja. Este documento é o passo a passo.

## O que muda na edição da loja

| | Fora da loja (.dmg, instalador, .deb) | Edição da loja (`-tags loja`) |
|---|---|---|
| Versão nova | Consulta o GitHub uma vez por dia, aviso do dia e "Baixar" | Nada: quem atualiza é a loja (Apple 2.4.5(vii)). `internal/atualizacao` nem faz a consulta |
| "Conectar" do assistente de IA | Escreve a configuração do Claude Desktop, Codex, Claude Code e Cursor | **Não escreve em outros apps** (Apple 2.5.2; no MSIX o arquivo novo ficaria virtualizado). "Como conectar" mostra o arquivo, o trecho exato (JSON, TOML ou comando), "Copiar" e os passos. "Funcionando" continua aparecendo quando o assistente fala com o Notefy |
| Cofre no macOS | go-keyring (`/usr/bin/security`) | Chaves pela API nativa (Security.framework, `SecItem*`), com proteção de dados, que funciona no App Sandbox |
| Configurações → Sobre | versão | versão + selo "Edição da loja" e "As atualizações chegam pela loja" |

O resto é igual: servidor local do assistente (só `127.0.0.1`, desligado por
padrão, fecha com o app), níveis, confirmação de emissão, backup, Google.

Código: `internal/edicao` (constante `Loja`), `internal/cofre/sistema*.go`
(porta `CofreDoSistema`), `internal/aplicacao/assistente_loja.go`.

Para conferir no Linux: `go test -race -tags "webkit2_41 loja" ./...`.

---

## Mac App Store

### 1. Conta e identificadores (uma vez)

1. **Apple Developer Program** (US$ 99/ano), em nome de pessoa física ou empresa.
   O nome que aparece na loja é o da conta.
2. Em Certificates, Identifiers & Profiles → **Identifiers**, crie o App ID
   (explícito) com o identificador definitivo, por exemplo `br.com.notefy`.
   **Escolha com cuidado**: os dados do app no Mac ficam em
   `~/Library/Containers/<identificador>`; trocar depois "perde" os dados.
   Não precisa ligar nenhuma capability extra.
3. Em **Certificates**, crie (num Mac, pelo Xcode → Settings → Accounts →
   Manage Certificates, que é o jeito mais simples):
   - *Apple Distribution* (ou *3rd Party Mac Developer Application*) para assinar o app;
   - *Mac Installer Distribution* (*3rd Party Mac Developer Installer*) para assinar o `.pkg`.
4. Em **Profiles**, crie um perfil **Mac App Store Connect** para o App ID e o
   certificado acima e baixe o `.provisionprofile`. Para testar no próprio Mac
   antes de enviar, crie também um perfil **macOS App Development** (com o seu
   Mac cadastrado em Devices) e um certificado *Apple Development*.
5. No **App Store Connect**: My Apps → + → New App (plataforma macOS, nome
   "Notefy", idioma principal Português (Brasil), o mesmo Bundle ID, SKU livre).

### 2. Gerar o pacote

Num Mac com as Command Line Tools e o Wails (README → Preparar o ambiente):

```bash
# Só compila (para antes de assinar):
scripts/empacotar-mac-app-store.sh

# Compila, assina e gera o .pkg:
BUNDLE_ID=br.com.notefy \
TEAM_ID=ABCDE12345 \
PERFIL_PROVISIONAMENTO=~/Downloads/Notefy_Mac_App_Store.provisionprofile \
IDENTIDADE_APP="Apple Distribution: Leandro Ferreira (ABCDE12345)" \
IDENTIDADE_INSTALADOR="3rd Party Mac Developer Installer: Leandro Ferreira (ABCDE12345)" \
NUMERO_BUILD=1 \
scripts/empacotar-mac-app-store.sh
```

O script compila o binário universal com `-tags loja`, confere que só usa
bibliotecas do sistema, ajusta o `Info.plist` (identificador, categoria
Negócios, macOS 10.15 ou mais novo, número do build), confere que o perfil é do
mesmo App ID, embute o perfil, assina com `build/darwin/loja/entitlements.plist`
e gera `build/loja/mac/Notefy-mac-app-store.pkg`. `NUMERO_BUILD` precisa subir a
cada envio da mesma versão. `GOOGLE_CLIENT_ID`/`GOOGLE_CLIENT_SECRET` ligam o
"Entrar com Google", como no CI.

Permissões pedidas (cada uma justificada no próprio arquivo):

- `com.apple.security.app-sandbox` (obrigatória, 2.4.5(i));
- `network.client` (Sefin/ADN com mTLS, SMTP, Google, teste de internet e a ponte do assistente até `127.0.0.1`);
- `network.server` (servidor local do assistente e retorno do login do Google, ambos só em `127.0.0.1`);
- `files.user-selected.read-write` (abrir `.pfx`, CSV e backup escolhidos; "Salvar como"; pasta de backup);
- `application-identifier` e `team-identifier` (grupo próprio nas Chaves).

### 3. Testar antes de enviar (no seu Mac)

Assine com o perfil e o certificado de **desenvolvimento** (mesmo comando, com
`IDENTIDADE_APP="Apple Development: …"` e o perfil de desenvolvimento; o `.pkg`
pode ser ignorado) e abra `build/loja/mac/Notefy.app`. Confira:

1. Criar o cofre, fechar e abrir de novo (as Chaves nativas; se aparecer
   "errSecMissingEntitlement", o app não foi assinado com o perfil).
2. Touch ID: ligar e destravar.
3. Cliente com certificado A1 (`.pfx` escolhido na janela) e "Testar conexão".
4. "Salvar como" de PDF/XML/CSV e restaurar um backup escolhido no seletor.
5. **Backup automático em pasta**: o sandbox só libera a pasta escolhida
   enquanto o app está aberto. Depois de fechar e abrir, confira se o backup
   automático ainda consegue gravar. Se não conseguir, use o Google Drive nesta
   edição ou implemente *security-scoped bookmarks*
   (`com.apple.security.files.bookmarks.app-scope`); não foi feito ainda.
6. Assistente de IA: ligar, "Como conectar" → Claude Desktop, colar o trecho,
   reabrir o Claude e pedir "Quanto o Salão da Ana emitiu este mês?". A ponte
   (`…/Notefy.app/Contents/MacOS/nfse-emissor mcp`) roda dentro do sandbox, no
   mesmo contêiner do app. Na loja ela **não abre o Notefy sozinha** (um
   processo do sandbox não pode iniciar de novo o executável do app): com o
   Notefy fechado, o assistente responde que é preciso abri-lo.
7. "Entrar com Google" (navegador volta para `127.0.0.1`).
8. Fechar o app e conferir que a porta do assistente fechou (`lsof -i -P | grep nfse`).

### 4. Enviar e revisão

1. Envie o `.pkg` pelo app **Transporter** (ou `xcrun altool --upload-app -t macos -f … --apiKey … --apiIssuer …`).
2. Na versão do App Store Connect: capturas de tela (1280×800 ou maior),
   descrição, palavras-chave, URL de suporte e **URL da política de
   privacidade** (obrigatória).
3. **Privacidade do app** ("nutrition label"): o desenvolvedor não coleta dados;
   tudo fica no Mac. As notas vão para a Receita/Sefin e os e-mails/backup para
   o Google por escolha da pessoa. Confirme a resposta com o que o app faz na
   versão enviada.
4. **Criptografia (exportação)**: o app usa AES-GCM/Argon2 para proteger dados
   locais e TLS. Responda o questionário do App Store Connect; se a conclusão
   for "isento", dá para acrescentar `ITSAppUsesNonExemptEncryption = false` ao
   `Info.plist` no script e não perguntar mais. Decisão do dono.
5. **Notas para a revisão** (App Review Information), sugestão:
   - "Notefy é um emissor de NFS-e (nota fiscal de serviço) do Brasil para
     escritórios de contabilidade. A emissão exige o certificado digital A1 do
     cliente (ICP-Brasil), que não podemos fornecer; segue vídeo mostrando o
     fluxo completo."
   - Grave um vídeo curto (cofre → cliente → lançar → revisar → emitir em
     produção restrita) e mande o link.
   - "O servidor local (network.server) só escuta em 127.0.0.1, vem desligado e
     serve para o assistente de IA (MCP) no mesmo Mac; fecha junto com o app.
     O app não escreve na configuração de outros apps: mostra o trecho para o
     usuário colar."
   - "Entrar com Google" só dá acesso a Gmail (enviar) e Drive (backup); não é o
     login do app, então a regra 4.8 (Sign in with Apple) não se aplica.
6. Categoria: Negócios (ou Finanças). Classificação etária: 4+.

### 5. Quem já usa a versão do .dmg

A edição da loja não enxerga os dados da outra (o sandbox muda a pasta para
`~/Library/Containers/<identificador>/Data/Library/Application Support/nfse-emissor`
e as Chaves são outras). Migração, uma vez, pelo backup que já existe:

1. Na versão do .dmg: Configurações → Backup → **Fazer backup agora** (numa
   pasta ou no Google Drive). O backup leva o banco, a chave do cofre e o
   segredo da equipe, tudo cifrado.
2. Instale a da loja e, na primeira tela, **Restaurar um backup** (arquivo
   `.nfsebak` ou Google Drive) com a senha do backup e a senha mestra.
3. Ligue de novo o Touch ID e reconecte o assistente de IA ("Como conectar":
   o caminho do programa mudou).
4. Apague o Notefy antigo da pasta Aplicativos (os dados antigos ficam em
   `~/Library/Application Support/nfse-emissor` até a pessoa apagar).

Coloque esses passos na descrição da loja ou na página de suporte. (Um botão
"Importar dados da versão de fora da loja", escolhendo a pasta antiga no
seletor, é possível no futuro, mas o backup já resolve sem código novo.)

---

## Microsoft Store

Há dois caminhos. O recomendado é o **MSIX** (o Partner Center assina; não
precisa comprar certificado).

### 1. Conta (uma vez)

1. Conta de desenvolvedor no **Partner Center** (individual ou empresa;
   confira a taxa atual).
2. Apps and games → New product → **MSIX or PWA app** → reserve o nome "Notefy".
3. Em Product management → **Product identity**, anote:
   `Package/Identity/Name`, `Package/Identity/Publisher` e
   `Package/Properties/PublisherDisplayName`.

### 2. Gerar o MSIX

No Windows, com o ambiente do README (MSYS2, Go, Node, Wails) e o **Windows SDK**
(traz `makeappx.exe` e `makepri.exe`):

```powershell
.\scripts\empacotar-msix.ps1 `
  -NomePacote "12345LeandroFerreira.Notefy" `
  -Publisher "CN=XXXXXXXX-XXXX-XXXX-XXXX-XXXXXXXXXXXX" `
  -NomePublicador "Leandro Ferreira"
```

Sem os parâmetros sai um pacote de rascunho (identidade de mentira), só para
conferir o empacotamento. O script compila com `-tags loja`, gera os ícones a
partir de `build/appicon.png`, preenche `build/windows/msix/AppxManifest.xml`
(versão do `wails.json` + `.0`) e gera `build/loja/msix/Notefy.msix`. **Não
assina.**

Pontos do manifesto:

- `runFullTrust` (capability restrita): o Notefy é um `.exe` de área de
  trabalho. Na submissão, justifique: "aplicativo Win32 (Wails/WebView2)
  empacotado em MSIX".
- Apelido de execução `notefy.exe`: o assistente de IA chama
  `%LOCALAPPDATA%\Microsoft\WindowsApps\notefy.exe mcp`, porque o `.exe` dentro
  de `C:\Program Files\WindowsApps` não pode ser executado por outros apps. O
  "Como conectar" já mostra esse caminho quando o app roda do pacote.
- **WebView2**: vem no Windows 11 e no Windows 10 atualizado. O MSIX não roda o
  instalador do WebView2 que o NSIS roda; se faltar, o Wails oferece baixar.
  Mínimo declarado: Windows 10 1809 (10.0.17763).
- Só x64. Para ARM64, compile `-platform windows/arm64` e gere outro pacote
  (ou um `.msixbundle`).

### 3. Testar o MSIX neste computador

O Windows só instala MSIX assinado. Com um certificado de teste cujo assunto
seja **igual** ao `-Publisher`:

```powershell
$cert = New-SelfSignedCertificate -Type Custom -Subject "CN=Notefy Rascunho" `
  -KeyUsage DigitalSignature -CertStoreLocation Cert:\CurrentUser\My `
  -TextExtension @("2.5.29.37={text}1.3.6.1.5.5.7.3.3", "2.5.29.19={text}")
Export-PfxCertificate -Cert $cert -FilePath teste-msix.pfx -Password (Read-Host -AsSecureString "Senha")
# Como administrador: confiar no certificado (Pessoas Confiáveis da máquina)
Import-PfxCertificate -FilePath teste-msix.pfx -CertStoreLocation Cert:\LocalMachine\TrustedPeople -Password (Read-Host -AsSecureString "Senha")
signtool sign /fd SHA256 /f teste-msix.pfx /p <senha> build\loja\msix\Notefy.msix
Add-AppxPackage build\loja\msix\Notefy.msix
```

(Gerado sem `-Publisher`, o rascunho usa `CN=Notefy Rascunho`.) Confira o mesmo
roteiro do Mac (cofre, certificado A1, salvar arquivos, backup, assistente com
"Como conectar" → Claude Desktop, Google). Não versione o `.pfx`.

### 4. Enviar

1. Partner Center → Submission → **Packages**: envie o `.msix` sem assinatura
   (a Microsoft assina).
2. Store listing (pt-BR): descrição, capturas, **política de privacidade**,
   site de suporte. Age ratings: questionário (fica Livre).
3. Notas para a certificação: as mesmas do Mac (certificado A1 do cliente,
   vídeo, servidor local só em 127.0.0.1, `runFullTrust`).

### Alternativa: enviar o instalador NSIS

O Partner Center também aceita o instalador `.exe` (produto "EXE or MSI app"),
mas ele precisa: ser **assinado** com certificado de assinatura de código
(OV/EV, comprado), ficar numa URL fixa por versão, instalar em silêncio
(`/S` no NSIS) e não se atualizar sozinho. Para isso, compile o instalador da
edição da loja: `wails build -nsis -tags loja`.

### Quem já usa o instalador do Windows

O MSIX lê `%LOCALAPPDATA%\nfse-emissor` e o Gerenciador de Credenciais como a
versão antiga (arquivos que já existem são alterados no lugar; arquivos novos
ficam numa pasta privada do pacote e somem ao desinstalar). Na prática ele
continua de onde a antiga parou, mas **não use as duas ao mesmo tempo**: o
SQLite cria arquivos novos (`-wal`, `-shm`) que só o MSIX enxergaria. Caminho
seguro: fazer um backup na versão antiga, desinstalar a antiga e, se algo
faltar, restaurar o backup na da loja. Reconecte o assistente de IA ("Como
conectar": o caminho mudou para o apelido `notefy.exe`).

---

## Linux (Flathub), se um dia

O Flathub exige **declarar código gerado por IA** na submissão e **não aceita
PR de submissão aberto por IA**: o pedido em `flathub/flathub` tem que ser
aberto pelo próprio dono, à mão. Confira a política atual antes. Lá também
vale o sandbox (Flatpak): escrever a configuração de outros apps exige
permissões de arquivo que a revisão questiona; a edição da loja (`-tags loja`)
serviria de ponto de partida, mas o cofre usaria o Secret Service pelo portal.

---

## Resumo do que falta (dono)

- [ ] Apple Developer Program, App ID definitivo, certificados, perfis (desenvolvimento e Mac App Store Connect), app no App Store Connect.
- [ ] Rodar `scripts/empacotar-mac-app-store.sh` assinado com o perfil de desenvolvimento e passar o roteiro de testes (principalmente Chaves, backup em pasta depois de reabrir e a ponte do assistente).
- [ ] Gerar o `.pkg` de distribuição e enviar pelo Transporter; política de privacidade, capturas, questionário de criptografia e notas da revisão com vídeo.
- [ ] Conta no Partner Center, reservar "Notefy", pegar a identidade do produto.
- [ ] Rodar `scripts/empacotar-msix.ps1` com a identidade, testar com certificado de teste, enviar o `.msix`.
- [ ] Texto de migração (backup → restaurar) na página de suporte das duas lojas.
