package store

import (
	"context"
	"time"
)

// Rejeicao: um código que o governo já devolveu, quantas vezes e quando.
type Rejeicao struct {
	Codigo     string
	Descricao  string
	Vezes      int
	PrimeiraEm time.Time
	UltimaEm   time.Time
	UltimaDPS  string
}

// RegistrarRejeicao conta mais uma ocorrência do código (a descrição fica a mais recente).
func (s *Store) RegistrarRejeicao(ctx context.Context, codigo, descricao, dpsID string) error {
	agora := agoraTexto(s)
	_, err := s.db.ExecContext(ctx, `INSERT INTO rejeicoes (codigo, descricao, primeira_em, ultima_em, ultima_dps)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (codigo) DO UPDATE SET vezes = vezes + 1, descricao = excluded.descricao,
			ultima_em = excluded.ultima_em, ultima_dps = excluded.ultima_dps`, codigo, descricao, agora, agora, dpsID)
	return err
}

// Rejeicoes devolve os códigos já vistos, os mais recentes primeiro.
func (s *Store) Rejeicoes(ctx context.Context) ([]Rejeicao, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT codigo, descricao, vezes, primeira_em, ultima_em, ultima_dps
		FROM rejeicoes ORDER BY ultima_em DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var l []Rejeicao
	for rows.Next() {
		var r Rejeicao
		var primeira, ultima string
		if err := rows.Scan(&r.Codigo, &r.Descricao, &r.Vezes, &primeira, &ultima, &r.UltimaDPS); err != nil {
			return nil, err
		}
		r.PrimeiraEm, _ = time.Parse(time.RFC3339Nano, primeira)
		r.UltimaEm, _ = time.Parse(time.RFC3339Nano, ultima)
		l = append(l, r)
	}
	return l, rows.Err()
}
