-- Versão HTML do e-mail (a de texto continua em corpo). Vazia = só texto.
ALTER TABLE emails ADD COLUMN corpo_html TEXT NOT NULL DEFAULT '';
