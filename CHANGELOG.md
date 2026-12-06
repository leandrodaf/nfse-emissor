# Changelog

## v1.10.0 — 2026-12-06

### Outros
- Versão 1.10.0 (1503c7b)
- Histórico das etapas: página para o cliente (etapa 39) (f917b2c)
- Página para o cliente: HTML autocontido com as notas do ano, totais por mês, uso do limite, DAS e link de consulta de cada nota no portal nacional (CPF mascarado); botão nas Notas emitidas e anexo opcional no fechamento (migração 0023) (2d5f4cf)
- Testes: conferência recusa DPS de outro certificado; textos, competência e lembrete das recorrentes (e095da7)
- Teste do histórico espera o registro da emissão na linha do tempo (a fila grava logo depois de marcar emitida; falhava às vezes no macOS) (9dc77df)
- Testes: ciclo do captador de notas recebidas (iniciar, acordar, parar), rodada sem internet ou sem alvos e rótulos (694bd51)


## v1.9.0 — 2026-12-06

### Outros
- Versão 1.9.0 (2e0f468)
- Histórico das etapas: MCP enxuto e seguro (etapa 38) (482f5c1)
- MCP enxuto e seguro: instruções 46% menores sem perder regras, descrições curtas, listas com limite, campos vazios omitidos, sem cópia duplicada da resposta, CPF e e-mail mascarados nos relatórios e orçamento de tamanho medido em teste (63b3d75)
- Histórico das etapas: estimativa do DAS (etapa 37) (e252aba)
- Migração do anexo do Simples renumerada para 0022 (a 0020 e a 0021 já estão na main) (ac1c344)
- Estimativa do DAS: MEI (valor fixo do ano) e Simples (Anexos III e V, RBT12 das notas de produção), no Histórico, no e-mail de fechamento ({das}) e no assistente; anexo do Simples no cadastro (migração 0020) (99e25d7)
- Governo falso: LimparRoteiro e DefinirRoteiroEventos com trava; os testes não mexem mais no roteiro sem o mutex (corrida com a fila) (9090c5c)
- Teste: TestCompetenciaNoTopo calcula as datas a partir de hoje (a data fixa quebrou quando o certificado de teste passou a começar depois dela) (1b11195)


## v1.8.2 — 2026-12-05

### Outros
- Versão 1.8.2
- Notas recebidas: depois de uma busca que falhou, a automática tenta de novo em 30 minutos (não espera as 4 horas); assistente ganha buscar_notas_recebidas


## v1.8.1 — 2026-12-05

### Outros
- Versão 1.8.1
- E-mails: resumo em HTML com tabela e total, competência certa no {mes}, "Consumidor não identificado" e envio pelo assistente (emails_do_cliente, enviar_email)
- Notas recebidas: sempre manda o cnpjConsulta ao ADN (a busca automática falhava com REJEICAO sem código desde 03/11/2026)
- Honorários: a tela abre no mês em andamento quando o anterior não tem notas, e explica que as notas contam no mês da emissão (inclusive as retroativas)


## v1.8.0 — 2026-12-05

### Outros
- Versão 1.8.0
- Fila: "Tentar agora" (tela e assistente) sem corrida nem duplicidade, e hora da última e da próxima tentativa no resultado (9af741c, c6efe42)
- sefin: só HTTP/1.1 e com a renegociação TLS da Sefin de produção, que pede o certificado do cliente na rota /dps (d0b6955, 44ea2b1)
- Produção: testar_conexao com ambiente=producao sem trocar o ambiente do cliente; teste OK em produção vale no lugar da nota de teste para liberar a produção (c56797b, f6b6484)
- Teste TestCompetenciaNoTopo independente da data real (ca108da)


## v1.7.0 — 2026-12-04

### Outros
- Versão 1.7.0 (b82ba09)
- Conferência visual: ids próprios na janela de pessoa, Novo cliente só para quem cadastra, perfis dev-<nome> com o simulador (9ee304f)
- Junta as notas recebidas (Distribuição do ADN) e a procuração (034b298)
- Notas recebidas e procuração: distribuição de DF-e do ADN e certificado do escritório (ecaadad)
- Junta a NT 009 e o IBS/CBS do Simples (0150bd6)
- NT 009: leiaute da produção pela data oficial (07/12/2026), esquemas da produção restrita de 24/11/2026 e IBS/CBS do Simples Nacional na revisão (4f09e02)
- Junta a edição para as lojas (c357166)
- Edição para as lojas: build -tags loja (Mac App Store e Microsoft Store) sem aviso de versão nem "Baixar", assistente de IA que mostra o trecho para colar em vez de escrever na configuração de outros apps, Chaves nativas no macOS (porta CofreDoSistema), selo da edição em Sobre, empacotamento (entitlements + script da Mac App Store, AppxManifest + script do MSIX) e docs/lojas.md (e9cff4c)
- Junta as notas recorrentes (56251aa)
- Junta a exportação contábil (63e3fce)
- Notas recorrentes: modelos por cliente (aba Recorrentes) que viram rascunho no mês, uma vez por modelo e competência (repetir não duplica, rascunho apagado não volta sem pedir), botão no Lançar notas, lembrete e "gerar sozinho no dia" nos avisos do dia, origem na revisão e no histórico, e ferramentas no assistente (02178f3)
- Exportação contábil: "Exportar para a contabilidade" no Histórico (mês, cliente ou todos, formato), núcleo internal/exportacao com a nota neutra lida do XML autorizado e a porta Leiaute; planilha contábil completa (ISS, retenção, IBS/CBS, cotas do salão-parceiro) e ZIP dos XMLs com o cancelamento junto; canceladas com a data do cancelamento e cancelamentos de notas de meses anteriores (8a01ce0)
- README: equipe, portas para a versão web e licença (8a0f116)
- Equipe nas telas: login por pessoa, senha própria no primeiro acesso, Configurações → Equipe e menu conforme o papel; portas do frontend (transporte Wails/HTTP e plataforma) para a versão web; licença proprietária (94399ef)
- Equipe (multiusuário): papéis e permissões no núcleo (portas Sessao e Repositorio), senha por pessoa que abre o mesmo cofre, permissão conferida em todo método exposto, registro de uso com a pessoa (cb104f5)
- Histórico: "1 cancelada" no rodapé (0851ae4)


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
