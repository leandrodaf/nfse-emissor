-- Honorários (Tela 6): plano por cliente com vigência, fechamento do mês
-- congelado e ajustes de cancelamentos feitos depois do fechamento.
-- Dinheiro em centavos inteiros.

CREATE TABLE planos_honorario (
    id                 INTEGER PRIMARY KEY,
    cliente_id         INTEGER NOT NULL REFERENCES clientes (id),
    vigencia           TEXT    NOT NULL CHECK (length(vigencia) = 7), -- AAAA-MM: vale a partir deste mês
    valor_ate          INTEGER NOT NULL CHECK (valor_ate >= 0),
    limite             INTEGER NOT NULL CHECK (limite >= 0),
    valor_acima        INTEGER NOT NULL CHECK (valor_acima >= 0),
    mensalidade        INTEGER NOT NULL DEFAULT 0 CHECK (mensalidade >= 0),
    minimo             INTEGER NOT NULL DEFAULT 0 CHECK (minimo >= 0),
    canceladas_contam  INTEGER NOT NULL DEFAULT 1 CHECK (canceladas_contam IN (0, 1)),
    criado_em          TEXT    NOT NULL,
    atualizado_em      TEXT    NOT NULL,
    UNIQUE (cliente_id, vigencia)
) STRICT;

-- Um fechamento por cliente e mês. Os números ficam congelados (plano, cálculo
-- e a lista de notas como estavam); só o status de cobrança muda.
CREATE TABLE fechamentos (
    id           INTEGER PRIMARY KEY,
    cliente_id   INTEGER NOT NULL REFERENCES clientes (id),
    mes          TEXT    NOT NULL CHECK (length(mes) = 7),
    plano        TEXT    NOT NULL,  -- JSON do plano usado
    calculo      TEXT    NOT NULL,  -- JSON do cálculo
    notas        TEXT    NOT NULL,  -- JSON das notas do mês (com "contou")
    ajustes      TEXT    NOT NULL DEFAULT '[]', -- JSON dos ajustes incluídos
    total        INTEGER NOT NULL,
    status       TEXT    NOT NULL DEFAULT 'pendente' CHECK (status IN ('pendente', 'cobrado', 'pago')),
    usuario      TEXT    NOT NULL,
    fechado_em   TEXT    NOT NULL,
    cobrado_em   TEXT,
    pago_em      TEXT,
    UNIQUE (cliente_id, mes)
) STRICT;

CREATE TRIGGER fechamentos_congelados
BEFORE UPDATE OF cliente_id, mes, plano, calculo, notas, ajustes, total, usuario, fechado_em ON fechamentos
BEGIN
    SELECT RAISE(ABORT, 'mês fechado: os números não mudam');
END;

CREATE TRIGGER fechamentos_nunca_apaga BEFORE DELETE ON fechamentos
BEGIN
    SELECT RAISE(ABORT, 'fechamento nunca é apagado');
END;

-- Nota contada num mês já fechado e cancelada depois (sem contar mais): a
-- diferença entra no próximo fechamento do cliente. Uma por nota.
CREATE TABLE ajustes_honorario (
    id            INTEGER PRIMARY KEY,
    cliente_id    INTEGER NOT NULL REFERENCES clientes (id),
    nota_id       INTEGER NOT NULL UNIQUE REFERENCES notas (id),
    mes_origem    TEXT    NOT NULL,
    mes_aplicado  TEXT,              -- NULL = ainda não entrou num fechamento
    valor         INTEGER NOT NULL,  -- negativo = crédito do cliente
    descricao     TEXT    NOT NULL,
    criado_em     TEXT    NOT NULL
) STRICT;

CREATE TRIGGER ajustes_so_aplica BEFORE UPDATE ON ajustes_honorario
WHEN OLD.mes_aplicado IS NOT NULL
  OR NEW.cliente_id <> OLD.cliente_id OR NEW.nota_id <> OLD.nota_id OR NEW.mes_origem <> OLD.mes_origem
  OR NEW.valor <> OLD.valor
BEGIN
    SELECT RAISE(ABORT, 'ajuste aplicado não muda');
END;

CREATE TRIGGER ajustes_nunca_apaga BEFORE DELETE ON ajustes_honorario
BEGIN
    SELECT RAISE(ABORT, 'ajuste nunca é apagado');
END;
