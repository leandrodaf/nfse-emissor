-- Página do cliente (HTML com as notas do ano) como anexo do e-mail de
-- fechamento do mês: a preferência do cliente (desligada por padrão) e a
-- marca no e-mail preparado (o anexo é gerado na hora do envio).
ALTER TABLE preferencias_email ADD COLUMN pagina_cliente INTEGER NOT NULL DEFAULT 0;
ALTER TABLE emails ADD COLUMN pagina_cliente INTEGER NOT NULL DEFAULT 0;
