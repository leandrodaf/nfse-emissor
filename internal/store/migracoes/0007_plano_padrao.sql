-- Plano padrão do escritório: vale para todo cliente que não tem plano
-- próprio. No cliente, uma linha com usa_padrao = 1 diz "a partir deste mês,
-- seguir o padrão" (o histórico de vigências continua valendo).

ALTER TABLE planos_honorario ADD COLUMN usa_padrao INTEGER NOT NULL DEFAULT 0 CHECK (usa_padrao IN (0, 1));

CREATE TABLE planos_padrao (
    id                 INTEGER PRIMARY KEY,
    vigencia           TEXT    NOT NULL UNIQUE CHECK (length(vigencia) = 7),
    valor_ate          INTEGER NOT NULL CHECK (valor_ate >= 0),
    limite             INTEGER NOT NULL CHECK (limite >= 0),
    valor_acima        INTEGER NOT NULL CHECK (valor_acima >= 0),
    mensalidade        INTEGER NOT NULL DEFAULT 0 CHECK (mensalidade >= 0),
    minimo             INTEGER NOT NULL DEFAULT 0 CHECK (minimo >= 0),
    canceladas_contam  INTEGER NOT NULL DEFAULT 1 CHECK (canceladas_contam IN (0, 1)),
    criado_em          TEXT    NOT NULL,
    atualizado_em      TEXT    NOT NULL
) STRICT;
