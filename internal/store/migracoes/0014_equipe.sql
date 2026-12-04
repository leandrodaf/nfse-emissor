-- Multiusuário: a equipe do escritório. A pessoa da senha mestra é o "dono"
-- (sempre administradora, entra com a senha mestra). As outras pessoas entram
-- com a própria senha, que abre a mesma chave do cofre por uma credencial
-- (a chave de dados embrulhada com a senha dela e o segredo da equipe, que
-- fica no cofre do sistema operacional).
CREATE TABLE usuarios (
    id              INTEGER PRIMARY KEY,
    nome            TEXT    NOT NULL,
    login           TEXT    NOT NULL UNIQUE,
    papel           TEXT    NOT NULL CHECK (papel IN ('administrador', 'operador', 'financeiro', 'consulta')),
    dono            INTEGER NOT NULL DEFAULT 0 CHECK (dono IN (0, 1)),
    ativo           INTEGER NOT NULL DEFAULT 1 CHECK (ativo IN (0, 1)),
    credencial      BLOB,
    trocar_senha    INTEGER NOT NULL DEFAULT 0 CHECK (trocar_senha IN (0, 1)),
    criado_em       TEXT    NOT NULL,
    ultimo_uso      TEXT    NOT NULL DEFAULT ''
) STRICT;

-- Só existe um dono.
CREATE UNIQUE INDEX usuarios_um_dono ON usuarios (dono) WHERE dono = 1;

-- Registro de uso passa a guardar quem (id) além do nome.
ALTER TABLE auditoria ADD COLUMN usuario_id INTEGER;
