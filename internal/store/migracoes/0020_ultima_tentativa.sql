-- Hora da última tentativa de envio da nota (sucesso ou falha). Mostrada no
-- andamento junto com a próxima tentativa.
ALTER TABLE notas ADD COLUMN ultima_tentativa TEXT;
