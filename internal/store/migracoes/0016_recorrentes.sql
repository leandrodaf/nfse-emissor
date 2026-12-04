-- Notas recorrentes: modelos por cliente que viram RASCUNHO no mês (nunca
-- emitem sozinhos; a emissão passa pela Revisão de sempre).
CREATE TABLE recorrentes (
    id                INTEGER PRIMARY KEY,
    cliente_id        INTEGER NOT NULL REFERENCES clientes (id),
    nome              TEXT    NOT NULL,
    tomador_doc       TEXT    NOT NULL DEFAULT '',
    tomador_nome      TEXT    NOT NULL DEFAULT '',
    tomador_email     TEXT    NOT NULL DEFAULT '',
    servico_id        INTEGER NOT NULL DEFAULT 0,           -- 0 = padrão do cliente
    valor             INTEGER NOT NULL CHECK (valor > 0),   -- centavos
    descricao         TEXT    NOT NULL DEFAULT '',          -- com {mes}, {ano}, {competencia}
    dia               INTEGER NOT NULL CHECK (dia BETWEEN 0 AND 28), -- 0 = último dia do mês
    inicio            TEXT    NOT NULL,                     -- AAAA-MM
    fim               TEXT    NOT NULL DEFAULT '',          -- AAAA-MM; vazio = sem fim
    ativo             INTEGER NOT NULL DEFAULT 1 CHECK (ativo IN (0, 1)),
    profissional_cnpj TEXT    NOT NULL DEFAULT '',
    criado_em         TEXT    NOT NULL,
    atualizado_em     TEXT    NOT NULL
) STRICT;

CREATE INDEX recorrentes_por_cliente ON recorrentes (cliente_id);

-- Trava de idempotência: um modelo gera no máximo uma vez por competência.
-- Guarda o nome do modelo (a revisão e o histórico mostram "recorrente: X"
-- mesmo se o modelo for renomeado ou apagado depois).
CREATE TABLE recorrentes_geracoes (
    modelo_id    INTEGER NOT NULL,
    cliente_id   INTEGER NOT NULL,
    competencia  TEXT    NOT NULL,                          -- AAAA-MM
    nome_modelo  TEXT    NOT NULL,
    nota_id      INTEGER UNIQUE,                            -- NULL depois que o rascunho foi apagado
    situacao     TEXT    NOT NULL DEFAULT 'gerada' CHECK (situacao IN ('gerada', 'apagada')),
    gerada_em    TEXT    NOT NULL,
    usuario      TEXT    NOT NULL,
    PRIMARY KEY (modelo_id, competencia)
) STRICT;

CREATE INDEX recorrentes_geracoes_por_cliente ON recorrentes_geracoes (cliente_id, competencia);

-- Apagar o rascunho gerado registra a decisão: no mesmo mês ele não volta sozinho.
CREATE TRIGGER recorrentes_rascunho_apagado AFTER DELETE ON notas
BEGIN
    UPDATE recorrentes_geracoes SET nota_id = NULL, situacao = 'apagada' WHERE nota_id = OLD.id;
END;

-- Por cliente: "gerar sozinho no dia" (só cria os rascunhos; nunca emite).
CREATE TABLE recorrentes_clientes (
    cliente_id    INTEGER PRIMARY KEY REFERENCES clientes (id),
    gerar_sozinho INTEGER NOT NULL DEFAULT 0 CHECK (gerar_sozinho IN (0, 1))
) STRICT;
