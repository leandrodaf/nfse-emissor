-- ISS retido pelo tomador empresa (só ME/EPP) e a alíquota do prestador
-- (centésimos: 2,00% = 200). Notas para pessoa física seguem sem retenção.
ALTER TABLE clientes ADD COLUMN iss_retido INTEGER NOT NULL DEFAULT 0 CHECK (iss_retido IN (0, 1));
ALTER TABLE clientes ADD COLUMN aliquota_iss INTEGER NOT NULL DEFAULT 0 CHECK (aliquota_iss BETWEEN 0 AND 500);
