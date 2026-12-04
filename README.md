# Notefy

Aplicativo desktop (Wails + Go) para escritório de contabilidade emitir NFS-e de vários clientes pela API do Emissor Nacional da NFS-e.

Criado por **Leandro Ferreira** — [github.com/leandrodaf](https://github.com/leandrodaf).

> O nome na tela é "Notefy"; os nomes internos (repositório, binário, pasta de dados e entrada no cofre do sistema) continuam `nfse-emissor` para não perder dados de quem já usa.

## O que faz

- Cadastro de clientes (prestadores) com certificado A1 guardado em cofre criptografado
- Importação de CSV ou lançamento rápido, revisão e emissão em lote
- Proteções contra erro (bloqueios, perguntas de confirmação) e emissão idempotente: nunca duplica nota
- Histórico, cancelamento, honorários por faixa de notas e e-mail de resumo ao dono da empresa
- Backup automático criptografado no Google Drive
- Assistente de IA (MCP): cole uma conversa do WhatsApp no Claude e ele lança, revisa e pede a emissão das notas

## Especificação

A especificação completa (telas, regras, fila, consistência) está em:
https://claude.ai/artifact/MweCgH4P6tWbpPyoKHkxTP

## Stack

- Go + [Wails](https://wails.io) (um executável para Windows)
- SQLite (Go puro), fila persistente no próprio banco
- API do Sistema Nacional NFS-e (produção restrita para testes)

## Licença

O código é aberto e o uso é livre, sob a [PolyForm Shield 1.0.0](https://polyformproject.org/licenses/shield/1.0.0)
(texto completo em `LICENSE`). Em palavras simples (o que vale é o texto da licença):

- **pode**: usar de graça, inclusive no seu escritório ou na sua empresa, para emitir as
  notas dos seus clientes; estudar, modificar e compilar; compartilhar mantendo a licença
  e o aviso de copyright;
- **não pode**: usar este código (ou obra derivada) para oferecer um produto ou serviço que
  concorra com o Notefy — por exemplo, outro emissor de NFS-e, um SaaS ou uma API de emissão,
  pago ou gratuito.

Para outro uso, fale com o autor. Os componentes de terceiros e as licenças deles estão em
`TERCEIROS.md`. O software é fornecido sem garantia: confira as notas antes de emitir em produção.

## Segurança

Nunca versionar certificados (`.pfx`), bancos, backups, XMLs/PDFs de clientes ou arquivos `.env`. O `.gitignore` já bloqueia esses arquivos.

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

## Instalar

Os pacotes saem do CI a cada release (tag `v*`):

- **macOS**: `Notefy-macos.dmg` — abra e arraste o Notefy para a pasta Aplicativos (binário universal: Apple Silicon e Intel). Sem assinatura da Apple, na primeira vez abra com clique direito → Abrir.
- **Windows**: `Notefy-instalador-windows.exe` — instala em Arquivos de Programas\Notefy, com atalho no menu Iniciar e na área de trabalho, e desinstalador no Painel de Controle.
- **Linux (Ubuntu/Debian)**: `notefy_<versão>_amd64.deb` — `sudo apt install ./notefy_*.deb`; o Notefy aparece no menu de aplicativos.

Edição para a Mac App Store e a Microsoft Store (`-tags loja`: a loja atualiza o app e o
assistente de IA não escreve na configuração de outros apps): empacotamento e o que falta
para publicar em [docs/lojas.md](docs/lojas.md).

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

## Preparar o ambiente

O app roda em Linux, macOS e Windows. A validação XSD usa a libxml2 via cgo,
então cada sistema precisa de um compilador C.

O CI (`.github/workflows/ci.yml`) foi feito para gastar pouco: em todo PR roda só
o Linux. macOS e Windows rodam quando sai uma release (tag `v*`), que também anexa
os binários dos três sistemas à release do GitHub, ou quando alguém dispara na mão
em Actions → CI → Run workflow.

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

## Prova técnica (etapa 1)

```bash
NFSE_PFX_SENHA='...' go run ./cmd/provadps --pfx empresa.pfx --regime mei --valor 10,00
```

Mostra a DPS assinada e validada, sem enviar nada. Com `--enviar`, manda para a
**produção restrita** (a etapa 1 nunca emite em produção). A numeração fica num
banco local (`--banco`); se o envio ficar sem resposta, a DPS fica *incerta* e o
reenvio é feito com `--reenviar <Id> --enviar`, sempre com o mesmo XML e o mesmo número.
`go run ./cmd/provadps -h` lista todas as opções.

## Status

Em desenvolvimento.

- Etapa 1: montagem, assinatura, validação e envio da DPS (prova técnica).
- Etapa 2: senha mestra e cofre de certificados, cadastro de clientes, serviços
  e certificado, e "Testar conexão" com o Sistema Nacional.
- Etapa 3: lançar notas (planilha, colagem do Excel, CSV), revisão com
  bloqueios/perguntas/avisos, fila de emissão em segundo plano e resultado em
  tempo real.
- Etapa 4: histórico com filtros e totais, detalhe da nota com linha do tempo
  (auditoria), PDF e XML, cancelamento seguro (consulta antes de repetir) e
  exportações do mês (planilha e XMLs).
- Etapa 5: honorários — plano por cliente (faixas, mensalidade, mínimo,
  vigência), Tela 6 com prévia e "Fechar mês" (números congelados,
  demonstrativo em PDF, pendente/cobrado/pago), ajuste no mês seguinte para
  cancelamento feito depois do fechamento e contador da faixa na Tela 2.
- Etapa 6: Configurações (engrenagem) — ambiente por cliente (produção só
  depois de uma nota de teste emitida e sem notas pendentes), conta de e-mail
  SMTP com senha cifrada no cofre e e-mail de teste, troca da senha mestra.
- Etapa 7: e-mails ao dono da empresa — resumo a cada lote, diário ou só no
  fechamento (com demonstrativo e Pix), prévia para conferir ou envio
  automático, anexos gerados na hora (PDFs, planilha, XMLs), fila com novas
  tentativas e pendências em Envios, modelos editáveis; assistente de e-mail
  (Gmail, Outlook, Yahoo, iCloud) com link para a senha de app; primeiros
  passos depois de criar a senha mestra; PDF visto dentro do app (pdf.js).
- Etapa 8: backup — senha de backup (diferente da mestra), cópia consistente
  do banco (VACUUM INTO) com a chave do cofre, arquivo cifrado numa pasta
  (pode ser a do Google Drive no computador), automático todo dia e depois de
  lote em produção ou fechamento, retenção 30 dias + 1 por mês, teste mensal
  de restauração, status no rodapé, restauração num computador novo com
  conferência da numeração no governo antes de liberar a emissão.
- Etapa 9: "Entrar com Google" (e-mail sem senha de app e backup no Google
  Drive, só com os arquivos do app), restauração direto do Drive e aba
  Honorário refeita (frase, faixas com controle deslizante, barra e simulação).
- Etapa 10: valores sem ambiguidade — leitura de dinheiro com milhar e
  decimal pelas mesmas regras no backend e nas máscaras ("1.200" é mil e
  duzentos, "85.50" é oitenta e cinco e cinquenta, formas ambíguas são
  recusadas, nada de dígito descartado em silêncio), médias em inteiros com
  arredondamento, e máscaras em todos os campos (dinheiro, CPF/CNPJ inclusive
  alfanumérico, data, telefone, percentual, códigos numéricos); dinheiro no
  modelo caixa eletrônico (os dígitos entram pelos centavos).
- Etapa 11: plano padrão de honorário do escritório; cada cliente segue o
  padrão ou tem plano próprio (com vigência).
- Etapa 12: sem internet — aviso na tela; ela continua lançando e revisando, e
  notas, e-mails e backup no Drive esperam sem gastar tentativas e saem
  sozinhos quando a conexão volta.
- Etapa 13: design de app nativo — fonte, cores e controles no padrão do
  macOS, barra lateral translúcida, barra de ferramentas arrastável, modo
  escuro automático, janela com vidro no Mac e Mica no Windows.
- Etapa 14: nome Notefy, ícone e créditos; menus nativos e atalhos;
  instaladores (dmg, NSIS, deb); "Entrar com Google" no início; destravar
  com Touch ID no Mac.
- Etapa 15: provas de consistência da especificação, automatizadas — o app
  morre em cada passo do envio (assinada, enviando sem resposta, enviando com
  a nota gerada, no meio da requisição) e, ao reabrir, sai no máximo uma nota
  por DPS sem gastar número; internet cai no meio do lote (nada sai, nenhuma
  tentativa é gasta, o lote termina na ordem quando volta); governo lento
  dentro e além do tempo limite (consulta antes de reenviar); duplo clique
  simultâneo em Emitir.
- Etapa 16: faixa de ambiente certa em todas as telas — dentro de um cliente,
  o ambiente dele; fora, vermelha se algum cliente está em produção ("PRODUÇÃO
  em 2 de 5 clientes"), atualizada na hora em que o ambiente muda. Revisão
  pergunta na primeira emissão em produção (sai só a primeira nota; as outras
  esperam a conferência no portal) e quando o lote é muito maior que o normal.
- Etapa 17: avisos que faltavam — cancelar nota que já foi ao dono por e-mail
  ou cujo mês já foi cobrado pede confirmação (o backend recusa sem ela);
  relógio do computador comparado com o do governo a cada resposta (aviso
  acima de 1 minuto no topo e no "Testar conexão"); certificado perto de
  vencer ou vencido avisado ao abrir o app, uma vez por dia.
- Etapa 18: cada tentativa de envio guarda o XML exatamente como foi e a
  resposta do governo (a da rejeitada não se perde na correção); governo fora
  do ar (a conexão nem abre, com internet) pausa a fila inteira sem gastar
  tentativas, avisa "volta sozinha às HH:MM" e retoma sozinha.
- Etapa 19: limite anual de faturamento — padrão do regime (MEI R$ 81.000,00,
  ME/EPP R$ 4,8 milhões) ou próprio do cliente, com o percentual de alerta
  configurável (padrão 80%); a revisão pergunta quando o lote chega ao alerta
  ou passa do limite, e mostra o faturado no ano. Corrige: salvar o cadastro
  voltava um cliente de produção para testes.
- Etapa 20: lembrete de fechamento no começo do mês (aviso do dia que abre
  Honorários enquanto o mês passado estiver aberto); "Baixar PDFs e XMLs" do
  lote num zip, na tela de Resultado; envios ao mesmo tempo ajustáveis (1 a 4)
  em Configurações → Fila de emissão, aplicados na hora.
- Etapa 21: PDF (e XML) da nota por e-mail ao tomador, pela conta do
  escritório — botão "Enviar ao tomador" no Resultado do lote e no detalhe da
  nota (reenviar), com o e-mail do tomador já preenchido; nota de testes vai
  marcada "[TESTE — sem valor fiscal]"; o envio fica na linha do tempo.
- Etapa 22: aviso de versão nova — o app consulta a última release pública no
  GitHub uma vez por dia (só lê; nada do usuário é enviado), avisa ao abrir
  com o botão "Baixar" e mostra em Configurações → Sobre.
- Etapa 23: um CSV, vários clientes — com a coluna cnpj_prestador, cada linha
  vai para o cliente daquele CNPJ (linha sem CNPJ fica com o cliente aberto;
  CNPJ não cadastrado impede a importação); a prévia e o resultado mostram
  quantas notas e quanto foi para cada cliente.
- Etapa 24: regras atualizáveis — cada código de rejeição do governo fica
  registrado (quantas vezes, quando, última DPS); Configurações → Rejeições do
  governo marca como "nova" a que o app ainda não explica (candidata a regra).
- Etapa 25: restauração completa — a reconciliação, além de avançar a
  numeração, traz do governo as notas emitidas depois da cópia (consulta a
  NFS-e pela chave, confere que é da DPS e do cliente e grava no histórico com
  o XML; PDF, honorários e exportações passam a contar com elas).
- Etapa 26: "já existe no governo" conferido antes de registrar — o app baixa a
  NFS-e e compara DPS, valor, data e tomador; se o número foi usado por outra
  nota (ex.: outro computador com a mesma série), vai para "atenção" sem
  registrar nada; quando bate, registra já com o XML da NFS-e (PDF oficial).
- Etapa 27: série própria por computador — depois de restaurar um backup (e de
  conferir a numeração antiga), cada cliente passa para uma série que o CNPJ
  nunca usou; o computador de onde veio o backup segue na dele e os números
  nunca colidem (uma vez por restauração, registrado na auditoria).
- Etapa 28: na Revisão, clicar numa nota abre a correção ali mesmo (data,
  valor, tomador, descrição, com as máscaras) e "Ver como vai sair": a prévia
  em PDF com a marca PRÉVIA, sem chave nem número, antes de emitir.
- Etapa 29: competência escolhida no topo do Lançar notas (mês atual e os dois
  anteriores): as linhas novas e a colagem recebem a data dela (hoje, no mês
  atual; o último dia, nos meses passados); a Revisão mostra a competência do
  lote e avisa quando ele mistura meses.
- Etapa 30: computador ativo — a marca fica junto das cópias (Drive ou pasta);
  restaurar num computador novo faz dele o ativo; o outro, ao conferir (a cada
  5 minutos), para de emitir e avisa no topo com "Usar este computador". O
  identificador de cada computador fica fora do banco (o banco viaja no backup).
- Etapa 32: ISS retido pelo tomador empresa (ME/EPP) — opção na aba
  Tributação com a alíquota (2,00 a 5,00); notas com tomador CNPJ saem com
  tpRetISSQN 2 e pAliq, as de pessoa física seguem sem retenção; MEI não tem
  retenção (E0600); a revisão avisa a retenção; DPS conferida no XSD oficial.
- Etapa 33: salão-parceiro (Lei 13.352/2016) — liga na aba Tributação e
  cadastra os profissionais (nome, CNPJ, % da cota); a nota aponta o
  profissional (lançamento ou coluna profissional_cnpj do CSV); as cotas são
  calculadas em centavos (a sobra fica com o salão), aparecem na revisão e vão
  na discriminação da DPS (regra da capital; a de Diadema está nos pontos em
  aberto). Revisão bloqueia profissional não cadastrado e avisa nota sem
  profissional.
- Etapa 35: equipe (multiusuário) — cada pessoa entra com o próprio login e
  senha (que abre o mesmo cofre: a chave de dados vai embrulhada com a senha
  dela e um segredo guardado no cofre do sistema, que também vai no backup);
  papéis Administrador, Operador, Financeiro e Só consulta; toda ação que muda
  dados confere a permissão no backend (um teste lê o código e garante que
  nenhum método exposto fica sem classificação); senha própria no primeiro
  acesso; registro de uso com a pessoa; o assistente de IA nunca pode mais
  que quem entrou. Portas para a versão web: no Go, `acesso.Sessao` e
  `acesso.Repositorio`; no frontend, `lib/backend.ts` (transporte Wails ou
  HTTP) e `lib/plataforma.ts` (eventos, links, janela).
- Exportação contábil: "Exportar para a contabilidade" no Histórico — mês,
  cliente ou todos, e o formato: planilha completa (CSV com ISS, retenção,
  IBS/CBS e cotas do salão-parceiro, lidos do XML autorizado) ou ZIP dos XMLs
  com o do cancelamento junto (Domínio e Alterdata importam o XML nacional
  direto). Canceladas saem com a data do cancelamento e se foi depois do
  fechamento; o mês leva também os cancelamentos de notas de meses anteriores.
  Leiaute próprio de sistema contábil só com especificação pública do fornecedor.
- Notas recorrentes: aba Recorrentes no cliente (tomador, serviço, valor, descrição
  com {mes}, {ano} e {competencia}, dia 1–28 ou último, início/fim, pausar,
  profissional do salão-parceiro); "Gerar recorrentes de <mês>" no Lançar notas
  cria rascunhos que seguem a Revisão de sempre (nunca emite sozinho), uma vez
  por modelo e mês: repetir não duplica e rascunho apagado não volta sem pedir.
  Lembrete nos avisos do dia, opção "gerar sozinho no dia" (só rascunhos),
  "recorrente: <modelo>" na revisão e no histórico, e ferramentas
  listar_recorrentes e gerar_recorrentes no assistente.
- NT 009 e IBS/CBS do Simples Nacional: esquemas da produção restrita de
  24/11/2026; DPS no leiaute da NT 009 na produção restrita e, a partir de
  07/12/2026 (data oficial), na produção, escolhido pela hora da emissão (XSD
  idem); a revisão bloqueia nota do Simples sem IBS/CBS a partir da
  competência obrigatória (01/01/2027; 01/03/2027 para 1.03, 1.05, 1.09 e
  16.01) e avisa a ME/EPP da release 4 (campos do Simples ainda sem esquema).
- Notas recebidas e procuração: o app busca no ADN (distribuição por NSU, de
  poucas em poucas horas e no "Buscar agora", parado sem internet, com o
  governo fora ou em outro computador) as NFS-e em que o cliente é tomador,
  prestador ou intermediário; guarda cada uma uma vez só com o XML; aba
  Recebidas com filtros por mês e papel, totais, DANFSe, XML e exportação
  (ZIP com XMLs e planilha); marca as emitidas fora do Notefy. Certificado do
  escritório (e-CNPJ ou e-CPF) em Configurações e, por cliente, "Como acessar
  o governo": certificado próprio ou procuração eletrônica (cnpjConsulta). Emitir
  e cancelar pela procuração é opção à parte, em teste: falta confirmar numa
  nota real na produção restrita como a Sefin confere a DPS assinada pelo escritório.
- Falta o primeiro envio real na produção restrita com um certificado de cliente.
