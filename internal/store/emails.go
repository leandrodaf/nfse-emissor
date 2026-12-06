package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// EstadoEmail de um e-mail na fila.
type EstadoEmail string

const (
	EmailPrevia     EstadoEmail = "previa"     // preparado; ela confere antes de enviar
	EmailNaFila     EstadoEmail = "na_fila"    // vai sair
	EmailEnviando   EstadoEmail = "enviando"   // o carteiro pegou
	EmailEnviado    EstadoEmail = "enviado"    // o servidor aceitou
	EmailFalhou     EstadoEmail = "falhou"     // pendência para reenviar
	EmailIncerto    EstadoEmail = "incerto"    // app caiu no meio: pode ter saído
	EmailDescartado EstadoEmail = "descartado" // ela decidiu não mandar
)

// Erros dos e-mails.
var (
	ErrEmailJaExiste  = errors.New("este resumo já foi preparado")
	ErrEmailNaoMuda   = errors.New("o e-mail mudou de estado; atualize a tela")
	ErrEmailNaoExiste = errors.New("e-mail não encontrado")
)

// PreferenciasEmail do cliente.
type PreferenciasEmail struct {
	ClienteID  int64
	Destinos   string
	Quando     string // lote | diario | fechamento
	Anexos     bool
	XMLs       bool
	Automatico bool
	Pix        string
	// PaginaCliente: anexar a página do cliente (HTML com as notas do ano)
	// ao e-mail de fechamento.
	PaginaCliente bool
	AtivoDesde    time.Time
	// Salvas: false quando o cliente nunca configurou (valores padrão).
	Salvas bool
}

// SalvarPreferenciasEmail grava as preferências. ativo_desde só é marcado
// quando os destinos passam de vazio para preenchido (ligar não manda o passado).
func (s *Store) SalvarPreferenciasEmail(ctx context.Context, p PreferenciasEmail) error {
	agora := agoraTexto(s)
	_, err := s.db.ExecContext(ctx, `INSERT INTO preferencias_email
		(cliente_id, destinos, quando, anexos, xmls, automatico, pix, pagina_cliente, ativo_desde, atualizado_em)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (cliente_id) DO UPDATE SET
			ativo_desde = CASE WHEN preferencias_email.destinos = '' AND excluded.destinos <> '' THEN excluded.ativo_desde
			                   ELSE preferencias_email.ativo_desde END,
			destinos = excluded.destinos, quando = excluded.quando, anexos = excluded.anexos, xmls = excluded.xmls,
			automatico = excluded.automatico, pix = excluded.pix, pagina_cliente = excluded.pagina_cliente,
			atualizado_em = excluded.atualizado_em`,
		p.ClienteID, p.Destinos, p.Quando, boolInt(p.Anexos), boolInt(p.XMLs), boolInt(p.Automatico), p.Pix, boolInt(p.PaginaCliente), agora, agora)
	return err
}

// PreferenciasDoCliente devolve as preferências (padrão se nunca salvou).
func (s *Store) PreferenciasDoCliente(ctx context.Context, clienteID int64) (*PreferenciasEmail, error) {
	p := &PreferenciasEmail{ClienteID: clienteID, Quando: "lote", Anexos: true}
	var anexos, xmls, auto, pagina int
	var desde string
	err := s.db.QueryRowContext(ctx, `SELECT destinos, quando, anexos, xmls, automatico, pix, pagina_cliente, ativo_desde
		FROM preferencias_email WHERE cliente_id = ?`, clienteID).Scan(&p.Destinos, &p.Quando, &anexos, &xmls, &auto, &p.Pix, &pagina, &desde)
	if errors.Is(err, sql.ErrNoRows) {
		return p, nil
	}
	if err != nil {
		return nil, err
	}
	p.Anexos, p.XMLs, p.Automatico, p.PaginaCliente, p.Salvas = anexos == 1, xmls == 1, auto == 1, pagina == 1, true
	p.AtivoDesde, _ = time.Parse(time.RFC3339Nano, desde)
	return p, nil
}

// ClientesComEmail lista as preferências de quem tem destino cadastrado.
func (s *Store) ClientesComEmail(ctx context.Context) ([]PreferenciasEmail, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT cliente_id FROM preferencias_email WHERE destinos <> '' ORDER BY cliente_id`)
	if err != nil {
		return nil, err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		ids = append(ids, id)
	}
	rows.Close()
	var l []PreferenciasEmail
	for _, id := range ids {
		p, err := s.PreferenciasDoCliente(ctx, id)
		if err != nil {
			return nil, err
		}
		l = append(l, *p)
	}
	return l, nil
}

// Email na fila de e-mails.
type Email struct {
	ID               int64
	Chave            string
	ClienteID        int64
	Tipo             string
	Referencia       string
	Estado           EstadoEmail
	Teste            bool
	Para             string
	Assunto          string
	Corpo            string
	CorpoHTML        string // vazio = só texto
	Anexos           bool
	XMLs             bool
	PaginaCliente    bool // fechamento: anexa a página do cliente
	Tentativas       int
	ProximaTentativa time.Time
	Mensagem         string
	CriadoEm         time.Time
	EnviadoEm        time.Time
}

// RefazerPrevia troca assunto e corpos de um e-mail que ainda é prévia (não
// saiu). Para e-mails de versões antigas, sem HTML.
func (s *Store) RefazerPrevia(ctx context.Context, id int64, assunto, corpo, html string) error {
	r, err := s.db.ExecContext(ctx, `UPDATE emails SET assunto = ?, corpo = ?, corpo_html = ?, atualizado_em = ?
		WHERE id = ? AND estado = 'previa'`, assunto, corpo, html, agoraTexto(s), id)
	if err != nil {
		return err
	}
	if n, _ := r.RowsAffected(); n == 0 {
		return ErrEmailNaoEPrevia
	}
	return nil
}

// ErrEmailNaoEPrevia: o e-mail já saiu da prévia (enviado, na fila ou descartado).
var ErrEmailNaoEPrevia = errors.New("o e-mail não está mais em prévia")

// CriarEmail grava um resumo preparado. A chave é única (ErrEmailJaExiste).
func (s *Store) CriarEmail(ctx context.Context, e *Email) error {
	agora := agoraTexto(s)
	r, err := s.db.ExecContext(ctx, `INSERT INTO emails (chave, cliente_id, tipo, referencia, estado, teste, para, assunto, corpo,
		corpo_html, anexos, xmls, pagina_cliente, criado_em, atualizado_em) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (chave) DO NOTHING`,
		e.Chave, e.ClienteID, e.Tipo, e.Referencia, string(e.Estado), boolInt(e.Teste), e.Para, e.Assunto, e.Corpo,
		e.CorpoHTML, boolInt(e.Anexos), boolInt(e.XMLs), boolInt(e.PaginaCliente), agora, agora)
	if err != nil {
		return err
	}
	if n, _ := r.RowsAffected(); n == 0 {
		return ErrEmailJaExiste
	}
	e.ID, _ = r.LastInsertId()
	return nil
}

// ExisteEmail diz se a chave já foi preparada.
func (s *Store) ExisteEmail(ctx context.Context, chave string) (bool, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM emails WHERE chave = ?`, chave).Scan(&n)
	return n > 0, err
}

const colunasEmail = `id, chave, cliente_id, tipo, referencia, estado, teste, para, assunto, corpo, anexos, xmls, tentativas,
	coalesce(proxima_tentativa, ''), mensagem, criado_em, coalesce(enviado_em, ''), corpo_html, pagina_cliente`

func lerEmail(sc interface{ Scan(...any) error }) (*Email, error) {
	var (
		e                        Email
		estado, prox, cri, envio string
		teste, anexos, xmls, pag int
	)
	if err := sc.Scan(&e.ID, &e.Chave, &e.ClienteID, &e.Tipo, &e.Referencia, &estado, &teste, &e.Para, &e.Assunto, &e.Corpo,
		&anexos, &xmls, &e.Tentativas, &prox, &e.Mensagem, &cri, &envio, &e.CorpoHTML, &pag); err != nil {
		return nil, err
	}
	e.Estado = EstadoEmail(estado)
	e.Teste, e.Anexos, e.XMLs, e.PaginaCliente = teste == 1, anexos == 1, xmls == 1, pag == 1
	e.ProximaTentativa, _ = time.Parse(time.RFC3339Nano, prox)
	e.CriadoEm, _ = time.Parse(time.RFC3339Nano, cri)
	e.EnviadoEm, _ = time.Parse(time.RFC3339Nano, envio)
	return &e, nil
}

// BuscarEmail pelo id.
func (s *Store) BuscarEmail(ctx context.Context, id int64) (*Email, error) {
	e, err := lerEmail(s.db.QueryRowContext(ctx, `SELECT `+colunasEmail+` FROM emails WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrEmailNaoExiste
	}
	return e, err
}

// FiltroEmails para listar.
type FiltroEmails struct {
	ClienteID int64
	Estados   []EstadoEmail
	Limite    int
}

// ListarEmails, mais recentes primeiro.
func (s *Store) ListarEmails(ctx context.Context, f FiltroEmails) ([]Email, error) {
	cond, args := []string{"1 = 1"}, []any{}
	if f.ClienteID != 0 {
		cond, args = append(cond, "cliente_id = ?"), append(args, f.ClienteID)
	}
	if len(f.Estados) > 0 {
		ph := strings.TrimSuffix(strings.Repeat("?, ", len(f.Estados)), ", ")
		cond = append(cond, "estado IN ("+ph+")")
		for _, e := range f.Estados {
			args = append(args, string(e))
		}
	}
	if f.Limite == 0 {
		f.Limite = 200
	}
	rows, err := s.db.QueryContext(ctx, `SELECT `+colunasEmail+` FROM emails WHERE `+strings.Join(cond, " AND ")+
		fmt.Sprintf(` ORDER BY id DESC LIMIT %d`, f.Limite), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var l []Email
	for rows.Next() {
		e, err := lerEmail(rows)
		if err != nil {
			return nil, err
		}
		l = append(l, *e)
	}
	return l, rows.Err()
}

// MudarEmail troca o estado só se o atual for um dos esperados.
func (s *Store) MudarEmail(ctx context.Context, id int64, de []EstadoEmail, para EstadoEmail, mensagem string) error {
	ph := strings.TrimSuffix(strings.Repeat("?, ", len(de)), ", ")
	args := []any{string(para), mensagem, agoraTexto(s), id}
	for _, e := range de {
		args = append(args, string(e))
	}
	q := `UPDATE emails SET estado = ?, mensagem = ?, atualizado_em = ?, proxima_tentativa = NULL`
	if para == EmailNaFila {
		q += `, tentativas = 0`
	}
	r, err := s.db.ExecContext(ctx, q+` WHERE id = ? AND estado IN (`+ph+`)`, args...)
	if err != nil {
		return err
	}
	if n, _ := r.RowsAffected(); n == 0 {
		return ErrEmailNaoMuda
	}
	return nil
}

// PegarProximoEmail marca como "enviando" o próximo e-mail da fila cuja hora
// chegou (nil se não há). Gravar antes de enviar: se o app cair no meio, o
// e-mail vira "incerto" e não é reenviado sozinho.
func (s *Store) PegarProximoEmail(ctx context.Context, agora time.Time) (*Email, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	e, err := lerEmail(tx.QueryRowContext(ctx, `SELECT `+colunasEmail+` FROM emails
		WHERE estado = 'na_fila' AND (proxima_tentativa IS NULL OR proxima_tentativa <= ?)
		ORDER BY id LIMIT 1`, agora.UTC().Format(time.RFC3339Nano)))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE emails SET estado = 'enviando', tentativas = tentativas + 1, atualizado_em = ?
		WHERE id = ? AND estado = 'na_fila'`, agoraTexto(s), e.ID); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	e.Estado, e.Tentativas = EmailEnviando, e.Tentativas+1
	return e, nil
}

// ConcluirEmail grava o resultado do envio.
func (s *Store) ConcluirEmail(ctx context.Context, id int64, estado EstadoEmail, mensagem string, proxima time.Time) error {
	agora := agoraTexto(s)
	var prox, enviado any
	if !proxima.IsZero() {
		prox = proxima.UTC().Format(time.RFC3339Nano)
	}
	if estado == EmailEnviado {
		enviado = agora
	}
	r, err := s.db.ExecContext(ctx, `UPDATE emails SET estado = ?, mensagem = ?, proxima_tentativa = ?, enviado_em = coalesce(?, enviado_em),
		atualizado_em = ? WHERE id = ? AND estado = 'enviando'`, string(estado), mensagem, prox, enviado, agora, id)
	if err != nil {
		return err
	}
	if n, _ := r.RowsAffected(); n == 0 {
		return ErrEmailNaoMuda
	}
	return nil
}

// RecuperarEmails: o que estava "enviando" quando o app fechou vira "incerto".
func (s *Store) RecuperarEmails(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `UPDATE emails SET estado = 'incerto', atualizado_em = ?,
		mensagem = 'o app fechou durante o envio: pode ter sido enviado' WHERE estado = 'enviando'`, agoraTexto(s))
	return err
}

// ProximaHoraEmail devolve quando o próximo e-mail agendado vence (zero se nenhum).
func (s *Store) ProximaHoraEmail(ctx context.Context) (time.Time, error) {
	var t sql.NullString
	err := s.db.QueryRowContext(ctx, `SELECT min(coalesce(proxima_tentativa, '')) FROM emails WHERE estado = 'na_fila'`).Scan(&t)
	if err != nil || !t.Valid {
		return time.Time{}, err
	}
	if t.String == "" {
		return time.Now(), nil
	}
	p, _ := time.Parse(time.RFC3339Nano, t.String)
	return p, nil
}

// Lote é um grupo de notas enviadas juntas (mesmo cliente e mesma hora de envio).
type Lote struct {
	ClienteID  int64
	Referencia string // enfileirada_em
	Emitidas   int
	Pendentes  int // atenção
	NaFila     int
}

// LotesTerminados lista os lotes desde 'desde' sem nota na fila e com ao
// menos uma emitida.
func (s *Store) LotesTerminados(ctx context.Context, clienteID int64, desde time.Time) ([]Lote, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT cliente_id, enfileirada_em,
			count(*) FILTER (WHERE estado = 'emitida'), count(*) FILTER (WHERE estado = 'atencao'),
			count(*) FILTER (WHERE estado = 'na_fila')
		FROM notas WHERE cliente_id = ? AND enfileirada_em IS NOT NULL AND julianday(enfileirada_em) >= julianday(?)
		GROUP BY cliente_id, enfileirada_em
		HAVING count(*) FILTER (WHERE estado = 'na_fila') = 0 AND count(*) FILTER (WHERE estado = 'emitida') > 0
		ORDER BY enfileirada_em`, clienteID, desde.UTC().Format(time.RFC3339Nano))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var l []Lote
	for rows.Next() {
		var x Lote
		if err := rows.Scan(&x.ClienteID, &x.Referencia, &x.Emitidas, &x.Pendentes, &x.NaFila); err != nil {
			return nil, err
		}
		l = append(l, x)
	}
	return l, rows.Err()
}

// NotasDoLote devolve as notas de um lote (com DPS, quando houver).
func (s *Store) NotasDoLote(ctx context.Context, clienteID int64, referencia string) ([]NotaComDPS, error) {
	return s.listarNotasOnde(ctx, `n.cliente_id = ? AND n.enfileirada_em = ?`, clienteID, referencia)
}

// NotasEmitidasEntre devolve as notas emitidas do cliente com emitida_em em [ini, fim).
func (s *Store) NotasEmitidasEntre(ctx context.Context, clienteID int64, ini, fim time.Time) ([]NotaComDPS, error) {
	return s.listarNotasOnde(ctx, `n.cliente_id = ? AND n.estado = 'emitida' AND julianday(n.emitida_em) >= julianday(?)
		AND julianday(n.emitida_em) < julianday(?)`, clienteID, ini.UTC().Format(time.RFC3339), fim.UTC().Format(time.RFC3339))
}

func (s *Store) listarNotasOnde(ctx context.Context, cond string, args ...any) ([]NotaComDPS, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+colunasNota+` FROM notas n LEFT JOIN dps d ON d.id = n.dps_id
		WHERE `+cond+` ORDER BY coalesce(d.numero, 0), n.id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var l []NotaComDPS
	for rows.Next() {
		r, err := lerNota(rows)
		if err != nil {
			return nil, err
		}
		l = append(l, *r)
	}
	return l, rows.Err()
}

// DevolverEmail põe de volta na fila um e-mail que não saiu por falta de
// internet, sem contar a tentativa.
func (s *Store) DevolverEmail(ctx context.Context, id int64, mensagem string) error {
	r, err := s.db.ExecContext(ctx, `UPDATE emails SET estado = 'na_fila', tentativas = max(tentativas - 1, 0), mensagem = ?,
		proxima_tentativa = NULL, atualizado_em = ? WHERE id = ? AND estado = 'enviando'`, mensagem, agoraTexto(s), id)
	if err != nil {
		return err
	}
	if n, _ := r.RowsAffected(); n == 0 {
		return ErrEmailNaoMuda
	}
	return nil
}

// Comunicacao da nota antes de um cancelamento: se ela já saiu num e-mail
// enviado ao dono (lote, dia ou fechamento) e se o mês dela já foi cobrado.
type Comunicacao struct {
	EmailEnviado   bool
	EmailPara      string
	EmailEnviadoEm time.Time
	StatusMes      string // "cobrado" ou "pago" (vazio se o mês não foi cobrado)
}

// ComunicacaoDaNota responde o que a revisão do cancelamento precisa saber.
func (s *Store) ComunicacaoDaNota(ctx context.Context, notaID int64) (Comunicacao, error) {
	var c Comunicacao
	var para, enviado sql.NullString
	// Diário: o dia da emissão no horário de Brasília (UTC-3, sem horário de verão).
	err := s.db.QueryRowContext(ctx, `SELECT e.para, e.enviado_em FROM notas n
		JOIN emails e ON e.cliente_id = n.cliente_id AND e.estado = 'enviado'
		WHERE n.id = ? AND (
			(e.tipo = 'lote' AND e.referencia = n.enfileirada_em)
			OR (e.tipo = 'diario' AND n.emitida_em IS NOT NULL AND e.referencia = date(n.emitida_em, '-3 hours'))
			OR (e.tipo = 'fechamento' AND e.referencia = substr(n.data_servico, 1, 7)))
		ORDER BY e.enviado_em DESC LIMIT 1`, notaID).Scan(&para, &enviado)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return c, err
	}
	c.EmailEnviado = err == nil
	c.EmailPara = para.String
	c.EmailEnviadoEm, _ = time.Parse(time.RFC3339Nano, enviado.String)
	var status sql.NullString
	err = s.db.QueryRowContext(ctx, `SELECT f.status FROM notas n
		JOIN fechamentos f ON f.cliente_id = n.cliente_id AND f.mes = substr(n.data_servico, 1, 7)
		WHERE n.id = ? AND f.status IN ('cobrado', 'pago')`, notaID).Scan(&status)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return c, err
	}
	c.StatusMes = status.String
	return c, nil
}
