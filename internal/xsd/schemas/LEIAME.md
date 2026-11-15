# Esquemas XSD oficiais da NFS-e nacional

Cópia sem alteração dos pacotes publicados em gov.br/nfse → Biblioteca → Documentação técnica.

| Pasta | Pacote | Onde |
|---|---|---|
| `producao/` | NFSe-ESQUEMAS_XSD-v1.01-20260209 (pasta `Schemas/1.01`) | Documentação atual → Esquemas XSD |
| `producao-restrita/` | NFSe-ESQUEMAS_XSD-PRODREST-v1.01-20261020 | Produção restrita → Esquemas XSD |

Diferenças que importam para o app (produção restrita é mais nova):

- `TSCNPJ` e o `Id` da DPS aceitam CNPJ alfanumérico (`[0-9A-Z]{14}`).
- `TSSerieDPS` corrigido: o pacote de produção usa `^0{0,4}\d{1,5}$`; em XSD, `^` e `$`
  não são âncoras, e a libxml2 os exige como caracteres (testado: recusa a série `1`).
  O app corrige esse padrão só na cópia temporária usada para compilar (veja `correcoes`
  em `xsd.go`); os arquivos aqui ficam idênticos aos oficiais.
- `finNFSe` (finalidade, `0` = NFS-e regular) passou a ser obrigatório em `infDPS`.
  O montador da DPS escolhe o leiaute pelo ambiente (`leiautePara` em `internal/dps`).
- Grupo IBS/CBS com vários campos que passaram a ser opcionais.

Ao trocar de pacote, rode `go test ./internal/xsd/` — os XMLs de referência de
`internal/dps/testdata` precisam continuar válidos no ambiente correspondente.
