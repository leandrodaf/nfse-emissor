-- E-mails para o dono da empresa: preferências por cliente e a fila de
-- e-mails. A chave (tipo + cliente + lote, dia ou mês) é única: o mesmo
-- resumo nunca é preparado duas vezes.

CREATE TABLE preferencias_email (
    cliente_id     INTEGER PRIMARY KEY REFERENCES clientes (id),
    destinos       TEXT    NOT NULL DEFAULT '',  -- e-mails separados por vírgula
    quando         TEXT    NOT NULL DEFAULT 'lote' CHECK (quando IN ('lote', 'diario', 'fechamento')),
    anexos         INTEGER NOT NULL DEFAULT 1 CHECK (anexos IN (0, 1)),
    xmls           INTEGER NOT NULL DEFAULT 0 CHECK (xmls IN (0, 1)),
    automatico     INTEGER NOT NULL DEFAULT 0 CHECK (automatico IN (0, 1)), -- 0 = confere a prévia antes
    pix            TEXT    NOT NULL DEFAULT '',
    -- Só lotes, dias e meses a partir daqui geram e-mail (ligar não manda o passado).
    ativo_desde    TEXT    NOT NULL,
    atualizado_em  TEXT    NOT NULL
) STRICT;

CREATE TABLE emails (
    id                 INTEGER PRIMARY KEY,
    chave              TEXT    NOT NULL UNIQUE,
    cliente_id         INTEGER NOT NULL REFERENCES clientes (id),
    tipo               TEXT    NOT NULL CHECK (tipo IN ('lote', 'diario', 'fechamento')),
    referencia         TEXT    NOT NULL, -- lote: enfileirada_em; diário: AAAA-MM-DD; fechamento: AAAA-MM
    estado             TEXT    NOT NULL CHECK (estado IN ('previa', 'na_fila', 'enviando', 'enviado', 'falhou', 'incerto', 'descartado')),
    teste              INTEGER NOT NULL DEFAULT 0 CHECK (teste IN (0, 1)), -- notas de teste (sem valor fiscal)
    para               TEXT    NOT NULL,
    assunto            TEXT    NOT NULL,
    corpo              TEXT    NOT NULL,
    anexos             INTEGER NOT NULL DEFAULT 0 CHECK (anexos IN (0, 1)),
    xmls               INTEGER NOT NULL DEFAULT 0 CHECK (xmls IN (0, 1)),
    tentativas         INTEGER NOT NULL DEFAULT 0,
    proxima_tentativa  TEXT,
    mensagem           TEXT    NOT NULL DEFAULT '',
    criado_em          TEXT    NOT NULL,
    enviado_em         TEXT,
    atualizado_em      TEXT    NOT NULL
) STRICT;

CREATE INDEX emails_por_cliente ON emails (cliente_id, id);
CREATE INDEX emails_fila ON emails (estado, proxima_tentativa);

-- E-mail enviado é registro: não muda e nada é apagado.
CREATE TRIGGER emails_enviado_imutavel BEFORE UPDATE ON emails
WHEN OLD.estado = 'enviado'
BEGIN
    SELECT RAISE(ABORT, 'e-mail enviado não pode ser alterado');
END;

CREATE TRIGGER emails_nunca_apaga BEFORE DELETE ON emails
BEGIN
    SELECT RAISE(ABORT, 'e-mail nunca é apagado (descarte muda o estado)');
END;

CREATE INDEX notas_lote ON notas (cliente_id, enfileirada_em);
