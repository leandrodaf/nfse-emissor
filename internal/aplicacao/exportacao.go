package aplicacao

import (
	"bytes"
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/clientes"
	"github.com/leandrodaf/nfse-emissor/internal/dps"
	"github.com/leandrodaf/nfse-emissor/internal/evento"
	"github.com/leandrodaf/nfse-emissor/internal/exportacao"
	"github.com/leandrodaf/nfse-emissor/internal/store"
)

// ---------- Exportar para a contabilidade ----------

// OpcaoLeiaute é um formato de arquivo na lista da tela.
type OpcaoLeiaute struct {
	Valor     string `json:"valor"`
	Rotulo    string `json:"rotulo"`
	Descricao string `json:"descricao"`
}

// TelaExportacaoContabil traz as opções do diálogo "Exportar para a
// contabilidade" e o que vem escolhido.
type TelaExportacaoContabil struct {
	Clientes []Opcao        `json:"clientes"`
	Meses    []Opcao        `json:"meses"`
	Leiautes []OpcaoLeiaute `json:"leiautes"`
	// Mes e Leiaute escolhidos de início (o mês passado: é o que vai para a
	// contabilidade no começo do mês).
	Mes     string `json:"mes"`
	Leiaute string `json:"leiaute"`
	Ajuda   string `json:"ajuda"`
}

// ExportacaoContabil devolve as opções do diálogo de exportação.
func (a *App) ExportacaoContabil() (*TelaExportacaoContabil, error) {
	if err := a.pronto(); err != nil {
		return nil, err
	}
	lista, err := a.banco.ListarClientes(a.ctx)
	if err != nil {
		return nil, err
	}
	t := &TelaExportacaoContabil{Clientes: []Opcao{{Valor: "0", Rotulo: "Todos os clientes"}},
		Meses: a.opcoesMeses()[1:], Ajuda: exportacao.AjudaImportacao}
	for _, c := range lista {
		t.Clientes = append(t.Clientes, Opcao{Valor: strconv.FormatInt(c.ID, 10), Rotulo: c.RazaoSocial})
	}
	for _, l := range exportacao.Leiautes() {
		t.Leiautes = append(t.Leiautes, OpcaoLeiaute{Valor: l.Codigo(), Rotulo: l.Nome(), Descricao: l.Descricao()})
	}
	if len(t.Meses) > 1 {
		t.Mes = t.Meses[1].Valor
	}
	if len(t.Leiautes) > 0 {
		t.Leiaute = t.Leiautes[0].Valor
	}
	return t, nil
}

// PedidoExportacaoContabil como a tela manda.
type PedidoExportacaoContabil struct {
	ClienteID int64  `json:"clienteId"` // 0 = todos
	Mes       string `json:"mes"`       // competência AAAA-MM
	Leiaute   string `json:"leiaute"`
}

// ResultadoExportacaoContabil diz o que foi exportado.
type ResultadoExportacaoContabil struct {
	Resultado
	Mensagem string `json:"mensagem"`
}

// ExportarParaContabilidade gera o arquivo do leiaute com as notas da
// competência (um cliente ou todos) e abre o "salvar como". Vão as notas
// emitidas e as canceladas do mês (com a data do cancelamento) e, no fim, as
// notas de meses anteriores canceladas neste mês: a contabilidade já pode ter
// lançado o mês delas como emitidas.
func (a *App) ExportarParaContabilidade(p PedidoExportacaoContabil) ResultadoExportacaoContabil {
	if err := a.pronto(); err != nil {
		return ResultadoExportacaoContabil{Resultado: falha(err)}
	}
	erros := map[string]string{}
	inicio, err := time.ParseInLocation("2006-01", p.Mes, dps.FusoBrasilia)
	if err != nil {
		erros["mes"] = "Escolha o mês."
	}
	leiaute, ok := exportacao.Buscar(p.Leiaute)
	if !ok {
		erros["leiaute"] = "Escolha o formato do arquivo."
	}
	var cli *clientes.Cliente
	if p.ClienteID != 0 {
		if cli, err = a.banco.BuscarCliente(a.ctx, p.ClienteID); err != nil {
			erros["cliente"] = "Cliente não encontrado."
		}
	}
	if len(erros) > 0 {
		return ResultadoExportacaoContabil{Resultado: errosCampo(erros)}
	}

	notas, err := a.notasParaContabilidade(a.ctx, p.ClienteID, inicio)
	if err != nil {
		return ResultadoExportacaoContabil{Resultado: falha(err)}
	}
	if len(notas) == 0 {
		return ResultadoExportacaoContabil{Resultado: falha(errors.New("nenhuma nota emitida ou cancelada em " + nomeMesAno(inicio)))}
	}
	var arquivo bytes.Buffer
	if err := leiaute.Escrever(&arquivo, notas); err != nil {
		if errors.Is(err, exportacao.ErrNenhumXML) {
			err = errors.New("as notas de " + nomeMesAno(inicio) + " não têm XML guardado")
		}
		return ResultadoExportacaoContabil{Resultado: falha(err)}
	}
	quem := "todos"
	if cli != nil {
		quem = cli.CNPJ
	}
	r := a.salvar("contabilidade-"+quem+"-"+p.Mes+leiaute.Extensao(), arquivo.Bytes())
	if !r.OK {
		return ResultadoExportacaoContabil{Resultado: r}
	}
	return ResultadoExportacaoContabil{Resultado: r, Mensagem: resumoExportacao(notas, inicio)}
}

// notasParaContabilidade junta as notas da competência e as de meses
// anteriores canceladas no mês, já lidas do XML e ordenadas.
func (a *App) notasParaContabilidade(ctx context.Context, clienteID int64, inicio time.Time) ([]exportacao.Nota, error) {
	mes := inicio.Format("2006-01")
	doMes, err := a.banco.ListarHistorico(ctx, store.FiltroHistorico{ClienteID: clienteID, Mes: mes})
	if err != nil {
		return nil, err
	}
	canceladas, err := a.banco.ListarHistorico(ctx, store.FiltroHistorico{ClienteID: clienteID, Situacao: "cancelada"})
	if err != nil {
		return nil, err
	}
	cadastro := map[int64]*clientes.Cliente{}
	var notas []exportacao.Nota
	for _, it := range doMes {
		n, err := a.notaParaContabilidade(ctx, it, cadastro)
		if err != nil {
			return nil, err
		}
		notas = append(notas, n)
	}
	fim := inicio.AddDate(0, 1, 0)
	for _, it := range canceladas {
		if !it.DataServico.Before(inicio) {
			continue // do próprio mês (já entrou) ou de mês seguinte
		}
		n, err := a.notaParaContabilidade(ctx, it, cadastro)
		if err != nil {
			return nil, err
		}
		if n.Situacao == exportacao.Cancelada && !n.CanceladaEm.Before(inicio) && n.CanceladaEm.Before(fim) {
			n.DeMesAnterior = true
			notas = append(notas, n)
		}
	}
	exportacao.Ordenar(notas)
	return notas, nil
}

// notaParaContabilidade monta a nota neutra: o banco dá o cadastro, a
// situação e as datas do app; o XML autorizado dá os campos fiscais.
func (a *App) notaParaContabilidade(ctx context.Context, it store.ItemHistorico, cadastro map[int64]*clientes.Cliente) (exportacao.Nota, error) {
	cli, ok := cadastro[it.ClienteID]
	if !ok {
		var err error
		if cli, err = a.banco.BuscarCliente(ctx, it.ClienteID); err != nil {
			return exportacao.Nota{}, err
		}
		cadastro[it.ClienteID] = cli
	}
	n := exportacao.Nota{
		PrestadorCNPJ: cli.CNPJ, PrestadorRazao: cli.RazaoSocial, PrestadorIM: cli.InscricaoMunicipal,
		NumeroDPS: it.DPSNumero, IDDPS: it.DPSID, ChaveAcesso: it.ChaveAcesso, EmitidaEm: it.EmitidaEm,
		Competencia: it.DataServico, Situacao: exportacao.Emitida, TomadorDoc: it.TomadorDoc,
		TomadorNome: it.TomadorNome, Valor: it.Valor, Descricao: it.Descricao,
	}
	n.XMLNFSe, n.XMLDPS, _ = a.banco.NFSeDaNota(ctx, it.ID)
	// Sem XML legível (não deveria acontecer em nota emitida) fica o que o banco tem.
	_ = n.CompletarDoXML()

	switch it.EstadoCancelamento {
	case store.EventoEnviando, store.EventoIncerto:
		n.Situacao = exportacao.CancelamentoEmAndamento
	case store.EventoRegistrado:
		n.Situacao = exportacao.Cancelada
		ev, err := a.banco.EventoDaNota(ctx, it.ID, evento.TipoCancelamento)
		if err != nil {
			return exportacao.Nota{}, err
		}
		if ev != nil {
			n.XMLCancelamento = ev.XMLEvento
			// A data do governo (dhProc do evento); sem ela, quando o app registrou.
			if n.CanceladaEm = exportacao.DataDoEvento(ev.XMLEvento); n.CanceladaEm.IsZero() {
				n.CanceladaEm = ev.AtualizadoEm
			}
		}
		if f, err := a.banco.FechamentoDoMes(ctx, it.ClienteID, it.DataServico.Format("2006-01")); err == nil {
			n.CanceladaAposFechamento = !n.CanceladaEm.IsZero() && n.CanceladaEm.After(f.FechadoEm)
		} else if !errors.Is(err, store.ErrSemFechamento) {
			return exportacao.Nota{}, err
		}
	}
	return n, nil
}

// resumoExportacao: "12 notas de novembro/2026 exportadas (2 canceladas) e
// 1 cancelamento de mês anterior".
func resumoExportacao(notas []exportacao.Nota, inicio time.Time) string {
	var doMes, canceladas, anteriores int
	for _, n := range notas {
		switch {
		case n.DeMesAnterior:
			anteriores++
		default:
			doMes++
			if n.Situacao == exportacao.Cancelada {
				canceladas++
			}
		}
	}
	var b strings.Builder
	b.WriteString(plural(doMes, "nota", "notas") + " de " + nomeMesAno(inicio))
	if canceladas > 0 {
		b.WriteString(" (" + plural(canceladas, "cancelada", "canceladas") + ")")
	}
	if anteriores > 0 {
		if doMes > 0 {
			b.WriteString(" e ")
		} else {
			b.Reset()
		}
		b.WriteString(plural(anteriores, "cancelamento", "cancelamentos") + " de nota de mês anterior")
	}
	return "Exportado: " + b.String() + "."
}
