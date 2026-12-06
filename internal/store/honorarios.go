package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/dps"
	"github.com/leandrodaf/nfse-emissor/internal/honorario"
)

// Erros dos honorários.
var (
	ErrMesJaFechado    = errors.New("este mês já foi fechado para o cliente")
	ErrVigenciaFechada = errors.New("o plano não pode começar num mês já fechado: reajuste não altera meses fechados")
	ErrSemFechamento   = errors.New("o mês ainda não foi fechado para este cliente")
)

// SalvarPlano grava (ou troca) o plano do cliente que vale a partir de p.Vigencia.
// Recusa vigência num mês já fechado.
func (s *Store) SalvarPlano(ctx context.Context, clienteID int64, p honorario.Plano) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if ultimo, err := ultimoFechado(ctx, tx, clienteID); err != nil {
		return err
	} else if ultimo != "" && p.Vigencia <= ultimo {
		return ErrVigenciaFechada
	}
	agora := agoraTexto(s)
	if _, err := tx.ExecContext(ctx, `INSERT INTO planos_honorario
		(cliente_id, vigencia, valor_ate, limite, valor_acima, mensalidade, minimo, canceladas_contam, usa_padrao, criado_em, atualizado_em)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (cliente_id, vigencia) DO UPDATE SET valor_ate = excluded.valor_ate, limite = excluded.limite,
			valor_acima = excluded.valor_acima, mensalidade = excluded.mensalidade, minimo = excluded.minimo,
			canceladas_contam = excluded.canceladas_contam, usa_padrao = excluded.usa_padrao, atualizado_em = excluded.atualizado_em`,
		clienteID, p.Vigencia, p.ValorAte, p.Limite, p.ValorAcima, p.Mensalidade, p.Minimo, boolInt(p.CanceladasContam),
		boolInt(p.UsaPadrao), agora, agora); err != nil {
		return err
	}
	return tx.Commit()
}

// RemoverPlano apaga um plano que ainda não valeu em mês fechado.
func (s *Store) RemoverPlano(ctx context.Context, clienteID int64, vigencia string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if ultimo, err := ultimoFechado(ctx, tx, clienteID); err != nil {
		return err
	} else if ultimo != "" && vigencia <= ultimo {
		return ErrVigenciaFechada
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM planos_honorario WHERE cliente_id = ? AND vigencia = ?`, clienteID, vigencia); err != nil {
		return err
	}
	return tx.Commit()
}

// PlanosDoCliente lista os planos do cliente, da vigência mais recente à mais antiga.
func (s *Store) PlanosDoCliente(ctx context.Context, clienteID int64) ([]honorario.Plano, error) {
	return s.lerPlanos(ctx, `SELECT vigencia, valor_ate, limite, valor_acima, mensalidade, minimo, canceladas_contam, usa_padrao
		FROM planos_honorario WHERE cliente_id = ? ORDER BY vigencia DESC`, clienteID)
}

func (s *Store) lerPlanos(ctx context.Context, q string, args ...any) ([]honorario.Plano, error) {
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var l []honorario.Plano
	for rows.Next() {
		var p honorario.Plano
		var cc, up int
		if err := rows.Scan(&p.Vigencia, &p.ValorAte, &p.Limite, &p.ValorAcima, &p.Mensalidade, &p.Minimo, &cc, &up); err != nil {
			return nil, err
		}
		p.CanceladasContam, p.UsaPadrao = cc == 1, up == 1
		l = append(l, p)
	}
	return l, rows.Err()
}

// PlanosPadrao lista os planos padrão do escritório (vigência mais recente primeiro).
func (s *Store) PlanosPadrao(ctx context.Context) ([]honorario.Plano, error) {
	return s.lerPlanos(ctx, `SELECT vigencia, valor_ate, limite, valor_acima, mensalidade, minimo, canceladas_contam, 0
		FROM planos_padrao ORDER BY vigencia DESC`)
}

// UltimoMesFechadoGeral é o mês fechado mais recente de qualquer cliente.
func (s *Store) UltimoMesFechadoGeral(ctx context.Context) (string, error) {
	var m string
	err := s.db.QueryRowContext(ctx, `SELECT coalesce(max(mes), '') FROM fechamentos`).Scan(&m)
	return m, err
}

// SalvarPlanoPadrao grava (ou troca) o plano padrão que vale a partir de
// p.Vigencia. Recusa vigência num mês já fechado para algum cliente.
func (s *Store) SalvarPlanoPadrao(ctx context.Context, p honorario.Plano) error {
	if ultimo, err := s.UltimoMesFechadoGeral(ctx); err != nil {
		return err
	} else if ultimo != "" && p.Vigencia <= ultimo {
		return ErrVigenciaFechada
	}
	agora := agoraTexto(s)
	_, err := s.db.ExecContext(ctx, `INSERT INTO planos_padrao
		(vigencia, valor_ate, limite, valor_acima, mensalidade, minimo, canceladas_contam, criado_em, atualizado_em)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (vigencia) DO UPDATE SET valor_ate = excluded.valor_ate, limite = excluded.limite,
			valor_acima = excluded.valor_acima, mensalidade = excluded.mensalidade, minimo = excluded.minimo,
			canceladas_contam = excluded.canceladas_contam, atualizado_em = excluded.atualizado_em`,
		p.Vigencia, p.ValorAte, p.Limite, p.ValorAcima, p.Mensalidade, p.Minimo, boolInt(p.CanceladasContam), agora, agora)
	return err
}

// RemoverPlanoPadrao apaga um plano padrão que ainda não valeu em mês fechado.
func (s *Store) RemoverPlanoPadrao(ctx context.Context, vigencia string) error {
	if ultimo, err := s.UltimoMesFechadoGeral(ctx); err != nil {
		return err
	} else if ultimo != "" && vigencia <= ultimo {
		return ErrVigenciaFechada
	}
	_, err := s.db.ExecContext(ctx, `DELETE FROM planos_padrao WHERE vigencia = ?`, vigencia)
	return err
}

// NotasDoMes lista as notas emitidas do cliente no mês do honorário (data de
// emissão no fuso de São Paulo), com ambiente e cancelamento registrado.
func (s *Store) NotasDoMes(ctx context.Context, clienteID int64, mes string) ([]honorario.Nota, error) {
	ini, fim, err := honorario.IntervaloDoMes(mes, dps.FusoBrasilia)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT n.id, coalesce(d.numero, 0), n.emitida_em, n.tomador_nome, n.tomador_doc, n.valor,
			coalesce(d.ambiente, 2), coalesce(e.estado, ''), coalesce(e.origem, '')
		FROM notas n
		LEFT JOIN dps d ON d.id = n.dps_id
		LEFT JOIN eventos e ON e.id = `+eventoQueCancela+`
		WHERE n.cliente_id = ? AND n.estado = 'emitida' AND n.emitida_em IS NOT NULL
		  AND julianday(n.emitida_em) >= julianday(?) AND julianday(n.emitida_em) < julianday(?)
		ORDER BY n.emitida_em, n.id`, clienteID, ini.Format(time.RFC3339), fim.Format(time.RFC3339))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var l []honorario.Nota
	for rows.Next() {
		var (
			n                  honorario.Nota
			emitida, nome, doc string
			amb                int
			estadoEv, origemEv string
		)
		if err := rows.Scan(&n.ID, &n.Numero, &emitida, &nome, &doc, &n.Valor, &amb, &estadoEv, &origemEv); err != nil {
			return nil, err
		}
		n.EmitidaEm, _ = time.Parse(time.RFC3339Nano, emitida)
		n.Tomador = nome
		if n.Tomador == "" {
			n.Tomador = doc
		}
		n.Producao = amb == 1
		if EstadoEvento(estadoEv) == EventoRegistrado {
			n.Cancelada = true
			n.OrigemCancelamento = origemEv
		}
		l = append(l, n)
	}
	return l, rows.Err()
}

// EmitidasNoMes conta as notas emitidas no mês (pela data de emissão), de
// todos os clientes.
func (s *Store) EmitidasNoMes(ctx context.Context, mes string) (int, error) {
	ini, fim, err := honorario.IntervaloDoMes(mes, dps.FusoBrasilia)
	if err != nil {
		return 0, err
	}
	var n int
	err = s.db.QueryRowContext(ctx, `SELECT count(*) FROM notas n WHERE n.estado = 'emitida' AND n.emitida_em IS NOT NULL
		AND julianday(n.emitida_em) >= julianday(?) AND julianday(n.emitida_em) < julianday(?)`,
		ini.Format(time.RFC3339), fim.Format(time.RFC3339)).Scan(&n)
	return n, err
}

// CancelamentosEmAndamento conta, no mês, notas do cliente com cancelamento
// enviado e sem resposta definitiva (o fechamento espera por elas).
func (s *Store) CancelamentosEmAndamento(ctx context.Context, clienteID int64, mes string) (int, error) {
	ini, fim, err := honorario.IntervaloDoMes(mes, dps.FusoBrasilia)
	if err != nil {
		return 0, err
	}
	var n int
	err = s.db.QueryRowContext(ctx, `SELECT count(*) FROM notas n JOIN eventos e ON e.id = `+eventoQueCancela+`
		WHERE n.cliente_id = ? AND e.estado IN ('enviando', 'incerto')
		  AND julianday(n.emitida_em) >= julianday(?) AND julianday(n.emitida_em) < julianday(?)`,
		clienteID, ini.Format(time.RFC3339), fim.Format(time.RFC3339)).Scan(&n)
	return n, err
}

// NotaFechada é uma nota como estava no fechamento.
type NotaFechada struct {
	honorario.Nota
	Contou bool `json:"contou"`
}

// Ajuste de honorário: nota de mês fechado que deixou de contar.
type Ajuste struct {
	ID          int64  `json:"id"`
	ClienteID   int64  `json:"clienteId"`
	NotaID      int64  `json:"notaId"`
	MesOrigem   string `json:"mesOrigem"`
	MesAplicado string `json:"mesAplicado,omitempty"`
	Valor       int64  `json:"valor"`
	Descricao   string `json:"descricao"`
}

// Fechamento do mês de um cliente.
type Fechamento struct {
	ClienteID int64
	Mes       string
	Plano     honorario.Plano
	Calculo   honorario.Calculo
	Notas     []NotaFechada
	Ajustes   []Ajuste
	Status    string
	Usuario   string
	FechadoEm time.Time
	CobradoEm time.Time
	PagoEm    time.Time
}

// GravarFechamento congela o mês do cliente e marca os ajustes incluídos.
// Um fechamento por cliente e mês (ErrMesJaFechado).
func (s *Store) GravarFechamento(ctx context.Context, f *Fechamento) error {
	plano, _ := json.Marshal(f.Plano)
	calc, _ := json.Marshal(f.Calculo)
	nts, _ := json.Marshal(f.Notas)
	if f.Ajustes == nil {
		f.Ajustes = []Ajuste{}
	}
	for i := range f.Ajustes {
		f.Ajustes[i].MesAplicado = f.Mes
	}
	ajs, _ := json.Marshal(f.Ajustes)

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	agora := s.agora()
	if _, err := tx.ExecContext(ctx, `INSERT INTO fechamentos (cliente_id, mes, plano, calculo, notas, ajustes, total, usuario, fechado_em)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, f.ClienteID, f.Mes, string(plano), string(calc), string(nts), string(ajs),
		f.Calculo.Total, f.Usuario, agora.UTC().Format(time.RFC3339Nano)); err != nil {
		if strings.Contains(err.Error(), "UNIQUE") {
			return ErrMesJaFechado
		}
		return err
	}
	for _, a := range f.Ajustes {
		r, err := tx.ExecContext(ctx, `UPDATE ajustes_honorario SET mes_aplicado = ? WHERE id = ? AND cliente_id = ? AND mes_aplicado IS NULL`,
			f.Mes, a.ID, f.ClienteID)
		if err != nil {
			return err
		}
		if n, _ := r.RowsAffected(); n != 1 {
			return ErrEstadoMudou
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	f.Status, f.FechadoEm = honorario.Pendente, agora
	return nil
}

const colunasFechamento = `cliente_id, mes, plano, calculo, notas, ajustes, status, usuario, fechado_em,
	coalesce(cobrado_em, ''), coalesce(pago_em, '')`

func lerFechamento(sc interface{ Scan(...any) error }) (*Fechamento, error) {
	var (
		f                      Fechamento
		plano, calc, nts, ajs  string
		fechado, cobrado, pago string
	)
	if err := sc.Scan(&f.ClienteID, &f.Mes, &plano, &calc, &nts, &ajs, &f.Status, &f.Usuario, &fechado, &cobrado, &pago); err != nil {
		return nil, err
	}
	for _, j := range []struct {
		txt string
		dst any
	}{{plano, &f.Plano}, {calc, &f.Calculo}, {nts, &f.Notas}, {ajs, &f.Ajustes}} {
		if err := json.Unmarshal([]byte(j.txt), j.dst); err != nil {
			return nil, fmt.Errorf("fechamento %d/%s: %w", f.ClienteID, f.Mes, err)
		}
	}
	f.FechadoEm, _ = time.Parse(time.RFC3339Nano, fechado)
	f.CobradoEm, _ = time.Parse(time.RFC3339Nano, cobrado)
	f.PagoEm, _ = time.Parse(time.RFC3339Nano, pago)
	return &f, nil
}

// FechamentoDoMes devolve o fechamento do cliente no mês (ErrSemFechamento se não houver).
func (s *Store) FechamentoDoMes(ctx context.Context, clienteID int64, mes string) (*Fechamento, error) {
	f, err := lerFechamento(s.db.QueryRowContext(ctx, `SELECT `+colunasFechamento+` FROM fechamentos
		WHERE cliente_id = ? AND mes = ?`, clienteID, mes))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrSemFechamento
	}
	return f, err
}

// Fechamentos lista fechamentos: de um mês (clienteID 0) ou de um cliente (mes "").
func (s *Store) Fechamentos(ctx context.Context, clienteID int64, mes string) ([]Fechamento, error) {
	cond, args := []string{"1 = 1"}, []any{}
	if clienteID != 0 {
		cond, args = append(cond, "cliente_id = ?"), append(args, clienteID)
	}
	if mes != "" {
		cond, args = append(cond, "mes = ?"), append(args, mes)
	}
	rows, err := s.db.QueryContext(ctx, `SELECT `+colunasFechamento+` FROM fechamentos WHERE `+strings.Join(cond, " AND ")+
		` ORDER BY mes DESC, cliente_id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var l []Fechamento
	for rows.Next() {
		f, err := lerFechamento(rows)
		if err != nil {
			return nil, err
		}
		l = append(l, *f)
	}
	return l, rows.Err()
}

// MudarStatusFechamento marca o mês do cliente como pendente, cobrado ou pago.
func (s *Store) MudarStatusFechamento(ctx context.Context, clienteID int64, mes, status string) error {
	if !honorario.StatusValido(status) {
		return fmt.Errorf("status desconhecido %q", status)
	}
	agora := agoraTexto(s)
	var q string
	switch status {
	case honorario.Pendente:
		q = `UPDATE fechamentos SET status = 'pendente', cobrado_em = NULL, pago_em = NULL WHERE cliente_id = ? AND mes = ?`
	case honorario.Cobrado:
		q = `UPDATE fechamentos SET status = 'cobrado', cobrado_em = coalesce(cobrado_em, '` + agora + `'), pago_em = NULL WHERE cliente_id = ? AND mes = ?`
	case honorario.Pago:
		q = `UPDATE fechamentos SET status = 'pago', pago_em = coalesce(pago_em, '` + agora + `') WHERE cliente_id = ? AND mes = ?`
	}
	r, err := s.db.ExecContext(ctx, q, clienteID, mes)
	if err != nil {
		return err
	}
	if n, _ := r.RowsAffected(); n == 0 {
		return ErrSemFechamento
	}
	return nil
}

// UltimoMesFechado do cliente ("" se nunca fechou).
func (s *Store) UltimoMesFechado(ctx context.Context, clienteID int64) (string, error) {
	return ultimoFechado(ctx, s.db, clienteID)
}

type consultor interface {
	QueryRowContext(ctx context.Context, q string, args ...any) *sql.Row
}

func ultimoFechado(ctx context.Context, db consultor, clienteID int64) (string, error) {
	var m string
	err := db.QueryRowContext(ctx, `SELECT coalesce(max(mes), '') FROM fechamentos WHERE cliente_id = ?`, clienteID).Scan(&m)
	return m, err
}

// CandidataAjuste é uma nota contada num mês fechado que foi cancelada depois
// e ainda não tem ajuste.
type CandidataAjuste struct {
	Fechamento Fechamento
	Nota       NotaFechada
	Origem     string // origem do cancelamento
}

// CandidatasAjuste procura, nos meses fechados, notas que contaram e foram
// canceladas depois, ainda sem ajuste. Quem decide se deixou de contar é o
// pacote honorario (pelo plano congelado).
func (s *Store) CandidatasAjuste(ctx context.Context) ([]CandidataAjuste, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT f.cliente_id, f.mes, j.value, e.origem
		FROM fechamentos f, json_each(f.notas) j
		JOIN eventos e ON e.nota_id = j.value ->> 'id' AND e.tipo IN ('101101', '105102') AND e.estado = 'registrado'
		LEFT JOIN ajustes_honorario a ON a.nota_id = e.nota_id
		WHERE (j.value ->> 'contou') = 1 AND (j.value ->> 'cancelada') = 0 AND a.id IS NULL
		ORDER BY f.mes, e.nota_id`)
	if err != nil {
		return nil, err
	}
	type linha struct {
		cliente      int64
		mes, nota, o string
	}
	var ls []linha
	for rows.Next() {
		var l linha
		if err := rows.Scan(&l.cliente, &l.mes, &l.nota, &l.o); err != nil {
			rows.Close()
			return nil, err
		}
		ls = append(ls, l)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	var out []CandidataAjuste
	for _, l := range ls {
		f, err := s.FechamentoDoMes(ctx, l.cliente, l.mes)
		if err != nil {
			return nil, err
		}
		var n NotaFechada
		if err := json.Unmarshal([]byte(l.nota), &n); err != nil {
			return nil, err
		}
		out = append(out, CandidataAjuste{Fechamento: *f, Nota: n, Origem: l.o})
	}
	return out, nil
}

// CriarAjuste grava o ajuste de uma nota (uma vez só: a segunda chamada não faz nada).
func (s *Store) CriarAjuste(ctx context.Context, a Ajuste) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO ajustes_honorario (cliente_id, nota_id, mes_origem, valor, descricao, criado_em)
		VALUES (?, ?, ?, ?, ?, ?) ON CONFLICT (nota_id) DO NOTHING`,
		a.ClienteID, a.NotaID, a.MesOrigem, a.Valor, a.Descricao, agoraTexto(s))
	return err
}

// AjustesDoMesOrigem conta quantas notas do mês fechado já viraram ajuste.
func (s *Store) AjustesDoMesOrigem(ctx context.Context, clienteID int64, mes string) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM ajustes_honorario WHERE cliente_id = ? AND mes_origem = ?`,
		clienteID, mes).Scan(&n)
	return n, err
}

// AjustesPendentes lista os ajustes do cliente que ainda não entraram num
// fechamento, de meses anteriores a 'ate'.
func (s *Store) AjustesPendentes(ctx context.Context, clienteID int64, ate string) ([]Ajuste, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, cliente_id, nota_id, mes_origem, valor, descricao FROM ajustes_honorario
		WHERE cliente_id = ? AND mes_aplicado IS NULL AND mes_origem < ? ORDER BY id`, clienteID, ate)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var l []Ajuste
	for rows.Next() {
		var a Ajuste
		if err := rows.Scan(&a.ID, &a.ClienteID, &a.NotaID, &a.MesOrigem, &a.Valor, &a.Descricao); err != nil {
			return nil, err
		}
		l = append(l, a)
	}
	return l, rows.Err()
}
