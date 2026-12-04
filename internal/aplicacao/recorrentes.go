package aplicacao

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/acesso"
	"github.com/leandrodaf/nfse-emissor/internal/clientes"
	"github.com/leandrodaf/nfse-emissor/internal/dps"
	"github.com/leandrodaf/nfse-emissor/internal/formato"
	"github.com/leandrodaf/nfse-emissor/internal/recorrencia"
)

// ---------- Notas recorrentes (aba Recorrentes do cliente) ----------
//
// As regras (vigência, dia, marcadores, idempotência) ficam em
// internal/recorrencia; aqui só o texto da tela e o registro de uso. O modelo
// só cria rascunho: a emissão passa pela Revisão e pela confirmação de sempre.

// usuarioGerarSozinho aparece no registro de uso dos rascunhos criados no dia.
const usuarioGerarSozinho = NomeApp + " (gerar sozinho no dia)"

// ModeloRecorrenteForm é o modelo como a tela mostra e edita (texto).
type ModeloRecorrenteForm struct {
	ID           int64  `json:"id"`
	Nome         string `json:"nome"`
	TomadorDoc   string `json:"tomadorDoc"`
	TomadorNome  string `json:"tomadorNome"`
	TomadorEmail string `json:"tomadorEmail"`
	ServicoID    string `json:"servicoId"` // "0" = padrão
	Valor        string `json:"valor"`
	Descricao    string `json:"descricao"`
	Dia          string `json:"dia"`    // "1".."28" ou "ultimo"
	Inicio       string `json:"inicio"` // mm/aaaa
	Fim          string `json:"fim"`    // mm/aaaa; vazio = sem fim
	Ativo        bool   `json:"ativo"`
	// ProfissionalCNPJ: salão-parceiro, o profissional da nota (vazio = nenhum).
	ProfissionalCNPJ string `json:"profissionalCnpj"`
}

// ItemRecorrente é uma linha da aba Recorrentes.
type ItemRecorrente struct {
	Form     ModeloRecorrenteForm `json:"form"`
	Resumo   string               `json:"resumo"`   // "Todo dia 10 · R$ 1.500,00 · Corte"
	Tomador  string               `json:"tomador"`  // "Maria Souza · 529.982.247-25"
	Vigencia string               `json:"vigencia"` // "Desde 11/2026"
	Situacao string               `json:"situacao"` // Ativo | Pausado | Encerrado | Começa em 01/2027
	Cor      string               `json:"cor"`      // verde | amarelo | cinza
	// MesAtual: como está o mês atual ("Dezembro: gerado em 10/12").
	MesAtual string `json:"mesAtual"`
	// DescricaoMes: a descrição como sai na nota do mês atual (vazio = a do serviço).
	DescricaoMes string `json:"descricaoMes"`
	// PodeGerarDeNovo: o rascunho do mês foi apagado; só volta a pedido.
	PodeGerarDeNovo bool `json:"podeGerarDeNovo"`
}

// TelaRecorrentes é a aba Recorrentes do cliente.
type TelaRecorrentes struct {
	Modelos       []ItemRecorrente     `json:"modelos"`
	Novo          ModeloRecorrenteForm `json:"novo"`
	Servicos      []Opcao              `json:"servicos"`
	Profissionais []Opcao              `json:"profissionais"` // vazio se não é salão-parceiro
	Dias          []Opcao              `json:"dias"`
	GerarSozinho  bool                 `json:"gerarSozinho"`
	// Competencia atual (AAAA-MM), para "Gerar de novo".
	Competencia string `json:"competencia"`
	Marcadores  string `json:"marcadores"`
}

// ResultadoRecorrentes do botão "Gerar recorrentes de <mês>".
type ResultadoRecorrentes struct {
	OK       bool     `json:"ok"`
	Erro     string   `json:"erro,omitempty"`
	Geradas  int      `json:"geradas"`
	Mensagem string   `json:"mensagem"`
	Detalhes []string `json:"detalhes"`
	NotaIDs  []int64  `json:"notaIds"`
}

// Recorrentes lista os modelos do cliente.
func (a *App) Recorrentes(clienteID int64) (*TelaRecorrentes, error) {
	if err := a.pronto(); err != nil {
		return nil, err
	}
	ctx := a.ctx
	cli, servicos, _, err := a.dadosCliente(ctx, clienteID)
	if err != nil {
		return nil, err
	}
	modelos, err := a.banco.ModelosDoCliente(ctx, clienteID)
	if err != nil {
		return nil, err
	}
	agora := a.cfg.Agora()
	comp := recorrencia.Mes(agora)
	geracoes, err := a.banco.Geracoes(ctx, clienteID, recorrencia.Chave(comp))
	if err != nil {
		return nil, err
	}
	sozinho, err := a.banco.GerarSozinho(ctx, clienteID)
	if err != nil {
		return nil, err
	}
	t := &TelaRecorrentes{Modelos: make([]ItemRecorrente, 0, len(modelos)), Servicos: opcoesServico(servicos),
		Profissionais: []Opcao{}, GerarSozinho: sozinho, Competencia: recorrencia.Chave(comp),
		Novo:       ModeloRecorrenteForm{ServicoID: "0", Dia: "ultimo", Inicio: comp.Format("01/2006"), Ativo: true},
		Marcadores: "Na descrição: {mes} vira \"" + recorrencia.NomeMes(comp) + "\", {ano} vira \"" + strconv.Itoa(comp.Year()) + "\" e {competencia} vira \"" + comp.Format("01/2006") + "\"."}
	t.Dias = append(t.Dias, Opcao{Valor: "ultimo", Rotulo: "Último dia do mês"})
	for d := 1; d <= recorrencia.DiaMaximo; d++ {
		t.Dias = append(t.Dias, Opcao{Valor: strconv.Itoa(d), Rotulo: "Dia " + strconv.Itoa(d)})
	}
	if cli.SalaoParceiro {
		if profs, err := a.banco.Profissionais(ctx, clienteID); err == nil {
			for _, p := range profs {
				t.Profissionais = append(t.Profissionais, Opcao{Valor: formato.CNPJ(p.CNPJ), Rotulo: fmt.Sprintf("%s (%s%%)", p.Nome, formato.Decimal(int64(p.Cota)))})
			}
		}
	}
	for _, m := range modelos {
		var g *recorrencia.Geracao
		if x, ok := geracoes[m.ID]; ok {
			g = &x
		}
		t.Modelos = append(t.Modelos, itemRecorrente(m, servicos, comp, agora, g))
	}
	return t, nil
}

func itemRecorrente(m recorrencia.Modelo, servicos []clientes.Servico, comp, agora time.Time, g *recorrencia.Geracao) ItemRecorrente {
	it := ItemRecorrente{Form: formDoModelo(m), Tomador: tomadorTexto(m.TomadorNome, formatarDocumento(m.TomadorDoc)),
		Vigencia: "Desde " + m.Inicio.Format("01/2006"), Situacao: "Ativo", Cor: "verde"}
	servico := "—"
	if s, ok := servicoDe(m.ServicoID, servicos); ok {
		servico = s.Apelido
	}
	it.Resumo = fmt.Sprintf("Todo %s · %s · %s", m.TextoDia(), formato.Reais(int64(m.Valor)), servico)
	if !m.Fim.IsZero() {
		it.Vigencia = "De " + m.Inicio.Format("01/2006") + " a " + m.Fim.Format("01/2006")
	}
	switch {
	case !m.Ativo:
		it.Situacao, it.Cor = "Pausado", "cinza"
	case !m.Fim.IsZero() && comp.After(m.Fim):
		it.Situacao, it.Cor = "Encerrado", "cinza"
	case comp.Before(m.Inicio):
		it.Situacao, it.Cor = "Começa em "+m.Inicio.Format("01/2006"), "amarelo"
	}
	if m.Descricao != "" {
		it.DescricaoMes = recorrencia.ExpandirDescricao(m.Descricao, comp)
	}
	mes := primeiraMaiuscula(recorrencia.NomeMes(comp))
	switch recorrencia.Decidir(m, comp, agora, g) {
	case recorrencia.Gerar:
		it.MesAtual = mes + ": falta gerar (venceu no " + m.TextoDia() + ")"
	case recorrencia.JaGerada:
		it.MesAtual = mes + ": gerado em " + g.GeradaEm.In(dps.FusoBrasilia).Format("02/01")
	case recorrencia.RascunhoApagou:
		it.MesAtual = mes + ": o rascunho foi apagado; não gera de novo sozinho"
		it.PodeGerarDeNovo = m.Ativo && m.ValeEm(comp)
	case recorrencia.AindaNaoVenceu:
		it.MesAtual = mes + ": vence no " + m.TextoDia()
	}
	return it
}

func formDoModelo(m recorrencia.Modelo) ModeloRecorrenteForm {
	f := ModeloRecorrenteForm{ID: m.ID, Nome: m.Nome, TomadorDoc: formatarDocumento(m.TomadorDoc), TomadorNome: m.TomadorNome,
		TomadorEmail: m.TomadorEmail, ServicoID: strconv.FormatInt(m.ServicoID, 10), Valor: formato.Decimal(int64(m.Valor)),
		Descricao: m.Descricao, Dia: "ultimo", Inicio: m.Inicio.Format("01/2006"), Ativo: m.Ativo}
	if m.Dia != recorrencia.UltimoDia {
		f.Dia = strconv.Itoa(m.Dia)
	}
	if !m.Fim.IsZero() {
		f.Fim = m.Fim.Format("01/2006")
	}
	if m.ProfissionalCNPJ != "" {
		f.ProfissionalCNPJ = formato.CNPJ(m.ProfissionalCNPJ)
	}
	return f
}

// modeloDoForm lê o texto da tela; as regras ficam em recorrencia.Normalizar.
func modeloDoForm(f ModeloRecorrenteForm) (recorrencia.Modelo, map[string]string) {
	erros := map[string]string{}
	m := recorrencia.Modelo{ID: f.ID, Nome: f.Nome, TomadorDoc: f.TomadorDoc, TomadorNome: f.TomadorNome,
		TomadorEmail: f.TomadorEmail, Descricao: f.Descricao, Ativo: f.Ativo, ProfissionalCNPJ: f.ProfissionalCNPJ}
	if v := strings.TrimSpace(f.Valor); v != "" {
		c, err := formato.LerCentesimos(v)
		if err != nil {
			erros["valor"] = err.Error()
		}
		m.Valor = dps.Centavos(c)
	}
	if s := strings.TrimSpace(f.ServicoID); s != "" {
		id, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			erros["servicoId"] = "serviço inválido"
		}
		m.ServicoID = id
	}
	switch d := strings.TrimSpace(f.Dia); d {
	case "ultimo":
		m.Dia = recorrencia.UltimoDia
	case "":
		erros["dia"] = "escolha o dia do mês"
	default:
		n, err := strconv.Atoi(d)
		if err != nil || n < 1 {
			erros["dia"] = "escolha um dia de 1 a 28 ou o último dia do mês"
		}
		m.Dia = n
	}
	mes := func(campo, texto string) time.Time {
		texto = strings.TrimSpace(texto)
		if texto == "" {
			return time.Time{}
		}
		t, err := time.ParseInLocation("01/2006", texto, dps.FusoBrasilia)
		if err != nil {
			erros[campo] = "use mm/aaaa"
		}
		return t
	}
	m.Inicio, m.Fim = mes("inicio", f.Inicio), mes("fim", f.Fim)
	return m, erros
}

// SalvarModeloRecorrente cria ou altera um modelo (aba Recorrentes).
func (a *App) SalvarModeloRecorrente(clienteID int64, f ModeloRecorrenteForm) ResultadoSalvar {
	if err := a.exigir(acesso.Clientes); err != nil {
		return ResultadoSalvar{Resultado: falha(err)}
	}
	ctx := a.ctx
	cli, servicos, _, err := a.dadosCliente(ctx, clienteID)
	if err != nil {
		return ResultadoSalvar{Resultado: falha(err)}
	}
	profs, err := a.banco.Profissionais(ctx, clienteID)
	if err != nil {
		return ResultadoSalvar{Resultado: falha(err)}
	}
	m, erros := modeloDoForm(f)
	m.ClienteID = clienteID
	if e := m.Normalizar(recorrencia.Contexto{Cliente: *cli, Servicos: servicos, Profissionais: profs, Agora: a.cfg.Agora()}); e != nil {
		for k, v := range e {
			if _, ja := erros[k]; !ja {
				erros[k] = v
			}
		}
	}
	if len(erros) > 0 {
		return ResultadoSalvar{Resultado: errosCampo(erros)}
	}
	novo := m.ID == 0
	if err := a.banco.SalvarModelo(ctx, &m); err != nil {
		return ResultadoSalvar{Resultado: falha(err)}
	}
	acao := "Modelo recorrente alterado"
	if novo {
		acao = "Modelo recorrente criado"
	}
	_ = a.auditar(ctx, a.nomeDeQuem(), acao, clienteID, 0, fmt.Sprintf("%s · %s · todo %s", m.Nome, formato.Reais(int64(m.Valor)), m.TextoDia()))
	return ResultadoSalvar{Resultado: Resultado{OK: true}, ID: m.ID}
}

// PausarModeloRecorrente pausa (ativo=false) ou retoma o modelo.
func (a *App) PausarModeloRecorrente(clienteID, modeloID int64, ativo bool) Resultado {
	if err := a.exigir(acesso.Clientes); err != nil {
		return falha(err)
	}
	m, err := a.modeloDoCliente(a.ctx, clienteID, modeloID)
	if err != nil {
		return falha(err)
	}
	m.Ativo = ativo
	if err := a.banco.SalvarModelo(a.ctx, &m); err != nil {
		return falha(err)
	}
	acao := "Modelo recorrente pausado"
	if ativo {
		acao = "Modelo recorrente retomado"
	}
	_ = a.auditar(a.ctx, a.nomeDeQuem(), acao, clienteID, 0, m.Nome)
	return Resultado{OK: true}
}

// RemoverModeloRecorrente apaga o modelo (rascunhos e notas já gerados ficam).
func (a *App) RemoverModeloRecorrente(clienteID, modeloID int64) Resultado {
	if err := a.exigir(acesso.Clientes); err != nil {
		return falha(err)
	}
	m, err := a.modeloDoCliente(a.ctx, clienteID, modeloID)
	if err != nil {
		return falha(err)
	}
	if err := a.banco.RemoverModelo(a.ctx, clienteID, modeloID); err != nil {
		return falha(err)
	}
	_ = a.auditar(a.ctx, a.nomeDeQuem(), "Modelo recorrente apagado", clienteID, 0, m.Nome)
	return Resultado{OK: true}
}

// DefinirGerarSozinho liga ou desliga "gerar sozinho no dia" do cliente: os
// rascunhos são criados ao abrir o app no dia (nunca emitidos).
func (a *App) DefinirGerarSozinho(clienteID int64, ligado bool) Resultado {
	if err := a.exigir(acesso.Clientes); err != nil {
		return falha(err)
	}
	if _, err := a.banco.BuscarCliente(a.ctx, clienteID); err != nil {
		return falha(err)
	}
	if err := a.banco.DefinirGerarSozinho(a.ctx, clienteID, ligado); err != nil {
		return falha(err)
	}
	detalhe := "desligado"
	if ligado {
		detalhe = "ligado (só cria rascunhos; a emissão continua na Revisão)"
	}
	_ = a.auditar(a.ctx, a.nomeDeQuem(), "Gerar recorrentes sozinho no dia", clienteID, 0, detalhe)
	return Resultado{OK: true}
}

// GerarRecorrentes cria os rascunhos dos modelos do cliente para a
// competência (AAAA-MM, a escolhida no topo do Lançar notas). Repetir não
// duplica; rascunho apagado no mês não volta.
func (a *App) GerarRecorrentes(clienteID int64, competencia string) ResultadoRecorrentes {
	if err := a.exigir(acesso.Lancar); err != nil {
		return ResultadoRecorrentes{Erro: err.Error()}
	}
	r, err := a.gerarRecorrentes(a.ctx, clienteID, competencia, a.nomeDeQuem(), "Rascunho gerado do modelo recorrente")
	if err != nil {
		return ResultadoRecorrentes{Erro: err.Error()}
	}
	return r
}

// GerarRecorrenteDeNovo: o rascunho do mês foi apagado e a contadora pede de
// novo (decisão explícita; fica no registro de uso).
func (a *App) GerarRecorrenteDeNovo(clienteID, modeloID int64, competencia string) ResultadoRecorrentes {
	if err := a.exigir(acesso.Lancar); err != nil {
		return ResultadoRecorrentes{Erro: err.Error()}
	}
	m, err := a.modeloDoCliente(a.ctx, clienteID, modeloID)
	if err != nil {
		return ResultadoRecorrentes{Erro: err.Error()}
	}
	comp, err := recorrencia.LerCompetencia(competencia)
	if err != nil {
		return ResultadoRecorrentes{Erro: err.Error()}
	}
	if err := recorrencia.CompetenciaPermitida(comp, a.cfg.Agora()); err != nil {
		return ResultadoRecorrentes{Erro: err.Error()}
	}
	if err := a.banco.LiberarApagada(a.ctx, modeloID, recorrencia.Chave(comp)); err != nil {
		return ResultadoRecorrentes{Erro: err.Error()}
	}
	_ = a.auditar(a.ctx, a.nomeDeQuem(), "Recorrente liberado para gerar de novo", clienteID, 0, m.Nome+" · "+rotuloMes(recorrencia.Chave(comp)))
	r, err := a.gerarModelos(a.ctx, clienteID, []recorrencia.Modelo{m}, comp, a.nomeDeQuem(), "Rascunho gerado de novo do modelo recorrente")
	if err != nil {
		return ResultadoRecorrentes{Erro: err.Error()}
	}
	return r
}

func (a *App) modeloDoCliente(ctx context.Context, clienteID, modeloID int64) (recorrencia.Modelo, error) {
	modelos, err := a.banco.ModelosDoCliente(ctx, clienteID)
	if err != nil {
		return recorrencia.Modelo{}, err
	}
	for _, m := range modelos {
		if m.ID == modeloID {
			return m, nil
		}
	}
	return recorrencia.Modelo{}, errors.New("modelo recorrente não encontrado neste cliente")
}

// gerarRecorrentes: tela, assistente e "gerar sozinho" passam por aqui.
func (a *App) gerarRecorrentes(ctx context.Context, clienteID int64, competencia, usuario, acao string) (ResultadoRecorrentes, error) {
	if err := a.pronto(); err != nil {
		return ResultadoRecorrentes{}, err
	}
	if _, err := a.banco.BuscarCliente(ctx, clienteID); err != nil {
		return ResultadoRecorrentes{}, err
	}
	comp, err := recorrencia.LerCompetencia(competencia)
	if err != nil {
		return ResultadoRecorrentes{}, err
	}
	modelos, err := a.banco.ModelosDoCliente(ctx, clienteID)
	if err != nil {
		return ResultadoRecorrentes{}, err
	}
	if len(modelos) == 0 {
		return ResultadoRecorrentes{}, errors.New("este cliente não tem modelos recorrentes (cadastre na aba Recorrentes do cliente)")
	}
	return a.gerarModelos(ctx, clienteID, modelos, comp, usuario, acao)
}

func (a *App) gerarModelos(ctx context.Context, clienteID int64, modelos []recorrencia.Modelo, comp time.Time, usuario, acao string) (ResultadoRecorrentes, error) {
	res, err := recorrencia.GerarRascunhos(ctx, a.banco, modelos, comp, a.cfg.Agora(), usuario)
	if err != nil {
		return ResultadoRecorrentes{}, err
	}
	mes := rotuloMes(recorrencia.Chave(comp))
	r := ResultadoRecorrentes{OK: true, Geradas: res.Geradas(), Detalhes: []string{}, NotaIDs: []int64{}}
	for _, it := range res.Itens {
		if it.Decisao == recorrencia.Gerar {
			r.NotaIDs = append(r.NotaIDs, it.NotaID)
			_ = a.auditar(ctx, usuario, acao, clienteID, it.NotaID, it.Modelo.Nome+" · "+mes)
		}
		if it.Decisao != recorrencia.Pausado && it.Decisao != recorrencia.ForaDaVigencia {
			r.Detalhes = append(r.Detalhes, it.Texto)
		}
	}
	if r.Geradas > 0 {
		r.Mensagem = fmt.Sprintf("%s para %s: revise e emita em Revisar e emitir.", plural(r.Geradas, "rascunho recorrente gerado", "rascunhos recorrentes gerados"), mes)
	} else {
		r.Mensagem = "Nenhum rascunho novo para " + mes + "."
	}
	return r, nil
}

// rotuloRecorrentes: o texto do botão "Gerar recorrentes de <mês>" para cada
// competência do Lançar notas (vazio = nenhum modelo vale naquele mês).
func (a *App) rotuloRecorrentes(ctx context.Context, clienteID int64, comps []OpcaoCompetencia) {
	modelos, err := a.banco.ModelosDoCliente(ctx, clienteID)
	if err != nil || len(modelos) == 0 {
		return
	}
	agora := a.cfg.Agora()
	for i := range comps {
		comp, err := recorrencia.LerCompetencia(comps[i].Valor)
		if err != nil {
			continue
		}
		geracoes, err := a.banco.Geracoes(ctx, clienteID, recorrencia.Chave(comp))
		if err != nil {
			continue
		}
		valem, devidos := 0, 0
		for _, m := range modelos {
			if !m.Ativo || !m.ValeEm(comp) {
				continue
			}
			valem++
			var g *recorrencia.Geracao
			if x, ok := geracoes[m.ID]; ok {
				g = &x
			}
			if recorrencia.Devido(m, comp, agora, g) {
				devidos++
			}
		}
		if valem == 0 {
			continue
		}
		comps[i].Recorrentes = "Gerar recorrentes de " + recorrencia.NomeMes(comp)
		if devidos > 0 {
			comps[i].Recorrentes += fmt.Sprintf(" (%s)", plural(devidos, "pendente", "pendentes"))
		}
	}
}

// recorrentesDasNotas: nota → "recorrente: <nome do modelo>".
func (a *App) recorrentesDasNotas(ctx context.Context, clienteID int64) map[int64]string {
	nomes, err := a.banco.NomesPorNota(ctx, clienteID)
	if err != nil {
		return map[int64]string{}
	}
	for id, nome := range nomes {
		nomes[id] = "recorrente: " + nome
	}
	return nomes
}

// avisosRecorrentes: lembrete do dia (clientes com recorrentes vencidos e não
// gerados, no mês atual e no anterior). Cliente com "gerar sozinho no dia"
// tem os rascunhos criados aqui (nunca emitidos) e o aviso diz isso.
func (a *App) avisosRecorrentes(ctx context.Context, lista []clientes.Cliente) []AvisoDoDia {
	modelos, err := a.banco.ModelosAtivos(ctx)
	if err != nil || len(modelos) == 0 {
		return nil
	}
	nomes := map[int64]string{}
	for _, c := range lista {
		nomes[c.ID] = c.RazaoSocial
	}
	agora := a.cfg.Agora()
	atual := recorrencia.Mes(agora)
	var avisos []AvisoDoDia
	for _, comp := range []time.Time{atual.AddDate(0, -1, 0), atual} {
		geracoes, err := a.banco.Geracoes(ctx, 0, recorrencia.Chave(comp))
		if err != nil {
			continue
		}
		var ordem []int64
		devidos := map[int64][]recorrencia.Modelo{}
		for _, m := range modelos {
			var g *recorrencia.Geracao
			if x, ok := geracoes[m.ID]; ok {
				g = &x
			}
			if _, ok := nomes[m.ClienteID]; !ok || !recorrencia.Devido(m, comp, agora, g) {
				continue
			}
			if len(devidos[m.ClienteID]) == 0 {
				ordem = append(ordem, m.ClienteID)
			}
			devidos[m.ClienteID] = append(devidos[m.ClienteID], m)
		}
		mes := rotuloMes(recorrencia.Chave(comp))
		for _, id := range ordem {
			l := devidos[id]
			if sozinho, err := a.banco.GerarSozinho(ctx, id); err == nil && sozinho {
				if r, err := a.gerarModelos(ctx, id, l, comp, usuarioGerarSozinho, "Rascunho gerado sozinho do modelo recorrente"); err == nil && r.Geradas > 0 {
					avisos = append(avisos, AvisoDoDia{ClienteID: id, Tela: "lancar", Texto: fmt.Sprintf("%s: %s de %s. Revise e emita em Lançar notas (nada foi emitido).",
						nomes[id], plural(r.Geradas, "rascunho recorrente criado", "rascunhos recorrentes criados"), mes)})
				}
				continue
			}
			modelosTexto := make([]string, len(l))
			for i, m := range l {
				modelosTexto[i] = m.Nome
			}
			avisos = append(avisos, AvisoDoDia{ClienteID: id, Tela: "lancar", Texto: fmt.Sprintf("%s: %s de %s para gerar (%s). Use \"Gerar recorrentes\" em Lançar notas.",
				nomes[id], plural(len(l), "nota recorrente", "notas recorrentes"), mes, strings.Join(modelosTexto, ", "))})
		}
	}
	return avisos
}
