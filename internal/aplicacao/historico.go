package aplicacao

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"github.com/leandrodaf/nfse-emissor/internal/acesso"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/ambiente"
	"github.com/leandrodaf/nfse-emissor/internal/clientes"
	"github.com/leandrodaf/nfse-emissor/internal/danfse"
	"github.com/leandrodaf/nfse-emissor/internal/documentos"
	"github.com/leandrodaf/nfse-emissor/internal/dps"
	"github.com/leandrodaf/nfse-emissor/internal/emissao"
	"github.com/leandrodaf/nfse-emissor/internal/evento"
	"github.com/leandrodaf/nfse-emissor/internal/fila"
	"github.com/leandrodaf/nfse-emissor/internal/formato"
	"github.com/leandrodaf/nfse-emissor/internal/notas"
	"github.com/leandrodaf/nfse-emissor/internal/revisao"
	"github.com/leandrodaf/nfse-emissor/internal/sefin"
	"github.com/leandrodaf/nfse-emissor/internal/store"
)

// ---------- Tela 5: Histórico ----------

// FiltroHistorico como a tela manda.
type FiltroHistorico struct {
	ClienteID int64  `json:"clienteId"` // 0 = todos
	Mes       string `json:"mes"`       // AAAA-MM; "" = todos
	Situacao  string `json:"situacao"`  // "" | emitida | cancelada
	Tomador   string `json:"tomador"`
}

// ItemHistorico é uma linha do histórico.
type ItemHistorico struct {
	NotaID      int64  `json:"notaId"`
	ClienteID   int64  `json:"clienteId"`
	Cliente     string `json:"cliente"`
	DataServico string `json:"dataServico"`
	EmitidaEm   string `json:"emitidaEm"`
	Numero      string `json:"numero"`
	ChaveAcesso string `json:"chaveAcesso"`
	Tomador     string `json:"tomador"`
	Valor       string `json:"valor"`
	Situacao    string `json:"situacao"`
	Cor         string `json:"cor"`
	// Observacao: o vínculo de substituição ("Substitui a nº 41",
	// "Substituída pela nº 43"); vazio = nenhum.
	Observacao string `json:"observacao"`
}

// TelaHistorico traz a lista, os totais do rodapé e as opções dos filtros.
type TelaHistorico struct {
	Itens          []ItemHistorico `json:"itens"`
	Quantidade     int             `json:"quantidade"`
	TotalEmitido   string          `json:"totalEmitido"`
	Canceladas     int             `json:"canceladas"`
	TotalCancelado string          `json:"totalCancelado"`
	Clientes       []Opcao         `json:"clientes"`
	Meses          []Opcao         `json:"meses"`
	Situacoes      []Opcao         `json:"situacoes"`
}

// Historico das notas emitidas, filtrável.
func (a *App) Historico(f FiltroHistorico) (*TelaHistorico, error) {
	if err := a.pronto(); err != nil {
		return nil, err
	}
	itens, err := a.banco.ListarHistorico(a.ctx, store.FiltroHistorico{
		ClienteID: f.ClienteID, Mes: f.Mes, Situacao: f.Situacao, Tomador: f.Tomador})
	if err != nil {
		return nil, err
	}
	t := &TelaHistorico{Itens: make([]ItemHistorico, 0, len(itens)), Meses: a.opcoesMeses(),
		Situacoes: []Opcao{{Valor: "", Rotulo: "Todas"}, {Valor: "emitida", Rotulo: "Ativas"}, {Valor: "cancelada", Rotulo: "Canceladas ou substituídas"}}}
	var total, cancelado int64
	for _, it := range itens {
		situacao, cor := situacaoDoItem(it)
		t.Itens = append(t.Itens, ItemHistorico{
			NotaID: it.ID, ClienteID: it.ClienteID, Cliente: it.RazaoSocial,
			DataServico: formato.Data(it.DataServico), EmitidaEm: dataHora(it.EmitidaEm),
			Numero: strconv.FormatInt(it.DPSNumero, 10), ChaveAcesso: it.ChaveAcesso,
			Tomador: tomadorTexto(it.TomadorNome, formatarDocumento(it.TomadorDoc)), Valor: formato.Reais(int64(it.Valor)),
			Situacao: situacao, Cor: cor, Observacao: observacaoSubstituicao(it),
		})
		if it.EstadoCancelamento == store.EventoRegistrado {
			t.Canceladas++
			cancelado += int64(it.Valor)
		} else {
			total += int64(it.Valor)
		}
	}
	t.Quantidade = len(itens)
	t.TotalEmitido = formato.Reais(total)
	t.TotalCancelado = formato.Reais(cancelado)
	lista, err := a.banco.ListarClientes(a.ctx)
	if err != nil {
		return nil, err
	}
	t.Clientes = []Opcao{{Valor: "0", Rotulo: "Todos os clientes"}}
	for _, c := range lista {
		t.Clientes = append(t.Clientes, Opcao{Valor: strconv.FormatInt(c.ID, 10), Rotulo: c.RazaoSocial})
	}
	return t, nil
}

func (a *App) opcoesMeses() []Opcao {
	op := []Opcao{{Valor: "", Rotulo: "Todos os meses"}}
	inicio := time.Date(a.cfg.Agora().In(dps.FusoBrasilia).Year(), a.cfg.Agora().In(dps.FusoBrasilia).Month(), 1, 0, 0, 0, 0, dps.FusoBrasilia)
	for i := range 13 {
		m := inicio.AddDate(0, -i, 0)
		op = append(op, Opcao{Valor: m.Format("2006-01"), Rotulo: nomeMesAno(m)})
	}
	return op
}

// ---------- Detalhe da nota ----------

// PassoLinhaDoTempo é um acontecimento da nota.
type PassoLinhaDoTempo struct {
	Quando  string `json:"quando"`
	Texto   string `json:"texto"`
	Detalhe string `json:"detalhe"`
}

// InfoCancelamento para a tela.
type InfoCancelamento struct {
	Estado        string `json:"estado"` // texto
	Cor           string `json:"cor"`
	Motivo        string `json:"motivo"`
	Justificativa string `json:"justificativa"`
	Origem        string `json:"origem"`
	Mensagem      string `json:"mensagem"`
}

// DetalheNota é tudo o que a tela da nota mostra.
type DetalheNota struct {
	NotaID       int64               `json:"notaId"`
	ClienteID    int64               `json:"clienteId"`
	Cliente      string              `json:"cliente"`
	CNPJ         string              `json:"cnpj"`
	Numero       string              `json:"numero"`
	Serie        string              `json:"serie"`
	ChaveAcesso  string              `json:"chaveAcesso"`
	DataServico  string              `json:"dataServico"`
	EmitidaEm    string              `json:"emitidaEm"`
	Tomador      string              `json:"tomador"`
	TomadorEmail string              `json:"tomadorEmail"`
	Servico      string              `json:"servico"`
	Descricao    string              `json:"descricao"`
	Valor        string              `json:"valor"`
	Situacao     string              `json:"situacao"`
	Cor          string              `json:"cor"`
	Ambiente     InfoAmbiente        `json:"ambiente"`
	Cancelamento *InfoCancelamento   `json:"cancelamento"`
	LinhaDoTempo []PassoLinhaDoTempo `json:"linhaDoTempo"`
	PodeCancelar bool                `json:"podeCancelar"`
	// PodeSubstituir: emitida, sem cancelamento e sem substituta (botão "Substituir").
	PodeSubstituir bool `json:"podeSubstituir"`
	// Substituicao: o vínculo com a substituta ou com a nota substituída (nil = nenhum).
	Substituicao        *InfoSubstituicao `json:"substituicao"`
	MotivosSubstituicao []Opcao           `json:"motivosSubstituicao"`
	// PodeEnviarTomador: emitida e não cancelada (o PDF pode ir ao tomador).
	PodeEnviarTomador bool `json:"podeEnviarTomador"`
	// AvisosCancelar: perguntas antes de cancelar (já enviada ao dono, mês cobrado).
	AvisosCancelar []string `json:"avisosCancelar"`
	TemXML         bool     `json:"temXml"`
	Motivos        []Opcao  `json:"motivos"`
	Origens        []Opcao  `json:"origens"`
}

// DetalheDaNota devolve a nota emitida com a linha do tempo.
func (a *App) DetalheDaNota(notaID int64) (*DetalheNota, error) {
	if err := a.pronto(); err != nil {
		return nil, err
	}
	n, err := a.banco.BuscarNota(a.ctx, notaID)
	if err != nil {
		return nil, err
	}
	cli, servicos, _, err := a.dadosCliente(a.ctx, n.ClienteID)
	if err != nil {
		return nil, err
	}
	reg, err := a.banco.Buscar(a.ctx, n.DPSID)
	if err != nil {
		return nil, fmt.Errorf("a nota ainda não foi emitida")
	}
	ev, err := a.banco.CancelamentoDaNota(a.ctx, n.ID)
	if err != nil {
		return nil, err
	}
	substituta, err := a.banco.SubstitutaDaNota(a.ctx, n.ID)
	if err != nil {
		return nil, err
	}
	linha := paraLinha(*n, servicos)
	var estadoCanc store.EstadoEvento
	tipoCanc := ""
	if ev != nil {
		estadoCanc, tipoCanc = ev.Estado, ev.Tipo
	}
	situacao, cor := situacaoNota(estadoCanc, tipoCanc)
	// Cancelar ou substituir: emitida, sem substituta e sem cancelamento
	// registrado ou em andamento (um cancelamento sem resposta pode ser
	// repetido; o app confere antes de reenviar).
	livre := n.Estado == notas.Emitida && substituta == nil && (ev == nil || ev.Tipo == store.TipoCancelamento)
	d := &DetalheNota{
		NotaID: n.ID, ClienteID: cli.ID, Cliente: cli.RazaoSocial, CNPJ: formato.CNPJ(cli.CNPJ),
		Numero: strconv.FormatInt(reg.Numero, 10), Serie: strconv.Itoa(reg.Serie), ChaveAcesso: reg.ChaveAcesso,
		DataServico: linha.DataServico, Tomador: tomadorTexto(n.TomadorNome, linha.TomadorDoc), TomadorEmail: n.TomadorEmail,
		Servico: linha.Servico, Descricao: n.Descricao, Valor: linha.ValorExibicao, Situacao: situacao, Cor: cor,
		Ambiente: a.infoAmbiente(reg.Ambiente), TemXML: len(reg.XMLAssinado) > 0,
		PodeCancelar:   livre && (ev == nil || ev.Estado == store.EventoRejeitado || ev.Estado == store.EventoIncerto),
		PodeSubstituir: livre && (ev == nil || ev.Estado == store.EventoRejeitado),
		Substituicao:   a.infoSubstituicao(a.ctx, n, substituta), MotivosSubstituicao: opcoesMotivoSubstituicao(),
		Motivos: []Opcao{{Valor: string(evento.ErroNaEmissao), Rotulo: "1 — Erro na emissão"},
			{Valor: string(evento.ServicoNaoPrestado), Rotulo: "2 — Serviço não prestado"},
			{Valor: string(evento.Outros), Rotulo: "9 — Outros"}},
		Origens: []Opcao{{Valor: "cliente", Rotulo: "Pedido do cliente (entra no honorário)"},
			{Valor: "escritorio", Rotulo: "Erro do escritório (não entra no honorário)"}},
		LinhaDoTempo: []PassoLinhaDoTempo{},
	}
	if d.Descricao == "" {
		if s, ok := servicoDe(n.ServicoID, servicos); ok {
			d.Descricao = s.Descricao
		}
	}
	if ev != nil {
		estado, corEv := textoEvento(ev.Estado)
		motivo := evento.Motivo(ev.Motivo).Texto()
		if ev.Tipo == store.TipoCancelamentoSubstituicao {
			estado = "Cancelada por substituição"
			motivo = dps.MotivoSubstituicao(ev.Motivo).Texto()
		}
		d.Cancelamento = &InfoCancelamento{Estado: estado, Cor: corEv, Motivo: motivo,
			Justificativa: ev.Justificativa, Origem: textoOrigem(ev.Origem), Mensagem: ev.Mensagem}
	}
	registros, err := a.banco.RegistrosDaNota(a.ctx, n.ID)
	if err != nil {
		return nil, err
	}
	origem := origemLancamento(n.Origem)
	if rec := a.recorrentesDasNotas(a.ctx, n.ClienteID)[n.ID]; rec != "" {
		origem = rec
	}
	d.LinhaDoTempo = append(d.LinhaDoTempo, PassoLinhaDoTempo{Quando: formato.Data(n.CriadoEm), Texto: "Lançada (" + origem + ")"})
	for _, r := range registros {
		d.LinhaDoTempo = append(d.LinhaDoTempo, PassoLinhaDoTempo{Quando: dataHora(r.Quando), Texto: r.Acao + " — " + r.Usuario, Detalhe: r.Detalhe})
	}
	if len(registros) == 0 && reg.Estado == store.Emitida {
		d.LinhaDoTempo = append(d.LinhaDoTempo, PassoLinhaDoTempo{Quando: d.EmitidaEm, Texto: "Emitida", Detalhe: "Chave " + reg.ChaveAcesso})
	}
	if lista, err := a.banco.ListarHistorico(a.ctx, store.FiltroHistorico{ClienteID: cli.ID}); err == nil {
		for _, it := range lista {
			if it.ID == n.ID {
				d.EmitidaEm = dataHora(it.EmitidaEm)
			}
		}
	}
	d.PodeEnviarTomador = n.Estado == "emitida" && (ev == nil || ev.Estado != store.EventoRegistrado)
	if d.PodeCancelar {
		if avisos, err := a.avisosAntesDeCancelar(a.ctx, n.ID); err == nil {
			d.AvisosCancelar = avisos
		}
	}
	if d.AvisosCancelar == nil {
		d.AvisosCancelar = []string{}
	}
	return d, nil
}

// ---------- Cancelar ----------

// ResultadoCancelamento do botão "Cancelar nota".
type ResultadoCancelamento struct {
	OK       bool              `json:"ok"`
	Mensagem string            `json:"mensagem"`
	Erro     string            `json:"erro,omitempty"`
	Erros    map[string]string `json:"erros,omitempty"`
}

// CancelarNota pede o cancelamento ao governo (evento 101101). Sequência
// segura (spec, "Cancelamento em dobro"): trava a nota em "cancelando"; se a
// tentativa anterior ficou incerta, consulta os eventos da nota antes de
// reenviar; grava o pedido assinado; envia; grava a resposta.
func (a *App) CancelarNota(notaID int64, motivo, justificativa, origem string) ResultadoCancelamento {
	if err := a.exigir(acesso.Cancelar); err != nil {
		return ResultadoCancelamento{Erro: err.Error()}
	}
	return a.CancelarNotaConfirmando(notaID, motivo, justificativa, origem, false)
}

// avisosAntesDeCancelar: o que ela precisa saber antes de cancelar (pergunta
// da especificação: nota já enviada ao dono ou já cobrada).
func (a *App) avisosAntesDeCancelar(ctx context.Context, notaID int64) ([]string, error) {
	c, err := a.banco.ComunicacaoDaNota(ctx, notaID)
	if err != nil {
		return nil, err
	}
	var avisos []string
	if c.EmailEnviado {
		quando := ""
		if !c.EmailEnviadoEm.IsZero() {
			quando = ", em " + formato.Data(c.EmailEnviadoEm.In(dps.FusoBrasilia))
		}
		avisos = append(avisos, fmt.Sprintf("Esta nota já foi enviada ao dono da empresa (%s%s). Avise-o do cancelamento.", c.EmailPara, quando))
	}
	switch c.StatusMes {
	case "cobrado":
		avisos = append(avisos, "O honorário do mês desta nota já foi cobrado. O cancelamento entra como ajuste no próximo fechamento.")
	case "pago":
		avisos = append(avisos, "O honorário do mês desta nota já foi cobrado e pago. O cancelamento entra como ajuste no próximo fechamento.")
	}
	return avisos, nil
}

// CancelarNotaConfirmando cancela; se há avisos (nota já enviada ao dono ou
// mês já cobrado), só segue com avisosConfirmados — ela leu e confirmou.
func (a *App) CancelarNotaConfirmando(notaID int64, motivo, justificativa, origem string, avisosConfirmados bool) ResultadoCancelamento {
	if err := a.exigir(acesso.Cancelar); err != nil {
		return ResultadoCancelamento{Erro: err.Error()}
	}
	if err := a.pronto(); err != nil {
		return ResultadoCancelamento{Erro: err.Error()}
	}
	if avisos, err := a.avisosAntesDeCancelar(a.ctx, notaID); err != nil {
		return ResultadoCancelamento{Erro: err.Error()}
	} else if len(avisos) > 0 && !avisosConfirmados {
		return ResultadoCancelamento{Erros: map[string]string{"avisos": "Leia os avisos e confirme antes de cancelar"}}
	}
	ctx := a.ctx
	erros := map[string]string{}
	if !evento.Motivo(motivo).Valido() {
		erros["motivo"] = "escolha o motivo"
	}
	j := strings.Join(strings.Fields(justificativa), " ")
	if n := len([]rune(j)); n < evento.JustificativaMinima || n > evento.JustificativaMaxima {
		erros["justificativa"] = fmt.Sprintf("escreva de %d a %d caracteres", evento.JustificativaMinima, evento.JustificativaMaxima)
	}
	if origem != "cliente" && origem != "escritorio" {
		erros["origem"] = "diga quem originou o cancelamento"
	}
	if len(erros) > 0 {
		return ResultadoCancelamento{Erros: erros}
	}
	n, err := a.banco.BuscarNota(ctx, notaID)
	if err != nil {
		return ResultadoCancelamento{Erro: err.Error()}
	}
	cli, err := a.banco.BuscarCliente(ctx, n.ClienteID)
	if err != nil {
		return ResultadoCancelamento{Erro: err.Error()}
	}
	usuario := a.nomeDeQuem()
	ev, anterior, err := a.banco.IniciarEvento(ctx, store.PedidoEvento{NotaID: n.ID, Tipo: evento.TipoCancelamento,
		Motivo: motivo, Justificativa: j, Origem: origem, Usuario: usuario})
	if err != nil {
		return ResultadoCancelamento{Erro: err.Error()}
	}
	_ = a.auditar(ctx, usuario, "Cancelamento solicitado", cli.ID, n.ID,
		fmt.Sprintf("%s; %s; %s", evento.Motivo(motivo).Texto(), textoOrigem(origem), j))

	certificado, err := a.certificadoParaGoverno(ctx, cli.ID)
	if err != nil {
		_ = a.banco.ConcluirEvento(ctx, ev.ID, store.EventoRejeitado, nil, "certificado: "+err.Error())
		return ResultadoCancelamento{Erro: "Não deu para usar o certificado: " + err.Error()}
	}
	api, err := a.clienteSefin(certificado, cli.Ambiente)
	if err != nil {
		_ = a.banco.ConcluirEvento(ctx, ev.ID, store.EventoRejeitado, nil, err.Error())
		return ResultadoCancelamento{Erro: err.Error()}
	}

	registrar := func(xmlEvento []byte, comoSoube string) ResultadoCancelamento {
		if err := a.banco.ConcluirEvento(ctx, ev.ID, store.EventoRegistrado, xmlEvento, ""); err != nil {
			return ResultadoCancelamento{Erro: err.Error()}
		}
		_ = a.auditar(ctx, usuario, "Nota cancelada", cli.ID, n.ID, comoSoube)
		a.notificar(n.ClienteID, n.ID, "cancelada")
		return ResultadoCancelamento{OK: true, Mensagem: "Nota cancelada no Sistema Nacional."}
	}

	// A tentativa anterior ficou sem resposta: conferir antes de reenviar.
	if anterior == store.EventoIncerto {
		if x, err := api.ConsultarEvento(ctx, n.ChaveAcesso, evento.TipoCancelamento, 1); err == nil {
			return registrar(x, "o governo já tinha registrado o cancelamento (conferido antes de reenviar)")
		} else if !errors.Is(err, sefin.ErrEventoNaoEncontrado) {
			_ = a.banco.ConcluirEvento(ctx, ev.ID, store.EventoIncerto, nil, "não deu para conferir: "+err.Error())
			return ResultadoCancelamento{Erro: "Não deu para conferir com o governo se o cancelamento anterior foi registrado. Tente de novo em alguns minutos."}
		}
	}

	pedido, err := evento.PrepararCancelamento(evento.Cancelamento{
		Ambiente: cli.Ambiente, CNPJAutor: cli.CNPJ, ChaveAcesso: n.ChaveAcesso, Motivo: evento.Motivo(motivo),
		Justificativa: j, Agora: a.cfg.Agora(), VersaoAplic: "nfse-emissor " + a.cfg.Versao,
	}, certificado)
	if err != nil {
		_ = a.banco.ConcluirEvento(ctx, ev.ID, store.EventoRejeitado, nil, err.Error())
		return ResultadoCancelamento{Erro: err.Error()}
	}
	if err := a.banco.GravarPedidoEvento(ctx, ev.ID, pedido.ID, pedido.XML); err != nil {
		return ResultadoCancelamento{Erro: err.Error()}
	}
	resp, err := api.RegistrarEvento(ctx, n.ChaveAcesso, pedido.XML)
	var rej *sefin.Rejeicao
	switch {
	case err == nil:
		return registrar(resp.XML, "registrado pelo governo")
	case errors.As(err, &rej):
		// Já existe? (ex.: a resposta anterior se perdeu) → confere e registra.
		if x, e := api.ConsultarEvento(ctx, n.ChaveAcesso, evento.TipoCancelamento, 1); e == nil {
			return registrar(x, "o governo já tinha o cancelamento registrado")
		}
		msg := fila.Explicar(rej)
		_ = a.banco.ConcluirEvento(ctx, ev.ID, store.EventoRejeitado, nil, msg)
		_ = a.auditar(ctx, usuario, "Cancelamento recusado", cli.ID, n.ID, msg)
		return ResultadoCancelamento{Erro: msg}
	case errors.Is(err, sefin.ErrAcessoNegado):
		_ = a.banco.ConcluirEvento(ctx, ev.ID, store.EventoRejeitado, nil, err.Error())
		return ResultadoCancelamento{Erro: "O governo recusou o certificado do cliente. " + err.Error()}
	default:
		msg := "O governo não respondeu. O cancelamento pode ter sido registrado: tente de novo; o app confere antes de reenviar."
		_ = a.banco.ConcluirEvento(ctx, ev.ID, store.EventoIncerto, nil, msg+" ("+err.Error()+")")
		return ResultadoCancelamento{Erro: msg}
	}
}

func (a *App) notificar(clienteID, notaID int64, estado string) {
	if a.cfg.Eventos != nil {
		a.cfg.Eventos(EventoFila, fila.Evento{NotaID: notaID, ClienteID: clienteID, Estado: estado})
	}
}

// ---------- Arquivos: PDF, XML, planilha e ZIP ----------

// SalvarPDF gera o PDF da nota e abre o "salvar como".
func (a *App) SalvarPDF(notaID int64) Resultado {
	if err := a.pronto(); err != nil {
		return falha(err)
	}
	pdf, nome, err := a.pdfDaNota(notaID)
	if err != nil {
		return falha(err)
	}
	return a.salvar(nome, pdf)
}

func (a *App) pdfDaNota(notaID int64) ([]byte, string, error) {
	d, nfseXML, err := a.dadosPDF(notaID)
	if err != nil {
		return nil, "", err
	}
	pdf, err := a.danfse(d, nfseXML)
	if err != nil {
		return nil, "", err
	}
	return pdf, fmt.Sprintf("NFSe-%s-%d.pdf", d.PrestadorCNPJ, d.NumeroDPS), nil
}

// danfse gera o PDF no leiaute oficial (gerador da Receita Federal) a partir
// do XML autorizado. Só quando não há XML da NFS-e legível (nota antiga do
// simulador, ou o governo não devolveu o XML) cai no PDF simples do app.
func (a *App) danfse(d *documentos.Nota, nfseXML []byte) ([]byte, error) {
	if len(nfseXML) > 0 {
		situacao := danfse.Valida
		switch {
		case d.Cancelada && d.Substituida:
			situacao = danfse.Substituida
		case d.Cancelada:
			situacao = danfse.Cancelada
		}
		pdf, err := danfse.Gerar(a.ctx, nfseXML, danfse.Opcoes{Situacao: situacao, Canhoto: true})
		if err == nil {
			return pdf, nil
		}
		if !errors.Is(err, danfse.ErrXMLInvalido) {
			return nil, err
		}
	}
	return documentos.DANFSe(*d)
}

// ArquivoParaVer leva um PDF para a tela mostrar dentro do app.
type ArquivoParaVer struct {
	OK     bool   `json:"ok"`
	Erro   string `json:"erro,omitempty"`
	Nome   string `json:"nome"`
	Base64 string `json:"base64"`
}

// VerPDF devolve o PDF da nota para o visualizador do app.
func (a *App) VerPDF(notaID int64) ArquivoParaVer {
	if err := a.pronto(); err != nil {
		return ArquivoParaVer{Erro: err.Error()}
	}
	pdf, nome, err := a.pdfDaNota(notaID)
	if err != nil {
		return ArquivoParaVer{Erro: err.Error()}
	}
	return ArquivoParaVer{OK: true, Nome: nome, Base64: base64.StdEncoding.EncodeToString(pdf)}
}

// SalvarXML grava o XML da NFS-e autorizada (ou, se o governo não devolveu,
// o da DPS enviada).
func (a *App) SalvarXML(notaID int64) Resultado {
	if err := a.pronto(); err != nil {
		return falha(err)
	}
	n, err := a.banco.BuscarNota(a.ctx, notaID)
	if err != nil {
		return falha(err)
	}
	nfse, dpsXML, err := a.banco.NFSeDaNota(a.ctx, notaID)
	if err != nil {
		return falha(err)
	}
	if len(nfse) > 0 {
		return a.salvar("NFSe-"+n.ChaveAcesso+".xml", nfse)
	}
	return a.salvar("DPS-"+n.DPSID+".xml", dpsXML)
}

// ExportarPlanilha salva a planilha CSV das notas do mês (cliente 0 = todos).
func (a *App) ExportarPlanilha(clienteID int64, mes string) Resultado {
	if err := a.pronto(); err != nil {
		return falha(err)
	}
	itens, err := a.banco.ListarHistorico(a.ctx, store.FiltroHistorico{ClienteID: clienteID, Mes: mes})
	if err != nil {
		return falha(err)
	}
	if len(itens) == 0 {
		return falha(errors.New("nenhuma nota emitida neste filtro"))
	}
	linhas := make([]documentos.LinhaPlanilha, 0, len(itens))
	cnpjs := map[int64]string{}
	for _, it := range itens {
		if _, ok := cnpjs[it.ClienteID]; !ok {
			if c, err := a.banco.BuscarCliente(a.ctx, it.ClienteID); err == nil {
				cnpjs[it.ClienteID] = c.CNPJ
			}
		}
		situacao, _ := situacaoDoItem(it)
		linhas = append(linhas, documentos.LinhaPlanilha{Cliente: it.RazaoSocial, CNPJ: cnpjs[it.ClienteID],
			DataServico: it.DataServico, EmitidaEm: it.EmitidaEm, NumeroDPS: it.DPSNumero, ChaveAcesso: it.ChaveAcesso,
			TomadorNome: it.TomadorNome, TomadorDoc: it.TomadorDoc, Descricao: it.Descricao, Valor: it.Valor, Situacao: situacao})
	}
	return a.salvar(nomeExportacao("notas", mes, ".csv"), documentos.PlanilhaCSV(linhas))
}

// ExportarXMLs salva um ZIP com os XMLs das notas do filtro.
func (a *App) ExportarXMLs(clienteID int64, mes string) Resultado {
	if err := a.pronto(); err != nil {
		return falha(err)
	}
	itens, err := a.banco.ListarHistorico(a.ctx, store.FiltroHistorico{ClienteID: clienteID, Mes: mes})
	if err != nil {
		return falha(err)
	}
	arquivos := map[string][]byte{}
	for _, it := range itens {
		nfse, dpsXML, err := a.banco.NFSeDaNota(a.ctx, it.ID)
		if err != nil {
			continue
		}
		if len(nfse) > 0 {
			arquivos["NFSe-"+it.ChaveAcesso+".xml"] = nfse
		} else {
			arquivos["DPS-"+it.DPSID+".xml"] = dpsXML
		}
		if ev, _ := a.banco.CancelamentoDaNota(a.ctx, it.ID); ev != nil && ev.Estado == store.EventoRegistrado && len(ev.XMLEvento) > 0 {
			arquivos["Cancelamento-"+it.ChaveAcesso+".xml"] = ev.XMLEvento
		}
	}
	if len(arquivos) == 0 {
		return falha(errors.New("nenhum XML neste filtro"))
	}
	z, err := documentos.ZIP(arquivos)
	if err != nil {
		return falha(err)
	}
	return a.salvar(nomeExportacao("xmls", mes, ".zip"), z)
}

func (a *App) salvar(nome string, conteudo []byte) Resultado {
	if a.cfg.SalvarArquivo == nil {
		return falha(errors.New("salvar arquivo não está disponível aqui"))
	}
	caminho, err := a.cfg.SalvarArquivo(nome, conteudo)
	if err != nil {
		return falha(err)
	}
	if caminho == "" {
		return Resultado{} // cancelado pela pessoa
	}
	return Resultado{OK: true}
}

// dadosPDF junta o que vai no PDF e devolve também o XML da NFS-e autorizada
// (vazio se o governo não o devolveu).
func (a *App) dadosPDF(notaID int64) (*documentos.Nota, []byte, error) {
	n, err := a.banco.BuscarNota(a.ctx, notaID)
	if err != nil {
		return nil, nil, err
	}
	cli, servicos, _, err := a.dadosCliente(a.ctx, n.ClienteID)
	if err != nil {
		return nil, nil, err
	}
	reg, err := a.banco.Buscar(a.ctx, n.DPSID)
	if err != nil || reg.Estado != store.Emitida {
		return nil, nil, errors.New("a nota ainda não foi emitida")
	}
	ev, _ := a.banco.CancelamentoDaNota(a.ctx, n.ID)
	s, _ := servicoDe(n.ServicoID, servicos)
	descricao := n.Descricao
	if descricao == "" {
		descricao = s.Descricao
	}
	var emitida time.Time
	if lista, err := a.banco.ListarHistorico(a.ctx, store.FiltroHistorico{ClienteID: cli.ID}); err == nil {
		for _, it := range lista {
			if it.ID == n.ID {
				emitida = it.EmitidaEm
			}
		}
	}
	linha := paraLinha(*n, servicos)
	retido, aliquota := issDaDPS(reg.XMLAssinado)
	return &documentos.Nota{
		ISSRetido: retido, AliquotaISS: aliquota,
		ChaveAcesso: reg.ChaveAcesso, NumeroDPS: reg.Numero, Serie: reg.Serie, EmitidaEm: emitida,
		Competencia: n.DataServico, SemValorFiscal: reg.Ambiente != ambiente.Producao || a.cfg.RotuloAmbiente != "",
		Cancelada:      ev != nil && ev.Estado == store.EventoRegistrado,
		Substituida:    ev != nil && ev.Estado == store.EventoRegistrado && ev.Tipo == store.TipoCancelamentoSubstituicao,
		PrestadorRazao: cli.RazaoSocial, PrestadorCNPJ: cli.CNPJ, PrestadorIM: cli.InscricaoMunicipal,
		PrestadorMunicipio: cli.Municipio, Regime: nomeRegime(cli.Regime),
		TomadorNome: n.TomadorNome, TomadorDoc: linha.TomadorDoc, TomadorEmail: n.TomadorEmail,
		CodigoTributacao: s.CodigoTributacaoNacional, CodigoNBS: s.CodigoNBS, Descricao: descricao, Valor: n.Valor,
	}, reg.NFSeXML, nil
}

// ---------- auxiliares ----------

// situacaoNota: o texto e a cor da nota emitida pelo evento que a cancela
// (tipo 101101, cancelamento; 105102, substituição).
func situacaoNota(e store.EstadoEvento, tipo string) (string, string) {
	switch e {
	case store.EventoRegistrado:
		if tipo == store.TipoCancelamentoSubstituicao {
			return "Substituída", "cinza"
		}
		return "Cancelada", "vermelho"
	case store.EventoEnviando, store.EventoIncerto:
		return "Cancelamento em andamento", "amarelo"
	default:
		return "Emitida", "verde"
	}
}

func situacaoDoItem(it store.ItemHistorico) (string, string) {
	return situacaoNota(it.EstadoCancelamento, it.TipoEvento)
}

// observacaoSubstituicao: o vínculo de substituição da linha do histórico.
func observacaoSubstituicao(it store.ItemHistorico) string {
	switch {
	case it.Substituida() && it.NumeroSubstituta != 0:
		return fmt.Sprintf("Substituída pela nº %d", it.NumeroSubstituta)
	case it.NumeroSubstituida != 0:
		return fmt.Sprintf("Substitui a nº %d", it.NumeroSubstituida)
	}
	return ""
}

func textoEvento(e store.EstadoEvento) (string, string) {
	switch e {
	case store.EventoRegistrado:
		return "Cancelamento registrado", "vermelho"
	case store.EventoEnviando:
		return "Enviando o cancelamento…", "amarelo"
	case store.EventoIncerto:
		return "Sem resposta do governo — tente de novo (o app confere antes)", "amarelo"
	default:
		return "Cancelamento recusado", "cinza"
	}
}

func textoOrigem(o string) string {
	if o == "cliente" {
		return "Pedido do cliente"
	}
	return "Erro do escritório"
}

func origemLancamento(o string) string {
	switch o {
	case "csv":
		return "importada de CSV"
	case "colagem":
		return "colada do Excel"
	default:
		return "digitada"
	}
}

func tomadorTexto(nome, doc string) string {
	partes := []string{}
	if nome != "" {
		partes = append(partes, nome)
	}
	if doc != "" {
		partes = append(partes, doc)
	}
	if len(partes) == 0 {
		return "Não identificado"
	}
	return strings.Join(partes, " · ")
}

func dataHora(t time.Time) string {
	if t.IsZero() {
		return "—"
	}
	return t.In(dps.FusoBrasilia).Format("02/01/2006 15:04")
}

var nomesMeses = [...]string{"janeiro", "fevereiro", "março", "abril", "maio", "junho", "julho", "agosto",
	"setembro", "outubro", "novembro", "dezembro"}

func nomeMesAno(t time.Time) string { return nomesMeses[t.Month()-1] + "/" + strconv.Itoa(t.Year()) }

func nomeExportacao(prefixo, mes, ext string) string {
	if mes == "" {
		mes = "todos"
	}
	return prefixo + "-" + mes + ext
}

func servicoDe(id int64, servicos []clientes.Servico) (clientes.Servico, bool) {
	return revisao.ServicoDaNota(notas.Nota{ServicoID: id}, servicos)
}

// PreviaDaNota: a nota em revisão como vai sair (PDF com a marca PRÉVIA),
// para conferir antes de emitir (Tela 3: "clicar numa linha abre a nota como
// vai sair"). Só para rascunho do próprio cliente.
func (a *App) PreviaDaNota(clienteID, notaID int64) ArquivoParaVer {
	if err := a.pronto(); err != nil {
		return ArquivoParaVer{Erro: err.Error()}
	}
	n, err := a.banco.BuscarNota(a.ctx, notaID)
	if err != nil {
		return ArquivoParaVer{Erro: err.Error()}
	}
	if n.ClienteID != clienteID || n.Estado != notas.Rascunho {
		return ArquivoParaVer{Erro: "a prévia é só para nota em revisão deste cliente"}
	}
	cli, servicos, _, err := a.dadosCliente(a.ctx, clienteID)
	if err != nil {
		return ArquivoParaVer{Erro: err.Error()}
	}
	s, _ := servicoDe(n.ServicoID, servicos)
	descricao := n.Descricao
	if descricao == "" {
		descricao = s.Descricao
	}
	if cli.SalaoParceiro && n.ProfissionalCNPJ != "" {
		if profs, err := a.banco.Profissionais(a.ctx, clienteID); err == nil {
			if p := revisao.ProfissionalDaNota(n.Nota, profs); p != nil {
				descricao += emissao.DiscriminacaoCotas(cli.RazaoSocial, *p, n.Valor)
			}
		}
	}
	linha := paraLinha(*n, servicos)
	pdf, err := documentos.DANFSe(documentos.Nota{
		Previa: true, Serie: cli.Serie, Competencia: n.DataServico,
		ISSRetido: cli.ISSRetido && emissao.TomadorRetem(n.TomadorDoc), AliquotaISS: cli.AliquotaISS,
		SemValorFiscal: cli.Ambiente != ambiente.Producao || a.cfg.RotuloAmbiente != "",
		PrestadorRazao: cli.RazaoSocial, PrestadorCNPJ: cli.CNPJ, PrestadorIM: cli.InscricaoMunicipal,
		PrestadorMunicipio: cli.Municipio, Regime: nomeRegime(cli.Regime),
		TomadorNome: n.TomadorNome, TomadorDoc: linha.TomadorDoc, TomadorEmail: n.TomadorEmail,
		CodigoTributacao: s.CodigoTributacaoNacional, CodigoNBS: s.CodigoNBS, Descricao: descricao, Valor: n.Valor,
	})
	if err != nil {
		return ArquivoParaVer{Erro: err.Error()}
	}
	return ArquivoParaVer{OK: true, Nome: fmt.Sprintf("previa-%d.pdf", notaID), Base64: base64.StdEncoding.EncodeToString(pdf)}
}

var rePAliq = regexp.MustCompile(`<pAliq>([0-9]+)\.([0-9]{2})</pAliq>`)

// issDaDPS: a retenção do ISS como foi enviada (o cadastro pode ter mudado depois).
func issDaDPS(xml []byte) (bool, dps.Percentual) {
	if !bytes.Contains(xml, []byte("<tpRetISSQN>2</tpRetISSQN>")) {
		return false, 0
	}
	m := rePAliq.FindSubmatch(xml)
	if m == nil {
		return true, 0
	}
	i, _ := strconv.Atoi(string(m[1]))
	c, _ := strconv.Atoi(string(m[2]))
	return true, dps.Percentual(i*100 + c)
}
