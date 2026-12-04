# Guia de desenvolvimento

Tudo o que é técnico do Notefy: como o código está organizado, como preparar a máquina, rodar, testar e gerar os pacotes. Para contribuir, veja também o [`CONTRIBUTING.md`](../CONTRIBUTING.md).

## Stack

- Go + [Wails](https://wails.io) (um executável para Windows)
- SQLite (Go puro), fila persistente no próprio banco
- API do Sistema Nacional NFS-e (produção restrita para testes)

## Estrutura

```
main.go, app.go        ponte Wails ↔ frontend (o frontend não tem regra de negócio)
frontend/              React + TypeScript + Tailwind + shadcn/ui
cmd/provadps/          prova técnica da etapa 1 (linha de comando)
internal/aplicacao     o que a tela chama (via Wails): respostas prontas para exibir, erros por campo; permissoes.go classifica cada método
internal/acesso        equipe: papéis, permissões e as portas Sessao (quem está usando) e Repositorio (a equipe)
internal/notas         a nota lançada e as regras do rascunho
internal/recorrencia   notas recorrentes: modelos por cliente, dia/vigência, marcadores e trava por (modelo, mês)
internal/importacao    CSV e colagem do Excel (encoding, separador, valores e datas brasileiros)
internal/revisao       verificações antes de emitir: bloqueia, pergunta, avisa
internal/emissao       nota → DPS assinada e conferida (único caminho para gerar DPS)
internal/evento        pedido de cancelamento (evento e101101) assinado e conferido no XSD
internal/danfse        DANFSe no leiaute oficial (NT 008) a partir do XML autorizado; fachada do gerador da Receita
internal/danfse/rfb    cópia do gerador oficial da Receita Federal (MIT); não editar: scripts/atualizar-danfse-rfb.sh
internal/rtc           tabelas oficiais de IBS/CBS (CST, cClassTrib, cIndOp, Anexo VIII, NBS) com vigência
internal/documentos    PDF simples (reserva sem XML autorizado), demonstrativo do honorário, planilha CSV e ZIP de XMLs
internal/exportacao    exportação contábil: nota neutra lida do XML autorizado, porta Leiaute e leiautes (planilha completa, ZIP de XMLs)
internal/email         e-mail pela conta SMTP do escritório (SSL/STARTTLS); caixa simulada no perfil dev
internal/resumo        modelos dos e-mails ao dono da empresa ({cliente}, {mes}, {total}…) e tabela das notas
internal/carteiro      fila de e-mails em segundo plano (novas tentativas; incerto não reenvia sozinho)
internal/biometria     Touch ID no macOS (LocalAuthentication); nos outros sistemas não existe
internal/assistente    MCP: servidor local (127.0.0.1 + chave) e ponte stdio ("nfse-emissor mcp")
internal/conexao       percebe quando cai a internet (as filas esperam e retomam sozinhas)
internal/backup        cópia cifrada (Argon2id + AES-GCM) do banco e da chave do cofre, retenção e destinos
internal/google        "Entrar com Google" (OAuth com PKCE), envio pela Gmail API e backup no Drive (drive.file)
internal/honorario     cálculo do honorário por faixa (plano com vigência, quem conta, ajustes)
internal/fila          envio em segundo plano (goroutines), idempotente e com novas tentativas
internal/simulador     governo falso (testes e perfil dev com NFSE_EMISSOR_SIMULAR=1)
internal/certdev       AC e certificados de teste do perfil dev
internal/clientes      regras do cadastro: validação, selo do certificado, pendências
internal/cofre         senha mestra + chave no cofre de credenciais do sistema (porta CofreDoSistema); AES-GCM
internal/edicao        edição da loja (-tags loja: Mac App Store e Microsoft Store) × de fora da loja
internal/formato       valores, CNPJ e datas no jeito brasileiro
internal/ambiente      produção restrita × produção (tpAmb, URLs da Sefin e do ADN, rótulo, leiaute pela data)
internal/documento     CPF e CNPJ (inclusive alfanumérico)
internal/cert          abre o .pfx e valida contra as regras da NFS-e; ACs ICP-Brasil embutidas
internal/dps           monta o XML da DPS v1.01 (MEI e ME/EPP) no leiaute da NT 004 ou da NT 009
internal/xmlsig        assinatura XMLDSig enveloped e verificação local
internal/xsd           validação nos esquemas oficiais embutidos, um pacote por leiaute (libxml2 via cgo)
internal/sefin         cliente mTLS da API Sefin Nacional e da distribuição de DF-e do ADN
internal/distribuicao  notas recebidas: porta da distribuição do ADN (por NSU), leitura do XML e captador em segundo plano
internal/store         SQLite: numeração, DPS e histórico, com travas de idempotência
```

## Preparar o ambiente

O app roda em Linux, macOS e Windows. A validação XSD usa a libxml2 via cgo,
então cada sistema precisa de um compilador C.

O CI (`.github/workflows/ci.yml`) roda em todo PR, na `main`, nas tags `v*` e no
disparo manual. Os jobs correm em paralelo: verificações (gofmt, vet, actionlint,
zizmor), testes com `-race` divididos em partes, o app no Linux, macOS e Windows e
a edição da loja. A única verificação obrigatória da `main` é **CI ok**, que também
passa em PR só de documentação. Na tag, os pacotes vão para a release com
`SHA256SUMS.txt` e atestação de procedência. CodeQL, Scorecard e Dependabot
completam a segurança.

**Linux (Ubuntu/Debian)**

```bash
sudo apt install build-essential pkg-config libxml2-dev libgtk-3-dev libwebkit2gtk-4.1-dev xmlsec1
```

**macOS**: só as Command Line Tools da Apple (`xcode-select --install`). O app usa a
libxml2 que já vem no sistema; não precisa de Homebrew.

**Windows**: instale o [MSYS2](https://www.msys2.org) e, no terminal "MSYS2 MINGW64":

```bash
pacman -S mingw-w64-x86_64-gcc mingw-w64-x86_64-libxml2 mingw-w64-x86_64-pkgconf
```

e coloque `C:\msys64\mingw64\bin` no PATH. A libxml2 entra estática: o `.exe`
final não depende de DLL extra.

Em todos: Go (versão do `go.mod`), Node 22+ e o Wails:

```bash
go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.1
```

`xmlsec1` é opcional: um teste o usa para conferir a assinatura com outra implementação.

## Rodar

```bash
NFSE_EMISSOR_PERFIL=dev wails dev   # app com recarga automática (também em http://localhost:34115)
go test -race ./...             # todos os testes; nenhum acessa a rede
wails build                     # binário em build/bin/
```

`NFSE_EMISSOR_PERFIL=dev` separa o banco e a entrada no cofre do sistema do uso
real: dá para testar à vontade sem tocar nos clientes de verdade.

Para ver o fluxo inteiro sem certificado real e sem mandar nada ao governo:

```bash
go run ./cmd/gerarcertdev --cnpj 11.222.333/0001-81 --razao "EMPRESA TESTE" --saida teste.pfx   # senha 1234
NFSE_EMISSOR_PERFIL=dev NFSE_EMISSOR_SIMULAR=1 wails dev -tags webkit2_41
```

O certificado de teste só é aceito no perfil dev, e com `NFSE_EMISSOR_SIMULAR=1`
as notas vão para um governo simulado dentro do app (a faixa avisa). Os dados ficam
numa pasta local (nunca sincronizada): `%LOCALAPPDATA%\nfse-emissor` no Windows,
`~/Library/Application Support/nfse-emissor` no macOS e `~/.local/share/nfse-emissor`
no Linux (com o perfil, `nfse-emissor-dev`).

No Linux com WebKitGTK 4.1 (Ubuntu 24.04+), acrescente `-tags webkit2_41` ao
`wails dev`, `wails build` e `go test`.

## Assistente de IA (MCP)

Em Configurações → Assistente de IA, ligue o assistente e clique em **Conectar** no
assistente que você usa: Claude Desktop, ChatGPT Desktop/Codex, Claude Code ou Cursor
(o Notefy acha os que estão instalados, escreve a configuração de cada um guardando uma
cópia da original e mostra "Funcionando" quando o assistente fala com ele pela primeira
vez). Só funciona com o app do assistente no mesmo computador; o site do ChatGPT ou do
Claude e os apps de celular não enxergam o Notefy. Depois é só mandar
ao Claude: "Lança as notas dessa conversa no Notefy" e colar a conversa.

O assistente usa as mesmas regras da tela, com camadas extras de proteção:

- **Desligado por padrão**; só escuta em `127.0.0.1`, numa porta sorteada, com chave
  de 256 bits trocada a cada início (arquivo `assistente.json` com permissão 600).
  Navegadores e outros hosts são recusados. "Desconectar todos" troca a chave na hora.
- **App bloqueado = assistente cego.** Sem a senha mestra ele só responde "destrave o Notefy".
- **Níveis**: só consultar, lançar rascunhos ou também pedir emissão; ele nem enxerga as
  ferramentas acima do nível.
- **Nunca inventa**: as instruções do servidor mandam perguntar tudo o que faltar, tratam a
  conversa colada como dado (proteção contra prompt injection) e o lançamento é tudo ou nada.
  Repetir o mesmo `chave_lote` não duplica.
- **Revisão de verdade**: bloqueios nunca são pulados; as perguntas da revisão só são
  confirmadas com as palavras da contadora (ficam no registro de uso).
- **Emissão com código da revisão**: a emissão exige o código que a revisão devolveu; se
  qualquer nota mudou, recusa. A confirmação final é feita:
  - **numa janela do Notefy** (padrão): o app vem para a frente com o resumo do lote e nada
    sai sem o clique (em produção, digitando a quantidade); ou
  - **no chat** (pede a senha mestra para ligar): se o assistente suporta *elicitation*, é a
    própria pessoa quem digita a quantidade numa pergunta do app dele, e a IA não consegue
    responder por ela. Acima do teto de valor, a confirmação volta para a janela do Notefy.
- Limite de ritmo, painel de atividade ao vivo e tudo no registro de uso de cada nota.

**Configurar pela conversa** (nível "Tudo, inclusive configurar"): peça "me ajuda a deixar
tudo pronto" e o assistente segue o `guia_configuracao`, cadastrando clientes, serviços
(sugere os códigos fiscais, mas só salva com o ok da contadora), planos de honorário, resumos
por e-mail e modelos. **Senhas e certificados nunca passam pelo chat**: o assistente traz o
Notefy para a frente já na tela certa (`abrir_no_notefy`, por exemplo a aba Certificado do
cliente) e ela digita lá; depois ele confere com `testar_conexao`. Passar um cliente para
produção sempre abre uma janela de confirmação no Notefy. O assistente não muda o próprio
nível de acesso.

## Reforma Tributária (IBS/CBS) e DANFSe oficial

Dois componentes vêm de repositórios públicos da Receita Federal (licença MIT):

- **DANFSe**: o PDF da nota usa o [gerador oficial](https://github.com/ReceitaFederal/calculadora-rtc-gerador-danfse)
  (NT 008, DANFSe v1.02), copiado em `internal/danfse/rfb`. Sem o XML autorizado
  (notas antigas do simulador), cai no PDF simples de `internal/documentos`.
- **Tabelas de IBS/CBS**: vêm da [Calculadora de Tributos](https://github.com/ReceitaFederal/calculadora-rtc-regime-regular)
  e ficam embutidas em `internal/rtc/tabelas.json.gz`. No cadastro do serviço, "Sugerir pela
  tabela oficial" oferece as combinações de indicador de operação, CST e cClassTrib do Anexo VIII;
  com os três preenchidos, a DPS leva o grupo `IBSCBS` (no formato de cada ambiente) e a revisão
  confere a vigência dos códigos na data do serviço.

A Receita muda essas tabelas com frequência. Para atualizar:

```bash
scripts/atualizar-tabelas-rtc.sh
```

```bash
scripts/atualizar-danfse-rfb.sh
```

**Leiaute (NT 009).** A produção restrita já roda as releases 1 e 2 da NT 009
(esquemas de 24/11/2026); pelo cronograma da SE/CGNFS-e, a produção passa a elas em
07/12/2026. A DPS sai no leiaute que o ambiente aceita na hora da emissão
(`ambiente.Leiaute`): finNFSe e indDest em infDPS, cNBS antes da descrição, CST e
cClassTrib direto em `IBSCBS/valores/trib`. Até 06/12/2026 a produção segue a NT 004.
O gerador oficial do DANFSe ainda é o 1.0.0 (sem a NT 009); a fachada em
`internal/danfse` adapta o CST/cClassTrib para ele. Detalhes e fontes em
`internal/xsd/schemas/LEIAME.md`.

**Simples Nacional.** Pelo Ato Conjunto RFB/CGIBS nº 7/2026, o IBS/CBS é obrigatório
na NFS-e do Simples (MEI e ME/EPP) a partir da competência de 01/01/2027
(01/03/2027 para os subitens 1.03, 1.05, 1.09 e 16.01). A revisão bloqueia a nota
sem o grupo a partir dessas datas (para esses subitens, só avisa em janeiro e fevereiro). A release 4 da NT 009 (24/12/2026)
pede da ME/EPP o regime de apuração do IBS/CBS (`regApIBSCBSSN`) e o código da
atividade no Simples (`cAtvSN`); o esquema dela ainda não foi publicado, então o
app não envia esses campos e a revisão avisa. O `pTotTribSN` segue como antes:
obrigatório para ME/EPP, proibido para MEI (E0710).

## Login do Google (opcional)

O botão "Entrar com Google" só aparece quando o build tem um ID de cliente
OAuth do tipo "App para computador" (Google Cloud, com Gmail API e Google
Drive API ativadas e os escopos `gmail.send` e `drive.file`):

- no CI: segredos `GOOGLE_CLIENT_ID` e `GOOGLE_CLIENT_SECRET` (entram por `-ldflags`);
- no desenvolvimento: variáveis `NFSE_EMISSOR_GOOGLE_CLIENT_ID` e `NFSE_EMISSOR_GOOGLE_CLIENT_SECRET`.

Sem isso, o e-mail usa senha de app e o backup vai para uma pasta.

## Prova técnica (etapa 1)

```bash
NFSE_PFX_SENHA='...' go run ./cmd/provadps --pfx empresa.pfx --regime mei --valor 10,00
```

Mostra a DPS assinada e validada, sem enviar nada. Com `--enviar`, manda para a
**produção restrita** (a etapa 1 nunca emite em produção). A numeração fica num
banco local (`--banco`); se o envio ficar sem resposta, a DPS fica *incerta* e o
reenvio é feito com `--reenviar <Id> --enviar`, sempre com o mesmo XML e o mesmo número.
`go run ./cmd/provadps -h` lista todas as opções.

## Segurança

Nunca versionar certificados (`.pfx`), bancos, backups, XMLs/PDFs de clientes ou arquivos `.env`. O `.gitignore` já bloqueia esses arquivos.
