package aplicacao

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"github.com/leandrodaf/nfse-emissor/internal/acesso"
	"os/user"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/ambiente"
	"github.com/leandrodaf/nfse-emissor/internal/cert"
	"github.com/leandrodaf/nfse-emissor/internal/clientes"
	"github.com/leandrodaf/nfse-emissor/internal/documentos"
	"github.com/leandrodaf/nfse-emissor/internal/dps"
	"github.com/leandrodaf/nfse-emissor/internal/fila"
	"github.com/leandrodaf/nfse-emissor/internal/formato"
	"github.com/leandrodaf/nfse-emissor/internal/importacao"
	"github.com/leandrodaf/nfse-emissor/internal/notas"
	"github.com/leandrodaf/nfse-emissor/internal/revisao"
	"github.com/leandrodaf/nfse-emissor/internal/sefin"
	"github.com/leandrodaf/nfse-emissor/internal/store"
)

// EventoFila é o nome do evento que a tela escuta para atualizar em tempo real.
const EventoFila = "fila:nota"

// ---------- Fila: liga e desliga junto com o cofre ----------

func (a *App) iniciarFila() {
	a.filaMu.Lock()
	defer a.filaMu.Unlock()
	if a.fila != nil || a.banco == nil {
		return
	}
	// Depois de restaurar um backup a fila espera a numeração ser conferida
	// (o guardião liga a fila quando terminar).
	if a.reconciliacaoPendente(a.ctx) != "" {
		return
	}
	a.fila = fila.Nova(fila.Config{
		MaxClientes:      a.enviosSimultaneos(a.ctx),
		Bloqueio:         a.bloqueioDeComputador,
		Banco:            a.banco,
		Certificado:      a.certificadoParaGoverno,
		QualCertificado:  a.qualCertificado,
		Sefin:            a.clienteSefin,
		VersaoAplicativo: "nfse-emissor " + a.cfg.Versao,
		Agora:            a.cfg.Agora,
		Notificar: func(e fila.Evento) {
			if a.cfg.Eventos != nil {
				a.cfg.Eventos(EventoFila, e)
			}
			// Nota mudou: um lote pode ter terminado e o resumo fica pronto.
			a.avisarResumos()
			a.conferirRelogio()
			if e.Estado == string(notas.Emitida) {
				a.pedirBackup() // backup depois do lote (spec)
			}
		},
		Esperas:          a.cfg.EsperasFila,
		IntervaloIncerta: a.cfg.IntervaloIncerta,
		Ocioso:           a.cfg.OciosoFila,
		Conexao:          a.conexaoOuNil(),
	})
	if err := a.fila.Iniciar(a.ctx); err != nil {
		a.fila = nil
	}
}

func (a *App) pararFila() {
	a.filaMu.Lock()
	f := a.fila
	a.fila = nil
	a.filaMu.Unlock()
	if f != nil {
		f.Parar()
	}
}

func (a *App) acordarFila() {
	a.filaMu.Lock()
	defer a.filaMu.Unlock()
	if a.fila != nil {
		a.fila.Acordar()
	}
}

func (a *App) clienteSefin(c *cert.Certificado, amb ambiente.Ambiente) (*sefin.Cliente, error) {
	op := a.cfg.OpcoesSefin(amb)
	op.UserAgent = "nfse-emissor/" + a.cfg.Versao
	sf, err := sefin.Novo(c.TLS(), op)
	return a.relogio.usar(sf), err
}

// SituacaoFila para o rodapé/cabeçalho.
type SituacaoFila struct {
	Ligada      bool   `json:"ligada"`
	Pausada     bool   `json:"pausada"`
	EmAndamento int    `json:"emAndamento"`
	NaFila      int    `json:"naFila"`
	Atencao     int    `json:"atencao"`
	Texto       string `json:"texto"`
	// GovernoFora: o governo não atende; a fila espera e volta sozinha.
	GovernoFora bool `json:"governoFora"`
}

// SituacaoDaFila resume a fila de todos os clientes.
func (a *App) SituacaoDaFila() (SituacaoFila, error) {
	if err := a.pronto(); err != nil {
		return SituacaoFila{}, err
	}
	var s SituacaoFila
	var voltaGoverno time.Time
	a.filaMu.Lock()
	if a.fila != nil {
		f := a.fila.Situacao()
		s.Ligada, s.Pausada, s.EmAndamento = true, f.Pausada, f.EmAndamento
		s.GovernoFora = !f.GovernoForaAte.IsZero()
		voltaGoverno = f.GovernoForaAte
	}
	a.filaMu.Unlock()
	lista, err := a.banco.ListarNotas(a.ctx, store.FiltroNotas{Estados: []notas.Estado{notas.NaFila, notas.Atencao}})
	if err != nil {
		return s, err
	}
	for _, n := range lista {
		if n.Estado == notas.NaFila {
			s.NaFila++
		} else {
			s.Atencao++
		}
	}
	switch {
	case !s.Ligada:
		s.Texto = "Fila desligada"
	case s.Pausada:
		s.Texto = fmt.Sprintf("Fila pausada (%d na fila)", s.NaFila)
	case s.GovernoFora:
		s.Texto = fmt.Sprintf("Governo fora do ar: %d na fila esperando; volta sozinha às %s", s.NaFila,
			voltaGoverno.In(dps.FusoBrasilia).Format("15:04"))
	case s.NaFila > 0:
		s.Texto = fmt.Sprintf("Enviando: %d na fila", s.NaFila)
	default:
		s.Texto = "Fila vazia"
	}
	if s.Atencao > 0 {
		s.Texto += " · " + plural(s.Atencao, "precisa", "precisam") + " de atenção"
	}
	return s, nil
}

// PausarFila pausa os envios (o que está saindo termina).
func (a *App) PausarFila() Resultado {
	if err := a.exigir(acesso.Emitir); err != nil {
		return falha(err)
	}
	return a.comFila(func(f *fila.Fila) error { return f.Pausar(a.ctx) })
}

// RetomarFila retoma os envios.
func (a *App) RetomarFila() Resultado {
	if err := a.exigir(acesso.Emitir); err != nil {
		return falha(err)
	}
	return a.comFila(func(f *fila.Fila) error { return f.Retomar(a.ctx) })
}

// TentarAgora antecipa as notas que esperam nova tentativa (clienteID 0 =
// todos os clientes). Devolve quantas foram antecipadas.
func (a *App) TentarAgora(clienteID int64) ResultadoTentarAgora {
	if err := a.exigir(acesso.Emitir); err != nil {
		return ResultadoTentarAgora{Erro: err.Error()}
	}
	var n int
	r := a.comFila(func(f *fila.Fila) error {
		var err error
		n, err = f.TentarAgora(a.ctx, clienteID)
		return err
	})
	if !r.OK {
		return ResultadoTentarAgora{Erro: r.Erro}
	}
	_ = a.auditar(a.ctx, a.nomeDeQuem(), fmt.Sprintf("Nova tentativa pedida agora (%d nota(s))", n), clienteID, 0, "")
	return ResultadoTentarAgora{OK: true, Antecipadas: n}
}

// ResultadoTentarAgora do botão "Tentar agora".
type ResultadoTentarAgora struct {
	OK          bool   `json:"ok"`
	Erro        string `json:"erro,omitempty"`
	Antecipadas int    `json:"antecipadas"`
}

func (a *App) comFila(fn func(*fila.Fila) error) Resultado {
	if err := a.pronto(); err != nil {
		return falha(err)
	}
	a.filaMu.Lock()
	f := a.fila
	a.filaMu.Unlock()
	if f == nil {
		return falha(errors.New("a fila está desligada"))
	}
	if err := fn(f); err != nil {
		return falha(err)
	}
	return Resultado{OK: true}
}

// ---------- Tela 2: Lançar notas ----------

// NotaLinha é uma nota como a tela mostra e edita (texto).
type NotaLinha struct {
	ID           int64  `json:"id"`
	DataServico  string `json:"dataServico"`
	Valor        string `json:"valor"`
	ServicoID    string `json:"servicoId"` // "0" = padrão
	Descricao    string `json:"descricao"`
	TomadorDoc   string `json:"tomadorDoc"`
	TomadorNome  string `json:"tomadorNome"`
	TomadorEmail string `json:"tomadorEmail"`
	// ProfissionalCNPJ: salão-parceiro, o profissional da nota (vazio = nenhum).
	ProfissionalCNPJ string `json:"profissionalCnpj"`
	// Só para exibir:
	Cotas         string `json:"cotas"` // "salão R$ 34,00 · profissional R$ 51,00"
	ValorExibicao string `json:"valorExibicao"`
	Servico       string `json:"servico"`
	Origem        string `json:"origem"`
	Mensagem      string `json:"mensagem"`
	Numerada      bool   `json:"numerada"`
	// Recorrente: gerada de um modelo recorrente ("recorrente: Aluguel"); vazio = lançada à mão.
	Recorrente string `json:"recorrente"`
	// Substitui: a nota é substituta de outra ("Substitui a nota nº 41: quando
	// for emitida, a anterior é cancelada pelo governo"); vazio = nota comum.
	Substitui string `json:"substitui"`
}

// TelaLancamento traz o que a tela de lançamento precisa.
type TelaLancamento struct {
	ClienteID   int64        `json:"clienteId"`
	RazaoSocial string       `json:"razaoSocial"`
	CNPJ        string       `json:"cnpj"`
	Pronto      bool         `json:"pronto"`
	Pendencias  []string     `json:"pendencias"`
	Servicos    []Opcao      `json:"servicos"`
	Rascunhos   []NotaLinha  `json:"rascunhos"`
	Total       string       `json:"total"`
	NovaLinha   NotaLinha    `json:"novaLinha"`
	Ambiente    InfoAmbiente `json:"ambiente"`
	// Faixa do honorário no mês ("28 de 30 notas na faixa 1"); vazio sem plano.
	Faixa string `json:"faixa"`
	// Competencias que ela escolhe no topo (mês atual e os dois anteriores):
	// a escolhida define a data das linhas novas e da colagem.
	Competencias []OpcaoCompetencia `json:"competencias"`
	// Profissionais do salão-parceiro (vazio se o cliente não é salão-parceiro).
	Profissionais []Opcao `json:"profissionais"`
}

// OpcaoCompetencia: um mês para lançar e a data que as linhas novas recebem
// (hoje, no mês atual; o último dia, nos meses passados).
type OpcaoCompetencia struct {
	Valor      string `json:"valor"` // AAAA-MM
	Rotulo     string `json:"rotulo"`
	DataPadrao string `json:"dataPadrao"` // dd/mm/aaaa
	// Recorrentes: texto do botão "Gerar recorrentes de <mês>" (vazio = nenhum modelo no mês).
	Recorrentes string `json:"recorrentes"`
}

// competencias: o mês atual e os dois anteriores.
func (a *App) competencias() []OpcaoCompetencia {
	agora := a.cfg.Agora().In(dps.FusoBrasilia)
	inicio := time.Date(agora.Year(), agora.Month(), 1, 0, 0, 0, 0, dps.FusoBrasilia)
	l := make([]OpcaoCompetencia, 0, 3)
	for i := range 3 {
		mes := inicio.AddDate(0, -i, 0)
		data := agora
		if i > 0 {
			data = mes.AddDate(0, 1, -1) // último dia do mês
		}
		l = append(l, OpcaoCompetencia{Valor: mes.Format("2006-01"), Rotulo: primeiraMaiuscula(rotuloMes(mes.Format("2006-01"))),
			DataPadrao: formato.Data(data)})
	}
	return l
}

// Lancamento devolve os rascunhos do cliente.
func (a *App) Lancamento(clienteID int64) (*TelaLancamento, error) {
	if err := a.pronto(); err != nil {
		return nil, err
	}
	ctx := a.ctx
	cli, servicos, certInfo, err := a.dadosCliente(ctx, clienteID)
	if err != nil {
		return nil, err
	}
	rascunhos, err := a.banco.ListarNotas(ctx, store.FiltroNotas{ClienteID: clienteID, Estados: []notas.Estado{notas.Rascunho}})
	if err != nil {
		return nil, err
	}
	pend := clientes.Pendencias(*cli, servicos, certInfo, a.cfg.Agora())
	t := &TelaLancamento{
		ClienteID: cli.ID, RazaoSocial: cli.RazaoSocial, CNPJ: formato.CNPJ(cli.CNPJ),
		Pronto: len(pend) == 0, Pendencias: orVazio(pend), Servicos: opcoesServico(servicos),
		Rascunhos: make([]NotaLinha, 0, len(rascunhos)), NovaLinha: a.linhaNova(),
		Ambiente: a.infoAmbiente(cli.Ambiente), Faixa: a.contadorFaixa(clienteID), Competencias: a.competencias(),
	}
	a.rotuloRecorrentes(ctx, clienteID, t.Competencias)
	t.Profissionais = []Opcao{}
	if cli.SalaoParceiro {
		if profs, err := a.banco.Profissionais(ctx, clienteID); err == nil {
			for _, p := range profs {
				t.Profissionais = append(t.Profissionais, Opcao{Valor: formato.CNPJ(p.CNPJ), Rotulo: fmt.Sprintf("%s (%s%%)", p.Nome, formato.Decimal(int64(p.Cota)))})
			}
		}
	}
	var total int64
	for _, n := range rascunhos {
		l := paraLinha(n, servicos)
		l.Substitui = a.textoSubstitui(ctx, n.Nota)
		t.Rascunhos = append(t.Rascunhos, l)
		total += int64(n.Valor)
	}
	t.Total = fmt.Sprintf("%s · %s", plural(len(rascunhos), "nota", "notas"), formato.Reais(total))
	return t, nil
}

func (a *App) linhaNova() NotaLinha {
	return NotaLinha{DataServico: formato.Data(a.cfg.Agora()), ServicoID: "0"}
}

// SalvarNota grava um rascunho (nova linha ou edição).
func (a *App) SalvarNota(clienteID int64, l NotaLinha) ResultadoSalvar {
	if err := a.exigir(acesso.Lancar); err != nil {
		return ResultadoSalvar{Resultado: falha(err)}
	}
	if err := a.pronto(); err != nil {
		return ResultadoSalvar{Resultado: falha(err)}
	}
	n, erros := daLinha(l, a.cfg.Agora())
	n.ClienteID = clienteID
	if e := n.Normalizar(a.cfg.Agora()); e != nil {
		for k, v := range e {
			if _, ja := erros[k]; !ja {
				erros[k] = v
			}
		}
	}
	if len(erros) > 0 {
		return ResultadoSalvar{Resultado: errosCampo(erros)}
	}
	if err := a.banco.SalvarNota(a.ctx, n); err != nil {
		return ResultadoSalvar{Resultado: falha(err)}
	}
	return ResultadoSalvar{Resultado: Resultado{OK: true}, ID: n.ID}
}

// RemoverNota apaga um rascunho ainda sem número.
func (a *App) RemoverNota(clienteID, notaID int64) Resultado {
	if err := a.exigir(acesso.Lancar); err != nil {
		return falha(err)
	}
	if err := a.pronto(); err != nil {
		return falha(err)
	}
	if err := a.banco.RemoverNota(a.ctx, clienteID, notaID); err != nil {
		return falha(err)
	}
	return Resultado{OK: true}
}

// ResultadoImportacao da colagem ou do CSV.
type ResultadoImportacao struct {
	OK         bool     `json:"ok"`
	Importadas int      `json:"importadas"`
	Erros      []string `json:"erros"`
	Erro       string   `json:"erro,omitempty"`
	// PorCliente: quando o arquivo tinha vários clientes, quanto foi para cada um.
	PorCliente []string `json:"porCliente,omitempty"`
}

// ColarDoExcel cria rascunhos a partir de um trecho copiado do Excel.
// dataPadrao (dd/mm/aaaa) vale para linhas sem data.
func (a *App) ColarDoExcel(clienteID int64, texto, dataPadrao string) ResultadoImportacao {
	if err := a.exigir(acesso.Lancar); err != nil {
		return ResultadoImportacao{Erro: err.Error()}
	}
	if err := a.pronto(); err != nil {
		return ResultadoImportacao{Erro: err.Error()}
	}
	padrao, err := time.ParseInLocation("02/01/2006", strings.TrimSpace(dataPadrao), dps.FusoBrasilia)
	if err != nil {
		padrao = a.cfg.Agora()
	}
	r, err := importacao.LerColagem(texto, padrao, a.cfg.Agora())
	if err != nil {
		return ResultadoImportacao{Erro: err.Error()}
	}
	lista, erros, err := a.resolverLinhas(a.ctx, clienteID, r, notas.OrigemColagem)
	if err != nil {
		return ResultadoImportacao{Erro: err.Error()}
	}
	if len(erros) > 0 {
		return ResultadoImportacao{Erros: erros}
	}
	for i := range lista {
		if err := a.banco.SalvarNota(a.ctx, &lista[i]); err != nil {
			return ResultadoImportacao{Erro: err.Error(), Importadas: i}
		}
	}
	return ResultadoImportacao{OK: true, Importadas: len(lista), Erros: []string{}}
}

// PreviaImportacao mostra as primeiras linhas já interpretadas, antes de gravar.
type PreviaImportacao struct {
	OK          bool        `json:"ok"`
	Erro        string      `json:"erro,omitempty"`
	Primeiras   []NotaLinha `json:"primeiras"`
	TotalLinhas int         `json:"totalLinhas"`
	Total       string      `json:"total"`
	// Erros por linha: com qualquer erro, nada é importado.
	Erros   []string `json:"erros"`
	Duvidas int      `json:"duvidas"`
	// PorCliente: arquivo com vários clientes, separado ("Salão X: 3 notas · R$ 255,00").
	PorCliente []string `json:"porCliente"`
}

// PreverImportacao lê o CSV sem gravar e mostra as 3 primeiras linhas interpretadas.
func (a *App) PreverImportacao(clienteID int64, arquivoBase64 string) PreviaImportacao {
	if err := a.exigir(acesso.Lancar); err != nil {
		return PreviaImportacao{Erro: err.Error()}
	}
	if err := a.pronto(); err != nil {
		return PreviaImportacao{Erro: err.Error()}
	}
	dados, r, err := a.lerCSV(arquivoBase64)
	_ = dados
	if err != nil {
		return PreviaImportacao{Erro: err.Error()}
	}
	lista, erros, err := a.resolverLinhas(a.ctx, clienteID, r, notas.OrigemCSV)
	if err != nil {
		return PreviaImportacao{Erro: err.Error()}
	}
	_, servicos, _, _ := a.dadosCliente(a.ctx, clienteID)
	p := PreviaImportacao{OK: len(erros) == 0, TotalLinhas: len(r.Linhas), Erros: orVazio(erros), Primeiras: []NotaLinha{}}
	var total int64
	for i, n := range lista {
		total += int64(n.Valor)
		p.Duvidas += len(n.AlertasImportacao)
		if i < 3 {
			p.Primeiras = append(p.Primeiras, paraLinha(store.NotaComDPS{Nota: n}, servicos))
		}
	}
	p.Total = fmt.Sprintf("%s · %s", plural(len(lista), "nota", "notas"), formato.Reais(total))
	p.PorCliente, _ = a.resumoPorCliente(a.ctx, lista)
	return p
}

// ConfirmarImportacao grava as notas do CSV. O mesmo arquivo não entra duas vezes.
func (a *App) ConfirmarImportacao(clienteID int64, nomeArquivo, arquivoBase64 string) ResultadoImportacao {
	if err := a.exigir(acesso.Lancar); err != nil {
		return ResultadoImportacao{Erro: err.Error()}
	}
	if err := a.pronto(); err != nil {
		return ResultadoImportacao{Erro: err.Error()}
	}
	_, r, err := a.lerCSV(arquivoBase64)
	if err != nil {
		return ResultadoImportacao{Erro: err.Error()}
	}
	lista, erros, err := a.resolverLinhas(a.ctx, clienteID, r, notas.OrigemCSV)
	if err != nil {
		return ResultadoImportacao{Erro: err.Error()}
	}
	if len(erros) > 0 {
		return ResultadoImportacao{Erros: erros}
	}
	porCliente, quantos := a.resumoPorCliente(a.ctx, lista)
	imp := store.Importacao{ClienteID: clienteID, Hash: r.Hash, NomeArquivo: nomeArquivo}
	if quantos > 1 {
		imp.ClienteID = 0 // arquivo com vários clientes
	}
	if _, err := a.banco.ImportarNotas(a.ctx, imp, lista); err != nil {
		return ResultadoImportacao{Erro: err.Error()}
	}
	return ResultadoImportacao{OK: true, Importadas: len(lista), Erros: []string{}, PorCliente: porCliente}
}

// ModeloCSV abre o "salvar como" para guardar o modelo de CSV.
func (a *App) ModeloCSV() Resultado {
	if a.cfg.SalvarArquivo == nil {
		return falha(errors.New("salvar arquivo não está disponível aqui"))
	}
	caminho, err := a.cfg.SalvarArquivo("modelo-notas.csv", importacao.Modelo())
	if err != nil {
		return falha(err)
	}
	if caminho == "" {
		return Resultado{}
	}
	return Resultado{OK: true}
}

func (a *App) lerCSV(arquivoBase64 string) ([]byte, *importacao.Resultado, error) {
	if _, depois, ok := strings.Cut(arquivoBase64, ";base64,"); ok {
		arquivoBase64 = depois
	}
	if len(arquivoBase64) > 20<<20 {
		return nil, nil, errors.New("arquivo grande demais (máximo 15 MB)")
	}
	dados, err := base64.StdEncoding.DecodeString(strings.TrimSpace(arquivoBase64))
	if err != nil {
		return nil, nil, errors.New("não foi possível ler o arquivo")
	}
	r, err := importacao.LerCSV(dados, a.cfg.Agora())
	return dados, r, err
}

// resolverLinhas liga cada linha ao cliente e ao serviço. Erros de qualquer
// linha impedem a importação inteira (o arquivo é corrigido e importado de novo).
//
// Um CSV, vários clientes (spec): com a coluna cnpj_prestador, cada linha vai
// para o cliente daquele CNPJ; linha sem o CNPJ fica com o cliente aberto na
// tela; CNPJ que não é de nenhum cliente cadastrado é erro.
func (a *App) resolverLinhas(ctx context.Context, clienteID int64, r *importacao.Resultado, origem string) ([]notas.Nota, []string, error) {
	cli, err := a.banco.BuscarCliente(ctx, clienteID)
	if err != nil {
		return nil, nil, err
	}
	porCNPJ := map[string]*clientes.Cliente{cli.CNPJ: cli}
	if r.VariosClientes {
		todos, err := a.banco.ListarClientes(ctx)
		if err != nil {
			return nil, nil, err
		}
		for i := range todos {
			porCNPJ[todos[i].CNPJ] = &todos[i]
		}
	}
	servicosDe := map[int64][]clientes.Servico{}
	var (
		lista []notas.Nota
		erros []string
	)
	for _, l := range r.Linhas {
		msgs := append([]string(nil), l.Erros...)
		dono := cli
		if l.CNPJPrestador != "" {
			if c, ok := porCNPJ[l.CNPJPrestador]; ok {
				dono = c
			} else {
				msgs = append(msgs, fmt.Sprintf("o CNPJ do prestador (%s) não é de nenhum cliente cadastrado", formato.CNPJ(l.CNPJPrestador)))
			}
		}
		servicos, ok := servicosDe[dono.ID]
		if !ok {
			if servicos, err = a.banco.ListarServicos(ctx, dono.ID); err != nil {
				return nil, nil, err
			}
			servicosDe[dono.ID] = servicos
		}
		n := l.Nota
		n.ClienteID, n.Origem, n.Linha = dono.ID, origem, l.Numero
		if l.Servico != "" {
			idx := slices.IndexFunc(servicos, func(s clientes.Servico) bool { return strings.EqualFold(s.Apelido, l.Servico) })
			if idx < 0 {
				msgs = append(msgs, fmt.Sprintf("serviço '%s' não está cadastrado em %s", l.Servico, dono.RazaoSocial))
			} else {
				n.ServicoID = servicos[idx].ID
			}
		}
		if len(msgs) > 0 {
			erros = append(erros, fmt.Sprintf("Linha %d: %s", l.Numero, strings.Join(msgs, "; ")))
			continue
		}
		lista = append(lista, n)
	}
	return lista, erros, nil
}

// resumoPorCliente: "Salão da Ana: 3 notas · R$ 255,00", na ordem em que os
// clientes aparecem no arquivo (só quando há mais de um cliente).
func (a *App) resumoPorCliente(ctx context.Context, lista []notas.Nota) ([]string, int) {
	var ordem []int64
	qtd, soma := map[int64]int{}, map[int64]int64{}
	for _, n := range lista {
		if qtd[n.ClienteID] == 0 {
			ordem = append(ordem, n.ClienteID)
		}
		qtd[n.ClienteID]++
		soma[n.ClienteID] += int64(n.Valor)
	}
	if len(ordem) < 2 {
		return []string{}, len(ordem)
	}
	out := make([]string, 0, len(ordem))
	for _, id := range ordem {
		nome := fmt.Sprint(id)
		if c, err := a.banco.BuscarCliente(ctx, id); err == nil {
			nome = c.RazaoSocial
		}
		out = append(out, fmt.Sprintf("%s: %s · %s", nome, plural(qtd[id], "nota", "notas"), formato.Reais(soma[id])))
	}
	return out, len(ordem)
}

// ---------- Tela 3: Revisão ----------

// Pergunta da revisão para a tela.
type PerguntaRevisao struct {
	Chave      string `json:"chave"`
	Texto      string `json:"texto"`
	Respondida bool   `json:"respondida"`
}

// ItemRevisao é uma linha da revisão.
type ItemRevisao struct {
	Nota      NotaLinha         `json:"nota"`
	Situacao  string            `json:"situacao"` // pronta | pendente | bloqueada
	Cor       string            `json:"cor"`      // verde | amarelo | vermelho
	Bloqueios []string          `json:"bloqueios"`
	Perguntas []PerguntaRevisao `json:"perguntas"`
	Avisos    []string          `json:"avisos"`
}

// TelaRevisao é o lote em revisão.
type TelaRevisao struct {
	ClienteID    int64         `json:"clienteId"`
	RazaoSocial  string        `json:"razaoSocial"`
	Ambiente     InfoAmbiente  `json:"ambiente"`
	Itens        []ItemRevisao `json:"itens"`
	Quantidade   int           `json:"quantidade"`
	Total        string        `json:"total"`
	Prontas      int           `json:"prontas"`
	Pendentes    int           `json:"pendentes"`
	Bloqueadas   int           `json:"bloqueadas"`
	TotalProntas string        `json:"totalProntas"`
	// ExigeDigitar: em produção, a confirmação pede para digitar a quantidade.
	ExigeDigitar bool `json:"exigeDigitar"`
	// Confirmacao é o texto da pergunta final ("Emitir 30 notas de ... ?").
	Confirmacao string `json:"confirmacao"`
	// AcumuladoAno: faturado no ano antes deste lote e quanto do limite isso é.
	AcumuladoAno string `json:"acumuladoAno"`
	// Competencia das notas do lote ("Competência: novembro de 2026").
	Competencia string `json:"competencia"`
}

// Revisao confere todos os rascunhos do cliente.
func (a *App) Revisao(clienteID int64) (*TelaRevisao, error) {
	if err := a.pronto(); err != nil {
		return nil, err
	}
	itens, cli, err := a.revisar(a.ctx, clienteID)
	if err != nil {
		return nil, err
	}
	t := &TelaRevisao{ClienteID: clienteID, RazaoSocial: cli.RazaoSocial, Ambiente: a.infoAmbiente(cli.Ambiente),
		Itens: make([]ItemRevisao, 0, len(itens)), ExigeDigitar: cli.Ambiente == ambiente.Producao}
	ano := a.cfg.Agora().In(dps.FusoBrasilia).Year()
	if faturado, err := a.banco.FaturadoNoAno(a.ctx, clienteID, ano, cli.Ambiente); err == nil {
		t.AcumuladoAno = fmt.Sprintf("Faturado em %d: %s (%d%% do limite anual de %s)", ano, formato.Reais(int64(faturado)),
			int64(faturado)*100/int64(cli.Limite()), formato.Reais(int64(cli.Limite())))
	}
	var total, totalProntas int64
	for _, it := range itens {
		t.Itens = append(t.Itens, it.tela)
		total += int64(it.nota.Valor)
		switch it.situacao {
		case revisao.Pronta:
			t.Prontas++
			totalProntas += int64(it.nota.Valor)
		case revisao.Pendente:
			t.Pendentes++
		default:
			t.Bloqueadas++
		}
	}
	t.Competencia = competenciaDoLote(itens)
	t.Quantidade = len(itens)
	t.Total = formato.Reais(total)
	t.TotalProntas = formato.Reais(totalProntas)
	t.Confirmacao = fmt.Sprintf("Emitir %s de %s, total %s, em %s?", plural(t.Prontas, "nota", "notas"), cli.RazaoSocial,
		t.TotalProntas, a.infoAmbiente(cli.Ambiente).Rotulo)
	return t, nil
}

type itemInterno struct {
	nota      notas.Nota
	situacao  revisao.Situacao
	perguntas map[string]string
	tela      ItemRevisao
}

func (a *App) revisar(ctx context.Context, clienteID int64) ([]itemInterno, *clientes.Cliente, error) {
	cli, servicos, certInfo, err := a.dadosCliente(ctx, clienteID)
	if err != nil {
		return nil, nil, err
	}
	agora := a.cfg.Agora()
	rascunhos, err := a.banco.ListarNotas(ctx, store.FiltroNotas{ClienteID: clienteID, Estados: []notas.Estado{notas.Rascunho}})
	if err != nil {
		return nil, nil, err
	}
	inicio := notas.Competencia(agora).AddDate(0, -revisao.MesesHistorico, 0)
	hist, err := a.banco.HistoricoCliente(ctx, clienteID, inicio, revisao.MesesHistorico)
	if err != nil {
		return nil, nil, err
	}
	respondidas, err := a.banco.Confirmadas(ctx, clienteID)
	if err != nil {
		return nil, nil, err
	}
	lote := make([]notas.Nota, 0, len(rascunhos))
	for _, r := range rascunhos {
		lote = append(lote, r.Nota)
	}
	emProducao := 0
	if cli.Ambiente == ambiente.Producao {
		_, emitidas, err := a.banco.NotasPorAmbiente(ctx, clienteID)
		if err != nil {
			return nil, nil, err
		}
		andamento, err := a.banco.NotasEmAndamento(ctx, clienteID)
		if err != nil {
			return nil, nil, err
		}
		emProducao = emitidas + andamento
	}
	faturado, err := a.banco.FaturadoNoAno(ctx, clienteID, agora.In(dps.FusoBrasilia).Year(), cli.Ambiente)
	if err != nil {
		return nil, nil, err
	}
	profs, err := a.banco.Profissionais(ctx, clienteID)
	if err != nil {
		return nil, nil, err
	}
	substituidas, err := a.substituidas(ctx, rascunhos)
	if err != nil {
		return nil, nil, err
	}
	rc := revisao.Contexto{
		Substituidas:  substituidas,
		Profissionais: profs,
		Cliente:       *cli, Servicos: servicos, Certificado: certInfo, Agora: agora,
		MediaValor: hist.MediaValor, QtdHistorico: hist.QtdNotas, MediaPorMes: hist.MediaPorMes,
		NomePorDocumento: hist.NomePorDocumento, Existentes: hist.Existentes, Lote: lote,
		NotasEmProducao: emProducao, FaturadoNoAno: faturado,
	}
	recorrentes := a.recorrentesDasNotas(ctx, clienteID)
	var itens []itemInterno
	for _, r := range rascunhos {
		v := revisao.Verificar(r.Nota, rc)
		situacao := revisao.SituacaoDe(v, respondidas[r.ID])
		it := itemInterno{nota: r.Nota, situacao: situacao, perguntas: map[string]string{}}
		it.tela = ItemRevisao{Nota: paraLinha(r, servicos), Situacao: string(situacao), Cor: corDe(situacao),
			Bloqueios: []string{}, Perguntas: []PerguntaRevisao{}, Avisos: []string{}}
		it.tela.Nota.Recorrente = recorrentes[r.ID]
		if o, ok := substituidas[r.SubstituiNotaID]; ok && r.SubstituiNotaID != 0 {
			it.tela.Nota.Substitui = fmt.Sprintf("Substitui a nota nº %d", o.Numero)
		}
		if p := revisao.ProfissionalDaNota(r.Nota, profs); p != nil && cli.SalaoParceiro {
			prof, sal := clientes.DividirCotas(r.Valor, p.Cota)
			it.tela.Nota.Cotas = fmt.Sprintf("salão %s · %s %s", formato.Reais(int64(sal)), p.Nome, formato.Reais(int64(prof)))
		}
		for _, x := range v {
			switch x.Nivel {
			case revisao.Bloqueia:
				it.tela.Bloqueios = append(it.tela.Bloqueios, x.Mensagem)
			case revisao.Pergunta:
				it.perguntas[x.Chave] = x.Mensagem
				it.tela.Perguntas = append(it.tela.Perguntas, PerguntaRevisao{Chave: x.Chave, Texto: x.Mensagem,
					Respondida: respondidas[r.ID][x.Chave]})
			case revisao.Avisa:
				it.tela.Avisos = append(it.tela.Avisos, x.Mensagem)
			}
		}
		itens = append(itens, it)
	}
	return itens, cli, nil
}

// ResponderPergunta grava "sim, está certo" para uma pergunta da nota.
func (a *App) ResponderPergunta(clienteID, notaID int64, chave string) Resultado {
	if err := a.exigir(acesso.Lancar); err != nil {
		return falha(err)
	}
	if err := a.pronto(); err != nil {
		return falha(err)
	}
	itens, _, err := a.revisar(a.ctx, clienteID)
	if err != nil {
		return falha(err)
	}
	for _, it := range itens {
		if it.nota.ID != notaID {
			continue
		}
		texto, ok := it.perguntas[chave]
		if !ok {
			return falha(errors.New("essa pergunta não vale mais para esta nota (os dados mudaram)"))
		}
		if err := a.banco.Confirmar(a.ctx, notaID, chave, texto, a.nomeDeQuem()); err != nil {
			return falha(err)
		}
		return Resultado{OK: true}
	}
	return falha(errors.New("nota não está em revisão"))
}

// ResultadoEmissao do botão "Emitir".
type ResultadoEmissao struct {
	OK           bool   `json:"ok"`
	Enfileiradas int    `json:"enfileiradas"`
	Erro         string `json:"erro,omitempty"`
}

// Emitir manda para a fila as notas prontas do cliente. Confere tudo de novo
// aqui (a tela pode estar desatualizada). Em produção, quantidadeDigitada
// tem de ser igual ao número de notas prontas.
func (a *App) Emitir(clienteID int64, quantidadeDigitada int) ResultadoEmissao {
	if err := a.exigir(acesso.Emitir); err != nil {
		return ResultadoEmissao{Erro: err.Error()}
	}
	if err := a.pronto(); err != nil {
		return ResultadoEmissao{Erro: err.Error()}
	}
	if aviso := a.reconciliacaoPendente(a.ctx); aviso != "" {
		return ResultadoEmissao{Erro: aviso}
	}
	if aviso := a.bloqueioDeComputador(); aviso != "" {
		return ResultadoEmissao{Erro: aviso}
	}
	itens, cli, err := a.revisar(a.ctx, clienteID)
	if err != nil {
		return ResultadoEmissao{Erro: err.Error()}
	}
	var ids []int64
	for _, it := range itens {
		if it.situacao == revisao.Pronta {
			ids = append(ids, it.nota.ID)
		}
	}
	if len(ids) == 0 {
		return ResultadoEmissao{Erro: "nenhuma nota pronta para emitir (responda as perguntas ou corrija os bloqueios)"}
	}
	if cli.Ambiente == ambiente.Producao && quantidadeDigitada != len(ids) {
		return ResultadoEmissao{Erro: fmt.Sprintf("para emitir em PRODUÇÃO, digite a quantidade de notas: %d", len(ids))}
	}
	k, err := a.banco.Enfileirar(a.ctx, clienteID, ids)
	if err != nil {
		return ResultadoEmissao{Erro: err.Error()}
	}
	usuario := a.nomeDeQuem()
	for _, id := range ids {
		_ = a.auditar(a.ctx, usuario, "Emissão confirmada na revisão", clienteID, id, a.infoAmbiente(cli.Ambiente).Rotulo)
	}
	a.acordarFila()
	return ResultadoEmissao{OK: true, Enfileiradas: k}
}

// ---------- Tela 4: Resultado do lote ----------

// ItemResultado é uma nota no resultado do lote.
type ItemResultado struct {
	Nota        NotaLinha `json:"nota"`
	Estado      string    `json:"estado"` // texto para a tela
	Cor         string    `json:"cor"`    // verde | amarelo | vermelho | cinza
	Numero      string    `json:"numero"`
	ChaveAcesso string    `json:"chaveAcesso"`
	PodeVoltar  bool      `json:"podeVoltar"` // atenção: pode voltar para a fila
	PodeTirar   bool      `json:"podeTirar"`  // na fila e ainda sem número
	// PodeEnviarTomador: emitida (o PDF pode ir ao tomador por e-mail).
	PodeEnviarTomador bool `json:"podeEnviarTomador"`
	// UltimaTentativa e ProximaTentativa: dd/mm hh:mm:ss (vazio = nenhuma).
	UltimaTentativa  string `json:"ultimaTentativa"`
	ProximaTentativa string `json:"proximaTentativa"`
	// PodeTentarAgora: na fila esperando nova tentativa.
	PodeTentarAgora bool `json:"podeTentarAgora"`
}

func horaTentativa(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.In(dps.FusoBrasilia).Format("02/01 15:04:05")
}

// TelaResultado é o andamento das notas enviadas recentemente.
type TelaResultado struct {
	ClienteID   int64           `json:"clienteId"`
	RazaoSocial string          `json:"razaoSocial"`
	Itens       []ItemResultado `json:"itens"`
	Emitidas    int             `json:"emitidas"`
	NaFila      int             `json:"naFila"`
	Atencao     int             `json:"atencao"`
	Rejeitadas  int             `json:"rejeitadas"`
	Resumo      string          `json:"resumo"`
}

// ResultadoLote mostra as notas na fila, em atenção e as enviadas nas últimas 24 horas.
func (a *App) ResultadoLote(clienteID int64) (*TelaResultado, error) {
	if err := a.pronto(); err != nil {
		return nil, err
	}
	cli, servicos, _, err := a.dadosCliente(a.ctx, clienteID)
	if err != nil {
		return nil, err
	}
	lista, err := a.banco.ListarNotas(a.ctx, store.FiltroNotas{ClienteID: clienteID,
		EnfileiradasDesde: a.cfg.Agora().Add(-24 * time.Hour)})
	if err != nil {
		return nil, err
	}
	t := &TelaResultado{ClienteID: clienteID, RazaoSocial: cli.RazaoSocial, Itens: []ItemResultado{}}
	for _, n := range lista {
		it := ItemResultado{Nota: paraLinha(n, servicos), ChaveAcesso: n.ChaveAcesso,
			UltimaTentativa: horaTentativa(n.UltimaTentativa)}
		if n.DPSNumero > 0 {
			it.Numero = strconv.FormatInt(n.DPSNumero, 10)
		}
		switch {
		case n.Estado == notas.Emitida:
			it.Estado, it.Cor, it.PodeEnviarTomador = "Emitida", "verde", true
			t.Emitidas++
		case n.Estado == notas.Atencao:
			it.Estado, it.Cor, it.PodeVoltar = "Precisa de atenção", "vermelho", true
			t.Atencao++
		case n.Estado == notas.Rascunho && n.DPSEstado == store.Rejeitada:
			it.Estado, it.Cor = "Rejeitada — voltou ao rascunho", "vermelho"
			t.Rejeitadas++
		case n.Estado == notas.NaFila:
			it.Estado, it.Cor = textoNaFila(n), "amarelo"
			it.PodeTirar = n.DPSID == ""
			if n.ProximaTentativa.After(a.cfg.Agora()) {
				it.ProximaTentativa, it.PodeTentarAgora = horaTentativa(n.ProximaTentativa), true
			}
			t.NaFila++
		default:
			continue
		}
		t.Itens = append(t.Itens, it)
	}
	t.Resumo = fmt.Sprintf("%s · %d na fila · %s · %s de atenção", plural(t.Emitidas, "emitida", "emitidas"), t.NaFila,
		plural(t.Rejeitadas, "rejeitada", "rejeitadas"), plural(t.Atencao, "precisa", "precisam"))
	return t, nil
}

// VoltarParaFila devolve à fila notas que precisavam de atenção (mesmo número).
func (a *App) VoltarParaFila(clienteID int64, ids []int64) Resultado {
	if err := a.exigir(acesso.Emitir); err != nil {
		return falha(err)
	}
	if err := a.pronto(); err != nil {
		return falha(err)
	}
	if _, err := a.banco.Enfileirar(a.ctx, clienteID, ids); err != nil {
		return falha(err)
	}
	a.acordarFila()
	return Resultado{OK: true}
}

// TirarDaFila devolve ao rascunho notas que ainda não foram numeradas.
func (a *App) TirarDaFila(clienteID int64, ids []int64) Resultado {
	if err := a.exigir(acesso.Emitir); err != nil {
		return falha(err)
	}
	if err := a.pronto(); err != nil {
		return falha(err)
	}
	k, err := a.banco.TirarDaFila(a.ctx, clienteID, ids)
	if err != nil {
		return falha(err)
	}
	if k < len(ids) {
		return Resultado{OK: k > 0, Erro: "algumas notas já foram numeradas e não podem mais sair da fila"}
	}
	return Resultado{OK: true}
}

// ---------- auxiliares ----------

func (a *App) dadosCliente(ctx context.Context, clienteID int64) (*clientes.Cliente, []clientes.Servico, *clientes.Certificado, error) {
	cli, err := a.banco.BuscarCliente(ctx, clienteID)
	if err != nil {
		return nil, nil, nil, err
	}
	servicos, err := a.banco.ListarServicos(ctx, clienteID)
	if err != nil {
		return nil, nil, nil, err
	}
	certInfo, err := a.certificadoInfo(ctx, clienteID)
	if err != nil {
		return nil, nil, nil, err
	}
	return cli, servicos, certInfo, nil
}

func textoNaFila(n store.NotaComDPS) string {
	switch n.DPSEstado {
	case store.Enviando:
		return "Enviando…"
	case store.Incerta:
		return "Conferindo com o governo"
	}
	if n.Mensagem != "" {
		return "Aguardando nova tentativa"
	}
	return "Na fila"
}

func corDe(s revisao.Situacao) string {
	switch s {
	case revisao.Pronta:
		return "verde"
	case revisao.Pendente:
		return "amarelo"
	default:
		return "vermelho"
	}
}

func opcoesServico(servicos []clientes.Servico) []Opcao {
	op := []Opcao{{Valor: "0", Rotulo: "Padrão"}}
	for _, s := range servicos {
		rot := s.Apelido
		if s.Padrao {
			rot += " (padrão)"
		}
		op = append(op, Opcao{Valor: strconv.FormatInt(s.ID, 10), Rotulo: rot})
	}
	return op
}

func paraLinha(n store.NotaComDPS, servicos []clientes.Servico) NotaLinha {
	l := NotaLinha{
		ID: n.ID, DataServico: formato.Data(n.DataServico), Valor: formato.Decimal(int64(n.Valor)),
		ServicoID: strconv.FormatInt(n.ServicoID, 10), Descricao: n.Descricao,
		TomadorNome: n.TomadorNome, TomadorEmail: n.TomadorEmail, ValorExibicao: formato.Reais(int64(n.Valor)),
		Origem: n.Origem, Mensagem: n.Mensagem, Numerada: n.DPSID != "",
	}
	l.TomadorDoc = formatarDocumento(n.TomadorDoc)
	if n.ProfissionalCNPJ != "" {
		l.ProfissionalCNPJ = formato.CNPJ(n.ProfissionalCNPJ)
	}
	if s, ok := revisao.ServicoDaNota(n.Nota, servicos); ok {
		l.Servico = s.Apelido
	} else {
		l.Servico = "—"
	}
	return l
}

func daLinha(l NotaLinha, agora time.Time) (*notas.Nota, map[string]string) {
	erros := map[string]string{}
	n := &notas.Nota{ID: l.ID, Descricao: l.Descricao, TomadorDoc: l.TomadorDoc, TomadorNome: l.TomadorNome,
		TomadorEmail: l.TomadorEmail, ProfissionalCNPJ: l.ProfissionalCNPJ, Origem: notas.OrigemManual}
	if d := strings.TrimSpace(l.DataServico); d != "" {
		t, err := time.ParseInLocation("02/01/2006", d, dps.FusoBrasilia)
		if err != nil {
			erros["dataServico"] = "use dd/mm/aaaa"
		}
		n.DataServico = t
	}
	// Digitado na tela (com a máscara): mesmas regras do leitor de valores do
	// app ("1.234,56", "1.200" = mil e duzentos). A planilha tem leitor próprio.
	if v := strings.TrimSpace(l.Valor); v != "" {
		c, err := formato.LerCentesimos(v)
		if err != nil {
			erros["valor"] = err.Error()
		}
		n.Valor = dps.Centavos(c)
	}
	if s := strings.TrimSpace(l.ServicoID); s != "" {
		id, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			erros["servicoId"] = "serviço inválido"
		}
		n.ServicoID = id
	}
	_ = agora
	return n, erros
}

func usuarioDoSistema() string {
	if u, err := user.Current(); err == nil && u.Username != "" {
		return u.Username
	}
	return "desconhecido"
}

// formatarDocumento escreve CPF (000.000.000-00) ou CNPJ (00.000.000/0000-00).
func formatarDocumento(d string) string {
	switch len(d) {
	case 14:
		return formato.CNPJ(d)
	case 11:
		return d[:3] + "." + d[3:6] + "." + d[6:9] + "-" + d[9:]
	default:
		return d
	}
}

// BaixarLote salva num zip os PDFs e os XMLs das notas emitidas mostradas no
// Resultado (as enviadas nas últimas 24 horas) — Tela 4: "baixar todos".
func (a *App) BaixarLote(clienteID int64) Resultado {
	if err := a.pronto(); err != nil {
		return falha(err)
	}
	cli, err := a.banco.BuscarCliente(a.ctx, clienteID)
	if err != nil {
		return falha(err)
	}
	lista, err := a.banco.ListarNotas(a.ctx, store.FiltroNotas{ClienteID: clienteID, Estados: []notas.Estado{notas.Emitida},
		EnfileiradasDesde: a.cfg.Agora().Add(-24 * time.Hour)})
	if err != nil {
		return falha(err)
	}
	arquivos := map[string][]byte{}
	for _, n := range lista {
		pdf, nome, err := a.pdfDaNota(n.ID)
		if err != nil {
			return falha(fmt.Errorf("PDF da nota %d: %w", n.DPSNumero, err))
		}
		arquivos[nome] = pdf
		if nfse, _, err := a.banco.NFSeDaNota(a.ctx, n.ID); err == nil && len(nfse) > 0 {
			arquivos["NFSe-"+n.ChaveAcesso+".xml"] = nfse
		}
	}
	if len(arquivos) == 0 {
		return falha(errors.New("nenhuma nota emitida neste lote ainda"))
	}
	z, err := documentos.ZIP(arquivos)
	if err != nil {
		return falha(err)
	}
	return a.salvar(fmt.Sprintf("notas-%s-%s.zip", cli.CNPJ, a.cfg.Agora().In(dps.FusoBrasilia).Format("2006-01-02")), z)
}

const cfgEnviosSimultaneos = "envios_simultaneos"

// enviosSimultaneos: quantos clientes enviam ao mesmo tempo (padrão 2).
func (a *App) enviosSimultaneos(ctx context.Context) int {
	if v, err := a.banco.Configuracao(ctx, cfgEnviosSimultaneos); err == nil {
		if n, err := strconv.Atoi(v); err == nil && n >= fila.MinEnviosSimultaneos && n <= fila.MaxEnviosSimultaneos {
			return n
		}
	}
	return 2
}

// DefinirEnviosSimultaneos grava e aplica na hora (Configurações → Fila).
func (a *App) DefinirEnviosSimultaneos(n int) Resultado {
	if err := a.exigir(acesso.Configurar); err != nil {
		return falha(err)
	}
	if err := a.pronto(); err != nil {
		return falha(err)
	}
	if n < fila.MinEnviosSimultaneos || n > fila.MaxEnviosSimultaneos {
		return Resultado{Erros: map[string]string{"enviosSimultaneos": fmt.Sprintf("de %d a %d", fila.MinEnviosSimultaneos, fila.MaxEnviosSimultaneos)}}
	}
	if err := a.banco.DefinirConfiguracao(a.ctx, cfgEnviosSimultaneos, strconv.Itoa(n)); err != nil {
		return falha(err)
	}
	a.filaMu.Lock()
	if a.fila != nil {
		_ = a.fila.DefinirEnviosSimultaneos(n)
	}
	a.filaMu.Unlock()
	return Resultado{OK: true}
}

// competenciaDoLote: os meses das notas em revisão, em ordem.
func competenciaDoLote(itens []itemInterno) string {
	var meses []string
	vistos := map[string]bool{}
	for _, it := range itens {
		m := it.nota.DataServico.Format("2006-01")
		if !vistos[m] {
			vistos[m] = true
			meses = append(meses, m)
		}
	}
	slices.Sort(meses)
	if len(meses) == 0 {
		return ""
	}
	rotulos := make([]string, len(meses))
	for i, m := range meses {
		rotulos[i] = rotuloMes(m)
	}
	if len(rotulos) == 1 {
		return "Competência: " + rotulos[0]
	}
	return "Competências: " + strings.Join(rotulos[:len(rotulos)-1], ", ") + " e " + rotulos[len(rotulos)-1] + " (lote com mais de um mês)"
}
