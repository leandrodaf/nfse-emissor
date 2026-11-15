-- Cadastro de clientes (prestadores), serviços e certificados.

CREATE TABLE clientes (
    id                   INTEGER PRIMARY KEY,
    cnpj                 TEXT    NOT NULL UNIQUE,
    razao_social         TEXT    NOT NULL,
    inscricao_municipal  TEXT    NOT NULL DEFAULT '',
    email                TEXT    NOT NULL DEFAULT '',
    telefone             TEXT    NOT NULL DEFAULT '',
    municipio            TEXT    NOT NULL CHECK (length(municipio) = 7),
    regime               INTEGER NOT NULL CHECK (regime IN (2, 3)),
    apuracao             INTEGER NOT NULL DEFAULT 0 CHECK (apuracao BETWEEN 0 AND 3),
    -- % aproximado de tributos do Simples, em centésimos (6,00% = 600); NULL = não informado
    percentual_sn        INTEGER CHECK (percentual_sn BETWEEN 0 AND 9999),
    serie                INTEGER NOT NULL CHECK (serie BETWEEN 1 AND 49999),
    ambiente             INTEGER NOT NULL DEFAULT 2 CHECK (ambiente IN (1, 2)),
    criado_em            TEXT    NOT NULL,
    atualizado_em        TEXT    NOT NULL,
    -- MEI nunca tem apuração nem % do Simples
    CHECK (regime = 3 OR (apuracao = 0 AND percentual_sn IS NULL))
) STRICT;

CREATE TABLE servicos (
    id             INTEGER PRIMARY KEY,
    cliente_id     INTEGER NOT NULL REFERENCES clientes (id),
    apelido        TEXT    NOT NULL COLLATE NOCASE,
    ctribnac       TEXT    NOT NULL CHECK (length(ctribnac) = 6),
    cnbs           TEXT    NOT NULL DEFAULT '',
    descricao      TEXT    NOT NULL,
    valor_padrao   INTEGER CHECK (valor_padrao > 0), -- centavos; NULL = sem valor padrão
    padrao         INTEGER NOT NULL DEFAULT 0 CHECK (padrao IN (0, 1)),
    UNIQUE (cliente_id, apelido)
) STRICT;

-- No máximo um serviço padrão por cliente.
CREATE UNIQUE INDEX servicos_um_padrao ON servicos (cliente_id) WHERE padrao = 1;

-- Certificado A1 de cada cliente: o .pfx e a senha só existem cifrados (cofre).
CREATE TABLE certificados (
    cliente_id     INTEGER PRIMARY KEY REFERENCES clientes (id),
    pfx_cifrado    BLOB    NOT NULL,
    senha_cifrada  BLOB    NOT NULL,
    titular        TEXT    NOT NULL,
    emissor        TEXT    NOT NULL,
    cnpj           TEXT    NOT NULL,
    valido_de      TEXT    NOT NULL,
    valido_ate     TEXT    NOT NULL,
    importado_em   TEXT    NOT NULL
) STRICT;
