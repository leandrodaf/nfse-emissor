-- Cada código de rejeição que o governo devolveu (spec: "cada rejeição nova do
-- governo fica registrada e vira candidata a regra de bloqueio").
CREATE TABLE rejeicoes (
    codigo       TEXT    PRIMARY KEY,
    descricao    TEXT    NOT NULL,
    vezes        INTEGER NOT NULL DEFAULT 1,
    primeira_em  TEXT    NOT NULL,
    ultima_em    TEXT    NOT NULL,
    ultima_dps   TEXT    NOT NULL DEFAULT ''
) STRICT;
