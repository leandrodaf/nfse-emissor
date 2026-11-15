-- Lançamento de notas, importações, confirmações da revisão e fila.

CREATE TABLE importacoes (
    id            INTEGER PRIMARY KEY,
    cliente_id    INTEGER REFERENCES clientes (id), -- NULL = arquivo com vários clientes
    -- Impressão digital do arquivo: o mesmo arquivo nunca é importado duas vezes.
    hash          TEXT    NOT NULL UNIQUE,
    nome_arquivo  TEXT    NOT NULL,
    linhas        INTEGER NOT NULL,
    importado_em  TEXT    NOT NULL
) STRICT;

CREATE TABLE notas (
    id                   INTEGER PRIMARY KEY,
    cliente_id           INTEGER NOT NULL REFERENCES clientes (id),
    data_servico         TEXT    NOT NULL,                    -- AAAA-MM-DD
    valor                INTEGER NOT NULL CHECK (valor > 0),  -- centavos
    servico_id           INTEGER NOT NULL DEFAULT 0,          -- 0 = padrão do cliente
    descricao            TEXT    NOT NULL DEFAULT '',
    tomador_doc          TEXT    NOT NULL DEFAULT '',
    tomador_nome         TEXT    NOT NULL DEFAULT '',
    tomador_email        TEXT    NOT NULL DEFAULT '',
    origem               TEXT    NOT NULL CHECK (origem IN ('manual', 'csv', 'colagem')),
    importacao_id        INTEGER REFERENCES importacoes (id),
    linha                INTEGER NOT NULL DEFAULT 0,
    alertas              TEXT    NOT NULL DEFAULT '[]',       -- JSON: dúvidas da importação
    estado               TEXT    NOT NULL DEFAULT 'rascunho'
                         CHECK (estado IN ('rascunho', 'na_fila', 'emitida', 'atencao')),
    dps_id               TEXT    UNIQUE REFERENCES dps (id),
    mensagem             TEXT    NOT NULL DEFAULT '',
    -- Fila
    enfileirada_em       TEXT,
    proxima_tentativa    TEXT,
    tentativas           INTEGER NOT NULL DEFAULT 0,
    consultas_negativas  INTEGER NOT NULL DEFAULT 0,
    versao               INTEGER NOT NULL DEFAULT 1,
    criado_em            TEXT    NOT NULL,
    atualizado_em        TEXT    NOT NULL
) STRICT;

CREATE INDEX notas_por_cliente ON notas (cliente_id, estado);
CREATE INDEX notas_fila ON notas (estado, enfileirada_em, id);

-- Só rascunho ainda sem número pode ser apagado: número de DPS nunca some.
CREATE TRIGGER notas_apagar_so_rascunho BEFORE DELETE ON notas
WHEN OLD.estado <> 'rascunho' OR OLD.dps_id IS NOT NULL
BEGIN
    SELECT RAISE(ABORT, 'só rascunho sem número pode ser apagado');
END;

-- Conteúdo da nota só muda enquanto é rascunho (na fila fica só leitura).
CREATE TRIGGER notas_conteudo_so_rascunho
BEFORE UPDATE OF cliente_id, data_servico, valor, servico_id, descricao, tomador_doc, tomador_nome, tomador_email ON notas
WHEN OLD.estado <> 'rascunho'
BEGIN
    SELECT RAISE(ABORT, 'nota fora de rascunho não pode ser alterada');
END;

-- Depois de numerada, a nota fica presa à mesma DPS para sempre.
CREATE TRIGGER notas_dps_imutavel BEFORE UPDATE OF dps_id ON notas
WHEN OLD.dps_id IS NOT NULL AND (NEW.dps_id IS NULL OR NEW.dps_id <> OLD.dps_id)
BEGIN
    SELECT RAISE(ABORT, 'a DPS de uma nota numerada não muda');
END;

-- Respostas às perguntas da revisão ("sim, está certo"): só inclusão.
CREATE TABLE confirmacoes (
    id             INTEGER PRIMARY KEY,
    -- Sem chave estrangeira de propósito: o histórico fica mesmo se o rascunho for apagado.
    nota_id        INTEGER NOT NULL,
    chave          TEXT    NOT NULL,   -- identifica a pergunta e os dados que ela viu
    pergunta       TEXT    NOT NULL,
    usuario        TEXT    NOT NULL,
    confirmada_em  TEXT    NOT NULL,
    UNIQUE (nota_id, chave)
) STRICT;

CREATE TRIGGER confirmacoes_so_inclui_upd BEFORE UPDATE ON confirmacoes
BEGIN
    SELECT RAISE(ABORT, 'confirmação não pode ser alterada');
END;

CREATE TRIGGER confirmacoes_so_inclui_del BEFORE DELETE ON confirmacoes
BEGIN
    SELECT RAISE(ABORT, 'confirmação não pode ser apagada');
END;

CREATE TABLE configuracoes (
    chave  TEXT PRIMARY KEY,
    valor  TEXT NOT NULL
) STRICT;
