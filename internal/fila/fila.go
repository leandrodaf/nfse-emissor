// Package fila envia as notas ao governo em segundo plano, dentro do app.
//
// Não há fila externa: a fila é a tabela de notas no SQLite. Um laço acorda
// quando chega nota (ou na hora de uma nova tentativa) e entrega cada nota a um
// trabalhador (goroutine). Regras (spec, "Fila de emissão" e "Consistência"):
//   - uma nota por vez por cliente, na ordem em que entrou na fila;
//   - até MaxClientes clientes ao mesmo tempo;
//   - cada nota segue a sequência segura: numera e assina na mesma transação,
//     pergunta ao governo se a DPS já existe, envia o XML gravado e grava a
//     resposta; sem resposta, a DPS fica "incerta" e só é reenviada depois de
//     duas consultas negativas espaçadas, sempre com o mesmo Id;
//   - erro do servidor: novas tentativas espaçadas; esgotadas, a nota vai
//     para "precisa de atenção";
//   - rejeição: a nota volta ao rascunho com a explicação (a correção sai com
//     o mesmo número).
package fila

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/ambiente"
	"github.com/leandrodaf/nfse-emissor/internal/cert"
	"github.com/leandrodaf/nfse-emissor/internal/clientes"
	"github.com/leandrodaf/nfse-emissor/internal/emissao"
	"github.com/leandrodaf/nfse-emissor/internal/notas"
	"github.com/leandrodaf/nfse-emissor/internal/revisao"
	"github.com/leandrodaf/nfse-emissor/internal/sefin"
	"github.com/leandrodaf/nfse-emissor/internal/store"
)

// Esperas entre tentativas quando o servidor do governo falha (spec: 1, 2, 5 e 10 min).
var EsperasPadrao = []time.Duration{time.Minute, 2 * time.Minute, 5 * time.Minute, 10 * time.Minute}

const (
	chavePausada         = "fila_pausada"
	consultasParaReenvio = 2
)

// Evento enviado à tela quando uma nota muda.
type Evento struct {
	NotaID    int64  `json:"notaId"`
	ClienteID int64  `json:"clienteId"`
	Estado    string `json:"estado"`
	Mensagem  string `json:"mensagem"`
}

// Config da fila.
type Config struct {
	Banco *store.Store
	// Certificado decifra (só na memória) o certificado do cliente.
	Certificado func(ctx context.Context, clienteID int64) (*cert.Certificado, error)
	// Sefin cria o cliente da API com o certificado do cliente.
	Sefin            func(c *cert.Certificado, a ambiente.Ambiente) (*sefin.Cliente, error)
	VersaoAplicativo string
	Agora            func() time.Time
	Notificar        func(Evento)
	MaxClientes      int
	Esperas          []time.Duration
	// IntervaloIncerta entre as consultas de uma DPS incerta (spec: 5 min).
	IntervaloIncerta time.Duration
	// Ocioso: de quanto em quanto tempo o laço olha a fila sem ter sido acordado.
	Ocioso time.Duration
	// Conexao (opcional): sem internet a fila espera, sem gastar tentativas.
	Conexao Conexao
}

// Conexao informa se há internet (ver pacote conexao).
type Conexao interface {
	Online() bool
	SemInternet(ctx context.Context, err error) bool
}

// Fila de emissão. Seguro para várias goroutines.
type Fila struct {
	cfg     Config
	acordar chan struct{}

	mu          sync.Mutex
	emAndamento map[int64]bool
	pausada     bool
	parar       context.CancelFunc
	trabalhos   sync.WaitGroup
	laco        sync.WaitGroup
}

// Nova cria a fila (parada). Chame Iniciar.
func Nova(cfg Config) *Fila {
	if cfg.Agora == nil {
		cfg.Agora = time.Now
	}
	if cfg.Notificar == nil {
		cfg.Notificar = func(Evento) {}
	}
	if cfg.MaxClientes <= 0 {
		cfg.MaxClientes = 2
	}
	if len(cfg.Esperas) == 0 {
		cfg.Esperas = EsperasPadrao
	}
	if cfg.IntervaloIncerta == 0 {
		cfg.IntervaloIncerta = 5 * time.Minute
	}
	if cfg.Ocioso == 0 {
		cfg.Ocioso = 30 * time.Second
	}
	return &Fila{cfg: cfg, acordar: make(chan struct{}, 1), emAndamento: map[int64]bool{}}
}

// Iniciar recupera envios interrompidos e liga o laço em segundo plano.
func (f *Fila) Iniciar(ctx context.Context) error {
	f.mu.Lock()
	if f.parar != nil {
		f.mu.Unlock()
		return nil
	}
	ctx, cancelar := context.WithCancel(ctx)
	f.parar = cancelar
	f.mu.Unlock()

	if _, err := f.cfg.Banco.RecuperarEnvios(ctx); err != nil {
		return fmt.Errorf("recuperar envios interrompidos: %w", err)
	}
	pausada, err := f.cfg.Banco.Configuracao(ctx, chavePausada)
	if err != nil {
		return err
	}
	f.mu.Lock()
	f.pausada = pausada == "sim"
	f.mu.Unlock()

	f.laco.Add(1)
	go f.lacoPrincipal(ctx)
	return nil
}

// Parar encerra o laço e espera os trabalhadores terminarem a nota atual.
func (f *Fila) Parar() {
	f.mu.Lock()
	parar := f.parar
	f.parar = nil
	f.mu.Unlock()
	if parar != nil {
		parar()
	}
	f.laco.Wait()
	f.trabalhos.Wait()
}

// Acordar avisa o laço que há novidade (nota entrou na fila, retomada...).
func (f *Fila) Acordar() {
	select {
	case f.acordar <- struct{}{}:
	default:
	}
}

// Pausar a fila inteira (o que está sendo enviado termina).
func (f *Fila) Pausar(ctx context.Context) error {
	if err := f.cfg.Banco.DefinirConfiguracao(ctx, chavePausada, "sim"); err != nil {
		return err
	}
	f.mu.Lock()
	f.pausada = true
	f.mu.Unlock()
	return nil
}

// Retomar a fila.
func (f *Fila) Retomar(ctx context.Context) error {
	if err := f.cfg.Banco.DefinirConfiguracao(ctx, chavePausada, "nao"); err != nil {
		return err
	}
	f.mu.Lock()
	f.pausada = false
	f.mu.Unlock()
	f.Acordar()
	return nil
}

// Situacao da fila para a tela.
type Situacao struct {
	Pausada     bool `json:"pausada"`
	EmAndamento int  `json:"emAndamento"`
}

// Situacao atual.
func (f *Fila) Situacao() Situacao {
	f.mu.Lock()
	defer f.mu.Unlock()
	return Situacao{Pausada: f.pausada, EmAndamento: len(f.emAndamento)}
}

func (f *Fila) lacoPrincipal(ctx context.Context) {
	defer f.laco.Done()
	for {
		espera := f.distribuir(ctx)
		timer := time.NewTimer(espera)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-f.acordar:
		case <-timer.C:
		}
		timer.Stop()
	}
}

// distribuir entrega as notas prontas aos trabalhadores e diz quanto esperar.
func (f *Fila) distribuir(ctx context.Context) time.Duration {
	f.mu.Lock()
	if f.pausada {
		f.mu.Unlock()
		return f.cfg.Ocioso
	}
	if f.cfg.Conexao != nil && !f.cfg.Conexao.Online() {
		f.mu.Unlock()
		return f.cfg.Ocioso // a conexão voltando acorda a fila
	}
	livres := f.cfg.MaxClientes - len(f.emAndamento)
	ocupados := make([]int64, 0, len(f.emAndamento))
	for c := range f.emAndamento {
		ocupados = append(ocupados, c)
	}
	f.mu.Unlock()

	agora := f.cfg.Agora()
	if livres > 0 {
		prontas, err := f.cfg.Banco.ProximasDaFila(ctx, agora, ocupados)
		if err != nil {
			return f.cfg.Ocioso
		}
		for _, n := range prontas {
			if livres == 0 {
				break
			}
			f.mu.Lock()
			f.emAndamento[n.ClienteID] = true
			f.mu.Unlock()
			livres--
			f.trabalhos.Add(1)
			go func(n store.NotaComDPS) {
				defer f.trabalhos.Done()
				f.processar(ctx, n)
				f.mu.Lock()
				delete(f.emAndamento, n.ClienteID)
				f.mu.Unlock()
				f.Acordar()
			}(n)
		}
	}
	// Dorme até a próxima tentativa agendada (ou o intervalo ocioso).
	if proxima, err := f.cfg.Banco.ProximaTentativaDaFila(ctx); err == nil && !proxima.IsZero() {
		if d := proxima.Sub(agora); d < f.cfg.Ocioso {
			if d < 0 {
				d = 0
			}
			return d + time.Millisecond
		}
	}
	return f.cfg.Ocioso
}

// processar cuida de uma nota do começo ao fim desta tentativa.
func (f *Fila) processar(ctx context.Context, n store.NotaComDPS) {
	cli, err := f.cfg.Banco.BuscarCliente(ctx, n.ClienteID)
	if err != nil {
		f.atencao(ctx, n, "Cliente não encontrado: "+err.Error())
		return
	}
	certificado, err := f.cfg.Certificado(ctx, n.ClienteID)
	if err != nil {
		f.atencao(ctx, n, "Não deu para usar o certificado do cliente: "+err.Error())
		return
	}
	api, err := f.cfg.Sefin(certificado, cli.Ambiente)
	if err != nil {
		f.atencao(ctx, n, err.Error())
		return
	}

	reg, err := f.garantirDPS(ctx, n, cli, certificado)
	if err != nil {
		f.atencao(ctx, n, "Não deu para montar a nota: "+err.Error())
		return
	}
	if reg.Estado == store.Emitida {
		f.concluir(ctx, n, reg.ChaveAcesso)
		return
	}
	// "Enviando" aqui só existe se uma tentativa anterior parou no meio:
	// tratar como incerta (consultar antes de qualquer reenvio).
	if reg.Estado == store.Enviando {
		if err := f.cfg.Banco.MudarEstado(ctx, reg.ID, store.Enviando, store.Incerta, ""); err != nil {
			f.atencao(ctx, n, err.Error())
			return
		}
		reg.Estado = store.Incerta
	}

	// Antes de enviar, pergunta ao governo se esta DPS já virou nota.
	existe, err := api.DPSExiste(ctx, reg.ID)
	if err != nil {
		f.falhaDeComunicacao(ctx, n, reg, err)
		return
	}
	if existe {
		f.jaEmitida(ctx, n, reg, api)
		return
	}
	if reg.Estado == store.Incerta {
		negativas, _ := f.cfg.Banco.ConsultasNegativas(ctx, n.ID)
		negativas++
		if negativas < consultasParaReenvio {
			msg := fmt.Sprintf("Conferindo com o governo se a nota foi gerada (%dª consulta: ainda não). Nova consulta em %s.",
				negativas, duracao(f.cfg.IntervaloIncerta))
			f.agendar(ctx, n, f.cfg.Agora().Add(f.cfg.IntervaloIncerta), negativas, msg, false)
			return
		}
	}

	if err := f.cfg.Banco.MudarEstado(ctx, reg.ID, reg.Estado, store.Enviando, ""); err != nil {
		f.atencao(ctx, n, "Estado da DPS mudou durante o envio: "+err.Error())
		return
	}
	f.notificar(n, "enviando", "Enviando ao governo…")
	resp, err := api.Emitir(ctx, reg.XMLAssinado)
	var rej *sefin.Rejeicao
	switch {
	case err == nil:
		_ = f.cfg.Banco.RegistrarTentativa(ctx, reg.ID, "emitida", resp.ChaveAcesso)
		if err := f.cfg.Banco.RegistrarNFSe(ctx, reg.ID, store.Enviando, resp.ChaveAcesso, resp.NFSeXML); err != nil {
			// Emitida no governo, mas não gravada aqui: fica incerta, e a próxima
			// tentativa consulta e só registra (nunca reenvia uma nota que existe).
			_ = f.cfg.Banco.MudarEstado(ctx, reg.ID, store.Enviando, store.Incerta, "")
			f.atencao(ctx, n, "A nota foi emitida, mas não deu para gravar aqui ("+err.Error()+"). "+
				"Volte-a para a fila: o app consulta o governo e registra a chave.")
			return
		}
		f.concluir(ctx, n, resp.ChaveAcesso)
	case errors.As(err, &rej) && rej.Tem("E0014"):
		_ = f.cfg.Banco.RegistrarTentativa(ctx, reg.ID, "ja-emitida", err.Error())
		reg.Estado = store.Enviando
		f.jaEmitida(ctx, n, reg, api)
	case errors.As(err, &rej):
		_ = f.cfg.Banco.RegistrarTentativa(ctx, reg.ID, "rejeitada", err.Error())
		_ = f.cfg.Banco.MudarEstado(ctx, reg.ID, store.Enviando, store.Rejeitada, "")
		msg := Explicar(rej)
		if err := f.cfg.Banco.FinalizarNota(ctx, n.ID, notas.Rascunho, msg); err == nil {
			f.notificar(n, "rejeitada", msg)
		}
	case errors.Is(err, sefin.ErrAcessoNegado):
		_ = f.cfg.Banco.RegistrarTentativa(ctx, reg.ID, "acesso-negado", err.Error())
		_ = f.cfg.Banco.MudarEstado(ctx, reg.ID, store.Enviando, store.Incerta, "")
		f.atencao(ctx, n, "O governo recusou o certificado do cliente. Confira o certificado e tente de novo. ("+err.Error()+")")
	default:
		_ = f.cfg.Banco.RegistrarTentativa(ctx, reg.ID, "incerta", err.Error())
		_ = f.cfg.Banco.MudarEstado(ctx, reg.ID, store.Enviando, store.Incerta, "")
		reg.Estado = store.Incerta
		f.falhaDeComunicacao(ctx, n, reg, err)
	}
}

// garantirDPS numera a nota (primeira vez) ou refaz o XML de uma DPS
// rejeitada com o MESMO Id (correção). Nunca gera número novo para nota numerada.
func (f *Fila) garantirDPS(ctx context.Context, n store.NotaComDPS, cli *clientes.Cliente, c *cert.Certificado) (*store.Registro, error) {
	servicos, err := f.cfg.Banco.ListarServicos(ctx, cli.ID)
	if err != nil {
		return nil, err
	}
	servico, ok := revisao.ServicoDaNota(n.Nota, servicos)
	if !ok {
		return nil, errors.New("o serviço da nota não existe mais no cadastro")
	}
	montar := func(numero int64) (string, []byte, error) {
		return emissao.Preparar(emissao.DPS(emissao.Entrada{
			Cliente: *cli, Servico: servico, Nota: n.Nota, Numero: numero,
			Agora: f.cfg.Agora(), VersaoAplicativo: f.cfg.VersaoAplicativo,
		}), c)
	}
	if n.DPSID == "" {
		f.notificar(n, "assinando", "Numerando e assinando…")
		return f.cfg.Banco.ReservarParaNota(ctx, n.ID, store.Reserva{
			Ambiente: cli.Ambiente, CNPJ: cli.CNPJ, Municipio: cli.Municipio, Serie: cli.Serie,
		}, montar)
	}
	reg, err := f.cfg.Banco.Buscar(ctx, n.DPSID)
	if err != nil {
		return nil, err
	}
	if reg.Estado == store.Rejeitada {
		id, xml, err := montar(reg.Numero)
		if err != nil {
			return nil, err
		}
		if id != reg.ID {
			return nil, fmt.Errorf("o Id da correção (%s) difere do original (%s): o cadastro do cliente mudou", id, reg.ID)
		}
		if err := f.cfg.Banco.Corrigir(ctx, reg.ID, xml); err != nil {
			return nil, err
		}
		return f.cfg.Banco.Buscar(ctx, reg.ID)
	}
	return reg, nil
}

// jaEmitida: o governo já tem nota para esta DPS; só buscar a chave e registrar.
func (f *Fila) jaEmitida(ctx context.Context, n store.NotaComDPS, reg *store.Registro, api *sefin.Cliente) {
	chave, err := api.ConsultarDPS(ctx, reg.ID)
	if err != nil {
		f.falhaDeComunicacao(ctx, n, reg, err)
		return
	}
	de := reg.Estado
	if de == store.Assinada {
		if err := f.cfg.Banco.MudarEstado(ctx, reg.ID, store.Assinada, store.Enviando, ""); err != nil {
			f.atencao(ctx, n, err.Error())
			return
		}
		de = store.Enviando
	}
	if err := f.cfg.Banco.MudarEstado(ctx, reg.ID, de, store.Emitida, chave); err != nil {
		f.atencao(ctx, n, "A nota existe no governo, mas não deu para registrar: "+err.Error())
		return
	}
	f.concluir(ctx, n, chave)
}

// falhaDeComunicacao: sem resposta ou erro do servidor. A DPS (se enviada) já
// está incerta; agenda nova tentativa ou, esgotadas, pede atenção.
func (f *Fila) falhaDeComunicacao(ctx context.Context, n store.NotaComDPS, _ *store.Registro, err error) {
	if errors.Is(err, sefin.ErrAcessoNegado) {
		f.atencao(ctx, n, "O governo recusou o certificado do cliente. ("+err.Error()+")")
		return
	}
	if f.cfg.Conexao != nil && f.cfg.Conexao.SemInternet(ctx, err) {
		// Sem internet não conta tentativa: a nota sai quando a conexão voltar.
		f.agendar(ctx, n, f.cfg.Agora().Add(30*time.Second), 0, "Sem internet: a nota sai sozinha quando a conexão voltar.", false)
		return
	}
	if n.Tentativas >= len(f.cfg.Esperas) {
		f.atencao(ctx, n, fmt.Sprintf("Sem resposta do governo depois de %d tentativas. A nota está guardada; "+
			"ao voltar para a fila, o app confere antes de reenviar. (%v)", n.Tentativas, err))
		return
	}
	espera := f.cfg.Esperas[n.Tentativas]
	f.agendar(ctx, n, f.cfg.Agora().Add(espera), 0,
		fmt.Sprintf("O governo não respondeu (%v). Nova tentativa em %s.", err, duracao(espera)), true)
}

func (f *Fila) agendar(ctx context.Context, n store.NotaComDPS, quando time.Time, negativas int, msg string, contar bool) {
	if err := f.cfg.Banco.Agendar(ctx, n.ID, quando, negativas, msg, contar); err == nil {
		f.notificar(n, "aguardando", msg)
	}
}

func (f *Fila) concluir(ctx context.Context, n store.NotaComDPS, chave string) {
	msg := "Emitida. Chave de acesso: " + chave
	if err := f.cfg.Banco.FinalizarNota(ctx, n.ID, notas.Emitida, msg); err == nil {
		// Registro de uso: com qual certificado a nota saiu.
		detalhe := "Chave " + chave
		if g, err := f.cfg.Banco.BuscarCertificado(ctx, n.ClienteID); err == nil {
			detalhe += fmt.Sprintf("; certificado de %s, emitido por %s, válido até %s",
				g.Titular, g.Emissor, g.ValidoAte.Format("02/01/2006"))
		}
		_ = f.cfg.Banco.Auditar(ctx, "fila de emissão", "Nota emitida", n.ClienteID, n.ID, detalhe)
		f.notificar(n, "emitida", msg)
	}
}

func (f *Fila) atencao(ctx context.Context, n store.NotaComDPS, msg string) {
	if err := f.cfg.Banco.FinalizarNota(ctx, n.ID, notas.Atencao, msg); err == nil {
		f.notificar(n, "atencao", msg)
	}
}

func (f *Fila) notificar(n store.NotaComDPS, estado, msg string) {
	f.cfg.Notificar(Evento{NotaID: n.ID, ClienteID: n.ClienteID, Estado: estado, Mensagem: msg})
}

func duracao(d time.Duration) string {
	switch {
	case d >= time.Minute:
		return fmt.Sprintf("%d min", int(d.Minutes()))
	case d >= time.Second:
		return fmt.Sprintf("%d s", int(d.Seconds()))
	default:
		return d.String()
	}
}
