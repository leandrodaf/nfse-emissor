# Como contribuir

Que bom que você quer ajudar o Notefy! Este guia é curto: o essencial para rodar,
testar e mandar um PR que entra sem sofrimento.

## Antes de começar

- **Falha de segurança** não vai em issue: veja o [SECURITY.md](SECURITY.md).
- **Bug ou ideia**: abra uma issue pelos modelos (Issues → New issue). Para mudança
  grande, combine na issue antes de programar.
- **Nunca** cole certificado, senha ou dado de cliente real em issue, PR, log ou teste.

## Preparar e rodar

O passo a passo de cada sistema (Go, Node, Wails, libxml2) está no README, em
"Preparar o ambiente". Com tudo instalado:

```bash
# Certificado de teste (senha 1234): só vale no perfil dev
go run ./cmd/gerarcertdev --cnpj 11.222.333/0001-81 --razao "EMPRESA TESTE" --saida teste.pfx

# App com recarga automática, banco e cofre separados e o governo simulado
NFSE_EMISSOR_PERFIL=dev NFSE_EMISSOR_SIMULAR=1 wails dev -tags webkit2_41
```

- `NFSE_EMISSOR_PERFIL=dev` separa banco e cofre do uso real. Para ter mais de um
  ambiente de teste, use `dev-<nome>` (ex.: `dev-conferencia`): cada nome tem banco e
  cofre próprios.
- `NFSE_EMISSOR_SIMULAR=1` manda as notas a um governo falso dentro do app: nada sai
  para a Receita.
- `-tags webkit2_41` é para Linux com WebKitGTK 4.1 (Ubuntu 24.04+); no macOS e no
  Windows, tire.

## Testes

```bash
go test -race -tags webkit2_41 ./...   # todos; nenhum acessa a rede
gofmt -l .                             # tem que sair vazio
go vet -tags webkit2_41 ./...
```

Alguns testes usam `xmlsec1` e `pdftotext` (poppler-utils), se estiverem instalados.
Bug corrigido vem com o teste que o pega; regra nova, com o teste da regra.

O CI roda tudo isso nos três sistemas (Linux, macOS e Windows). O PR só entra com o
**CI ok** verde.

## Regras do projeto

- **O frontend não tem regra de negócio.** Validação, cálculo, permissão e texto de
  erro ficam no Go (`internal/`); a tela só mostra o que o backend devolve.
- **Toda ação confere a permissão no backend.** Método novo exposto à tela entra na
  tabela de `internal/aplicacao/permissoes.go`; o teste `TestTodoMetodoTemPermissao`
  lê o código e falha se faltar algum ou se a permissão não bater.
- **Português em tudo**: código (nomes, comentários), mensagens, commits, PRs e
  documentação. Português do Brasil, com acentos.
- `internal/danfse/rfb` é cópia do gerador oficial da Receita: não edite à mão (use
  `scripts/atualizar-danfse-rfb.sh`).
- Nunca versione `.pfx`, bancos, backups, XMLs/PDFs de clientes ou `.env`.

## Pull request

- Um assunto por PR, com descrição do que muda e de como testou (o modelo ajuda).
- Commits em português, dizendo o que muda para quem usa ou para quem mantém.
- PR rascunho não roda o CI; marque "pronto para revisão" quando quiser rodar.

## Licença

O Notefy está sob a [PolyForm Shield 1.0.0](LICENSE). Ao mandar uma contribuição,
você concorda que ela fica sob a mesma licença.

## Conduta

Seja gentil e respeitoso. Valem as regras do [Código de Conduta](CODE_OF_CONDUCT.md).
