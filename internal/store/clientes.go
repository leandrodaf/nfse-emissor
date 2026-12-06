package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/ambiente"
	"github.com/leandrodaf/nfse-emissor/internal/clientes"
	"github.com/leandrodaf/nfse-emissor/internal/das"
	"github.com/leandrodaf/nfse-emissor/internal/dps"
)

// Erros do cadastro.
var (
	ErrClienteNaoEncontrado = errors.New("cliente não encontrado")
	ErrCNPJDuplicado        = errors.New("já existe um cliente com este CNPJ")
	ErrApelidoDuplicado     = errors.New("este cliente já tem um serviço com esse apelido")
	ErrSemCertificado       = errors.New("o cliente não tem certificado guardado")
	ErrNumeroJaUsado        = errors.New("esse número já foi usado nesta série; o próximo número só pode avançar")
	ErrCNPJComNotas         = errors.New("o CNPJ não pode mudar depois que o cliente emitiu notas")
)

// SalvarCliente cria (ID = 0) ou atualiza o cliente. Valide antes com Normalizar.
func (s *Store) SalvarCliente(ctx context.Context, c *clientes.Cliente) error {
	agora := s.agora().UTC().Format(time.RFC3339Nano)
	var pct any
	if c.PercentualTributosSN != nil {
		pct = int(*c.PercentualTributosSN)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if c.ID == 0 {
		res, err := tx.ExecContext(ctx, `INSERT INTO clientes (cnpj, razao_social, inscricao_municipal, email,
			telefone, municipio, regime, apuracao, percentual_sn, serie, ambiente, limite_anual, alerta_limite,
			iss_retido, aliquota_iss, salao_parceiro, anexo_simples, criado_em, atualizado_em)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			c.CNPJ, c.RazaoSocial, c.InscricaoMunicipal, c.Email, c.Telefone, c.Municipio, int(c.Regime),
			int(c.Apuracao), pct, c.Serie, int(c.Ambiente), int64(c.LimiteAnual), c.AlertaLimite,
			boolInt(c.ISSRetido), int(c.AliquotaISS), boolInt(c.SalaoParceiro), anexoDoCliente(c), agora, agora)
		if err != nil {
			return traduzirUnico(err)
		}
		if c.ID, err = res.LastInsertId(); err != nil {
			return err
		}
		return tx.Commit()
	}

	var cnpjAtual string
	if err := tx.QueryRowContext(ctx, `SELECT cnpj FROM clientes WHERE id = ?`, c.ID).Scan(&cnpjAtual); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrClienteNaoEncontrado
		}
		return err
	}
	if cnpjAtual != c.CNPJ {
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM dps WHERE cnpj = ?`, cnpjAtual).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			return ErrCNPJComNotas
		}
	}
	// O ambiente NÃO é gravado aqui: o formulário do cadastro não o traz, e
	// trocar testes ↔ produção só pode acontecer por DefinirAmbiente (com as
	// conferências da troca). Antes, salvar o cadastro voltava o cliente para testes.
	if _, err := tx.ExecContext(ctx, `UPDATE clientes SET cnpj = ?, razao_social = ?, inscricao_municipal = ?,
		email = ?, telefone = ?, municipio = ?, regime = ?, apuracao = ?, percentual_sn = ?, serie = ?,
		limite_anual = ?, alerta_limite = ?, iss_retido = ?, aliquota_iss = ?, salao_parceiro = ?, anexo_simples = ?,
		atualizado_em = ? WHERE id = ?`,
		c.CNPJ, c.RazaoSocial, c.InscricaoMunicipal, c.Email, c.Telefone, c.Municipio, int(c.Regime),
		int(c.Apuracao), pct, c.Serie, int64(c.LimiteAnual), c.AlertaLimite, boolInt(c.ISSRetido), int(c.AliquotaISS), boolInt(c.SalaoParceiro), anexoDoCliente(c), agora, c.ID); err != nil {
		return traduzirUnico(err)
	}
	return tx.Commit()
}

// anexoDoCliente: o anexo gravado (vazio vira o padrão, III).
func anexoDoCliente(c *clientes.Cliente) string {
	if c.AnexoSimples == "" {
		return string(das.AnexoIII)
	}
	return string(c.AnexoSimples)
}

const colunasCliente = `id, cnpj, razao_social, inscricao_municipal, email, telefone, municipio,
	regime, apuracao, percentual_sn, serie, ambiente, limite_anual, alerta_limite, iss_retido, aliquota_iss, salao_parceiro,
	anexo_simples`

func lerCliente(row interface{ Scan(...any) error }) (*clientes.Cliente, error) {
	var (
		c                     clientes.Cliente
		regime, apuracao, amb int
		pct                   sql.NullInt64
		limite                int64
		issRetido, aliquota   int
		salao                 int
		anexo                 string
	)
	if err := row.Scan(&c.ID, &c.CNPJ, &c.RazaoSocial, &c.InscricaoMunicipal, &c.Email, &c.Telefone,
		&c.Municipio, &regime, &apuracao, &pct, &c.Serie, &amb, &limite, &c.AlertaLimite, &issRetido, &aliquota, &salao, &anexo); err != nil {
		return nil, err
	}
	c.Regime = dps.Regime(regime)
	c.Apuracao = dps.RegimeApuracao(apuracao)
	c.Ambiente = ambiente.Ambiente(amb)
	c.LimiteAnual = dps.Centavos(limite)
	c.ISSRetido, c.AliquotaISS = issRetido == 1, dps.Percentual(aliquota)
	c.SalaoParceiro = salao == 1
	c.AnexoSimples = das.Anexo(anexo)
	if pct.Valid {
		p := dps.Percentual(pct.Int64)
		c.PercentualTributosSN = &p
	}
	return &c, nil
}

// BuscarCliente devolve o cliente pelo ID.
func (s *Store) BuscarCliente(ctx context.Context, id int64) (*clientes.Cliente, error) {
	c, err := lerCliente(s.db.QueryRowContext(ctx, `SELECT `+colunasCliente+` FROM clientes WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrClienteNaoEncontrado
	}
	return c, err
}

// ListarClientes devolve todos, em ordem de razão social.
func (s *Store) ListarClientes(ctx context.Context) ([]clientes.Cliente, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+colunasCliente+` FROM clientes ORDER BY razao_social COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var lista []clientes.Cliente
	for rows.Next() {
		c, err := lerCliente(rows)
		if err != nil {
			return nil, err
		}
		lista = append(lista, *c)
	}
	return lista, rows.Err()
}

// SalvarServico cria ou atualiza um serviço. Se ele for o padrão, os outros
// do cliente deixam de ser (na mesma transação).
func (s *Store) SalvarServico(ctx context.Context, sv *clientes.Servico) error {
	var valor any
	if sv.ValorPadrao != nil {
		valor = int64(*sv.ValorPadrao)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if sv.Padrao {
		if _, err := tx.ExecContext(ctx, `UPDATE servicos SET padrao = 0 WHERE cliente_id = ? AND id <> ?`,
			sv.ClienteID, sv.ID); err != nil {
			return err
		}
	}
	if sv.ID == 0 {
		res, err := tx.ExecContext(ctx, `INSERT INTO servicos (cliente_id, apelido, ctribnac, cnbs, descricao,
			valor_padrao, padrao, cindop, cst_ibscbs, cclasstrib) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			sv.ClienteID, sv.Apelido, sv.CodigoTributacaoNacional, sv.CodigoNBS, sv.Descricao, valor, boolInt(sv.Padrao),
			sv.CIndOp, sv.CST, sv.CClassTrib)
		if err != nil {
			return traduzirUnico(err)
		}
		if sv.ID, err = res.LastInsertId(); err != nil {
			return err
		}
	} else {
		res, err := tx.ExecContext(ctx, `UPDATE servicos SET apelido = ?, ctribnac = ?, cnbs = ?, descricao = ?,
			valor_padrao = ?, padrao = ?, cindop = ?, cst_ibscbs = ?, cclasstrib = ? WHERE id = ? AND cliente_id = ?`,
			sv.Apelido, sv.CodigoTributacaoNacional, sv.CodigoNBS, sv.Descricao, valor, boolInt(sv.Padrao),
			sv.CIndOp, sv.CST, sv.CClassTrib, sv.ID, sv.ClienteID)
		if err != nil {
			return traduzirUnico(err)
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return errors.New("serviço não encontrado para este cliente")
		}
	}
	return tx.Commit()
}

// RemoverServico apaga um serviço do cadastro (as notas emitidas guardam os
// códigos no próprio XML; nada se perde).
func (s *Store) RemoverServico(ctx context.Context, clienteID, servicoID int64) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM servicos WHERE id = ? AND cliente_id = ?`, servicoID, clienteID)
	return err
}

// ListarServicos do cliente, o padrão primeiro.
func (s *Store) ListarServicos(ctx context.Context, clienteID int64) ([]clientes.Servico, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, cliente_id, apelido, ctribnac, cnbs, descricao,
		valor_padrao, padrao, cindop, cst_ibscbs, cclasstrib FROM servicos WHERE cliente_id = ? ORDER BY padrao DESC, apelido`, clienteID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var lista []clientes.Servico
	for rows.Next() {
		var (
			sv     clientes.Servico
			valor  sql.NullInt64
			padrao int
		)
		if err := rows.Scan(&sv.ID, &sv.ClienteID, &sv.Apelido, &sv.CodigoTributacaoNacional, &sv.CodigoNBS,
			&sv.Descricao, &valor, &padrao, &sv.CIndOp, &sv.CST, &sv.CClassTrib); err != nil {
			return nil, err
		}
		if valor.Valid {
			v := dps.Centavos(valor.Int64)
			sv.ValorPadrao = &v
		}
		sv.Padrao = padrao == 1
		lista = append(lista, sv)
	}
	return lista, rows.Err()
}

// CertificadoGuardado é o .pfx e a senha já cifrados pelo cofre, com o resumo.
type CertificadoGuardado struct {
	clientes.Certificado
	PFXCifrado   []byte
	SenhaCifrada []byte
}

// SalvarCertificado guarda (ou troca) o certificado do cliente.
func (s *Store) SalvarCertificado(ctx context.Context, clienteID int64, c CertificadoGuardado) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO certificados (cliente_id, pfx_cifrado, senha_cifrada, titular,
		emissor, cnpj, valido_de, valido_ate, importado_em) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (cliente_id) DO UPDATE SET pfx_cifrado = excluded.pfx_cifrado,
		senha_cifrada = excluded.senha_cifrada, titular = excluded.titular, emissor = excluded.emissor,
		cnpj = excluded.cnpj, valido_de = excluded.valido_de, valido_ate = excluded.valido_ate,
		importado_em = excluded.importado_em`,
		clienteID, c.PFXCifrado, c.SenhaCifrada, c.Titular, c.Emissor, c.CNPJ,
		c.ValidoDe.UTC().Format(time.RFC3339), c.ValidoAte.UTC().Format(time.RFC3339),
		s.agora().UTC().Format(time.RFC3339Nano))
	if err != nil {
		return fmt.Errorf("guardar certificado: %w", err)
	}
	return nil
}

// BuscarCertificado devolve o certificado cifrado do cliente.
func (s *Store) BuscarCertificado(ctx context.Context, clienteID int64) (*CertificadoGuardado, error) {
	var (
		c       CertificadoGuardado
		de, ate string
	)
	err := s.db.QueryRowContext(ctx, `SELECT pfx_cifrado, senha_cifrada, titular, emissor, cnpj, valido_de,
		valido_ate FROM certificados WHERE cliente_id = ?`, clienteID).
		Scan(&c.PFXCifrado, &c.SenhaCifrada, &c.Titular, &c.Emissor, &c.CNPJ, &de, &ate)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrSemCertificado
	}
	if err != nil {
		return nil, err
	}
	c.ValidoDe, _ = time.Parse(time.RFC3339, de)
	c.ValidoAte, _ = time.Parse(time.RFC3339, ate)
	return &c, nil
}

// ResumoNotas do cliente para a lista: notas emitidas no mês e a última emissão.
type ResumoNotas struct {
	NoMes         int
	UltimaEmissao time.Time
}

// ResumirNotas conta as DPS emitidas do CNPJ a partir de inicioMes.
func (s *Store) ResumirNotas(ctx context.Context, cnpj string, inicioMes time.Time) (ResumoNotas, error) {
	var (
		r      ResumoNotas
		ultima sql.NullString
	)
	err := s.db.QueryRowContext(ctx, `SELECT
		count(*) FILTER (WHERE atualizado_em >= ?), max(atualizado_em)
		FROM dps WHERE cnpj = ? AND estado = 'emitida'`,
		inicioMes.UTC().Format(time.RFC3339Nano), cnpj).Scan(&r.NoMes, &ultima)
	if err != nil {
		return r, err
	}
	if ultima.Valid {
		r.UltimaEmissao, _ = time.Parse(time.RFC3339Nano, ultima.String)
	}
	return r, nil
}

// ProximoNumero da série (1 se a série ainda não foi usada).
func (s *Store) ProximoNumero(ctx context.Context, cnpj, municipio string, serie int) (int64, error) {
	var n int64
	err := s.db.QueryRowContext(ctx, `SELECT proximo_numero FROM series_dps
		WHERE cnpj = ? AND municipio = ? AND serie = ?`, cnpj, municipio, serie).Scan(&n)
	if errors.Is(err, sql.ErrNoRows) {
		return 1, nil
	}
	return n, err
}

// AjustarProximoNumero define o próximo número da série, por exemplo para
// continuar a numeração de outro emissor. Só pode avançar: nunca aponta para
// um número já gravado nesta série.
func (s *Store) AjustarProximoNumero(ctx context.Context, cnpj, municipio string, serie int, proximo int64) error {
	if proximo < 1 || proximo > dps.NumeroMaximo {
		return fmt.Errorf("o próximo número vai de 1 a %d", int64(dps.NumeroMaximo))
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var maior sql.NullInt64
	if err := tx.QueryRowContext(ctx, `SELECT max(numero) FROM dps WHERE cnpj = ? AND municipio = ? AND serie = ?`,
		cnpj, municipio, serie).Scan(&maior); err != nil {
		return err
	}
	if maior.Valid && proximo <= maior.Int64 {
		return fmt.Errorf("%w (o último usado foi %d)", ErrNumeroJaUsado, maior.Int64)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO series_dps (cnpj, municipio, serie, proximo_numero)
		VALUES (?, ?, ?, ?) ON CONFLICT (cnpj, municipio, serie) DO UPDATE SET proximo_numero = excluded.proximo_numero`,
		cnpj, municipio, serie, proximo); err != nil {
		return err
	}
	return tx.Commit()
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// traduzirUnico transforma violações de UNIQUE em erros com mensagem para a tela.
func traduzirUnico(err error) error {
	msg := err.Error()
	switch {
	case strings.Contains(msg, "clientes.cnpj"):
		return ErrCNPJDuplicado
	case strings.Contains(msg, "servicos.cliente_id, servicos.apelido"):
		return ErrApelidoDuplicado
	default:
		return err
	}
}

// DefinirAmbiente troca o ambiente de emissão do cliente (1 produção, 2 produção restrita).
func (s *Store) DefinirAmbiente(ctx context.Context, clienteID int64, amb ambiente.Ambiente) error {
	r, err := s.db.ExecContext(ctx, `UPDATE clientes SET ambiente = ?, atualizado_em = ? WHERE id = ?`, int(amb), agoraTexto(s), clienteID)
	if err != nil {
		return err
	}
	if n, _ := r.RowsAffected(); n == 0 {
		return fmt.Errorf("cliente %d não encontrado", clienteID)
	}
	return nil
}

// NotasPorAmbiente conta as notas emitidas do cliente em cada ambiente.
func (s *Store) NotasPorAmbiente(ctx context.Context, clienteID int64) (teste, producao int, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT
		count(*) FILTER (WHERE d.ambiente = 2), count(*) FILTER (WHERE d.ambiente = 1)
		FROM notas n JOIN dps d ON d.id = n.dps_id
		WHERE n.cliente_id = ? AND n.estado = 'emitida'`, clienteID).Scan(&teste, &producao)
	return teste, producao, err
}

// NotasEmAndamento conta as notas do cliente na fila ou esperando atenção
// (trocar o ambiente com elas pendentes misturaria testes e produção).
func (s *Store) NotasEmAndamento(ctx context.Context, clienteID int64) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM notas WHERE cliente_id = ? AND estado IN ('na_fila', 'atencao')`,
		clienteID).Scan(&n)
	return n, err
}

// FaturadoNoAno soma as notas emitidas do cliente no ano (pela data do
// serviço), no ambiente dado, sem as canceladas. Em centavos inteiros.
func (s *Store) FaturadoNoAno(ctx context.Context, clienteID int64, ano int, amb ambiente.Ambiente) (dps.Centavos, error) {
	var soma int64
	err := s.db.QueryRowContext(ctx, `SELECT coalesce(sum(n.valor), 0) FROM notas n
		JOIN dps d ON d.id = n.dps_id
		WHERE n.cliente_id = ? AND n.estado = 'emitida' AND d.ambiente = ? AND substr(n.data_servico, 1, 4) = ?
		AND NOT EXISTS (SELECT 1 FROM eventos e WHERE e.nota_id = n.id AND e.tipo IN ('101101', '105102')
		    AND e.estado = 'registrado')`,
		clienteID, int(amb), fmt.Sprintf("%04d", ano)).Scan(&soma)
	return dps.Centavos(soma), err
}

// SerieLivre: a próxima série que este CNPJ nunca usou no município (nem em
// DPS nem na numeração), acima da atual. Usada para cada instalação numerar
// numa série própria (números nunca colidem entre computadores).
func (s *Store) SerieLivre(ctx context.Context, cnpj, municipio string, atual int) (int, error) {
	var maior int
	err := s.db.QueryRowContext(ctx, `SELECT max(m) FROM (
		SELECT coalesce(max(serie), 0) AS m FROM dps WHERE cnpj = ? AND municipio = ?
		UNION ALL SELECT coalesce(max(serie), 0) FROM series_dps WHERE cnpj = ? AND municipio = ?
		UNION ALL SELECT ?)`, cnpj, municipio, cnpj, municipio, atual).Scan(&maior)
	if err != nil {
		return 0, err
	}
	if maior+1 > dps.SerieMaxima {
		return 0, fmt.Errorf("não há série livre para o CNPJ %s", cnpj)
	}
	return maior + 1, nil
}

// DefinirSerie troca a série de DPS do cliente (só ela; o resto do cadastro não muda).
func (s *Store) DefinirSerie(ctx context.Context, clienteID int64, serie int) error {
	if serie < dps.SerieMinima || serie > dps.SerieMaxima {
		return fmt.Errorf("série fora do intervalo: %d", serie)
	}
	r, err := s.db.ExecContext(ctx, `UPDATE clientes SET serie = ?, atualizado_em = ? WHERE id = ?`, serie, agoraTexto(s), clienteID)
	if err != nil {
		return err
	}
	if n, _ := r.RowsAffected(); n == 0 {
		return ErrClienteNaoEncontrado
	}
	return nil
}
