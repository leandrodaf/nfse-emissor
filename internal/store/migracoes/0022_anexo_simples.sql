-- Anexo do Simples Nacional do cliente ME/EPP, para a estimativa do DAS:
-- III (padrão; cabeleireiro e afins com fator R de 28% ou mais) ou V (fator R
-- abaixo de 28%). Para MEI o campo não é usado.
ALTER TABLE clientes ADD COLUMN anexo_simples TEXT NOT NULL DEFAULT 'III' CHECK (anexo_simples IN ('III','V'));
