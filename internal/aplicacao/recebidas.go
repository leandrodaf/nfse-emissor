package aplicacao

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/acesso"
	"github.com/leandrodaf/nfse-emissor/internal/clientes"
	"github.com/leandrodaf/nfse-emissor/internal/danfse"
	"github.com/leandrodaf/nfse-emissor/internal/distribuicao"
	"github.com/leandrodaf/nfse-emissor/internal/documentos"
	"github.com/leandrodaf/nfse-emissor/internal/dps"
	"github.com/leandrodaf/nfse-emissor/internal/formato"
	"github.com/leandrodaf/nfse-emissor/internal/sefin"
	"github.com/leandrodaf/nfse-emissor/internal/store"
)

// Notas recebidas: a distribuição de DF-e do ADN (porta distribuicao.Fonte),
// capturada em segundo plano como o carteiro e o guardião. O captador só
// liga com o cofre aberto (precisa decifrar os certificados), espera a
// internet e o governo voltarem, obedece ao "computador ativo" e nunca segura
// a fila de emissão (goroutine e conexões próprias).

// EventoRecebidas é o evento que a tela escuta quando uma captura termina.
const EventoRecebidas = "recebidas"

// Padrões de tempo do captador no app (Config.InicioRecebidas e IntervaloRecebidas mudam nos testes).
const (
	inicioRecebidasPadrao = time.Minute
)

type estadoRecebidas struct {
	mu       sync.Mutex
	captador *distribuicao.Captador
}

func (a *App) iniciarCaptador() {
	a.recebidas.mu.Lock()
	defer a.recebidas.mu.Unlock()
	if a.recebidas.captador != nil || a.banco == nil {
		return
	}
	inicio := a.cfg.InicioRecebidas
	if inicio == 0 {
		inicio = inicioRecebidasPadrao
	}
	cfg := distribuicao.Config{
		Repositorio: a.banco,
		Alvos:       a.alvosRecebidas,
		Pausa:       a.bloqueioDeComputador,
		GovernoFora: governoFora,
		Agora:       a.cfg.Agora,
		Notificar: func(e distribuicao.Evento) {
			if a.cfg.Eventos != nil {
				a.cfg.Eventos(EventoRecebidas, e)
			}
		},
		Intervalo: a.cfg.IntervaloRecebidas,
		Inicio:    inicio,
	}
	if a.conexao != nil {
		cfg.Conexao = a.conexao
	}
	c := distribuicao.Novo(cfg)
	c.Iniciar(a.ctx)
	a.recebidas.captador = c
}

func (a *App) pararCaptador() {
	a.recebidas.mu.Lock()
	c := a.recebidas.captador
	a.recebidas.captador = nil
	a.recebidas.mu.Unlock()
	if c != nil {
		c.Parar()
	}
}

func (a *App) acordarCaptador() {
	if c := a.captador(); c != nil {
		c.Acordar()
	}
}

func (a *App) captador() *distribuicao.Captador {
	a.recebidas.mu.Lock()
	defer a.recebidas.mu.Unlock()
	return a.recebidas.captador
}

// governoFora: o ADN não atendeu, não respondeu ou deu erro do lado dele.
func governoFora(err error) bool {
	if errors.Is(err, sefin.ErrSemResposta) {
		return true
	}
	_, ok := errors.AsType[*sefin.ErroServidor](err)
	return ok
}

// alvosRecebidas: os clientes com algum jeito de buscar as notas (o próprio
// certificado ou a procuração com o certificado do escritório).
func (a *App) alvosRecebidas(ctx context.Context) ([]distribuicao.Alvo, error) {
	lista, err := a.banco.ListarClientes(ctx)
	if err != nil {
		return nil, err
	}
	alvos := make([]distribuicao.Alvo, 0, len(lista))
	for i := range lista {
		if alvo, ok := a.alvoRecebidas(ctx, &lista[i]); ok {
			alvos = append(alvos, alvo)
		}
	}
	return alvos, nil
}

// alvoRecebidas monta a captura de um cliente (ok=false: não tem como buscar).
func (a *App) alvoRecebidas(ctx context.Context, cli *clientes.Cliente) (distribuicao.Alvo, bool) {
	ac, err := a.banco.AcessoGoverno(ctx, cli.ID)
	if err != nil {
		return distribuicao.Alvo{}, false
	}
	alvo := distribuicao.Alvo{ClienteID: cli.ID, Documento: cli.CNPJ, Ambiente: cli.Ambiente}
	if ac.ProcuracaoNaDistribuicao() {
		if _, err := a.banco.BuscarCertificadoEscritorio(ctx); err != nil {
			return alvo, false
		}
		alvo.Abrir = func(ctx context.Context) (distribuicao.Fonte, error) {
			c, err := a.abrirCertificadoEscritorio(ctx)
			if err != nil {
				return nil, err
			}
			sf, err := a.clienteSefin(c, cli.Ambiente)
			if err != nil {
				return nil, err
			}
			return sf.Distribuicao(cli.CNPJ), nil
		}
		return alvo, true
	}
	if _, err := a.banco.BuscarCertificado(ctx, cli.ID); err != nil {
		return alvo, false
	}
	alvo.Abrir = func(ctx context.Context) (distribuicao.Fonte, error) {
		c, err := a.abrirCertificado(ctx, cli.ID)
		if err != nil {
			return nil, err
		}
		sf, err := a.clienteSefin(c, cli.Ambiente)
		if err != nil {
			return nil, err
		}
		// O titular do certificado é o próprio cliente, mas o ADN exige o
		// cnpjConsulta mesmo assim (desde 03/11/2026).
		return sf.Distribuicao(cli.CNPJ), nil
	}
	return alvo, true
}

// explicarFalhaRecebidas traduz o erro da captura para a tela.
func explicarFalhaRecebidas(err error) string {
	switch {
	case errors.Is(err, distribuicao.ErrSemProcuracao):
		return "o cliente ainda não deu procuração eletrônica ao escritório (e-CAC da Receita Federal, serviço \"NFS-e\")."
	case errors.Is(err, sefin.ErrAcessoNegado):
		return "o governo recusou o certificado. Confira a validade e se é o certificado certo."
	case governoFora(err):
		return "o governo não respondeu; o Notefy tenta de novo sozinho."
	default:
		return err.Error()
	}
}

// ---------- Tela "Notas recebidas" ----------

// FiltroRecebidas como a tela manda.
type FiltroRecebidas struct {
	ClienteID int64  `json:"clienteId"`
	Mes       string `json:"mes"`   // AAAA-MM; "" = todos
	Papel     string `json:"papel"` // "" | prestador | tomador | intermediario
}

// ItemRecebida é uma linha da lista.
type ItemRecebida struct {
	ID          int64  `json:"id"`
	Competencia string `json:"competencia"`
	EmitidaEm   string `json:"emitidaEm"`
	Numero      string `json:"numero"`
	ChaveAcesso string `json:"chaveAcesso"`
	Papel       string `json:"papel"`
	// Outra parte: quem prestou (cliente tomador) ou para quem (cliente prestador).
	OutraParte string `json:"outraParte"`
	Descricao  string `json:"descricao"`
	Valor      string `json:"valor"`
	Situacao   string `json:"situacao"`
	Cor        string `json:"cor"`
	// Aviso: "Emitida fora do Notefy" ou "XML ilegível".
	Aviso string `json:"aviso,omitempty"`
}

// CapturaRecebidas: como está a busca automática do cliente.
type CapturaRecebidas struct {
	Texto string `json:"texto"`
	Cor   string `json:"cor"` // verde | amarelo | vermelho | cinza
	// PodeBuscar: há como buscar (certificado ou procuração).
	PodeBuscar bool `json:"podeBuscar"`
}

// TelaRecebidas traz a lista, os totais e as opções dos filtros.
type TelaRecebidas struct {
	Itens        []ItemRecebida   `json:"itens"`
	Quantidade   int              `json:"quantidade"`
	Totais       []string         `json:"totais"` // "Como tomador: 3 notas · R$ 929,90"
	ForaDoNotefy int              `json:"foraDoNotefy"`
	AvisoFora    string           `json:"avisoFora,omitempty"`
	Meses        []Opcao          `json:"meses"`
	Papeis       []Opcao          `json:"papeis"`
	Captura      CapturaRecebidas `json:"captura"`
	Ambiente     InfoAmbiente     `json:"ambiente"`
}

// NotasRecebidas: as NFS-e em que o cliente aparece (distribuição do ADN).
func (a *App) NotasRecebidas(f FiltroRecebidas) (*TelaRecebidas, error) {
	if err := a.pronto(); err != nil {
		return nil, err
	}
	ctx := a.ctx
	cli, err := a.banco.BuscarCliente(ctx, f.ClienteID)
	if err != nil {
		return nil, err
	}
	lista, err := a.banco.ListarRecebidas(ctx, store.FiltroRecebidas{ClienteID: cli.ID, Ambiente: cli.Ambiente, Mes: f.Mes, Papel: f.Papel})
	if err != nil {
		return nil, err
	}
	t := &TelaRecebidas{Itens: make([]ItemRecebida, 0, len(lista)), Quantidade: len(lista), Ambiente: a.infoAmbiente(cli.Ambiente),
		Papeis: []Opcao{{Valor: "", Rotulo: "Todos os papéis"}, {Valor: string(distribuicao.Tomador), Rotulo: "Cliente tomador (recebidas)"},
			{Valor: string(distribuicao.Prestador), Rotulo: "Cliente prestador (emitidas)"},
			{Valor: string(distribuicao.Intermediario), Rotulo: "Cliente intermediário"}},
		Captura: a.situacaoCaptura(ctx, cli)}
	type soma struct {
		n     int
		valor int64
	}
	somas := map[distribuicao.Papel]*soma{}
	canceladas := 0
	for _, n := range lista {
		it := itemRecebida(n)
		t.Itens = append(t.Itens, it)
		if n.ForaDoNotefy {
			t.ForaDoNotefy++
		}
		if n.Situacao != distribuicao.Valida {
			canceladas++
			continue
		}
		s := somas[n.Papel]
		if s == nil {
			s = &soma{}
			somas[n.Papel] = s
		}
		s.n++
		s.valor += int64(n.Valor)
	}
	for _, p := range []distribuicao.Papel{distribuicao.Tomador, distribuicao.Prestador, distribuicao.Intermediario} {
		if s := somas[p]; s != nil {
			t.Totais = append(t.Totais, fmt.Sprintf("Como %s: %s · %s", strings.ToLower(p.Rotulo()),
				plural(s.n, "nota", "notas"), formato.Reais(s.valor)))
		}
	}
	if canceladas > 0 {
		t.Totais = append(t.Totais, plural(canceladas, "cancelada ou substituída (fora dos totais)", "canceladas ou substituídas (fora dos totais)"))
	}
	if t.ForaDoNotefy > 0 {
		t.AvisoFora = fmt.Sprintf("%s em nome do cliente que não %s no histórico do Notefy (emitida no portal do governo ou em outro sistema). "+
			"Confira se o cliente sabia e se ela entra no honorário.", plural(t.ForaDoNotefy, "nota emitida", "notas emitidas"),
			map[bool]string{true: "está", false: "estão"}[t.ForaDoNotefy == 1])
	}
	meses, err := a.banco.MesesRecebidas(ctx, cli.ID, cli.Ambiente)
	if err != nil {
		return nil, err
	}
	t.Meses = []Opcao{{Valor: "", Rotulo: "Todos os meses"}}
	atual := a.cfg.Agora().In(dps.FusoBrasilia).Format("2006-01")
	if len(meses) == 0 || meses[0] != atual {
		meses = append([]string{atual}, meses...)
	}
	for _, m := range meses {
		t.Meses = append(t.Meses, Opcao{Valor: m, Rotulo: rotuloMes(m)})
	}
	return t, nil
}

func itemRecebida(n store.NotaRecebida) ItemRecebida {
	it := ItemRecebida{ID: n.ID, Competencia: formato.Data(n.Competencia), EmitidaEm: dataHora(n.EmitidaEm),
		Numero: n.Numero, ChaveAcesso: n.ChaveAcesso, Papel: n.Papel.Rotulo(), Descricao: n.Descricao,
		Valor: formato.Reais(int64(n.Valor)), Situacao: n.Situacao.Rotulo(), Cor: "verde"}
	if n.Competencia.IsZero() {
		it.Competencia = "—"
	}
	if it.Numero == "" {
		it.Numero = "—"
	}
	switch n.Papel {
	case distribuicao.Prestador:
		it.OutraParte = tomadorTexto(n.Tomador.Nome, formatarDocumento(n.Tomador.Documento))
	default:
		it.OutraParte = tomadorTexto(n.Prestador.Nome, formatarDocumento(n.Prestador.Documento))
	}
	switch n.Situacao {
	case distribuicao.Cancelada:
		it.Cor = "vermelho"
	case distribuicao.Substituida:
		it.Cor = "cinza"
	}
	switch {
	case n.ErroLeitura != "":
		it.Aviso, it.Cor = "XML ilegível: abra o XML", "amarelo"
	case n.ForaDoNotefy:
		it.Aviso = "Emitida fora do Notefy"
	}
	return it
}

// situacaoCaptura: o texto do status da busca automática.
func (a *App) situacaoCaptura(ctx context.Context, cli *clientes.Cliente) CapturaRecebidas {
	if _, ok := a.alvoRecebidas(ctx, cli); !ok {
		ac, _ := a.banco.AcessoGoverno(ctx, cli.ID)
		if ac.ProcuracaoNaDistribuicao() {
			return CapturaRecebidas{Cor: "vermelho", Texto: "Falta o certificado do escritório (Configurações) para buscar pela procuração."}
		}
		return CapturaRecebidas{Cor: "vermelho", Texto: "Sem como buscar: importe o certificado do cliente ou use a procuração para o escritório (aba Certificado do cadastro)."}
	}
	c := CapturaRecebidas{PodeBuscar: true, Cor: "verde"}
	est, err := a.banco.EstadoCaptura(ctx, cli.ID, cli.Ambiente)
	if err != nil {
		return CapturaRecebidas{Cor: "vermelho", Texto: err.Error(), PodeBuscar: true}
	}
	switch {
	case est.UltimaTentativa.IsZero():
		c.Cor, c.Texto = "cinza", "Ainda não buscou as notas deste cliente: a busca automática começa logo depois de abrir o app."
	case est.Erro != "":
		c.Cor, c.Texto = "amarelo", "A última busca ("+dataHora(est.UltimaTentativa)+") falhou: "+est.Erro
	default:
		c.Texto = "Última busca: " + dataHora(est.UltimaTentativa) + ". O Notefy busca de novo sozinho a cada poucas horas."
	}
	if b := a.bloqueioDeComputador(); b != "" {
		c.Cor, c.Texto = "amarelo", "Busca automática parada: outro computador é o ativo."
	} else if cp := a.captador(); cp != nil {
		if ate := cp.GovernoForaAte(); !ate.IsZero() {
			c.Cor, c.Texto = "amarelo", "Governo fora do ar: a busca volta sozinha às "+ate.In(dps.FusoBrasilia).Format("15:04")+"."
		}
	}
	if a.conexao != nil && !a.conexao.Online() {
		c.Cor, c.Texto = "amarelo", "Sem internet: a busca volta sozinha quando a conexão voltar."
	}
	return c
}

// ResultadoBusca do botão "Buscar agora".
type ResultadoBusca struct {
	Resultado
	Mensagem string `json:"mensagem"`
}

// BuscarNotasRecebidas busca agora as notas do cliente (sem esperar a rodada).
func (a *App) BuscarNotasRecebidas(clienteID int64) ResultadoBusca {
	if err := a.exigir(acesso.Ver); err != nil {
		return ResultadoBusca{Resultado: falha(err)}
	}
	ctx, cancelar := context.WithTimeout(a.ctx, 5*time.Minute)
	defer cancelar()
	cli, err := a.banco.BuscarCliente(ctx, clienteID)
	if err != nil {
		return ResultadoBusca{Resultado: falha(err)}
	}
	if b := a.bloqueioDeComputador(); b != "" {
		return ResultadoBusca{Resultado: falha(errors.New(b))}
	}
	if a.conexao != nil && !a.conexao.Online() {
		return ResultadoBusca{Resultado: falha(errors.New("sem internet: a busca volta sozinha quando a conexão voltar"))}
	}
	alvo, ok := a.alvoRecebidas(ctx, cli)
	if !ok {
		return ResultadoBusca{Resultado: falha(errors.New(a.situacaoCaptura(ctx, cli).Texto))}
	}
	c := a.captador()
	if c == nil {
		return ResultadoBusca{Resultado: falha(errors.New("a busca está desligada (app bloqueado)"))}
	}
	r, err := c.Capturar(ctx, alvo)
	a.conferirRelogio()
	if err != nil {
		return ResultadoBusca{Resultado: falha(errors.New("A busca falhou: " + explicarFalhaRecebidas(err)))}
	}
	msg := "Nenhuma nota nova."
	if r.Novos > 0 {
		msg = plural(r.Novos, "documento novo recebido", "documentos novos recebidos") + "."
	}
	if r.Mais {
		msg += " Ainda há mais no governo: a busca continua sozinha em instantes."
		c.Acordar()
	}
	return ResultadoBusca{Resultado: Resultado{OK: true}, Mensagem: msg}
}

// ---------- Arquivos das notas recebidas ----------

func (a *App) pdfRecebida(clienteID, id int64) ([]byte, string, error) {
	n, x, _, err := a.banco.XMLRecebida(a.ctx, clienteID, id)
	if err != nil {
		return nil, "", err
	}
	situacao := danfse.Valida
	switch n.Situacao {
	case distribuicao.Cancelada:
		situacao = danfse.Cancelada
	case distribuicao.Substituida:
		situacao = danfse.Substituida
	}
	pdf, err := danfse.Gerar(a.ctx, x, danfse.Opcoes{Situacao: situacao})
	if errors.Is(err, danfse.ErrXMLInvalido) {
		return nil, "", errors.New("não deu para montar o DANFSe desta nota a partir do XML recebido: use o XML")
	}
	if err != nil {
		return nil, "", err
	}
	return pdf, "NFSe-" + nomeChave(n.ChaveAcesso, id) + ".pdf", nil
}

func nomeChave(chave string, id int64) string {
	if chave != "" {
		return chave
	}
	return fmt.Sprintf("recebida-%d", id)
}

// VerPDFRecebida devolve o DANFSe da nota recebida para o visualizador do app.
func (a *App) VerPDFRecebida(clienteID, id int64) ArquivoParaVer {
	if err := a.pronto(); err != nil {
		return ArquivoParaVer{Erro: err.Error()}
	}
	pdf, nome, err := a.pdfRecebida(clienteID, id)
	if err != nil {
		return ArquivoParaVer{Erro: err.Error()}
	}
	return ArquivoParaVer{OK: true, Nome: nome, Base64: base64.StdEncoding.EncodeToString(pdf)}
}

// SalvarPDFRecebida gera o DANFSe da nota recebida e abre o "salvar como".
func (a *App) SalvarPDFRecebida(clienteID, id int64) Resultado {
	if err := a.pronto(); err != nil {
		return falha(err)
	}
	pdf, nome, err := a.pdfRecebida(clienteID, id)
	if err != nil {
		return falha(err)
	}
	return a.salvar(nome, pdf)
}

// SalvarXMLRecebida grava o XML da nota recebida (como o governo mandou).
func (a *App) SalvarXMLRecebida(clienteID, id int64) Resultado {
	if err := a.pronto(); err != nil {
		return falha(err)
	}
	n, x, _, err := a.banco.XMLRecebida(a.ctx, clienteID, id)
	if err != nil {
		return falha(err)
	}
	return a.salvar("NFSe-"+nomeChave(n.ChaveAcesso, id)+".xml", x)
}

// ExportarRecebidas salva um ZIP com os XMLs (notas e eventos) e a planilha
// CSV das notas recebidas do filtro (normalmente, o mês).
func (a *App) ExportarRecebidas(f FiltroRecebidas) Resultado {
	if err := a.pronto(); err != nil {
		return falha(err)
	}
	ctx := a.ctx
	cli, err := a.banco.BuscarCliente(ctx, f.ClienteID)
	if err != nil {
		return falha(err)
	}
	lista, err := a.banco.ListarRecebidas(ctx, store.FiltroRecebidas{ClienteID: cli.ID, Ambiente: cli.Ambiente, Mes: f.Mes, Papel: f.Papel})
	if err != nil {
		return falha(err)
	}
	if len(lista) == 0 {
		return falha(errors.New("nenhuma nota recebida neste filtro"))
	}
	arquivos := map[string][]byte{}
	linhas := make([]documentos.LinhaRecebida, 0, len(lista))
	for _, n := range lista {
		_, x, eventos, err := a.banco.XMLRecebida(ctx, cli.ID, n.ID)
		if err != nil {
			return falha(err)
		}
		arquivos["xml/NFSe-"+nomeChave(n.ChaveAcesso, n.ID)+".xml"] = x
		for nome, ev := range eventos {
			arquivos["xml/"+nome] = ev
		}
		linhas = append(linhas, documentos.LinhaRecebida{Competencia: n.Competencia, EmitidaEm: n.EmitidaEm, Numero: n.Numero,
			ChaveAcesso: n.ChaveAcesso, Papel: n.Papel.Rotulo(), PrestadorNome: n.Prestador.Nome,
			PrestadorDoc: formatarDocumento(n.Prestador.Documento), TomadorNome: n.Tomador.Nome,
			TomadorDoc: formatarDocumento(n.Tomador.Documento), IntermediarioDoc: formatarDocumento(n.Intermediario.Documento),
			Descricao: n.Descricao, Valor: n.Valor, Situacao: n.Situacao.Rotulo(), ForaDoNotefy: n.ForaDoNotefy,
			SomaNoTotal: n.Situacao == distribuicao.Valida, NSU: n.NSU})
	}
	arquivos["notas-recebidas.csv"] = documentos.PlanilhaRecebidasCSV(linhas)
	z, err := documentos.ZIP(arquivos)
	if err != nil {
		return falha(err)
	}
	return a.salvar(nomeExportacao("recebidas-"+cli.CNPJ, f.Mes, ".zip"), z)
}
