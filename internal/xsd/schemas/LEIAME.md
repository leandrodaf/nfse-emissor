# Esquemas XSD oficiais da NFS-e nacional

Cópia sem alteração dos pacotes publicados em gov.br/nfse → Biblioteca → Documentação técnica.
As pastas têm o nome do leiaute (`ambiente.Leiaute`), não do ambiente: a produção
troca de pacote numa data publicada pelo governo.

| Pasta | Pacote | Onde | Vale para |
|---|---|---|---|
| `nt004/` | NFSe-ESQUEMAS_XSD-v1.01-20260209 (`esquemas-xsd-v1.01-20260209.zip`, pasta `Schemas/1.01`) | Documentação atual → Esquemas XSD | produção até 06/12/2026 |
| `nt009/` | Esquemas XSD Produção Restrita 20261124 (`esquemas-xsd-producao-restrita-20261124.zip`) | Produção restrita → Esquemas XSD | produção restrita; produção a partir de 07/12/2026 |

O pacote `PRODREST-v1.01-20261020` (release 1 da NT 009) foi substituído pelo
20261124: só `tiposComplexos_v1.01.xsd` e `tiposSimples_v1.01.xsd` mudaram.

## Por que a produção troca em 07/12/2026

A NT 009 (SE/CGNFS-e, v1.02 de 23/10/2026, em Documentação técnica → RTC) é
implantada em releases. A notícia "CGNFS-e informa: disponibilizado no ambiente
de testes o Release 2 das evoluções da Nota Técnica 009" (gov.br/nfse → Notícias)
traz o cronograma: releases 1, 2 e 3 em produção em 07/12/2026; release 4
(Simples Nacional, item 2.4) em 24/12/2026 nos dois ambientes. A data fica em
`ambiente.NT009NaProducao`; a escolha do leiaute usa a hora da emissão (dhEmi).

Até a data desta cópia o governo **não publicou** um pacote de produção novo
("Documentação atual" ainda traz o v1.01-20260209). A produção a partir de
07/12/2026 é validada com o pacote da produção restrita das mesmas releases.
Quando o pacote de produção sair, compare-o com `nt009/`; se diferir, crie a
pasta dele e ajuste `ambiente.Leiaute` e `pastaDoLeiaute` em `xsd.go`.

A release 3 (condomínios, série da DPS na chave da NFS-e, grupo `emitRepres`)
não muda a DPS que o app monta. A release 4 (`regApIBSCBSSN`, `cAtvSN`,
`opSimpNac` = 4) ainda não tem esquema publicado: o app não envia esses campos.

## Diferenças que importam para o app

NT 009 (`nt009/`) em relação à NT 004 (`nt004/`):

- `finNFSe` (finalidade, `0` = NFS-e regular) é obrigatório em `infDPS` (item 2.2).
- `indDest` é obrigatório em `infDPS`, logo depois de `toma` (item 2.11); saiu do
  grupo `IBSCBS`.
- `cNBS` vem antes de `xDescServ`.
- `CST` e `cClassTrib` ficam direto em `IBSCBS/valores/trib` (item 2.16); o
  `gIBSCBS` e o `cIndOp` passam a ser opcionais no esquema (dependem do CST).
- `TSCNPJ` e o `Id` da DPS aceitam CNPJ alfanumérico (`[0-9A-Z]{14}`).
- `TSSerieDPS` corrigido: o pacote da NT 004 usa `^0{0,4}\d{1,5}$`; em XSD, `^` e `$`
  não são âncoras, e a libxml2 os exige como caracteres (testado: recusa a série `1`).
  O app corrige esse padrão só na cópia temporária usada para compilar (veja `correcoes`
  em `xsd.go`); os arquivos aqui ficam idênticos aos oficiais.
- Grupos novos que o app não usa: condomínios, comércio exterior refeito,
  `vAjusteBCIBSCBSComExt`, município do evento.

Ao trocar de pacote, rode `go test ./internal/xsd/ ./internal/dps/` — os XMLs de
referência de `internal/dps/testdata` precisam continuar válidos no leiaute correspondente.
