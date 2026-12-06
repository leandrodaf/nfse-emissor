package store

import (
	"context"
	"database/sql"

	"github.com/leandrodaf/nfse-emissor/internal/dps"
)

// receitaDeProducao filtra as notas "n" (com a DPS "d") que contam como
// receita: emitidas no ambiente de produção, sem cancelamento nem
// substituição registrados.
const receitaDeProducao = `n.estado = 'emitida' AND d.ambiente = 1
	AND NOT EXISTS (SELECT 1 FROM eventos e WHERE e.nota_id = n.id
	    AND e.tipo IN ('` + TipoCancelamento + `', '` + TipoCancelamentoSubstituicao + `') AND e.estado = 'registrado')`

// ReceitaPorMes soma, mês a mês (pela competência = data do serviço), as
// notas de produção do cliente entre os meses de e ate ("AAAA-MM",
// inclusive), sem canceladas nem substituídas. Meses sem nota não aparecem.
func (s *Store) ReceitaPorMes(ctx context.Context, clienteID int64, de, ate string) (map[string]dps.Centavos, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT substr(n.data_servico, 1, 7) AS mes, sum(n.valor) FROM notas n
		JOIN dps d ON d.id = n.dps_id
		WHERE n.cliente_id = ? AND `+receitaDeProducao+`
		  AND substr(n.data_servico, 1, 7) BETWEEN ? AND ?
		GROUP BY mes`, clienteID, de, ate)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	saida := map[string]dps.Centavos{}
	for rows.Next() {
		var (
			mes  string
			soma int64
		)
		if err := rows.Scan(&mes, &soma); err != nil {
			return nil, err
		}
		saida[mes] = dps.Centavos(soma)
	}
	return saida, rows.Err()
}

// PrimeiroMesComReceita é o mês ("AAAA-MM") da nota de produção mais antiga
// do cliente que conta como receita; "" se não houver nenhuma.
func (s *Store) PrimeiroMesComReceita(ctx context.Context, clienteID int64) (string, error) {
	var mes sql.NullString
	err := s.db.QueryRowContext(ctx, `SELECT min(substr(n.data_servico, 1, 7)) FROM notas n
		JOIN dps d ON d.id = n.dps_id
		WHERE n.cliente_id = ? AND `+receitaDeProducao, clienteID).Scan(&mes)
	return mes.String, err
}
