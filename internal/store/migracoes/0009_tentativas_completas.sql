-- Cada tentativa de envio guarda o XML exatamente como foi enviado e a
-- resposta do governo (spec: "Cada tentativa guarda o XML enviado e a
-- resposta"). Na correção de uma DPS rejeitada o xml_assinado da DPS é
-- trocado; o da tentativa rejeitada fica aqui, para sempre (só inclusão).
ALTER TABLE tentativas_dps ADD COLUMN xml_enviado BLOB;
ALTER TABLE tentativas_dps ADD COLUMN resposta TEXT NOT NULL DEFAULT '';
