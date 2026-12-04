-- Substituição de NFS-e: a nota nova (DPS com o grupo subst) aponta para a
-- nota emitida que ela substitui. Quando a nova é emitida, o governo cancela
-- a anterior sozinho (evento 105102), e o app registra esse evento na mesma
-- transação que marca a nova como emitida.
ALTER TABLE notas ADD COLUMN substitui_nota_id INTEGER REFERENCES notas (id);
-- cMotivo da substituição (01, 02, 03, 04, 05 ou 99).
ALTER TABLE notas ADD COLUMN subst_motivo TEXT NOT NULL DEFAULT '';
ALTER TABLE notas ADD COLUMN subst_justificativa TEXT NOT NULL DEFAULT '';
-- Quem originou (como no cancelamento: decide o honorário da nota substituída).
ALTER TABLE notas ADD COLUMN subst_origem TEXT NOT NULL DEFAULT ''
    CHECK (subst_origem IN ('', 'cliente', 'escritorio'));
-- Quem pediu a substituição (vai para o evento 105102 da nota anterior).
ALTER TABLE notas ADD COLUMN subst_usuario TEXT NOT NULL DEFAULT '';

-- Uma nota emitida tem no máximo UMA substituta (pendente ou emitida).
CREATE UNIQUE INDEX notas_substituta_unica ON notas (substitui_nota_id) WHERE substitui_nota_id IS NOT NULL;

-- O vínculo da substituição só muda enquanto a nota nova é rascunho.
CREATE TRIGGER notas_substituicao_so_rascunho
BEFORE UPDATE OF substitui_nota_id, subst_motivo, subst_justificativa, subst_origem, subst_usuario ON notas
WHEN OLD.estado <> 'rascunho'
BEGIN
    SELECT RAISE(ABORT, 'a substituição de uma nota fora de rascunho não pode ser alterada');
END;
