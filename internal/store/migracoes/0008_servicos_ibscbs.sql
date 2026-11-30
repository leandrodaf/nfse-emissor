-- IBS/CBS (Reforma Tributária do Consumo) no serviço do cliente: indicador de
-- operação, CST e classificação tributária. Vazios = a DPS sai sem o grupo
-- IBSCBS (como antes). Os três juntos ou nenhum.
ALTER TABLE servicos ADD COLUMN cindop TEXT NOT NULL DEFAULT '' CHECK (cindop = '' OR length(cindop) = 6);
ALTER TABLE servicos ADD COLUMN cst_ibscbs TEXT NOT NULL DEFAULT '' CHECK (cst_ibscbs = '' OR length(cst_ibscbs) = 3);
ALTER TABLE servicos ADD COLUMN cclasstrib TEXT NOT NULL DEFAULT '' CHECK (cclasstrib = '' OR length(cclasstrib) = 6);
