package store

import (
	"context"
	"errors"
	"strings"

	"github.com/leandrodaf/nfse-emissor/internal/clientes"
	"github.com/leandrodaf/nfse-emissor/internal/dps"
)

// ErrProfissionalDuplicado: o CNPJ já está cadastrado neste cliente.
var ErrProfissionalDuplicado = errors.New("este CNPJ já é um profissional deste salão")

// Profissionais do salão-parceiro, por nome.
func (s *Store) Profissionais(ctx context.Context, clienteID int64) ([]clientes.Profissional, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, cliente_id, nome, cnpj, cota FROM profissionais
		WHERE cliente_id = ? ORDER BY nome COLLATE NOCASE`, clienteID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var l []clientes.Profissional
	for rows.Next() {
		var p clientes.Profissional
		var cota int
		if err := rows.Scan(&p.ID, &p.ClienteID, &p.Nome, &p.CNPJ, &cota); err != nil {
			return nil, err
		}
		p.Cota = dps.Percentual(cota)
		l = append(l, p)
	}
	return l, rows.Err()
}

// SalvarProfissional inclui ou atualiza (pelo ID) um profissional.
func (s *Store) SalvarProfissional(ctx context.Context, p *clientes.Profissional) error {
	var err error
	if p.ID == 0 {
		var r interface{ LastInsertId() (int64, error) }
		r, err = s.db.ExecContext(ctx, `INSERT INTO profissionais (cliente_id, nome, cnpj, cota, criado_em) VALUES (?, ?, ?, ?, ?)`,
			p.ClienteID, p.Nome, p.CNPJ, int(p.Cota), agoraTexto(s))
		if err == nil {
			p.ID, err = r.LastInsertId()
		}
	} else {
		_, err = s.db.ExecContext(ctx, `UPDATE profissionais SET nome = ?, cnpj = ?, cota = ? WHERE id = ? AND cliente_id = ?`,
			p.Nome, p.CNPJ, int(p.Cota), p.ID, p.ClienteID)
	}
	if err != nil && strings.Contains(err.Error(), "UNIQUE") {
		return ErrProfissionalDuplicado
	}
	return err
}

// RemoverProfissional tira o profissional do cadastro (as notas já emitidas guardam o CNPJ).
func (s *Store) RemoverProfissional(ctx context.Context, clienteID, id int64) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM profissionais WHERE id = ? AND cliente_id = ?`, id, clienteID)
	return err
}
