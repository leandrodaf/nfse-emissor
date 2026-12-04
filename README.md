<p align="center">
  <img src="docs/imagens/banner.jpg" alt="Notefy: emita as NFS-e de todos os clientes do escritório, sem erro e sem nota duplicada" width="100%" />
</p>

<p align="center">
  <a href="https://github.com/leandrodaf/nfse-emissor/releases/latest"><img alt="Última versão" src="https://img.shields.io/github/v/release/leandrodaf/nfse-emissor?label=vers%C3%A3o&color=516ef2" /></a>
  <a href="https://github.com/leandrodaf/nfse-emissor/releases"><img alt="Downloads" src="https://img.shields.io/github/downloads/leandrodaf/nfse-emissor/total?label=downloads&color=3e94f8" /></a>
  <a href="https://github.com/leandrodaf/nfse-emissor/actions/workflows/ci.yml"><img alt="CI" src="https://github.com/leandrodaf/nfse-emissor/actions/workflows/ci.yml/badge.svg" /></a>
  <a href="https://scorecard.dev/viewer/?uri=github.com/leandrodaf/nfse-emissor"><img alt="OpenSSF Scorecard" src="https://api.scorecard.dev/projects/github.com/leandrodaf/nfse-emissor/badge" /></a>
  <img alt="Windows, macOS e Linux" src="https://img.shields.io/badge/Windows%20%C2%B7%20macOS%20%C2%B7%20Linux-8178ff" />
  <a href="LICENSE"><img alt="Licença PolyForm Shield 1.0.0" src="https://img.shields.io/badge/licen%C3%A7a-PolyForm%20Shield-555" /></a>
</p>

<h3 align="center">
  O emissor de NFS-e feito para escritório de contabilidade.<br/>
  Grátis, no seu computador, e com o certificado dos clientes guardado com você.
</h3>

<p align="center">
  🌐 <a href="https://leandrodaf.github.io/nfse-emissor/"><b>Conheça o Notefy e teste no navegador</b></a>
</p>

<p align="center">
  <a href="https://github.com/leandrodaf/nfse-emissor/releases/latest/download/Notefy-instalador-windows.exe"><b>⬇️ Baixar para Windows</b></a> &nbsp;·&nbsp;
  <a href="https://github.com/leandrodaf/nfse-emissor/releases/latest/download/Notefy-macos.dmg"><b>⬇️ Baixar para macOS</b></a> &nbsp;·&nbsp;
  <a href="https://github.com/leandrodaf/nfse-emissor/releases/latest"><b>⬇️ Baixar para Linux</b></a>
</p>

---

## Por que o Notefy existe

Desde **1º de novembro de 2026**, toda empresa do **Simples Nacional** e todo **MEI** emitem NFS-e pelo **Emissor Nacional**. Para quem cuida de dezenas de clientes, isso virou rotina pesada: entrar empresa por empresa, digitar nota por nota, torcer para o portal não cair e conferir no fim do mês se nada saiu repetido.

O Notefy resolve isso. Você cola a planilha do cliente, o app confere tudo **antes** de mandar para o governo e emite o lote inteiro sozinho, em segundo plano. Se a internet ou o governo cair no meio, ele espera, retoma e **nunca emite a mesma nota duas vezes**.

> 💬 Se emitir nota por nota no portal está tomando a sua tarde inteira, o Notefy nasceu para acabar com isso.

## O que dá para fazer

### 📋 Lançar o mês inteiro de uma vez
Cole as linhas direto do Excel, importe um CSV (até com vários clientes no mesmo arquivo) ou digite na tabela. Valores, CPF, CNPJ e datas no jeito brasileiro, com máscara em todo campo.

<img src="docs/imagens/02-lancar-notas.png" alt="Tela de lançamento de notas com várias linhas, tomadores e profissionais do salão-parceiro" width="100%" />

### ✅ Revisão que segura o erro antes do governo
Antes de emitir, cada nota passa por um pente-fino: **bloqueia** o que o governo vai rejeitar, **pergunta** o que pode ser engano (lote muito maior que o normal, primeira nota em produção, limite do MEI chegando) e **avisa** o resto. Dá para corrigir ali mesmo e ver a prévia do PDF.

<img src="docs/imagens/03-revisao.png" alt="Revisão do lote com cotas do salão-parceiro e aviso de nota sem CPF" width="100%" />

### 🚀 Emissão em segundo plano que nunca duplica
A fila manda as notas sozinha, várias empresas ao mesmo tempo. Caiu a internet? Pausa e volta quando ela voltar. O governo ficou mudo? O Notefy **consulta antes de reenviar** e só registra o que de fato saiu. Os testes simulam o app fechando em cada passo do envio.

<img src="docs/imagens/04-resultado-do-lote.png" alt="Resultado do lote com notas emitidas e chave de acesso" width="100%" />

### 📥 Notas recebidas, sem pedir nada ao cliente
O Notefy busca no Sistema Nacional as notas em que o cliente aparece, inclusive as que ele **recebeu** como tomador e as emitidas **fora do Notefy** (pelo portal ou por outro sistema). Dá para usar o certificado do cliente ou a **procuração eletrônica** com o certificado do escritório.

<img src="docs/imagens/05-notas-recebidas.png" alt="Notas recebidas do cliente com aviso de nota emitida fora do Notefy" width="100%" />

### 🔁 Notas recorrentes
Mensalidade, aluguel, plano de academia: crie o modelo uma vez e o Notefy prepara o rascunho todo mês, no dia certo. Nada sai sem passar pela revisão, e gerar duas vezes não duplica.

<img src="docs/imagens/06-notas-recorrentes.png" alt="Modelos recorrentes de um personal trainer" width="100%" />

### 🗂️ Histórico, PDF oficial e exportação para a contabilidade
Todas as notas com filtro por cliente, mês e situação, a **linha do tempo** de cada nota (quem lançou, quem emitiu, com qual certificado), o **DANFSe oficial** gerado no seu computador, cancelamento seguro e exportação do mês em planilha completa ou ZIP dos XMLs. O Domínio e o Alterdata importam o XML nacional direto.

<p>
  <img src="docs/imagens/07-historico.png" alt="Histórico de notas emitidas" width="49%" />
  <img src="docs/imagens/09-danfse.png" alt="DANFSe oficial gerado pelo Notefy" width="49%" />
</p>
<p>
  <img src="docs/imagens/08-detalhe-da-nota.png" alt="Detalhe da nota com a linha do tempo" width="49%" />
  <img src="docs/imagens/10-exportar-contabilidade.png" alt="Exportar para a contabilidade" width="49%" />
</p>

### 💰 Honorários por faixa de notas
Defina o plano do escritório (por exemplo, R$ 6,00 por nota até 30 e R$ 4,00 acima, mais a mensalidade), feche o mês e mande o demonstrativo em PDF. Cancelamento depois do fechamento vira ajuste no mês seguinte, sozinho.

<img src="docs/imagens/11-honorarios.png" alt="Honorários do mês por cliente" width="100%" />

### 👥 Equipe com permissões
Cada pessoa entra com o próprio login. Os papéis são **Administrador**, **Operador**, **Financeiro** e **Só consulta**, e o app nunca deixa alguém fazer o que o papel não permite. O registro de uso mostra quem fez o quê em cada nota.

<img src="docs/imagens/13-configuracoes-equipe.png" alt="Equipe do escritório com papéis" width="100%" />

### ✨ Assistente de IA (opcional)
Recebeu os atendimentos do mês pelo WhatsApp? Cole a conversa no Claude, no ChatGPT ou no Cursor e diga _"lança as notas dessa conversa no Notefy"_. O assistente usa as mesmas regras da tela, pergunta o que faltar e **nunca emite sem a sua confirmação** dentro do app.

<img src="docs/imagens/14-assistente-de-ia.png" alt="Configuração do assistente de IA" width="100%" />

### E mais
- **Reforma Tributária (IBS/CBS):** tabelas oficiais da Receita, sugestão de CST e classificação por serviço e leiaute da **NT 009** já no ar.
- **Salão-parceiro (Lei 13.352/2016):** cota do salão e de cada profissional calculada e descrita na nota.
- **ISS retido** pelo tomador empresa, com a alíquota certa.
- **Limite anual** do MEI e do Simples acompanhado nota a nota.
- **E-mail** do PDF e do XML ao tomador e **resumo do mês ao dono** da empresa, pela conta do escritório ou pelo Gmail.
- **Backup criptografado** automático numa pasta ou no **Google Drive**, com restauração completa num computador novo.
- **Funciona sem internet** para lançar e revisar; as notas saem quando a conexão volta.
- **Modo claro e escuro**, com cara de app nativo no Windows, no macOS e no Linux.

<img src="docs/imagens/01-clientes-escuro.png" alt="Lista de clientes no modo escuro" width="100%" />

## Notefy × emitir direto no portal

| | Emissor Nacional (portal) | Notefy |
|---|:---:|:---:|
| Várias empresas sem sair e entrar de novo | — | ✅ |
| Lote por planilha, colagem do Excel ou CSV | — | ✅ |
| Confere tudo antes de enviar | — | ✅ |
| Garante que a nota nunca sai duplicada | — | ✅ |
| Espera o governo voltar e retoma sozinho | — | ✅ |
| Notas recebidas e emitidas fora, por cliente | parcial | ✅ |
| Honorários do escritório por faixa de notas | — | ✅ |
| Equipe com papéis e registro de quem fez o quê | parcial | ✅ |
| Preço | grátis | **grátis** |

## Para quem é

- **Escritórios de contabilidade** que emitem para vários clientes do **Simples Nacional** e **MEI**.
- Qualquer **prestador de serviço** do Simples ou MEI, em **qualquer município do Brasil**, já que todos estão no Sistema Nacional.

> ℹ️ O Notefy emite **NFS-e (nota de serviço)**. Venda de produto (NF-e/NFC-e) e empresas do **Lucro Presumido ou Real** ainda não são atendidas.

## Como começar

1. **Baixe e instale** pelos links lá em cima.
   - **Windows:** rode o instalador.
   - **macOS:** arraste para Aplicativos. Na primeira vez, abra com clique direito → Abrir, porque o app ainda não é assinado pela Apple.
   - **Linux:** `sudo apt install ./notefy_*.deb`
2. **Crie a senha mestra.** Ela protege os certificados neste computador.
3. **Cadastre o cliente**, importe o **certificado A1** (`.pfx`) e o serviço. O botão **"Sugerir pela tabela oficial"** preenche o IBS/CBS.
4. **Teste primeiro na produção restrita**, o ambiente de testes do governo, onde nada tem valor fiscal. Depois passe o cliente para **produção** em Configurações.
5. **Lance, revise e emita.** 🎉

Quer ver tudo funcionando sem certificado nem governo? Rode em modo de desenvolvimento com o **simulador** (veja o [guia de desenvolvimento](docs/desenvolvimento.md)).

## Segurança e privacidade

- **O certificado não sai do seu computador.** Ele fica num cofre criptografado (AES-256-GCM), com a chave protegida pela senha mestra e pelo cofre do próprio sistema (Credenciais do Windows, Chaves do macOS, Secret Service no Linux).
- **Não existe servidor do Notefy.** O app fala direto com o governo. Nada dos seus clientes passa por nós.
- **Backup cifrado** com uma senha só sua, antes de ir para a pasta ou para o Google Drive.
- **Código aberto para auditar:** você pode ler cada linha e conferir o que o app faz.
- Achou uma falha de segurança? Veja o [`SECURITY.md`](SECURITY.md) e avise em particular.

## Perguntas frequentes

**É grátis mesmo?**
Sim. Escritórios e empresas podem usar à vontade, sem limite de notas.

**Preciso de certificado digital?**
Sim, o governo exige certificado ICP-Brasil para emitir por sistema: o **A1 (`.pfx`)** de cada cliente ou, com **procuração eletrônica**, só o certificado do escritório. A emissão por procuração ainda está marcada **"em teste"**: confirme numa nota da produção restrita antes de usar em produção.

**Funciona na minha cidade?**
Para o **Simples Nacional e o MEI**, sim: desde novembro de 2026 todos emitem pelo Sistema Nacional, em qualquer município.

**E se o governo cair no meio do lote?**
O Notefy pausa, avisa a hora em que tenta de novo e retoma sozinho. Antes de reenviar ele consulta o governo, para nunca duplicar nem pular número.

**Posso usar no meu escritório e cobrar dos meus clientes pelo serviço?**
Pode. O que a licença não permite é usar o código do Notefy para fazer **outro produto concorrente** (outro emissor, SaaS ou API de emissão). Veja abaixo.

**O Notefy é do governo?**
Não. É um projeto independente, que usa as APIs públicas do Sistema Nacional da NFS-e.

## Para desenvolvedores

Go + [Wails](https://wails.io) no backend, React + TypeScript + Tailwind + shadcn/ui na interface, SQLite para os dados e libxml2 para conferir a DPS no XSD oficial antes de assinar e enviar. São 40 pacotes com testes, incluindo provas de consistência da fila e um governo simulado para rodar tudo sem rede.

- 📘 [Guia de desenvolvimento](docs/desenvolvimento.md): estrutura, como rodar, testes e build.
- 🤝 [Como contribuir](CONTRIBUTING.md)
- 🏪 [Publicação nas lojas](docs/lojas.md) (Mac App Store e Microsoft Store)
- 🗺️ [Histórico das etapas](docs/historico-das-etapas.md) e [CHANGELOG](CHANGELOG.md)

```bash
NFSE_EMISSOR_PERFIL=dev NFSE_EMISSOR_SIMULAR=1 wails dev -tags webkit2_41   # app com o governo simulado
go test -race -tags webkit2_41 ./...                                          # todos os testes, sem rede
```

## Licença

O código é aberto e o uso é livre, sob a [PolyForm Shield 1.0.0](https://polyformproject.org/licenses/shield/1.0.0) (texto completo em [`LICENSE`](LICENSE)). Em palavras simples (vale o texto da licença):

- ✅ **Pode:** usar de graça, inclusive no seu escritório ou na sua empresa, para emitir as notas dos seus clientes; estudar, modificar e compilar; compartilhar mantendo a licença e o aviso de copyright.
- 🚫 **Não pode:** usar este código, ou uma obra derivada, para oferecer um produto ou serviço que concorra com o Notefy, como outro emissor de NFS-e, um SaaS ou uma API de emissão, pago ou gratuito.

Para outro uso, fale com o autor. Componentes de terceiros e as licenças deles estão em [`TERCEIROS.md`](TERCEIROS.md).

O software é fornecido **sem garantia**: confira as notas antes de emitir em produção. As telas acima usam **empresas e pessoas fictícias**, no ambiente de testes.

---

<p align="center">
  Feito no Brasil por <a href="https://github.com/leandrodaf">Leandro Ferreira</a>, para quem passa o mês emitindo nota. 🇧🇷<br/>
  Gostou? Deixe uma ⭐ e mande para aquele contador amigo.
</p>
