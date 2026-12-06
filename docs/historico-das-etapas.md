# Histórico das etapas

Como o Notefy foi construído, etapa por etapa. As versões publicadas estão no [`CHANGELOG.md`](../CHANGELOG.md).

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
- Substituição de nota: "Substituir" no detalhe da nota emitida (motivo do
  leiaute, justificativa e quem originou) cria um rascunho ligado à original
  para corrigir; a DPS sai com o grupo subst e, quando a nova é emitida, a
  original recebe o evento 105102 na mesma transação, aparece como
  "Substituída" (PDF com a marca SUBSTITUÍDA) e sai do faturamento, do limite
  anual e dos honorários. Uma substituta por nota; não substitui nota
  cancelada nem com cancelamento em andamento.
- Estimativa do DAS: MEI pelo valor fixo do ano (5% do salário mínimo mais
  R$ 5,00 de ISS) e ME/EPP pela alíquota efetiva dos Anexos III ou V, com o
  RBT12 das notas de produção emitidas pelo app (sem canceladas nem
  substituídas; início de atividade proporcional). Anexo do Simples no cadastro
  do cliente, cartão "DAS estimado" no Histórico (cliente e mês filtrados) com
  o cálculo passo a passo, campo {das} no e-mail de fechamento e ferramenta
  estimativa_das no assistente. Sempre marcada como estimativa (o valor
  oficial é o do PGDAS-D/PGMEI).
- MCP enxuto e seguro: instruções do assistente 46% menores (mesmas regras;
  orientações de uma tarefa só foram para a descrição da ferramenta ou para o
  prompt), descrições e esquemas curtos, listas com limite e "mais: N", campos
  vazios omitidos, resposta sem a cópia estruturada duplicada do go-sdk, CPF
  do tomador e e-mail mascarados nos relatórios, e um teste de orçamento que
  falha se as instruções ou a lista de ferramentas crescerem além do teto.
- Página para o cliente: arquivo HTML autocontido (sem script nem recurso
  externo) com as notas do ano, resumo com uso do limite, tabela mês a mês,
  DAS do último mês, link de consulta pública de cada nota e o passo a passo
  para ver tudo no portal nacional com a conta gov.br; CPF do tomador
  mascarado e texto escapado. Botão em Notas emitidas e anexo opcional no
  e-mail de fechamento (migração 0023).
- Falta o primeiro envio real na produção restrita com um certificado de cliente.
