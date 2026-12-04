package store

import (
	"context"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/nfselida"
)

// MensagemTrazidaDoGoverno marca a nota que voltou ao histórico pela
// reconciliação (emitida em outro computador ou depois do backup restaurado).
const MensagemTrazidaDoGoverno = "Trazida do governo depois da restauração do backup"

// ImportarNotaDoGoverno grava no histórico uma nota que o governo tem e este
// banco não: a DPS (emitida, com o XML da NFS-e) e a nota ligada a ela, numa
// transação só. Se a DPS já existe aqui, não faz nada (devolve false).
func (s *Store) ImportarNotaDoGoverno(ctx context.Context, clienteID int64, l *nfselida.Lida, chave string, nfseXML []byte) (bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	agora := agoraTexto(s)
	r, err := tx.ExecContext(ctx, `INSERT INTO dps (id, ambiente, cnpj, municipio, serie, numero, estado, xml_assinado,
		chave_acesso, nfse_xml, criado_em, atualizado_em) VALUES (?, ?, ?, ?, ?, ?, 'emitida', ?, ?, ?, ?, ?)
		ON CONFLICT (id) DO NOTHING`, l.DPSID, l.TipoAmbiente, l.CNPJ, l.Municipio, l.Serie, l.Numero, l.DPSXML,
		chave, nfseXML, agora, agora)
	if err != nil {
		return false, err
	}
	if n, _ := r.RowsAffected(); n == 0 {
		return false, nil
	}
	emitida := agora
	if !l.ProcessadaEm.IsZero() {
		emitida = l.ProcessadaEm.UTC().Format(time.RFC3339Nano)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO notas (cliente_id, data_servico, valor, descricao, tomador_doc,
		tomador_nome, tomador_email, origem, estado, dps_id, mensagem, emitida_em, criado_em, atualizado_em)
		VALUES (?, ?, ?, ?, ?, ?, ?, 'manual', 'emitida', ?, ?, ?, ?, ?)`,
		clienteID, l.DataServico.Format(formatoDia), int64(l.Valor), l.Descricao, l.TomadorDoc, l.TomadorNome,
		l.TomadorEmail, l.DPSID, MensagemTrazidaDoGoverno, emitida, agora, agora); err != nil {
		return false, err
	}
	return true, tx.Commit()
}
