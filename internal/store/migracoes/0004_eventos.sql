-- Eventos da NFS-e (cancelamento), registro de uso e data de emissão.

ALTER TABLE notas ADD COLUMN emitida_em TEXT;
UPDATE notas SET emitida_em = atualizado_em WHERE estado = 'emitida';

CREATE TABLE eventos (
    id             INTEGER PRIMARY KEY,
    nota_id        INTEGER NOT NULL REFERENCES notas (id),
    tipo           TEXT    NOT NULL,                     -- 101101 = cancelamento
    estado         TEXT    NOT NULL CHECK (estado IN ('enviando', 'incerto', 'registrado', 'rejeitado')),
    motivo         TEXT    NOT NULL,                     -- cMotivo: 1, 2 ou 9
    justificativa  TEXT    NOT NULL,
    -- Quem originou: pedido do cliente ou erro do escritório (decide o honorário).
    origem         TEXT    NOT NULL CHECK (origem IN ('cliente', 'escritorio')),
    id_pedido      TEXT    NOT NULL DEFAULT '',
    xml_pedido     BLOB,
    xml_evento     BLOB,
    mensagem       TEXT    NOT NULL DEFAULT '',
    usuario        TEXT    NOT NULL,
    versao         INTEGER NOT NULL DEFAULT 1,
    criado_em      TEXT    NOT NULL,
    atualizado_em  TEXT    NOT NULL,
    -- Um evento de cada tipo por nota: a mesma linha é a trava contra cancelamento em dobro.
    UNIQUE (nota_id, tipo)
) STRICT;

-- Evento registrado no governo não volta atrás.
CREATE TRIGGER eventos_registrado_imutavel BEFORE UPDATE ON eventos
WHEN OLD.estado = 'registrado'
BEGIN
    SELECT RAISE(ABORT, 'evento registrado não pode ser alterado');
END;

CREATE TRIGGER eventos_nunca_apaga BEFORE DELETE ON eventos
BEGIN
    SELECT RAISE(ABORT, 'evento nunca é apagado');
END;

-- Registro de uso: quem fez o quê, quando e com qual certificado. Só inclusão.
CREATE TABLE auditoria (
    id          INTEGER PRIMARY KEY,
    quando      TEXT    NOT NULL,
    usuario     TEXT    NOT NULL,
    acao        TEXT    NOT NULL,
    cliente_id  INTEGER,
    nota_id     INTEGER,
    detalhe     TEXT    NOT NULL DEFAULT ''
) STRICT;

CREATE INDEX auditoria_por_nota ON auditoria (nota_id);
CREATE INDEX auditoria_por_cliente ON auditoria (cliente_id, quando);

CREATE TRIGGER auditoria_so_inclui_upd BEFORE UPDATE ON auditoria
BEGIN
    SELECT RAISE(ABORT, 'registro de uso não pode ser alterado');
END;

CREATE TRIGGER auditoria_so_inclui_del BEFORE DELETE ON auditoria
BEGIN
    SELECT RAISE(ABORT, 'registro de uso não pode ser apagado');
END;
