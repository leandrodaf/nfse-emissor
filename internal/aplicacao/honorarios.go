package aplicacao

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"github.com/leandrodaf/nfse-emissor/internal/acesso"
	"strconv"
	"strings"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/clientes"
	"github.com/leandrodaf/nfse-emissor/internal/documentos"
	"github.com/leandrodaf/nfse-emissor/internal/dps"
	"github.com/leandrodaf/nfse-emissor/internal/formato"
	"github.com/leandrodaf/nfse-emissor/internal/honorario"
	"github.com/leandrodaf/nfse-emissor/internal/store"
)

// ---------- Plano do cliente (aba Honorário do cadastro) ----------

// PlanoForm é o formulário do plano (valores em texto, como digitados).
type PlanoForm struct {
	Vigencia         string `json:"vigencia"`
	ValorAte         string `json:"valorAte"`
	Limite           string `json:"limite"`
	ValorAcima       string `json:"valorAcima"`
	Mensalidade      string `json:"mensalidade"`
	Minimo           string `json:"minimo"`
	CanceladasContam bool   `json:"canceladasContam"`
	// UsaPadrao: o cliente segue o plano padrão do escritório a partir da vigência.
	UsaPadrao bool `json:"usaPadrao"`
}

// PlanoLinha é um plano já gravado.
type PlanoLinha struct {
	Vigencia    string `json:"vigencia"`
	Rotulo      string `json:"rotulo"` // "desde novembro/2026"
	Descricao   string `json:"descricao"`
	Vigente     bool   `json:"vigente"`
	PodeRemover bool   `json:"podeRemover"`
}

// MesHonorario é uma linha do histórico do cliente (o que pagou mês a mês).
type MesHonorario struct {
	Mes         string `json:"mes"`
	Rotulo      string `json:"rotulo"`
	Notas       int    `json:"notas"`
	Total       string `json:"total"`
	Status      string `json:"status"`
	StatusTexto string `json:"statusTexto"`
	Cor         string `json:"cor"`
}

// TelaHonorarioCliente é a aba Honorário do cadastro.
type TelaHonorarioCliente struct {
	Form      PlanoForm      `json:"form"`
	Vigencias []Opcao        `json:"vigencias"`
	Planos    []PlanoLinha   `json:"planos"`
	Historico []MesHonorario `json:"historico"`
	// MesAtual: faixa e prévia do mês corrente ("" sem plano).
	MesAtual string `json:"mesAtual"`
	// NotasTipicas: ponto de partida do simulador (média dos últimos meses ou 30).
	NotasTipicas int    `json:"notasTipicas"`
	Aviso        string `json:"aviso"`
	// Plano padrão do escritório que vale agora ("" se não houver).
	PadraoFrase string `json:"padraoFrase"`
}

// HonorarioDoCliente monta a aba Honorário.
func (a *App) HonorarioDoCliente(clienteID int64) (*TelaHonorarioCliente, error) {
	if err := a.exigir(acesso.Honorarios); err != nil {
		return nil, err
	}
	if err := a.pronto(); err != nil {
		return nil, err
	}
	ctx := a.ctx
	cli, err := a.banco.BuscarCliente(ctx, clienteID)
	if err != nil {
		return nil, err
	}
	planos, err := a.banco.PlanosDoCliente(ctx, clienteID)
	if err != nil {
		return nil, err
	}
	padroes, err := a.banco.PlanosPadrao(ctx)
	if err != nil {
		return nil, err
	}
	ultimo, err := a.banco.UltimoMesFechado(ctx, clienteID)
	if err != nil {
		return nil, err
	}
	atual := a.mesAtual()
	t := &TelaHonorarioCliente{Planos: []PlanoLinha{}, Historico: []MesHonorario{}}

	// Vigências possíveis: do mês seguinte ao último fechado (no mínimo 12 meses
	// para trás) até 12 meses à frente.
	primeiro := honorario.MesesAte(atual, 13)[12]
	if ultimo != "" && proximoMes(ultimo) > primeiro {
		primeiro = proximoMes(ultimo)
	}
	for _, m := range mesesEntre(primeiro, proximoMes(atual), 12) {
		t.Vigencias = append(t.Vigencias, Opcao{Valor: m, Rotulo: rotuloMes(m)})
	}

	proprio := honorario.PlanoDoMes(planos, atual)
	vigente := honorario.PlanoEfetivo(planos, padroes, atual)
	for _, p := range planos {
		t.Planos = append(t.Planos, PlanoLinha{
			Vigencia: p.Vigencia, Rotulo: "desde " + rotuloMes(p.Vigencia), Descricao: descreverPlano(p),
			Vigente: proprio != nil && p.Vigencia == proprio.Vigencia, PodeRemover: ultimo == "" || p.Vigencia > ultimo,
		})
	}
	if pp := honorario.PlanoDoMes(padroes, atual); pp != nil {
		t.PadraoFrase = frasePlano(*pp)
	}

	// Formulário: parte do plano que vale agora (o próprio ou o padrão) ou de
	// um plano em branco, valendo a partir do primeiro mês ainda aberto.
	t.Form = PlanoForm{CanceladasContam: true, Limite: "0", UsaPadrao: proprio == nil || proprio.UsaPadrao}
	if vigente != nil {
		usa := t.Form.UsaPadrao
		t.Form = formDoPlano(*vigente)
		t.Form.UsaPadrao = usa
	}
	t.Form.Vigencia = atual
	if ultimo != "" && atual <= ultimo {
		t.Form.Vigencia = proximoMes(ultimo)
	}

	if vigente != nil {
		m, err := a.calcularMes(ctx, cli, atual)
		if err != nil {
			return nil, err
		}
		t.MesAtual = fmt.Sprintf("%s · prévia de %s: %s", honorario.Faixa(*vigente, m.calculo.Notas), rotuloMes(atual),
			formato.Reais(m.calculo.Total))
	} else {
		t.Aviso = "Sem plano: o honorário deste cliente não é calculado. Defina o plano padrão na tela Honorários ou um plano próprio aqui."
	}
	if cli.Ambiente != 1 {
		t.Aviso = strings.TrimSpace(t.Aviso + " O cliente está no ambiente de testes: notas de teste nunca entram no honorário.")
	}

	t.NotasTipicas = a.notasTipicas(ctx, clienteID)
	fechs, err := a.banco.Fechamentos(ctx, clienteID, "")
	if err != nil {
		return nil, err
	}
	for _, f := range fechs {
		txt, cor := textoStatus(f.Status)
		t.Historico = append(t.Historico, MesHonorario{Mes: f.Mes, Rotulo: rotuloMes(f.Mes), Notas: f.Calculo.Notas,
			Total: formato.Reais(f.Calculo.Total), Status: f.Status, StatusTexto: txt, Cor: cor})
	}
	return t, nil
}

// SalvarPlano grava o plano do cliente a partir da vigência escolhida.
func (a *App) SalvarPlano(clienteID int64, f PlanoForm) Resultado {
	if err := a.exigir(acesso.Honorarios); err != nil {
		return falha(err)
	}
	if err := a.pronto(); err != nil {
		return falha(err)
	}
	p, erros := planoDoForm(f)
	if f.UsaPadrao {
		p, erros = honorario.Plano{Vigencia: strings.TrimSpace(f.Vigencia), UsaPadrao: true}, map[string]string{}
	}
	if e := p.Validar(); e != nil {
		for k, v := range e {
			if _, ja := erros[k]; !ja {
				erros[k] = v
			}
		}
	}
	if len(erros) > 0 {
		return errosCampo(erros)
	}
	if err := a.banco.SalvarPlano(a.ctx, clienteID, p); err != nil {
		if errors.Is(err, store.ErrVigenciaFechada) {
			return errosCampo(map[string]string{"vigencia": err.Error()})
		}
		return falha(err)
	}
	_ = a.auditar(a.ctx, a.nomeDeQuem(), "Plano de honorário salvo", clienteID, 0,
		"desde "+rotuloMes(p.Vigencia)+": "+descreverPlano(p))
	return Resultado{OK: true}
}

// RemoverPlano apaga um plano que ainda não valeu em mês fechado.
func (a *App) RemoverPlano(clienteID int64, vigencia string) Resultado {
	if err := a.exigir(acesso.Honorarios); err != nil {
		return falha(err)
	}
	if err := a.pronto(); err != nil {
		return falha(err)
	}
	if err := a.banco.RemoverPlano(a.ctx, clienteID, vigencia); err != nil {
		return falha(err)
	}
	_ = a.auditar(a.ctx, a.nomeDeQuem(), "Plano de honorário removido", clienteID, 0, "desde "+rotuloMes(vigencia))
	return Resultado{OK: true}
}

// contadorFaixa é o aviso da Tela 2: "28 de 30 notas na faixa 1".
// Vazio quando o cliente não tem plano.
func (a *App) contadorFaixa(clienteID int64) string {
	if a.pronto() != nil {
		return ""
	}
	ctx := a.ctx
	cli, err := a.banco.BuscarCliente(ctx, clienteID)
	if err != nil {
		return ""
	}
	if cli.Ambiente != 1 {
		return "Ambiente de testes: estas notas não entram no honorário"
	}
	m, err := a.calcularMes(ctx, cli, a.mesAtual())
	if err != nil || m.plano == nil {
		return ""
	}
	return "Honorário: " + honorario.Faixa(*m.plano, m.calculo.Notas)
}

// ---------- Tela 6: Honorários do mês ----------

// LinhaHonorario é um cliente na tabela do mês.
type LinhaHonorario struct {
	ClienteID   int64  `json:"clienteId"`
	Cliente     string `json:"cliente"`
	CNPJ        string `json:"cnpj"`
	Notas       int    `json:"notas"`
	Faixa1      int    `json:"faixa1"`
	Faixa2      int    `json:"faixa2"`
	Honorario   string `json:"honorario"`
	Detalhe     string `json:"detalhe"`
	SemPlano    bool   `json:"semPlano"`
	Fechado     bool   `json:"fechado"`
	Status      string `json:"status"`
	StatusTexto string `json:"statusTexto"`
	Cor         string `json:"cor"`
}

// TelaHonorarios é a Tela 6.
type TelaHonorarios struct {
	Mes        string           `json:"mes"`
	MesRotulo  string           `json:"mesRotulo"`
	Meses      []Opcao          `json:"meses"`
	Status     []Opcao          `json:"status"`
	Linhas     []LinhaHonorario `json:"linhas"`
	Total      string           `json:"total"`
	Recebido   string           `json:"recebido"`
	AReceber   string           `json:"aReceber"`
	PodeFechar bool             `json:"podeFechar"`
	// PorQueNaoFecha explica o botão desabilitado ("" se pode).
	PorQueNaoFecha string `json:"porQueNaoFecha"`
	// Lembrete do dia 1: mês anterior ainda aberto.
	Lembrete string `json:"lembrete"`
	Previa   bool   `json:"previa"`
	// PadraoFrase: o plano padrão do escritório no mês ("" = sem padrão).
	PadraoFrase string `json:"padraoFrase"`
	// Regra: como as notas entram na conta (data de emissão).
	Regra string `json:"regra"`
}

// Honorarios monta a Tela 6 do mês ("" = mês passado, que é o que se fecha).
func (a *App) Honorarios(mes string) (*TelaHonorarios, error) {
	if err := a.exigir(acesso.Honorarios); err != nil {
		return nil, err
	}
	if err := a.pronto(); err != nil {
		return nil, err
	}
	ctx := a.ctx
	a.honMu.Lock()
	defer a.honMu.Unlock()
	if err := a.reconciliarAjustes(ctx); err != nil {
		return nil, err
	}
	atual := a.mesAtual()
	anterior := honorario.MesesAte(atual, 2)[1]
	if mes == "" {
		// Abre no mês anterior (o que se fecha agora). Sem nenhuma nota emitida
		// nele, abre no mês em andamento, onde as notas estão contando.
		mes = anterior
		if n, err := a.banco.EmitidasNoMes(ctx, anterior); err == nil && n == 0 {
			if f, err := a.banco.Fechamentos(ctx, 0, anterior); err == nil && len(f) == 0 {
				mes = atual
			}
		}
	}
	if _, err := time.Parse("2006-01", mes); err != nil {
		return nil, fmt.Errorf("mês inválido")
	}
	t := &TelaHonorarios{Mes: mes, MesRotulo: rotuloMes(mes), Linhas: []LinhaHonorario{}, Previa: mes >= atual,
		Regra: "As notas contam no mês em que foram emitidas, inclusive as retroativas (de competência anterior)."}
	if padroes, err := a.banco.PlanosPadrao(ctx); err == nil {
		if p := honorario.PlanoDoMes(padroes, mes); p != nil {
			t.PadraoFrase = frasePlano(*p)
		}
	}
	for _, m := range honorario.MesesAte(atual, 13) {
		r := rotuloMes(m)
		if m == atual {
			r += " (em andamento)"
		}
		t.Meses = append(t.Meses, Opcao{Valor: m, Rotulo: r})
	}
	for _, s := range []string{honorario.Pendente, honorario.Cobrado, honorario.Pago} {
		txt, _ := textoStatus(s)
		t.Status = append(t.Status, Opcao{Valor: s, Rotulo: txt})
	}

	clis, err := a.banco.ListarClientes(ctx)
	if err != nil {
		return nil, err
	}
	var total, recebido int64
	abertos, comPlano := 0, 0
	for i := range clis {
		cli := &clis[i]
		l := LinhaHonorario{ClienteID: cli.ID, Cliente: cli.RazaoSocial, CNPJ: formato.CNPJ(cli.CNPJ)}
		if f, err := a.banco.FechamentoDoMes(ctx, cli.ID, mes); err == nil {
			l.Fechado, l.Status = true, f.Status
			l.Notas, l.Faixa1, l.Faixa2 = f.Calculo.Notas, f.Calculo.Faixa1, f.Calculo.Faixa2
			l.Honorario = formato.Reais(f.Calculo.Total)
			l.Detalhe = detalheCalculo(f.Calculo, contarTeste(f.Notas))
			total += f.Calculo.Total
			if f.Status == honorario.Pago {
				recebido += f.Calculo.Total
			}
			comPlano++
		} else if !errors.Is(err, store.ErrSemFechamento) {
			return nil, err
		} else {
			m, err := a.calcularMes(ctx, cli, mes)
			if err != nil {
				return nil, err
			}
			if m.plano == nil {
				l.SemPlano, l.Honorario, l.Detalhe = true, "—", "sem plano de honorário"
				l.Notas = len(m.contam) + len(m.naoContam)
			} else {
				comPlano++
				abertos++
				l.Notas, l.Faixa1, l.Faixa2 = m.calculo.Notas, m.calculo.Faixa1, m.calculo.Faixa2
				l.Honorario = formato.Reais(m.calculo.Total)
				l.Detalhe = detalheCalculo(m.calculo, len(m.teste))
				if m.plano.DoPadrao {
					l.Detalhe = strings.TrimSuffix("plano padrão · "+l.Detalhe, " · ")
				}
				total += m.calculo.Total
			}
		}
		l.StatusTexto, l.Cor = textoStatus(l.Status)
		if !l.Fechado {
			l.StatusTexto, l.Cor = "Aberto", "cinza"
			if l.SemPlano {
				l.StatusTexto = ""
			}
		}
		t.Linhas = append(t.Linhas, l)
	}
	t.Total, t.Recebido, t.AReceber = formato.Reais(total), formato.Reais(recebido), formato.Reais(total-recebido)

	switch {
	case mes >= atual:
		t.PorQueNaoFecha = "O mês ainda não terminou: os números são uma prévia."
	case comPlano == 0:
		t.PorQueNaoFecha = "Nenhum cliente tem plano de honorário: defina o plano padrão do escritório (botão acima)."
	case abertos == 0:
		t.PorQueNaoFecha = "Mês já fechado para todos os clientes com plano."
	default:
		t.PodeFechar = true
	}

	// Lembrete de fechamento (spec: dia 1 de cada mês): mês passado ainda aberto.
	if mes != anterior {
		if ab, err := a.clientesAbertos(ctx, clis, anterior); err == nil && ab > 0 {
			t.Lembrete = fmt.Sprintf("%s ainda não foi fechado (%s).", primeiraMaiuscula(rotuloMes(anterior)), plural(ab, "cliente", "clientes"))
		}
	} else if t.PodeFechar {
		t.Lembrete = fmt.Sprintf("%s terminou: confira os números e feche o mês.", primeiraMaiuscula(rotuloMes(anterior)))
	}
	return t, nil
}

// ResultadoFechamento do botão "Fechar mês".
type ResultadoFechamento struct {
	Resultado
	Mensagem string   `json:"mensagem"`
	Avisos   []string `json:"avisos"`
}

// FecharMes congela o mês de todos os clientes com plano. Cada cliente fecha
// uma vez só (o banco recusa o segundo); quem tem cancelamento sem resposta
// fica para depois.
func (a *App) FecharMes(mes string) ResultadoFechamento {
	if err := a.exigir(acesso.Honorarios); err != nil {
		return ResultadoFechamento{Resultado: falha(err)}
	}
	if err := a.pronto(); err != nil {
		return ResultadoFechamento{Resultado: falha(err)}
	}
	ctx := a.ctx
	a.honMu.Lock()
	defer a.honMu.Unlock()
	if _, err := time.Parse("2006-01", mes); err != nil {
		return ResultadoFechamento{Resultado: falha(errors.New("mês inválido"))}
	}
	if mes >= a.mesAtual() {
		return ResultadoFechamento{Resultado: falha(errors.New("o mês ainda não terminou; só dá para fechar mês passado"))}
	}
	if err := a.reconciliarAjustes(ctx); err != nil {
		return ResultadoFechamento{Resultado: falha(err)}
	}
	clis, err := a.banco.ListarClientes(ctx)
	if err != nil {
		return ResultadoFechamento{Resultado: falha(err)}
	}
	r := ResultadoFechamento{Avisos: []string{}}
	fechados := 0
	usuario := a.nomeDeQuem()
	for i := range clis {
		cli := &clis[i]
		if _, err := a.banco.FechamentoDoMes(ctx, cli.ID, mes); err == nil {
			continue
		}
		m, err := a.calcularMes(ctx, cli, mes)
		if err != nil {
			return ResultadoFechamento{Resultado: falha(err)}
		}
		if m.plano == nil {
			continue
		}
		if n, err := a.banco.CancelamentosEmAndamento(ctx, cli.ID, mes); err != nil {
			return ResultadoFechamento{Resultado: falha(err)}
		} else if n > 0 {
			r.Avisos = append(r.Avisos, fmt.Sprintf("%s ficou aberto: %s sem resposta do governo. Confira no Histórico e feche de novo.",
				cli.RazaoSocial, plural(n, "cancelamento", "cancelamentos")))
			continue
		}
		f := &store.Fechamento{ClienteID: cli.ID, Mes: mes, Plano: *m.plano, Calculo: m.calculo, Ajustes: m.ajustes, Usuario: usuario}
		for _, n := range m.todas {
			f.Notas = append(f.Notas, store.NotaFechada{Nota: n, Contou: honorario.Conta(*m.plano, n)})
		}
		if f.Notas == nil {
			f.Notas = []store.NotaFechada{}
		}
		if err := a.banco.GravarFechamento(ctx, f); err != nil {
			if errors.Is(err, store.ErrMesJaFechado) {
				continue
			}
			return ResultadoFechamento{Resultado: falha(fmt.Errorf("%s: %w", cli.RazaoSocial, err))}
		}
		_ = a.auditar(ctx, usuario, "Mês fechado", cli.ID, 0,
			fmt.Sprintf("%s: %s, honorário %s", rotuloMes(mes), plural(m.calculo.Notas, "nota", "notas"), formato.Reais(m.calculo.Total)))
		fechados++
	}
	r.OK = true
	if fechados > 0 {
		a.avisarResumos() // e-mail de fechamento para quem tem destino
		a.pedirBackup()
	}
	switch fechados {
	case 0:
		r.Mensagem = "Nenhum cliente fechado."
	default:
		r.Mensagem = fmt.Sprintf("%s fechado para %s. Os demonstrativos estão prontos.", primeiraMaiuscula(rotuloMes(mes)),
			plural(fechados, "cliente", "clientes"))
	}
	return r
}

// MudarStatusHonorario marca o mês do cliente como pendente, cobrado ou pago.
func (a *App) MudarStatusHonorario(clienteID int64, mes, status string) Resultado {
	if err := a.exigir(acesso.Honorarios); err != nil {
		return falha(err)
	}
	if err := a.pronto(); err != nil {
		return falha(err)
	}
	if err := a.banco.MudarStatusFechamento(a.ctx, clienteID, mes, status); err != nil {
		return falha(err)
	}
	txt, _ := textoStatus(status)
	_ = a.auditar(a.ctx, a.nomeDeQuem(), "Honorário: "+strings.ToLower(txt), clienteID, 0, rotuloMes(mes))
	return Resultado{OK: true}
}

// SalvarDemonstrativo grava o PDF do demonstrativo do cliente no mês
// (congelado se o mês foi fechado; senão, uma prévia).
func (a *App) SalvarDemonstrativo(clienteID int64, mes string) Resultado {
	if err := a.exigir(acesso.Honorarios); err != nil {
		return falha(err)
	}
	if err := a.pronto(); err != nil {
		return falha(err)
	}
	pdf, nome, err := a.pdfDemonstrativo(clienteID, mes)
	if err != nil {
		return falha(err)
	}
	return a.salvar(nome, pdf)
}

// VerDemonstrativo devolve o PDF do demonstrativo para o visualizador do app.
func (a *App) VerDemonstrativo(clienteID int64, mes string) ArquivoParaVer {
	if err := a.exigir(acesso.Honorarios); err != nil {
		return ArquivoParaVer{Erro: err.Error()}
	}
	if err := a.pronto(); err != nil {
		return ArquivoParaVer{Erro: err.Error()}
	}
	pdf, nome, err := a.pdfDemonstrativo(clienteID, mes)
	if err != nil {
		return ArquivoParaVer{Erro: err.Error()}
	}
	return ArquivoParaVer{OK: true, Nome: nome, Base64: base64.StdEncoding.EncodeToString(pdf)}
}

func (a *App) pdfDemonstrativo(clienteID int64, mes string) ([]byte, string, error) {
	d, err := a.demonstrativo(a.ctx, clienteID, mes)
	if err != nil {
		return nil, "", err
	}
	pdf, err := documentos.DemonstrativoPDF(*d)
	if err != nil {
		return nil, "", err
	}
	cli, err := a.banco.BuscarCliente(a.ctx, clienteID)
	if err != nil {
		return nil, "", err
	}
	return pdf, fmt.Sprintf("honorario-%s-%s.pdf", cli.CNPJ, mes), nil
}

// ---------- Por dentro ----------

type mesCalculado struct {
	plano     *honorario.Plano
	todas     []honorario.Nota
	contam    []honorario.Nota
	naoContam []honorario.Nota
	teste     []honorario.Nota
	ajustes   []store.Ajuste
	calculo   honorario.Calculo
}

// calcularMes conta as notas do mês (nunca um contador guardado) e aplica o plano.
func (a *App) calcularMes(ctx context.Context, cli *clientes.Cliente, mes string) (*mesCalculado, error) {
	plano, err := a.planoEfetivo(ctx, cli.ID, mes)
	if err != nil {
		return nil, err
	}
	m := &mesCalculado{plano: plano}
	if m.todas, err = a.banco.NotasDoMes(ctx, cli.ID, mes); err != nil {
		return nil, err
	}
	p := honorario.Plano{}
	if m.plano != nil {
		p = *m.plano
	}
	m.contam, m.naoContam, m.teste = honorario.Contar(p, m.todas)
	if m.plano == nil {
		return m, nil
	}
	if m.ajustes, err = a.banco.AjustesPendentes(ctx, cli.ID, mes); err != nil {
		return nil, err
	}
	var aj int64
	for _, x := range m.ajustes {
		aj += x.Valor
	}
	m.calculo = honorario.Calcular(p, len(m.contam), aj)
	return m, nil
}

// reconciliarAjustes procura notas contadas em meses fechados que foram
// canceladas depois e deixaram de contar, e grava o ajuste (uma vez por nota).
// Chamar com honMu travado: o valor depende de quantos ajustes o mês já tem.
func (a *App) reconciliarAjustes(ctx context.Context) error {
	cands, err := a.banco.CandidatasAjuste(ctx)
	if err != nil {
		return err
	}
	for _, c := range cands {
		n := c.Nota.Nota
		n.Cancelada, n.OrigemCancelamento = true, c.Origem
		if honorario.Conta(c.Fechamento.Plano, n) {
			continue // cancelamento a pedido do cliente que continua contando
		}
		ja, err := a.banco.AjustesDoMesOrigem(ctx, c.Fechamento.ClienteID, c.Fechamento.Mes)
		if err != nil {
			return err
		}
		contadas := 0
		for _, x := range c.Fechamento.Notas {
			if x.Contou {
				contadas++
			}
		}
		valor := honorario.AjusteDeCancelamento(c.Fechamento.Plano, contadas, ja)
		desc := fmt.Sprintf("Nota nº %d de %s cancelada depois do fechamento (%s)", n.Numero, rotuloMes(c.Fechamento.Mes),
			strings.ToLower(textoOrigem(c.Origem)))
		if err := a.banco.CriarAjuste(ctx, store.Ajuste{ClienteID: c.Fechamento.ClienteID, NotaID: n.ID,
			MesOrigem: c.Fechamento.Mes, Valor: valor, Descricao: desc}); err != nil {
			return err
		}
	}
	return nil
}

func (a *App) clientesAbertos(ctx context.Context, clis []clientes.Cliente, mes string) (int, error) {
	n := 0
	for i := range clis {
		if _, err := a.banco.FechamentoDoMes(ctx, clis[i].ID, mes); err == nil {
			continue
		}
		p, err := a.planoEfetivo(ctx, clis[i].ID, mes)
		if err != nil {
			return 0, err
		}
		if p != nil {
			n++
		}
	}
	return n, nil
}

func (a *App) demonstrativo(ctx context.Context, clienteID int64, mes string) (*documentos.Demonstrativo, error) {
	cli, err := a.banco.BuscarCliente(ctx, clienteID)
	if err != nil {
		return nil, err
	}
	d := &documentos.Demonstrativo{Cliente: cli.RazaoSocial, CNPJ: formato.CNPJ(cli.CNPJ), Mes: rotuloMes(mes)}
	var (
		plano   honorario.Plano
		calc    honorario.Calculo
		lista   []store.NotaFechada
		ajustes []store.Ajuste
	)
	if f, err := a.banco.FechamentoDoMes(ctx, clienteID, mes); err == nil {
		plano, calc, lista, ajustes = f.Plano, f.Calculo, f.Notas, f.Ajustes
		d.Status, _ = textoStatus(f.Status)
	} else if errors.Is(err, store.ErrSemFechamento) {
		a.honMu.Lock()
		err := a.reconciliarAjustes(ctx)
		a.honMu.Unlock()
		if err != nil {
			return nil, err
		}
		m, err := a.calcularMes(ctx, cli, mes)
		if err != nil {
			return nil, err
		}
		if m.plano == nil {
			return nil, errors.New("o cliente não tem plano de honorário neste mês")
		}
		plano, calc, ajustes, d.Previa = *m.plano, m.calculo, m.ajustes, true
		for _, n := range m.todas {
			lista = append(lista, store.NotaFechada{Nota: n, Contou: honorario.Conta(plano, n)})
		}
	} else {
		return nil, err
	}

	d.Plano = linhasPlano(plano)
	if calc.Faixa1 > 0 || plano.Limite > 0 {
		d.Linhas = append(d.Linhas, documentos.LinhaDemonstrativo{
			Descricao: fmt.Sprintf("Faixa 1: %s × %s", plural(calc.Faixa1, "nota", "notas"), formato.Reais(plano.ValorAte)),
			Valor:     formato.Reais(calc.ValorFaixa1)})
	}
	if calc.Faixa2 > 0 {
		d.Linhas = append(d.Linhas, documentos.LinhaDemonstrativo{
			Descricao: fmt.Sprintf("Faixa 2: %s × %s", plural(calc.Faixa2, "nota", "notas"), formato.Reais(plano.ValorAcima)),
			Valor:     formato.Reais(calc.ValorFaixa2)})
	}
	if calc.Mensalidade > 0 {
		d.Linhas = append(d.Linhas, documentos.LinhaDemonstrativo{Descricao: "Mensalidade fixa", Valor: formato.Reais(calc.Mensalidade)})
	}
	if calc.ComplementoMinimo > 0 {
		d.Linhas = append(d.Linhas, documentos.LinhaDemonstrativo{
			Descricao: "Complemento até o valor mínimo de " + formato.Reais(plano.Minimo), Valor: formato.Reais(calc.ComplementoMinimo)})
	}
	for _, aj := range ajustes {
		d.Linhas = append(d.Linhas, documentos.LinhaDemonstrativo{Descricao: "Ajuste: " + aj.Descricao, Valor: formato.Reais(aj.Valor)})
	}
	d.Total = formato.Reais(calc.Total)

	contam, teste := 0, 0
	for _, n := range lista {
		situacao := "Emitida"
		if n.Cancelada {
			situacao = "Cancelada"
		}
		conta := "não"
		switch {
		case n.Contou:
			conta, contam = "sim", contam+1
		case !n.Producao:
			conta, teste = "teste", teste+1
		}
		d.Notas = append(d.Notas, documentos.NotaDemonstrativo{Numero: strconv.FormatInt(n.Numero, 10),
			Emitida: n.EmitidaEm.In(dps.FusoBrasilia).Format("02/01/2006 15:04"), Tomador: n.Tomador,
			Valor: formato.Reais(n.Valor), Situacao: situacao, Conta: conta})
	}
	d.Notas2 = plural(len(lista), "nota", "notas") + " · " + fmt.Sprint(contam) + map[bool]string{true: " conta", false: " contam"}[contam == 1]
	d.Obs = append(d.Obs, "O mês do honorário é o da data de emissão (horário de Brasília).")
	if teste > 0 {
		d.Obs = append(d.Obs, "Notas de teste (produção restrita) nunca entram no honorário.")
	}
	if plano.CanceladasContam {
		d.Obs = append(d.Obs, "Nota cancelada entra só quando o cancelamento foi pedido pelo cliente; erro do escritório não entra.")
	} else {
		d.Obs = append(d.Obs, "Notas canceladas não entram no honorário.")
	}
	return d, nil
}

func (a *App) mesAtual() string { return honorario.MesDe(a.cfg.Agora(), dps.FusoBrasilia) }

func planoDoForm(f PlanoForm) (honorario.Plano, map[string]string) {
	erros := map[string]string{}
	p := honorario.Plano{Vigencia: strings.TrimSpace(f.Vigencia), CanceladasContam: f.CanceladasContam}
	dinheiro := func(campo, v string, dst *int64) {
		v = strings.TrimSpace(v)
		if v == "" {
			return
		}
		n, err := formato.LerCentesimos(v)
		if err != nil {
			erros[campo] = err.Error()
			return
		}
		*dst = n
	}
	dinheiro("valorAte", f.ValorAte, &p.ValorAte)
	dinheiro("valorAcima", f.ValorAcima, &p.ValorAcima)
	dinheiro("mensalidade", f.Mensalidade, &p.Mensalidade)
	dinheiro("minimo", f.Minimo, &p.Minimo)
	if v := strings.TrimSpace(f.Limite); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			erros["limite"] = "informe um número inteiro de notas (0 = sem segunda faixa)"
		} else {
			p.Limite = n
		}
	}
	// Sem faixas: o valor por nota vale para todas as notas (é o que a tela diz).
	if p.Limite == 0 {
		p.ValorAcima = p.ValorAte
	}
	return p, erros
}

func formDoPlano(p honorario.Plano) PlanoForm {
	return PlanoForm{Vigencia: p.Vigencia, ValorAte: formato.Decimal(p.ValorAte), Limite: strconv.Itoa(p.Limite),
		ValorAcima: formato.Decimal(p.ValorAcima), Mensalidade: formato.Decimal(p.Mensalidade), Minimo: formato.Decimal(p.Minimo),
		CanceladasContam: p.CanceladasContam}
}

func linhasPlano(p honorario.Plano) []string {
	l := []string{descreverFaixas(p)}
	if p.Mensalidade > 0 {
		l = append(l, "Mensalidade fixa de "+formato.Reais(p.Mensalidade))
	}
	if p.Minimo > 0 {
		l = append(l, "Valor mínimo no mês: "+formato.Reais(p.Minimo))
	}
	l = append(l, "Plano vigente desde "+rotuloMes(p.Vigencia))
	return l
}

func descreverFaixas(p honorario.Plano) string {
	if p.Limite == 0 {
		return formato.Reais(p.ValorAcima) + " por nota"
	}
	return fmt.Sprintf("%s por nota até %d notas; %s por nota acima", formato.Reais(p.ValorAte), p.Limite, formato.Reais(p.ValorAcima))
}

func descreverPlano(p honorario.Plano) string {
	if p.UsaPadrao {
		return "segue o plano padrão do escritório"
	}
	s := descreverFaixas(p)
	if p.Mensalidade > 0 {
		s += " + mensalidade " + formato.Reais(p.Mensalidade)
	}
	if p.Minimo > 0 {
		s += " · mínimo " + formato.Reais(p.Minimo)
	}
	if p.CanceladasContam {
		s += " · canceladas a pedido do cliente contam"
	} else {
		s += " · canceladas não contam"
	}
	return s
}

func detalheCalculo(c honorario.Calculo, teste int) string {
	var p []string
	if c.Mensalidade > 0 {
		p = append(p, "mensalidade "+formato.Reais(c.Mensalidade))
	}
	if c.ComplementoMinimo > 0 {
		p = append(p, "mínimo aplicado")
	}
	if c.Ajustes != 0 {
		p = append(p, "ajuste "+formato.Reais(c.Ajustes))
	}
	if teste > 0 {
		p = append(p, plural(teste, "nota", "notas")+" de teste não "+map[bool]string{true: "entra", false: "entram"}[teste == 1])
	}
	return strings.Join(p, " · ")
}

func contarTeste(l []store.NotaFechada) int {
	n := 0
	for _, x := range l {
		if !x.Producao {
			n++
		}
	}
	return n
}

func textoStatus(s string) (string, string) {
	switch s {
	case honorario.Pago:
		return "Pago", "verde"
	case honorario.Cobrado:
		return "Cobrado", "azul"
	default:
		return "Pendente", "amarelo"
	}
}

func rotuloMes(mes string) string {
	t, err := time.Parse("2006-01", mes)
	if err != nil {
		return mes
	}
	return nomeMesAno(t)
}

func proximoMes(mes string) string {
	t, err := time.Parse("2006-01", mes)
	if err != nil {
		return mes
	}
	return t.AddDate(0, 1, 0).Format("2006-01")
}

// mesesEntre lista de 'ini' até 'fim' mais 'extra' meses, em ordem crescente.
func mesesEntre(ini, fim string, extra int) []string {
	var l []string
	for m := ini; m <= fim; m = proximoMes(m) {
		l = append(l, m)
	}
	for range extra - 1 {
		l = append(l, proximoMes(l[len(l)-1]))
	}
	return l
}

func primeiraMaiuscula(s string) string {
	if s == "" {
		return s
	}
	r := []rune(s)
	return strings.ToUpper(string(r[0])) + string(r[1:])
}

// LinhaSimulacao é uma linha do cálculo simulado.
type LinhaSimulacao struct {
	Descricao string `json:"descricao"`
	Valor     string `json:"valor"`
}

// SimulacaoPlano mostra, enquanto ela digita, como o plano cobra.
type SimulacaoPlano struct {
	OK    bool              `json:"ok"`
	Erros map[string]string `json:"erros,omitempty"`
	// Frase do plano em português ("R$ 5,00 por nota até 30 notas; depois R$ 3,00 por nota").
	Frase  string           `json:"frase"`
	Linhas []LinhaSimulacao `json:"linhas"`
	Total  string           `json:"total"`
	// Faixa em que a quantidade simulada cai, para a barra: "faixa1" | "faixa2".
	Faixa string `json:"faixa"`
	// Media por nota no mês simulado.
	PorNota string `json:"porNota"`
}

// SimularPlano calcula o honorário do plano (ainda não salvo) para uma quantidade de notas.
func (a *App) SimularPlano(f PlanoForm, notas int) SimulacaoPlano {
	p, erros := planoDoForm(f)
	f.Vigencia = "2000-01" // a vigência não muda a conta
	p.Vigencia = f.Vigencia
	if e := p.Validar(); e != nil {
		for k, v := range e {
			if _, ja := erros[k]; !ja && k != "vigencia" {
				erros[k] = v
			}
		}
	}
	if len(erros) > 0 {
		return SimulacaoPlano{Erros: erros, Linhas: []LinhaSimulacao{}}
	}
	if notas < 0 {
		notas = 0
	}
	c := honorario.Calcular(p, notas, 0)
	s := SimulacaoPlano{OK: true, Frase: frasePlano(p), Linhas: []LinhaSimulacao{}, Total: formato.Reais(c.Total), Faixa: "faixa1"}
	if c.Faixa2 > 0 {
		s.Faixa = "faixa2"
	}
	if p.Limite == 0 {
		s.Linhas = append(s.Linhas, LinhaSimulacao{fmt.Sprintf("%s × %s", plural(notas, "nota", "notas"), formato.Reais(p.ValorAcima)), formato.Reais(c.ValorFaixa2)})
	} else {
		s.Linhas = append(s.Linhas, LinhaSimulacao{fmt.Sprintf("%s × %s", plural(c.Faixa1, "nota", "notas"), formato.Reais(p.ValorAte)), formato.Reais(c.ValorFaixa1)})
	}
	if c.Faixa2 > 0 && p.Limite > 0 {
		s.Linhas = append(s.Linhas, LinhaSimulacao{fmt.Sprintf("%s × %s (acima de %d)", plural(c.Faixa2, "nota", "notas"), formato.Reais(p.ValorAcima), p.Limite), formato.Reais(c.ValorFaixa2)})
	}
	if c.Mensalidade > 0 {
		s.Linhas = append(s.Linhas, LinhaSimulacao{"Mensalidade fixa", formato.Reais(c.Mensalidade)})
	}
	if c.ComplementoMinimo > 0 {
		s.Linhas = append(s.Linhas, LinhaSimulacao{"Complemento até o mínimo de " + formato.Reais(p.Minimo), formato.Reais(c.ComplementoMinimo)})
	}
	if notas > 0 {
		s.PorNota = formato.Reais(formato.DividirArredondado(c.Total, int64(notas))) + " por nota, em média"
	}
	return s
}

// frasePlano descreve o plano como ela falaria.
func frasePlano(p honorario.Plano) string {
	var partes []string
	switch {
	case p.Limite == 0 && p.ValorAcima > 0:
		partes = append(partes, formato.Reais(p.ValorAcima)+" por nota")
	case p.Limite > 0 && p.ValorAte == p.ValorAcima:
		partes = append(partes, formato.Reais(p.ValorAte)+" por nota, sem faixas")
	case p.Limite > 0:
		partes = append(partes, fmt.Sprintf("%s por nota até %s no mês; a partir da %dª, %s por nota",
			formato.Reais(p.ValorAte), plural(p.Limite, "nota", "notas"), p.Limite+1, formato.Reais(p.ValorAcima)))
	}
	if p.Mensalidade > 0 {
		partes = append(partes, "mais "+formato.Reais(p.Mensalidade)+" de mensalidade")
	}
	if p.Minimo > 0 {
		partes = append(partes, "nunca menos que "+formato.Reais(p.Minimo)+" no mês")
	}
	if len(partes) == 0 {
		return ""
	}
	s := strings.Join(partes, ", ") + "."
	return strings.ToUpper(s[:1]) + s[1:]
}

// notasTipicas: média de notas por mês nos últimos 3 meses (30 se não houver).
func (a *App) notasTipicas(ctx context.Context, clienteID int64) int {
	soma, meses := 0, 0
	for _, m := range honorario.MesesAte(a.mesAtual(), 4)[1:] {
		l, err := a.banco.NotasDoMes(ctx, clienteID, m)
		if err != nil || len(l) == 0 {
			continue
		}
		soma += len(l)
		meses++
	}
	if meses == 0 {
		return 30
	}
	return max(1, soma/meses)
}

// planoEfetivo resolve o plano do cliente no mês: o próprio ou o padrão do escritório.
func (a *App) planoEfetivo(ctx context.Context, clienteID int64, mes string) (*honorario.Plano, error) {
	planos, err := a.banco.PlanosDoCliente(ctx, clienteID)
	if err != nil {
		return nil, err
	}
	padroes, err := a.banco.PlanosPadrao(ctx)
	if err != nil {
		return nil, err
	}
	return honorario.PlanoEfetivo(planos, padroes, mes), nil
}

// ---------- Plano padrão do escritório ----------

// TelaPlanoPadrao é o editor do plano padrão (tela Honorários).
type TelaPlanoPadrao struct {
	Form         PlanoForm    `json:"form"`
	Vigencias    []Opcao      `json:"vigencias"`
	Planos       []PlanoLinha `json:"planos"`
	NotasTipicas int          `json:"notasTipicas"`
	// Clientes que seguem o padrão agora.
	Clientes int `json:"clientes"`
}

// PlanoPadrao monta o editor do plano padrão.
func (a *App) PlanoPadrao() (*TelaPlanoPadrao, error) {
	if err := a.exigir(acesso.Honorarios); err != nil {
		return nil, err
	}
	if err := a.pronto(); err != nil {
		return nil, err
	}
	ctx := a.ctx
	padroes, err := a.banco.PlanosPadrao(ctx)
	if err != nil {
		return nil, err
	}
	ultimo, err := a.banco.UltimoMesFechadoGeral(ctx)
	if err != nil {
		return nil, err
	}
	atual := a.mesAtual()
	t := &TelaPlanoPadrao{Planos: []PlanoLinha{}, NotasTipicas: 30}
	primeiro := atual
	if ultimo != "" && proximoMes(ultimo) > primeiro {
		primeiro = proximoMes(ultimo)
	}
	for _, m := range mesesEntre(primeiro, primeiro, 12) {
		t.Vigencias = append(t.Vigencias, Opcao{Valor: m, Rotulo: rotuloMes(m)})
	}
	vigente := honorario.PlanoDoMes(padroes, atual)
	for _, p := range padroes {
		t.Planos = append(t.Planos, PlanoLinha{Vigencia: p.Vigencia, Rotulo: "desde " + rotuloMes(p.Vigencia), Descricao: descreverPlano(p),
			Vigente: vigente != nil && p.Vigencia == vigente.Vigencia, PodeRemover: ultimo == "" || p.Vigencia > ultimo})
	}
	t.Form = PlanoForm{CanceladasContam: true, Limite: "0"}
	if vigente != nil {
		t.Form = formDoPlano(*vigente)
	}
	t.Form.Vigencia = primeiro
	clis, err := a.banco.ListarClientes(ctx)
	if err != nil {
		return nil, err
	}
	for i := range clis {
		if p, err := a.planoEfetivo(ctx, clis[i].ID, atual); err == nil && p != nil && p.DoPadrao {
			t.Clientes++
		}
	}
	return t, nil
}

// SalvarPlanoPadrao grava o plano padrão a partir da vigência escolhida.
func (a *App) SalvarPlanoPadrao(f PlanoForm) Resultado {
	if err := a.exigir(acesso.Honorarios); err != nil {
		return falha(err)
	}
	if err := a.pronto(); err != nil {
		return falha(err)
	}
	f.UsaPadrao = false
	p, erros := planoDoForm(f)
	if e := p.Validar(); e != nil {
		for k, v := range e {
			if _, ja := erros[k]; !ja {
				erros[k] = v
			}
		}
	}
	if len(erros) > 0 {
		return errosCampo(erros)
	}
	if err := a.banco.SalvarPlanoPadrao(a.ctx, p); err != nil {
		if errors.Is(err, store.ErrVigenciaFechada) {
			return errosCampo(map[string]string{"vigencia": "já há cliente com este mês fechado: escolha um mês depois"})
		}
		return falha(err)
	}
	_ = a.auditar(a.ctx, a.nomeDeQuem(), "Plano padrão de honorário salvo", 0, 0,
		"desde "+rotuloMes(p.Vigencia)+": "+descreverPlano(p))
	return Resultado{OK: true}
}

// RemoverPlanoPadrao apaga um plano padrão que ainda não valeu em mês fechado.
func (a *App) RemoverPlanoPadrao(vigencia string) Resultado {
	if err := a.exigir(acesso.Honorarios); err != nil {
		return falha(err)
	}
	if err := a.pronto(); err != nil {
		return falha(err)
	}
	if err := a.banco.RemoverPlanoPadrao(a.ctx, vigencia); err != nil {
		return falha(err)
	}
	return Resultado{OK: true}
}
