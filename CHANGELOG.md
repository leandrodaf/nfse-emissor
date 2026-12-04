# Changelog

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
