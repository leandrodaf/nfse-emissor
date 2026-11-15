-- Numeração e DPS. O identificador da DPS é a chave de idempotência:
-- uma vez atribuído, nunca muda e nunca é reaproveitado.

CREATE TABLE series_dps (
    cnpj            TEXT    NOT NULL,
    municipio       TEXT    NOT NULL,
    serie           INTEGER NOT NULL CHECK (serie BETWEEN 1 AND 49999),
    proximo_numero  INTEGER NOT NULL CHECK (proximo_numero >= 1),
    PRIMARY KEY (cnpj, municipio, serie)
) STRICT;

CREATE TABLE dps (
    id             TEXT    PRIMARY KEY CHECK (length(id) = 45),
    ambiente       INTEGER NOT NULL CHECK (ambiente IN (1, 2)),
    cnpj           TEXT    NOT NULL,
    municipio      TEXT    NOT NULL,
    serie          INTEGER NOT NULL,
    numero         INTEGER NOT NULL CHECK (numero >= 1),
    estado         TEXT    NOT NULL CHECK (estado IN ('assinada', 'enviando', 'incerta', 'emitida', 'rejeitada')),
    xml_assinado   BLOB    NOT NULL,
    chave_acesso   TEXT    UNIQUE,
    -- XML da NFS-e autorizada: fonte da verdade (o PDF é regerado a partir dele).
    nfse_xml       BLOB,
    versao         INTEGER NOT NULL DEFAULT 1,
    criado_em      TEXT    NOT NULL,
    atualizado_em  TEXT    NOT NULL,
    UNIQUE (cnpj, municipio, serie, numero)
) STRICT;

-- Nenhuma DPS é apagada: nota emitida só sai por cancelamento (evento).
CREATE TRIGGER dps_nunca_apaga BEFORE DELETE ON dps
BEGIN
    SELECT RAISE(ABORT, 'DPS nunca é apagada');
END;

-- Identidade da DPS é imutável.
CREATE TRIGGER dps_identidade_imutavel
BEFORE UPDATE OF id, ambiente, cnpj, municipio, serie, numero ON dps
BEGIN
    SELECT RAISE(ABORT, 'identidade da DPS não pode mudar');
END;

-- O XML só pode ser trocado na correção de uma DPS rejeitada (mesmo número,
-- porque nenhuma NFS-e foi gerada). Em qualquer outro estado, é o XML que foi
-- (ou pode ter sido) enviado e precisa ficar como está.
CREATE TRIGGER dps_xml_imutavel
BEFORE UPDATE OF xml_assinado ON dps
WHEN OLD.estado <> 'rejeitada'
BEGIN
    SELECT RAISE(ABORT, 'XML da DPS só muda na correção de uma rejeitada');
END;

-- Histórico de tentativas de envio: só recebe inclusões.
CREATE TABLE tentativas_dps (
    id         INTEGER PRIMARY KEY,
    dps_id     TEXT    NOT NULL REFERENCES dps (id),
    quando     TEXT    NOT NULL,
    resultado  TEXT    NOT NULL,
    detalhe    TEXT    NOT NULL DEFAULT ''
) STRICT;

CREATE INDEX tentativas_dps_por_dps ON tentativas_dps (dps_id);

CREATE TRIGGER tentativas_so_inclui_upd BEFORE UPDATE ON tentativas_dps
BEGIN
    SELECT RAISE(ABORT, 'histórico de tentativas não pode ser alterado');
END;

CREATE TRIGGER tentativas_so_inclui_del BEFORE DELETE ON tentativas_dps
BEGIN
    SELECT RAISE(ABORT, 'histórico de tentativas não pode ser apagado');
END;
