-- Limite anual de faturamento do cliente (centavos; 0 = o do regime: MEI
-- R$ 81.000,00, ME/EPP R$ 4.800.000,00) e o percentual em que a revisão
-- pergunta (0 = 80%).
ALTER TABLE clientes ADD COLUMN limite_anual INTEGER NOT NULL DEFAULT 0 CHECK (limite_anual >= 0);
ALTER TABLE clientes ADD COLUMN alerta_limite INTEGER NOT NULL DEFAULT 0 CHECK (alerta_limite BETWEEN 0 AND 100);
