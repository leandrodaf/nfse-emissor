package aplicacao

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/leandrodaf/nfse-emissor/internal/acesso"
	"maps"
	"runtime"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/leandrodaf/nfse-emissor/internal/ambiente"
	"github.com/leandrodaf/nfse-emissor/internal/carteiro"
	"github.com/leandrodaf/nfse-emissor/internal/clientes"
	"github.com/leandrodaf/nfse-emissor/internal/documentos"
	"github.com/leandrodaf/nfse-emissor/internal/dps"
	"github.com/leandrodaf/nfse-emissor/internal/email"
	"github.com/leandrodaf/nfse-emissor/internal/formato"
	"github.com/leandrodaf/nfse-emissor/internal/honorario"
	"github.com/leandrodaf/nfse-emissor/internal/notas"
	"github.com/leandrodaf/nfse-emissor/internal/resumo"
	"github.com/leandrodaf/nfse-emissor/internal/store"
)

// EventoEmail é o nome do evento que a tela escuta quando um e-mail muda.
const EventoEmail = "fila:email"

// Quanto para trás a preparação olha (lotes e dias).
const janelaResumos = 15 * 24 * time.Hour

// ---------- Carteiro e preparador: ligam e desligam com o cofre ----------

func (a *App) iniciarCarteiro() {
	a.carteiroMu.Lock()
	defer a.carteiroMu.Unlock()
	if a.carteiro != nil || a.banco == nil {
		return
	}
	a.carteiro = carteiro.Novo(carteiro.Config{
		Banco:  a.banco,
		Montar: a.montarEmail,
		Enviar: a.despacharResumo,
		Agora:  a.cfg.Agora,
		Notificar: func(e carteiro.Evento) {
			if a.cfg.Eventos != nil {
				a.cfg.Eventos(EventoEmail, e)
			}
		},
		Esperas: a.cfg.EsperasEmail,
		Ocioso:  a.cfg.OciosoFila,
		Conexao: a.conexaoOuNil(),
	})
	if err := a.carteiro.Iniciar(a.ctx); err != nil {
		a.carteiro = nil
		return
	}
	ctx, cancelar := context.WithCancel(a.ctx)
	a.pararPreparador = cancelar
	a.sinalResumos = make(chan struct{}, 1)
	feito := make(chan struct{})
	a.preparadorFeito = feito
	go a.preparador(ctx, a.sinalResumos, feito)
	a.sinalResumos <- struct{}{} // primeira rodada ao abrir (canal com folga: não bloqueia)
}

func (a *App) pararCarteiro() {
	a.carteiroMu.Lock()
	c, parar, feito := a.carteiro, a.pararPreparador, a.preparadorFeito
	a.carteiro, a.pararPreparador, a.preparadorFeito = nil, nil, nil
	a.carteiroMu.Unlock()
	if parar != nil {
		parar()
		<-feito
	}
	if c != nil {
		c.Parar()
	}
}

func (a *App) acordarCarteiro() {
	a.carteiroMu.Lock()
	c := a.carteiro
	a.carteiroMu.Unlock()
	if c != nil {
		c.Acordar()
	}
}

// avisarResumos pede uma rodada de preparação (lote terminou, mês fechado…).
func (a *App) avisarResumos() {
	a.carteiroMu.Lock()
	s := a.sinalResumos
	a.carteiroMu.Unlock()
	if s == nil {
		return
	}
	select {
	case s <- struct{}{}:
	default:
	}
}

// preparador roda a preparação quando avisado e de minuto em minuto (resumo diário).
func (a *App) preparador(ctx context.Context, sinal <-chan struct{}, feito chan<- struct{}) {
	defer close(feito)
	for {
		select {
		case <-ctx.Done():
			return
		case <-sinal:
		case <-time.After(time.Minute):
		}
		if n, err := a.prepararResumos(ctx); err == nil && n > 0 {
			a.acordarCarteiro()
			if a.cfg.Eventos != nil {
				a.cfg.Eventos(EventoEmail, carteiro.Evento{Estado: "preparado"})
			}
		}
	}
}

// ---------- Preparação dos resumos ----------

// prepararResumos cria os e-mails que faltam (lote, dia, fechamento). A chave
// única garante que nada é preparado duas vezes. Devolve quantos criou.
func (a *App) prepararResumos(ctx context.Context) (int, error) {
	a.resumosMu.Lock()
	defer a.resumosMu.Unlock()
	prefs, err := a.banco.ClientesComEmail(ctx)
	if err != nil || len(prefs) == 0 {
		return 0, err
	}
	criados := 0
	agora := a.cfg.Agora()
	for _, p := range prefs {
		cli, err := a.banco.BuscarCliente(ctx, p.ClienteID)
		if err != nil {
			return criados, err
		}
		desde := p.AtivoDesde
		if lim := agora.Add(-janelaResumos); desde.Before(lim) {
			desde = lim
		}
		switch p.Quando {
		case resumo.Lote:
			lotes, err := a.banco.LotesTerminados(ctx, cli.ID, desde)
			if err != nil {
				return criados, err
			}
			for _, l := range lotes {
				ok, err := a.criarResumo(ctx, cli, &p, resumo.Lote, l.Referencia)
				if err != nil {
					return criados, err
				}
				criados += ok
			}
		case resumo.Diario:
			hoje := time.Date(agora.In(dps.FusoBrasilia).Year(), agora.In(dps.FusoBrasilia).Month(), agora.In(dps.FusoBrasilia).Day(), 0, 0, 0, 0, dps.FusoBrasilia)
			ini := desde.In(dps.FusoBrasilia)
			for d := time.Date(ini.Year(), ini.Month(), ini.Day(), 0, 0, 0, 0, dps.FusoBrasilia); d.Before(hoje); d = d.AddDate(0, 0, 1) {
				ok, err := a.criarResumo(ctx, cli, &p, resumo.Diario, d.Format("2006-01-02"))
				if err != nil {
					return criados, err
				}
				criados += ok
			}
		}
		// Fechamento: todo cliente com e-mail recebe, qualquer que seja o "quando".
		fechs, err := a.banco.Fechamentos(ctx, cli.ID, "")
		if err != nil {
			return criados, err
		}
		for _, f := range fechs {
			if f.FechadoEm.Before(p.AtivoDesde) {
				continue
			}
			ok, err := a.criarResumo(ctx, cli, &p, resumo.Fechamento, f.Mes)
			if err != nil {
				return criados, err
			}
			criados += ok
		}
	}
	return criados, nil
}

func chaveResumo(tipo string, clienteID int64, ref string) string {
	return fmt.Sprintf("%s:%d:%s", tipo, clienteID, ref)
}

// criarResumo monta e grava um resumo (1 se criou, 0 se já existia ou não há o que mandar).
func (a *App) criarResumo(ctx context.Context, cli *clientes.Cliente, p *store.PreferenciasEmail, tipo, ref string) (int, error) {
	chave := chaveResumo(tipo, cli.ID, ref)
	if ja, err := a.banco.ExisteEmail(ctx, chave); err != nil || ja {
		return 0, err
	}
	c, err := a.conteudoResumo(ctx, cli, p, tipo, ref)
	if err != nil || c == nil {
		return 0, err
	}
	e := &store.Email{Chave: chave, ClienteID: cli.ID, Tipo: tipo, Referencia: ref, Estado: store.EmailPrevia, Teste: c.teste,
		Para: p.Destinos, Assunto: c.assunto, Corpo: c.texto, CorpoHTML: c.html, Anexos: p.Anexos, XMLs: p.XMLs && tipo != resumo.Fechamento,
		PaginaCliente: p.PaginaCliente && tipo == resumo.Fechamento}
	if p.Automatico && !c.teste {
		e.Estado = store.EmailNaFila
	}
	if err := a.banco.CriarEmail(ctx, e); err != nil {
		if errors.Is(err, store.ErrEmailJaExiste) {
			return 0, nil
		}
		return 0, err
	}
	return 1, nil
}

// conteudoEmail: assunto e corpos (texto e HTML) de um resumo.
type conteudoEmail struct {
	assunto, texto, html string
	teste                bool
}

// conteudoResumo monta o resumo a partir das notas e do modelo (nil = nada a mandar).
func (a *App) conteudoResumo(ctx context.Context, cli *clientes.Cliente, p *store.PreferenciasEmail, tipo, ref string) (*conteudoEmail, error) {
	conta, _, err := a.contaEmail(ctx)
	if err != nil {
		return nil, err
	}
	modelo, err := a.modeloEmail(ctx, tipo)
	if err != nil {
		return nil, err
	}
	campos := map[string]string{"cliente": cli.RazaoSocial, "escritorio": conta.Nome}
	cab := resumo.Cabecalho{Titulo: "Notas fiscais emitidas", Rodape: conta.Nome}
	var (
		emitidas []resumo.LinhaNota
		pend     []resumo.Pendencia
		teste    bool
	)
	switch tipo {
	case resumo.Lote, resumo.Diario:
		var lista []store.NotaComDPS
		if tipo == resumo.Lote {
			lista, err = a.banco.NotasDoLote(ctx, cli.ID, ref)
		} else {
			dia, _ := time.ParseInLocation("2006-01-02", ref, dps.FusoBrasilia)
			lista, err = a.banco.NotasEmitidasEntre(ctx, cli.ID, dia, dia.AddDate(0, 0, 1))
			campos["dia"] = dia.Format("02/01/2006")
		}
		if err != nil {
			return nil, err
		}
		emitidas, pend, teste, err = a.linhasResumo(ctx, cli.ID, lista)
		if err != nil {
			return nil, err
		}
		if len(emitidas) == 0 {
			return nil, nil
		}
		var total int64
		for _, n := range lista {
			if n.Estado == notas.Emitida {
				total += int64(n.Valor)
			}
		}
		campos["mes"] = competenciaDas(lista, a.cfg.Agora())
		campos["quantidade"] = plural(len(emitidas), "nota", "notas")
		campos["total"] = formato.Reais(total)
		campos["tabela"] = resumo.Tabela(emitidas)
		campos["pendencias"] = resumo.Pendencias(pend)
		cab.Subtitulo = cli.RazaoSocial + " · competência " + campos["mes"]
		if tipo == resumo.Diario {
			cab.Subtitulo = cli.RazaoSocial + " · emitidas em " + campos["dia"]
		}
		cab.Total, cab.Detalhe = campos["total"], campos["quantidade"]
	case resumo.Fechamento:
		if err := a.camposFechamento(ctx, cli, p, ref, campos); err != nil {
			return nil, err
		}
		cab.Titulo = "Fechamento de " + campos["mes"]
		cab.Subtitulo = cli.RazaoSocial
		cab.Total, cab.Detalhe = campos["total"], campos["quantidade"]
	}
	c := &conteudoEmail{teste: teste,
		assunto: strings.TrimSpace(resumo.Preencher(modelo.Assunto, campos)),
		texto:   strings.TrimSpace(resumo.Preencher(modelo.Corpo, campos)) + "\n"}
	if teste {
		c.assunto = "[TESTE — sem valor fiscal] " + c.assunto
	}
	// HTML: o mesmo modelo, com a tabela e as pendências como blocos e o
	// escritório no rodapé.
	camposHTML := maps.Clone(campos)
	camposHTML["tabela"], camposHTML["pendencias"], camposHTML["escritorio"] = resumo.MarcaTabela, resumo.MarcaPendencias, ""
	cab.Teste = teste
	c.html = resumo.HTML(cab, resumo.Preencher(modelo.Corpo, camposHTML), emitidas, campos["total"], pend)
	return c, nil
}

// competenciaDas: o mês (ou os meses) do serviço das notas emitidas, como
// "novembro/2026". É a competência, não o dia em que a nota saiu.
func competenciaDas(lista []store.NotaComDPS, agora time.Time) string {
	var meses []string
	vistos := map[string]bool{}
	for _, n := range lista {
		if n.Estado != notas.Emitida || n.DataServico.IsZero() {
			continue
		}
		m := nomeMesAno(n.DataServico.In(dps.FusoBrasilia))
		if !vistos[m] {
			vistos[m] = true
			meses = append(meses, m)
		}
	}
	if len(meses) == 0 {
		return nomeMesAno(agora.In(dps.FusoBrasilia))
	}
	if len(meses) == 1 {
		return meses[0]
	}
	return strings.Join(meses[:len(meses)-1], ", ") + " e " + meses[len(meses)-1]
}

// refazerPrevia atualiza uma prévia antiga (sem HTML) para o formato atual,
// com as mesmas notas.
func (a *App) refazerPrevia(ctx context.Context, e *store.Email) error {
	if e.Estado != store.EmailPrevia || e.CorpoHTML != "" {
		return nil
	}
	cli, err := a.banco.BuscarCliente(ctx, e.ClienteID)
	if err != nil {
		return err
	}
	p, err := a.banco.PreferenciasDoCliente(ctx, e.ClienteID)
	if err != nil {
		return err
	}
	c, err := a.conteudoResumo(ctx, cli, p, e.Tipo, e.Referencia)
	if err != nil || c == nil {
		return err
	}
	if err := a.banco.RefazerPrevia(ctx, e.ID, c.assunto, c.texto, c.html); err != nil {
		return err
	}
	e.Assunto, e.Corpo, e.CorpoHTML = c.assunto, c.texto, c.html
	return nil
}

// linhasResumo separa as notas emitidas (tabela) e as que ficaram com pendência.
func (a *App) linhasResumo(ctx context.Context, clienteID int64, lista []store.NotaComDPS) ([]resumo.LinhaNota, []resumo.Pendencia, bool, error) {
	servicos, err := a.banco.ListarServicos(ctx, clienteID)
	if err != nil {
		return nil, nil, false, err
	}
	var (
		emitidas []resumo.LinhaNota
		pend     []resumo.Pendencia
		teste    bool
	)
	for _, n := range lista {
		tomador := n.TomadorNome
		if tomador == "" && n.TomadorDoc != "" {
			tomador = formatarDocumento(n.TomadorDoc)
		}
		if tomador == "" && n.Estado == notas.Emitida {
			tomador = resumo.SemTomador
		}
		switch n.Estado {
		case notas.Emitida:
			s, _ := servicoDe(n.ServicoID, servicos)
			emitidas = append(emitidas, resumo.LinhaNota{Numero: strconv.FormatInt(n.DPSNumero, 10), Data: formato.Data(n.DataServico),
				Tomador: tomador, Servico: s.Apelido, Valor: formato.Reais(int64(n.Valor))})
			if reg, err := a.banco.Buscar(ctx, n.DPSID); err == nil && reg.Ambiente != ambiente.Producao {
				teste = true
			}
		case notas.Atencao:
			pend = append(pend, resumo.Pendencia{Valor: formato.Reais(int64(n.Valor)), Tomador: tomador, Motivo: n.Mensagem})
		}
	}
	return emitidas, pend, teste, nil
}

func (a *App) camposFechamento(ctx context.Context, cli *clientes.Cliente, p *store.PreferenciasEmail, mes string, campos map[string]string) error {
	f, err := a.banco.FechamentoDoMes(ctx, cli.ID, mes)
	if err != nil {
		return err
	}
	var total int64
	qtd, canceladas := 0, 0
	for _, n := range f.Notas {
		switch {
		case !n.Producao:
		case n.Cancelada:
			canceladas++
		default:
			qtd++
			total += n.Valor
		}
	}
	// Acumulado do ano até o mês: notas de produção não canceladas.
	var acumulado int64
	t, _ := time.Parse("2006-01", mes)
	for m := time.Date(t.Year(), 1, 1, 0, 0, 0, 0, time.UTC); !m.After(t); m = m.AddDate(0, 1, 0) {
		lista, err := a.banco.NotasDoMes(ctx, cli.ID, m.Format("2006-01"))
		if err != nil {
			return err
		}
		for _, n := range lista {
			if n.Producao && !n.Cancelada {
				acumulado += n.Valor
			}
		}
	}
	d, err := a.demonstrativo(ctx, cli.ID, mes)
	if err != nil {
		return err
	}
	var dem strings.Builder
	for _, l := range d.Linhas {
		fmt.Fprintf(&dem, "  %s: %s\n", l.Descricao, l.Valor)
	}
	campos["mes"] = rotuloMes(mes)
	campos["quantidade"] = plural(qtd, "nota", "notas")
	campos["canceladas"] = plural(canceladas, "cancelada", "canceladas")
	campos["total"] = formato.Reais(total)
	campos["acumulado"] = formato.Reais(acumulado)
	estimativa, err := a.estimarDAS(ctx, cli, mes)
	if err != nil {
		return err
	}
	campos["das"] = linhaDAS(estimativa)
	campos["honorario"] = formato.Reais(f.Calculo.Total)
	campos["demonstrativo"] = dem.String()
	if p.Pix != "" {
		campos["pix"] = "Chave Pix para pagamento: " + p.Pix + "\n"
	}
	return nil
}

// ---------- Montagem na hora do envio (anexos gerados do banco) ----------

func (a *App) montarEmail(ctx context.Context, e *store.Email) (email.Conta, email.Mensagem, error) {
	conta, _, err := a.contaEmail(ctx)
	if err != nil {
		return conta, email.Mensagem{}, err
	}
	if !conta.Configurada() {
		return conta, email.Mensagem{}, fmt.Errorf("%w: configure a conta de e-mail nas Configurações", carteiro.ErrPermanente)
	}
	para, err := email.EnderecosValidos(e.Para)
	if err != nil || len(para) == 0 {
		return conta, email.Mensagem{}, fmt.Errorf("%w: destinatário inválido (%s)", carteiro.ErrPermanente, e.Para)
	}
	m := email.Mensagem{Para: para, Assunto: e.Assunto, Texto: e.Corpo, HTML: e.CorpoHTML, Chave: e.Chave}
	if e.Anexos {
		if m.Anexos, err = a.anexosDoEmail(ctx, e); err != nil {
			return conta, m, err
		}
	}
	return conta, m, nil
}

func (a *App) anexosDoEmail(ctx context.Context, e *store.Email) ([]email.Anexo, error) {
	switch e.Tipo {
	case resumo.Fechamento:
		d, err := a.demonstrativo(ctx, e.ClienteID, e.Referencia)
		if err != nil {
			return nil, err
		}
		pdf, err := documentos.DemonstrativoPDF(*d)
		if err != nil {
			return nil, err
		}
		itens, err := a.banco.ListarHistorico(ctx, store.FiltroHistorico{ClienteID: e.ClienteID})
		if err != nil {
			return nil, err
		}
		var doMes []store.ItemHistorico
		for _, it := range itens {
			if honorario.MesDe(it.EmitidaEm, dps.FusoBrasilia) == e.Referencia {
				doMes = append(doMes, it)
			}
		}
		anexos := []email.Anexo{
			{Nome: "demonstrativo-" + e.Referencia + ".pdf", Tipo: "application/pdf", Dados: pdf},
			{Nome: "notas-" + e.Referencia + ".csv", Tipo: "text/csv", Dados: a.planilhaDe(ctx, doMes)},
		}
		if e.PaginaCliente {
			pag, err := a.anexoPaginaCliente(ctx, e.ClienteID, e.Referencia)
			if err != nil {
				return nil, err
			}
			if pag != nil {
				anexos = append(anexos, *pag)
			}
		}
		return anexos, nil
	default:
		var lista []store.NotaComDPS
		var err error
		if e.Tipo == resumo.Lote {
			lista, err = a.banco.NotasDoLote(ctx, e.ClienteID, e.Referencia)
		} else {
			dia, _ := time.ParseInLocation("2006-01-02", e.Referencia, dps.FusoBrasilia)
			lista, err = a.banco.NotasEmitidasEntre(ctx, e.ClienteID, dia, dia.AddDate(0, 0, 1))
		}
		if err != nil {
			return nil, err
		}
		ids := map[int64]bool{}
		arquivos := map[string][]byte{}
		// Os dados vêm do banco em sequência; os PDFs (o DANFSe oficial leva
		// alguns décimos de segundo cada) são desenhados em paralelo.
		type pedidoPDF struct {
			nome    string
			dados   *documentos.Nota
			nfseXML []byte
			pdf     []byte
		}
		var pedidos []*pedidoPDF
		for _, n := range lista {
			if n.Estado != notas.Emitida {
				continue
			}
			ids[n.ID] = true
			d, nfseXML, err := a.dadosPDF(n.ID)
			if err != nil {
				return nil, err
			}
			pedidos = append(pedidos, &pedidoPDF{nome: fmt.Sprintf("NFSe-%d.pdf", n.DPSNumero), dados: d, nfseXML: nfseXML})
			if e.XMLs {
				if nfse, _, err := a.banco.NFSeDaNota(ctx, n.ID); err == nil && len(nfse) > 0 {
					arquivos[fmt.Sprintf("NFSe-%d.xml", n.DPSNumero)] = nfse
				}
			}
		}
		var g errgroup.Group
		g.SetLimit(runtime.GOMAXPROCS(0))
		for _, p := range pedidos {
			g.Go(func() (err error) {
				p.pdf, err = a.danfse(p.dados, p.nfseXML)
				return err
			})
		}
		if err := g.Wait(); err != nil {
			return nil, err
		}
		for _, p := range pedidos {
			arquivos[p.nome] = p.pdf
		}
		itens, err := a.banco.ListarHistorico(ctx, store.FiltroHistorico{ClienteID: e.ClienteID})
		if err != nil {
			return nil, err
		}
		var doLote []store.ItemHistorico
		for _, it := range itens {
			if ids[it.ID] {
				doLote = append(doLote, it)
			}
		}
		arquivos["notas.csv"] = a.planilhaDe(ctx, doLote)
		z, err := documentos.ZIP(arquivos)
		if err != nil {
			return nil, err
		}
		nome := "notas-" + strings.NewReplacer(":", "", "-", "", "T", "-").Replace(e.Referencia)
		if len(nome) > 26 {
			nome = nome[:26]
		}
		return []email.Anexo{{Nome: nome + ".zip", Tipo: "application/zip", Dados: z}}, nil
	}
}

// planilhaDe gera o CSV de uma lista do histórico.
func (a *App) planilhaDe(ctx context.Context, itens []store.ItemHistorico) []byte {
	linhas := make([]documentos.LinhaPlanilha, 0, len(itens))
	cnpj := ""
	for _, it := range itens {
		if cnpj == "" {
			if c, err := a.banco.BuscarCliente(ctx, it.ClienteID); err == nil {
				cnpj = c.CNPJ
			}
		}
		situacao, _ := situacaoDoItem(it)
		linhas = append(linhas, documentos.LinhaPlanilha{Cliente: it.RazaoSocial, CNPJ: cnpj, DataServico: it.DataServico,
			EmitidaEm: it.EmitidaEm, NumeroDPS: it.DPSNumero, ChaveAcesso: it.ChaveAcesso, TomadorNome: it.TomadorNome,
			TomadorDoc: it.TomadorDoc, Descricao: it.Descricao, Valor: it.Valor, Situacao: situacao})
	}
	return documentos.PlanilhaCSV(linhas)
}

// nomesAnexos descreve os anexos para a tela.
func nomesAnexos(e *store.Email) []string {
	if !e.Anexos {
		return []string{}
	}
	switch e.Tipo {
	case resumo.Fechamento:
		l := []string{"Demonstrativo do honorário (PDF)", "Planilha das notas do mês (CSV)"}
		if e.PaginaCliente {
			l = append(l, "Página do cliente com as notas do ano (HTML)")
		}
		return l
	default:
		s := "ZIP com os PDFs das notas e a planilha"
		if e.XMLs {
			s = "ZIP com os PDFs, os XMLs e a planilha"
		}
		return []string{s}
	}
}

// ---------- Modelos editáveis ----------

func chaveModelo(tipo string) string { return "modelo.email." + tipo }

func (a *App) modeloEmail(ctx context.Context, tipo string) (resumo.Modelo, error) {
	j, err := a.banco.Configuracao(ctx, chaveModelo(tipo))
	if err != nil || j == "" {
		return resumo.Padrao(tipo), err
	}
	var m resumo.Modelo
	if err := json.Unmarshal([]byte(j), &m); err != nil {
		return resumo.Padrao(tipo), nil
	}
	return m, nil
}

// ModeloForm é um modelo de e-mail na tela de Configurações.
type ModeloForm struct {
	Tipo    string   `json:"tipo"`
	Rotulo  string   `json:"rotulo"`
	Assunto string   `json:"assunto"`
	Corpo   string   `json:"corpo"`
	Campos  []string `json:"campos"`
	Padrao  bool     `json:"padrao"`
}

var rotulosTipo = map[string]string{resumo.Lote: "Lote emitido", resumo.Diario: "Resumo do dia", resumo.Fechamento: "Fechamento do mês"}

// ModelosEmail lista os modelos (o salvo ou o de fábrica).
func (a *App) ModelosEmail() ([]ModeloForm, error) {
	if err := a.pronto(); err != nil {
		return nil, err
	}
	var l []ModeloForm
	for _, tipo := range []string{resumo.Lote, resumo.Diario, resumo.Fechamento} {
		m, err := a.modeloEmail(a.ctx, tipo)
		if err != nil {
			return nil, err
		}
		campos := []string{}
		for _, c := range resumo.Campos(tipo) {
			campos = append(campos, "{"+c+"}")
		}
		l = append(l, ModeloForm{Tipo: tipo, Rotulo: rotulosTipo[tipo], Assunto: m.Assunto, Corpo: m.Corpo, Campos: campos,
			Padrao: m == resumo.Padrao(tipo)})
	}
	return l, nil
}

// SalvarModeloEmail grava o modelo de um tipo (vazio = volta ao de fábrica).
func (a *App) SalvarModeloEmail(tipo, assunto, corpo string) Resultado {
	if err := a.exigir(acesso.Comunicacao); err != nil {
		return falha(err)
	}
	if err := a.pronto(); err != nil {
		return falha(err)
	}
	if _, ok := rotulosTipo[tipo]; !ok {
		return falha(errors.New("tipo de e-mail desconhecido"))
	}
	m := resumo.Modelo{Assunto: strings.TrimSpace(assunto), Corpo: corpo}
	if m.Assunto == "" && strings.TrimSpace(m.Corpo) == "" {
		m = resumo.Padrao(tipo)
	}
	erros := map[string]string{}
	if m.Assunto == "" {
		erros["assunto"] = "o assunto não pode ficar vazio"
	}
	if strings.TrimSpace(m.Corpo) == "" {
		erros["corpo"] = "o texto não pode ficar vazio"
	}
	if ruins := resumo.Conferir(tipo, m); len(ruins) > 0 {
		erros["corpo"] = "campos que este e-mail não conhece: {" + strings.Join(ruins, "}, {") + "}"
	}
	if len(erros) > 0 {
		return errosCampo(erros)
	}
	j, _ := json.Marshal(m)
	if err := a.banco.DefinirConfiguracao(a.ctx, chaveModelo(tipo), string(j)); err != nil {
		return falha(err)
	}
	return Resultado{OK: true}
}

// ---------- Preferências e histórico de e-mails do cliente ----------

// PreferenciasForm da aba E-mails do cliente.
type PreferenciasForm struct {
	Destinos   string `json:"destinos"`
	Quando     string `json:"quando"`
	Anexos     bool   `json:"anexos"`
	XMLs       bool   `json:"xmls"`
	Automatico bool   `json:"automatico"`
	Pix        string `json:"pix"`
	// PaginaCliente: anexa ao fechamento a página do cliente (notas do ano).
	PaginaCliente bool `json:"paginaCliente"`
}

// LinhaEmail é um e-mail na lista.
type LinhaEmail struct {
	ID          int64  `json:"id"`
	ClienteID   int64  `json:"clienteId"`
	Cliente     string `json:"cliente"`
	Tipo        string `json:"tipo"`
	Quando      string `json:"quando"`
	Para        string `json:"para"`
	Assunto     string `json:"assunto"`
	Estado      string `json:"estado"`
	EstadoTexto string `json:"estadoTexto"`
	Cor         string `json:"cor"`
	Mensagem    string `json:"mensagem"`
}

// TelaEmailsCliente é a aba E-mails do cliente.
type TelaEmailsCliente struct {
	Form             PreferenciasForm `json:"form"`
	Quandos          []Opcao          `json:"quandos"`
	Emails           []LinhaEmail     `json:"emails"`
	ContaConfigurada bool             `json:"contaConfigurada"`
}

// EmailsDoCliente monta a aba E-mails.
func (a *App) EmailsDoCliente(clienteID int64) (*TelaEmailsCliente, error) {
	if err := a.pronto(); err != nil {
		return nil, err
	}
	ctx := a.ctx
	p, err := a.banco.PreferenciasDoCliente(ctx, clienteID)
	if err != nil {
		return nil, err
	}
	conta, _, err := a.contaEmail(ctx)
	if err != nil {
		return nil, err
	}
	t := &TelaEmailsCliente{
		Form: PreferenciasForm{Destinos: p.Destinos, Quando: p.Quando, Anexos: p.Anexos, XMLs: p.XMLs, Automatico: p.Automatico, Pix: p.Pix,
			PaginaCliente: p.PaginaCliente},
		Quandos: []Opcao{{Valor: resumo.Lote, Rotulo: "A cada lote emitido"}, {Valor: resumo.Diario, Rotulo: "Uma vez por dia"},
			{Valor: resumo.Fechamento, Rotulo: "Só no fechamento do mês"}},
		ContaConfigurada: conta.Configurada(),
	}
	if !p.Salvas {
		// Primeira vez: sugere o e-mail do dono que já está no cadastro.
		if cli, err := a.banco.BuscarCliente(ctx, clienteID); err == nil {
			t.Form.Destinos = cli.Email
		}
	}
	t.Emails, err = a.linhasEmail(ctx, store.FiltroEmails{ClienteID: clienteID, Limite: 100})
	return t, err
}

// SalvarPreferenciasEmail grava as preferências do cliente.
func (a *App) SalvarPreferenciasEmail(clienteID int64, f PreferenciasForm) Resultado {
	if err := a.exigir(acesso.Comunicacao); err != nil {
		return falha(err)
	}
	if err := a.pronto(); err != nil {
		return falha(err)
	}
	erros := map[string]string{}
	destinos, err := email.EnderecosValidos(f.Destinos)
	if err != nil {
		erros["destinos"] = err.Error()
	}
	if f.Quando != resumo.Lote && f.Quando != resumo.Diario && f.Quando != resumo.Fechamento {
		erros["quando"] = "escolha quando enviar"
	}
	if len(erros) > 0 {
		return errosCampo(erros)
	}
	p := store.PreferenciasEmail{ClienteID: clienteID, Destinos: strings.Join(destinos, ", "), Quando: f.Quando,
		Anexos: f.Anexos, XMLs: f.XMLs, Automatico: f.Automatico, Pix: strings.TrimSpace(f.Pix), PaginaCliente: f.PaginaCliente}
	if err := a.banco.SalvarPreferenciasEmail(a.ctx, p); err != nil {
		return falha(err)
	}
	_ = a.auditar(a.ctx, a.nomeDeQuem(), "Preferências de e-mail salvas", clienteID, 0, p.Destinos)
	a.avisarResumos()
	return Resultado{OK: true}
}

// EmailsPendentes lista, de todos os clientes, o que espera por ela: prévias
// a conferir, falhas e envios incertos.
func (a *App) EmailsPendentes() ([]LinhaEmail, error) {
	if err := a.pronto(); err != nil {
		return nil, err
	}
	return a.linhasEmail(a.ctx, store.FiltroEmails{Estados: []store.EstadoEmail{store.EmailPrevia, store.EmailFalhou, store.EmailIncerto}})
}

func (a *App) linhasEmail(ctx context.Context, f store.FiltroEmails) ([]LinhaEmail, error) {
	l, err := a.banco.ListarEmails(ctx, f)
	if err != nil {
		return nil, err
	}
	nomes := map[int64]string{}
	out := make([]LinhaEmail, 0, len(l))
	for i := range l {
		e := &l[i]
		if _, ok := nomes[e.ClienteID]; !ok {
			if c, err := a.banco.BuscarCliente(ctx, e.ClienteID); err == nil {
				nomes[e.ClienteID] = c.RazaoSocial
			}
		}
		txt, cor := textoEstadoEmail(e.Estado)
		quando := e.CriadoEm
		if !e.EnviadoEm.IsZero() {
			quando = e.EnviadoEm
		}
		out = append(out, LinhaEmail{ID: e.ID, ClienteID: e.ClienteID, Cliente: nomes[e.ClienteID], Tipo: rotulosTipo[e.Tipo],
			Quando: dataHora(quando), Para: e.Para, Assunto: e.Assunto, Estado: string(e.Estado), EstadoTexto: txt, Cor: cor,
			Mensagem: e.Mensagem})
	}
	return out, nil
}

func textoEstadoEmail(e store.EstadoEmail) (string, string) {
	switch e {
	case store.EmailPrevia:
		return "Prévia: conferir e enviar", "amarelo"
	case store.EmailNaFila:
		return "Na fila", "cinza"
	case store.EmailEnviando:
		return "Enviando…", "cinza"
	case store.EmailEnviado:
		return "Enviado", "verde"
	case store.EmailFalhou:
		return "Falhou: reenviar", "vermelho"
	case store.EmailIncerto:
		return "Pode ter sido enviado", "amarelo"
	default:
		return "Descartado", "cinza"
	}
}

// DetalheEmail é a prévia do e-mail.
type DetalheEmail struct {
	LinhaEmail
	Corpo         string   `json:"corpo"`
	CorpoHTML     string   `json:"corpoHtml"` // a versão que o cliente vê
	Anexos        []string `json:"anexos"`
	PodeEnviar    bool     `json:"podeEnviar"`
	PodeReenviar  bool     `json:"podeReenviar"`
	PodeDescartar bool     `json:"podeDescartar"`
	// Pergunta antes de reenviar um e-mail incerto.
	Pergunta string `json:"pergunta"`
	Teste    bool   `json:"teste"`
}

// VerEmail devolve a prévia completa.
func (a *App) VerEmail(id int64) (*DetalheEmail, error) {
	if err := a.pronto(); err != nil {
		return nil, err
	}
	e, err := a.banco.BuscarEmail(a.ctx, id)
	if err != nil {
		return nil, err
	}
	l, err := a.linhasEmail(a.ctx, store.FiltroEmails{ClienteID: e.ClienteID, Limite: 1000})
	if err != nil {
		return nil, err
	}
	if err := a.refazerPrevia(a.ctx, e); err != nil {
		return nil, err
	}
	d := &DetalheEmail{Corpo: e.Corpo, CorpoHTML: e.CorpoHTML, Anexos: nomesAnexos(e), Teste: e.Teste}
	for _, x := range l {
		if x.ID == id {
			d.LinhaEmail = x
		}
	}
	switch e.Estado {
	case store.EmailPrevia:
		d.PodeEnviar, d.PodeDescartar = true, true
	case store.EmailFalhou:
		d.PodeReenviar, d.PodeDescartar = true, true
	case store.EmailIncerto:
		d.PodeReenviar, d.PodeDescartar = true, true
		d.Pergunta = "O app fechou durante o envio: este e-mail pode ter sido enviado. Reenviar mesmo assim?"
	}
	return d, nil
}

// EnviarEmail manda a prévia conferida para a fila.
func (a *App) EnviarEmail(id int64) Resultado {
	if err := a.exigir(acesso.Comunicacao); err != nil {
		return falha(err)
	}
	if err := a.pronto(); err != nil {
		return falha(err)
	}
	// Prévia de uma versão antiga: sai no formato atual (texto e HTML).
	if e, err := a.banco.BuscarEmail(a.ctx, id); err == nil {
		if err := a.refazerPrevia(a.ctx, e); err != nil {
			return falha(err)
		}
	}
	return a.mudarEmail(id, []store.EstadoEmail{store.EmailPrevia}, store.EmailNaFila, "E-mail enviado para a fila")
}

// ReenviarEmail põe de novo na fila um e-mail que falhou ou ficou incerto.
// O incerto só vai com confirmado = true (pode ter saído).
func (a *App) ReenviarEmail(id int64, confirmado bool) Resultado {
	if err := a.exigir(acesso.Comunicacao); err != nil {
		return falha(err)
	}
	if err := a.pronto(); err != nil {
		return falha(err)
	}
	e, err := a.banco.BuscarEmail(a.ctx, id)
	if err != nil {
		return falha(err)
	}
	if e.Estado == store.EmailIncerto && !confirmado {
		return falha(errors.New("este e-mail pode ter sido enviado; confirme antes de reenviar"))
	}
	return a.mudarEmail(id, []store.EstadoEmail{store.EmailFalhou, store.EmailIncerto}, store.EmailNaFila, "E-mail reenviado")
}

// DescartarEmail desiste de um e-mail que ainda não saiu.
func (a *App) DescartarEmail(id int64) Resultado {
	if err := a.exigir(acesso.Comunicacao); err != nil {
		return falha(err)
	}
	return a.mudarEmail(id, []store.EstadoEmail{store.EmailPrevia, store.EmailFalhou, store.EmailIncerto}, store.EmailDescartado, "E-mail descartado")
}

func (a *App) mudarEmail(id int64, de []store.EstadoEmail, para store.EstadoEmail, acao string) Resultado {
	if err := a.pronto(); err != nil {
		return falha(err)
	}
	e, err := a.banco.BuscarEmail(a.ctx, id)
	if err != nil {
		return falha(err)
	}
	if err := a.banco.MudarEmail(a.ctx, id, de, para, ""); err != nil {
		return falha(err)
	}
	_ = a.auditar(a.ctx, a.nomeDeQuem(), acao, e.ClienteID, 0, e.Assunto+" → "+e.Para)
	if para == store.EmailNaFila {
		a.acordarCarteiro()
	}
	if a.cfg.Eventos != nil {
		a.cfg.Eventos(EventoEmail, carteiro.Evento{EmailID: id, ClienteID: e.ClienteID, Estado: string(para)})
	}
	return Resultado{OK: true}
}
