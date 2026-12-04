package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/acesso"
)

// Adaptador SQLite da porta acesso.Repositorio.
var _ acesso.Repositorio = (*Store)(nil)

// ErrUsuarioNaoEncontrado: não há usuário com esse ID ou login.
var ErrUsuarioNaoEncontrado = errors.New("usuário não encontrado")

// ErrLoginEmUso: outro usuário já tem esse login.
var ErrLoginEmUso = errors.New("este login já é de outra pessoa")

const colunasUsuario = `id, nome, login, papel, dono, ativo, trocar_senha, criado_em, ultimo_uso`

func lerUsuario(sc interface{ Scan(...any) error }) (*acesso.Usuario, error) {
	var (
		u                         acesso.Usuario
		papel, criado, uso        string
		dono, ativo, trocarSenha int
	)
	if err := sc.Scan(&u.ID, &u.Nome, &u.Login, &papel, &dono, &ativo, &trocarSenha, &criado, &uso); err != nil {
		return nil, err
	}
	u.Papel, u.Dono, u.Ativo, u.TrocarSenha = acesso.Papel(papel), dono == 1, ativo == 1, trocarSenha == 1
	u.CriadoEm, _ = time.Parse(time.RFC3339Nano, criado)
	u.UltimoUso, _ = time.Parse(time.RFC3339Nano, uso)
	return &u, nil
}

// Usuarios da equipe: o dono primeiro, depois por nome.
func (s *Store) Usuarios(ctx context.Context) ([]acesso.Usuario, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+colunasUsuario+` FROM usuarios ORDER BY dono DESC, nome COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var l []acesso.Usuario
	for rows.Next() {
		u, err := lerUsuario(rows)
		if err != nil {
			return nil, err
		}
		l = append(l, *u)
	}
	return l, rows.Err()
}

func (s *Store) usuarioOnde(ctx context.Context, onde string, arg any) (*acesso.Usuario, error) {
	u, err := lerUsuario(s.db.QueryRowContext(ctx, `SELECT `+colunasUsuario+` FROM usuarios WHERE `+onde, arg))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrUsuarioNaoEncontrado
	}
	return u, err
}

// Usuario pelo ID.
func (s *Store) Usuario(ctx context.Context, id int64) (*acesso.Usuario, error) {
	return s.usuarioOnde(ctx, "id = ?", id)
}

// UsuarioPorLogin (o login já vem normalizado).
func (s *Store) UsuarioPorLogin(ctx context.Context, login string) (*acesso.Usuario, error) {
	return s.usuarioOnde(ctx, "login = ?", acesso.NormalizarLogin(login))
}

// Dono da senha mestra (ErrUsuarioNaoEncontrado se ainda não foi criado).
func (s *Store) Dono(ctx context.Context) (*acesso.Usuario, error) {
	return s.usuarioOnde(ctx, "dono = ?", 1)
}

func erroLogin(err error) error {
	if err != nil && strings.Contains(err.Error(), "UNIQUE") && strings.Contains(err.Error(), "login") {
		return ErrLoginEmUso
	}
	return err
}

// CriarUsuario grava a pessoa com a credencial do cofre (nil para o dono).
func (s *Store) CriarUsuario(ctx context.Context, u acesso.Usuario, credencial []byte) (int64, error) {
	r, err := s.db.ExecContext(ctx, `INSERT INTO usuarios (nome, login, papel, dono, ativo, credencial, trocar_senha, criado_em)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, strings.TrimSpace(u.Nome), acesso.NormalizarLogin(u.Login), string(u.Papel),
		boolInt(u.Dono), boolInt(u.Ativo), credencial, boolInt(u.TrocarSenha), agoraTexto(s))
	if err != nil {
		return 0, erroLogin(err)
	}
	return r.LastInsertId()
}

// AtualizarUsuario muda nome, login, papel e se está ativo (o dono continua dono).
func (s *Store) AtualizarUsuario(ctx context.Context, u acesso.Usuario) error {
	r, err := s.db.ExecContext(ctx, `UPDATE usuarios SET nome = ?, login = ?, papel = ?, ativo = ? WHERE id = ?`,
		strings.TrimSpace(u.Nome), acesso.NormalizarLogin(u.Login), string(u.Papel), boolInt(u.Ativo), u.ID)
	if err != nil {
		return erroLogin(err)
	}
	if n, _ := r.RowsAffected(); n == 0 {
		return ErrUsuarioNaoEncontrado
	}
	return nil
}

// Credencial do cofre da pessoa (nil para o dono, que usa a senha mestra).
func (s *Store) Credencial(ctx context.Context, id int64) ([]byte, error) {
	var c []byte
	err := s.db.QueryRowContext(ctx, `SELECT credencial FROM usuarios WHERE id = ?`, id).Scan(&c)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrUsuarioNaoEncontrado
	}
	return c, err
}

// TrocarCredencial grava a credencial nova (senha trocada ou redefinida).
func (s *Store) TrocarCredencial(ctx context.Context, id int64, credencial []byte, trocarNoProximo bool) error {
	r, err := s.db.ExecContext(ctx, `UPDATE usuarios SET credencial = ?, trocar_senha = ? WHERE id = ? AND dono = 0`,
		credencial, boolInt(trocarNoProximo), id)
	if err != nil {
		return err
	}
	if n, _ := r.RowsAffected(); n == 0 {
		return ErrUsuarioNaoEncontrado
	}
	return nil
}

// MarcarUso anota o último acesso.
func (s *Store) MarcarUso(ctx context.Context, id int64) error {
	_, err := s.db.ExecContext(ctx, `UPDATE usuarios SET ultimo_uso = ? WHERE id = ?`, agoraTexto(s), id)
	return err
}

