-- Salão-parceiro (Lei 13.352/2016): o cliente pode ligar o regime e cadastrar
-- os profissionais-parceiros; a nota aponta o profissional e o app divide o
-- valor em cotas (centavos inteiros; a sobra fica com o salão).
ALTER TABLE clientes ADD COLUMN salao_parceiro INTEGER NOT NULL DEFAULT 0 CHECK (salao_parceiro IN (0, 1));
ALTER TABLE notas ADD COLUMN profissional_cnpj TEXT NOT NULL DEFAULT '';

CREATE TABLE profissionais (
    id          INTEGER PRIMARY KEY,
    cliente_id  INTEGER NOT NULL REFERENCES clientes (id),
    nome        TEXT    NOT NULL,
    cnpj        TEXT    NOT NULL,
    cota        INTEGER NOT NULL CHECK (cota BETWEEN 1 AND 9999), -- % do profissional, em centésimos
    criado_em   TEXT    NOT NULL,
    UNIQUE (cliente_id, cnpj)
) STRICT;
