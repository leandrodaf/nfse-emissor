-- Notas recebidas (distribuição de DF-e do ADN) e procuração eletrônica.

-- Como o Notefy fala com o governo por cliente. Sem linha = certificado do
-- próprio cliente (como sempre foi).
CREATE TABLE acesso_governo (
    cliente_id             INTEGER PRIMARY KEY REFERENCES clientes (id),
    modo                   TEXT    NOT NULL CHECK (modo IN ('proprio', 'procuracao')),
    -- emissão e cancelamento também pelo certificado do escritório (em teste)
    emitir_por_procuracao  INTEGER NOT NULL DEFAULT 0 CHECK (emitir_por_procuracao IN (0, 1)),
    atualizado_em          TEXT    NOT NULL,
    CHECK (modo = 'procuracao' OR emitir_por_procuracao = 0)
) STRICT;

-- Certificado do escritório (o procurador): no máximo um. O .pfx e a senha
-- só existem cifrados (cofre), como os dos clientes.
CREATE TABLE certificado_escritorio (
    id             INTEGER PRIMARY KEY CHECK (id = 1),
    pfx_cifrado    BLOB    NOT NULL,
    senha_cifrada  BLOB    NOT NULL,
    titular        TEXT    NOT NULL,
    emissor        TEXT    NOT NULL,
    documento      TEXT    NOT NULL, -- CNPJ (e-CNPJ) ou CPF (e-CPF)
    valido_de      TEXT    NOT NULL,
    valido_ate     TEXT    NOT NULL,
    importado_em   TEXT    NOT NULL
) STRICT;

-- Até onde a distribuição de cada cliente já foi lida (o NSU é por ambiente).
CREATE TABLE distribuicao_estado (
    cliente_id        INTEGER NOT NULL REFERENCES clientes (id),
    ambiente          INTEGER NOT NULL CHECK (ambiente IN (1, 2)),
    ultimo_nsu        INTEGER NOT NULL DEFAULT 0 CHECK (ultimo_nsu >= 0),
    ultima_tentativa  TEXT    NOT NULL DEFAULT '',
    ultimo_sucesso    TEXT    NOT NULL DEFAULT '',
    erro              TEXT    NOT NULL DEFAULT '',
    PRIMARY KEY (cliente_id, ambiente)
) STRICT;

-- Cada documento distribuído, guardado uma vez só (NSU e chave de acesso),
-- com o resumo lido e o XML como veio.
CREATE TABLE notas_recebidas (
    id                  INTEGER PRIMARY KEY,
    cliente_id          INTEGER NOT NULL REFERENCES clientes (id),
    ambiente            INTEGER NOT NULL CHECK (ambiente IN (1, 2)),
    nsu                 INTEGER NOT NULL CHECK (nsu > 0),
    chave_acesso        TEXT    NOT NULL DEFAULT '',
    tipo                TEXT    NOT NULL CHECK (tipo IN ('nfse', 'evento')),
    tipo_evento         TEXT    NOT NULL DEFAULT '',
    nota_do_evento      TEXT    NOT NULL DEFAULT '',
    papel               TEXT    NOT NULL DEFAULT '' CHECK (papel IN ('', 'prestador', 'tomador', 'intermediario')),
    situacao            TEXT    NOT NULL DEFAULT 'valida' CHECK (situacao IN ('valida', 'cancelada', 'substituida')),
    numero              TEXT    NOT NULL DEFAULT '',
    dps_id              TEXT    NOT NULL DEFAULT '',
    prestador_doc       TEXT    NOT NULL DEFAULT '',
    prestador_nome      TEXT    NOT NULL DEFAULT '',
    tomador_doc         TEXT    NOT NULL DEFAULT '',
    tomador_nome        TEXT    NOT NULL DEFAULT '',
    intermediario_doc   TEXT    NOT NULL DEFAULT '',
    intermediario_nome  TEXT    NOT NULL DEFAULT '',
    valor               INTEGER NOT NULL DEFAULT 0, -- centavos
    competencia         TEXT    NOT NULL DEFAULT '', -- AAAA-MM-DD
    emitida_em          TEXT    NOT NULL DEFAULT '',
    descricao           TEXT    NOT NULL DEFAULT '',
    erro_leitura        TEXT    NOT NULL DEFAULT '',
    xml                 BLOB    NOT NULL,
    gerado_em           TEXT    NOT NULL DEFAULT '',
    recebido_em         TEXT    NOT NULL,
    UNIQUE (cliente_id, ambiente, nsu)
) STRICT;

CREATE UNIQUE INDEX notas_recebidas_chave ON notas_recebidas (cliente_id, ambiente, chave_acesso)
    WHERE tipo = 'nfse' AND chave_acesso <> '';
CREATE INDEX notas_recebidas_mes ON notas_recebidas (cliente_id, ambiente, competencia);
CREATE INDEX notas_recebidas_eventos ON notas_recebidas (cliente_id, ambiente, nota_do_evento) WHERE tipo = 'evento';

-- O XML que o governo mandou nunca é trocado.
CREATE TRIGGER notas_recebidas_xml_fixo BEFORE UPDATE OF xml ON notas_recebidas
BEGIN
    SELECT RAISE(ABORT, 'o XML recebido do governo não pode ser trocado');
END;
