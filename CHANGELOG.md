# Changelog

## v1.6.1 — 2026-12-04

### Outros
- Versão 1.6.1 (af3f16c)
- Conferência visual: tabela do lançamento com a coluna de profissional sem sobrepor; PDF diz se o ISS foi retido (e7046f2)


## v1.6.0 — 2026-12-04

### Outros
- Versão 1.6.0 (0978a7a)
- Etapa 33: salão-parceiro — profissionais e cotas no cadastro, nota com profissional (lançamento e CSV), cotas na revisão e na discriminação da DPS (bff7fa7)
- Etapa 32: ISS retido pelo tomador empresa (ME/EPP), com alíquota; pessoa física segue sem retenção; MEI sem retenção (638d3de)


## v1.5.0 — 2026-12-04

### Outros
- Versão 1.5.0 (782fee1)
- Textos no singular: "1 nota", "Emitir 1 nota", "1 emitida" (achados na conferência visual) (d73de18)
- Etapa 30: computador ativo — a marca fica junto das cópias; restaurar assume; o outro para de emitir e oferece "Usar este computador" (f6cabf6)


## v1.4.0 — 2026-12-04

### Outros
- Versão 1.4.0 (246e266)
- Etapa 29: competência escolhida no topo do lançamento (data das linhas novas e da colagem) e mostrada na revisão (88590c6)
- Etapa 28: na Revisão, clicar na nota abre a correção ali mesmo e a prévia em PDF de como ela vai sair (d7e6fa8)
- Etapa 27: depois de restaurar, cada cliente passa para uma série própria deste computador (números nunca colidem com o computador de origem) (08e0ff9)
- Etapa 26: nota já existente no governo é conferida (DPS, valor, data, tomador) antes de registrar; número usado por outra nota vai para atenção (b016c95)


## v1.3.1 — 2026-12-04

### Outros
- Versão 1.3.1 (c4b7117)
- gofmt (16141a0)
- Fila: confere a pausa (e o governo fora do ar) na hora de despachar; a nota podia sair com a fila recém-pausada (001d48b)
- CI: apt com limite de tempo e até 3 tentativas (espelho do Ubuntu travou o build do release); job Linux com 25 min (11591b5)


## v1.3.0 — 2026-12-04

### Outros
- Versão 1.3.0 (1a12b46)
- Etapa 25: a reconciliação depois de restaurar traz do governo as notas emitidas depois da cópia (NFS-e pela chave, conferida e gravada no histórico) (0b4858b)
- Backup: configurar e a rodada do guardião não se cruzam (saíam duas cópias juntas); corrige TestBackupERestauracao instável (80c2556)
- Etapa 24: rejeições do governo registradas; as sem explicação aparecem como candidatas a regra nas Configurações (f1cf651)
- Etapa 23: um CSV com vários clientes — cada linha vai para o cliente do cnpj_prestador, com a separação na prévia e no resultado (35292cf)
- Etapa 22: aviso de versão nova (última release do GitHub, uma consulta por dia) no aviso do dia e em Configurações (deafc09)
- Etapa 21: enviar o PDF e o XML da nota ao tomador por e-mail (Resultado e detalhe da nota) (2b655ef)
- Etapa 20: lembrete de fechamento nos avisos do dia, zip com PDFs e XMLs do lote e envios ao mesmo tempo ajustáveis (c14f097)


## v1.2.0 — 2026-12-04

### Outros
- Versão 1.2.0 (81e2fe2)
- Etapa 19: limite anual de faturamento (padrão do regime ou próprio, alerta configurável) com pergunta na revisão e faturado no ano; salvar o cadastro não volta mais o cliente de produção para testes (ded3b25)
- Etapa 18: tentativas guardam o XML enviado e a resposta do governo; governo fora do ar pausa a fila inteira e retoma sozinho (17d711e)
- Etapa 17: confirmação ao cancelar nota já enviada ao dono ou cobrada, relógio comparado com o do governo e aviso diário de certificado vencendo (22c8e0c)
- Etapa 16: faixa de ambiente por cliente (nunca TESTES com nota de verdade saindo) e perguntas de primeira emissão em produção e lote fora do normal (751bb63)
- Etapa 15: provas de consistência — queda do app em cada passo, internet caindo no meio do lote, governo lento e duplo clique em Emitir (8d8e042)


## v1.1.0 — 2026-12-04

### Novidades
- Assistente de IA (MCP): lançar, revisar e emitir notas pelo Claude a partir de uma conversa (4c30275)
- Assistente de IA configura o Notefy pela conversa (clientes, serviços, planos e e-mails) (f7ef253)
- Conectar com um clique: Claude Desktop, ChatGPT Desktop/Codex, Claude Code e Cursor (f17737a)

### Correções
- fix: telas não estouram mais com textos longos (pilhas de grid travadas na largura, colunas de nome quebram linha) (e268dc6)
- fix: tela da senha mestra não estoura mais o card (coluna do grid travada na largura do card; botões quebram linha) (9124917)

### Outros
- test: DANFSe confere o código de tributação formatado (06.01.01) e a marca d'água desenhada letra a letra (a3b231d)
- CI Linux: pacotes do sistema por apt-get (o cache restaurava sem os .pc do GTK) e poppler para conferir o texto dos PDFs (a166487)
- CI: CLI do Wails 2.17.1 (a do go.mod) e versão do Go na chave do cache; README idem (ee44664)
- Teste do DANFSe: marca d'água conferida no conteúdo do PDF (o pdftotext descarta texto diagonal) e código de serviço formatado (06.01.01) (ff18a7a)
- Segurança: echo v4.16.6 (X-Forwarded-For/X-Real-IP) e shadcn 4.24.1 (minimatch 11, sem DoS no glob) (b2e6426)
