package distribuicao

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/ambiente"
)

// Padrões do captador.
const (
	// IntervaloPadrao entre capturas de um mesmo cliente. O ADN pede para não
	// perguntar o tempo todo; as notas recebidas não têm pressa de minutos.
	IntervaloPadrao = 4 * time.Hour
	// IntervaloAposErroPadrao: depois de uma busca que falhou, tenta de novo
	// mais cedo (o ADN costuma voltar; e uma correção do app vale logo).
	IntervaloAposErroPadrao = 30 * time.Minute
	// OciosoPadrao: de quanto em quanto tempo o captador confere quem venceu.
	OciosoPadrao = 10 * time.Minute
	// EsperaGovernoForaPadrao: governo fora do ar, tenta de novo depois disso.
	EsperaGovernoForaPadrao = 30 * time.Minute
	// PaginasPadrao por cliente numa rodada (50 documentos cada); o resto vem
	// na rodada seguinte, sem monopolizar a conexão.
	PaginasPadrao = 20
)

// Alvo é um cliente a capturar, com a conexão pronta para abrir.
type Alvo struct {
	ClienteID int64
	// Documento do cliente (CNPJ): decide o papel dele em cada nota.
	Documento string
	Ambiente  ambiente.Ambiente
	// Abrir prepara a fonte (certificado do cliente ou do escritório).
	Abrir func(ctx context.Context) (Fonte, error)
}

// Conexao com a internet (internal/conexao.Monitor).
type Conexao interface {
	Online() bool
	SemInternet(ctx context.Context, err error) bool
}

// Evento avisado à tela quando a captura de um cliente termina.
type Evento struct {
	ClienteID int64  `json:"clienteId"`
	Novos     int    `json:"novos"`
	Erro      string `json:"erro,omitempty"`
}

// Config do captador.
type Config struct {
	Repositorio Repositorio
	// Alvos lista os clientes a capturar (recalculado a cada rodada).
	Alvos func(ctx context.Context) ([]Alvo, error)
	// Pausa diz por que não capturar agora ("" = pode). Ex.: outro computador
	// é o ativo.
	Pausa func() string
	// Conexao (opcional): sem internet o captador espera, sem gastar tentativas.
	Conexao Conexao
	// GovernoFora diz se o erro é o governo fora do ar (a rodada para e espera).
	GovernoFora func(error) bool
	Agora       func() time.Time
	Notificar   func(Evento)
	// Tempos (zero = padrão).
	Intervalo         time.Duration
	IntervaloAposErro time.Duration
	Ocioso            time.Duration
	EsperaGovernoFora time.Duration
	// Inicio: espera antes da primeira rodada (o app acabou de abrir).
	Inicio  time.Duration
	Paginas int
}

// Resultado de uma captura.
type Resultado struct {
	Novos int
	// Mais: parou no limite de páginas; ainda há documentos no governo.
	Mais bool
}

// Captador busca as notas recebidas em segundo plano.
type Captador struct {
	cfg     Config
	acordar chan struct{}
	parar   context.CancelFunc
	feito   chan struct{}

	mu       sync.Mutex
	travas   map[int64]*sync.Mutex
	foraAte  time.Time // governo fora do ar até
	iniciado bool
}

// Novo cria o captador (ainda parado).
func Novo(cfg Config) *Captador {
	if cfg.Agora == nil {
		cfg.Agora = time.Now
	}
	if cfg.Notificar == nil {
		cfg.Notificar = func(Evento) {}
	}
	if cfg.Pausa == nil {
		cfg.Pausa = func() string { return "" }
	}
	if cfg.GovernoFora == nil {
		cfg.GovernoFora = func(error) bool { return false }
	}
	if cfg.Intervalo == 0 {
		cfg.Intervalo = IntervaloPadrao
	}
	if cfg.IntervaloAposErro == 0 {
		cfg.IntervaloAposErro = min(IntervaloAposErroPadrao, cfg.Intervalo)
	}
	if cfg.Ocioso == 0 {
		cfg.Ocioso = OciosoPadrao
	}
	if cfg.EsperaGovernoFora == 0 {
		cfg.EsperaGovernoFora = EsperaGovernoForaPadrao
	}
	if cfg.Paginas == 0 {
		cfg.Paginas = PaginasPadrao
	}
	return &Captador{cfg: cfg, acordar: make(chan struct{}, 1), travas: map[int64]*sync.Mutex{}}
}

// Iniciar começa as rodadas em segundo plano.
func (c *Captador) Iniciar(ctx context.Context) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.iniciado {
		return
	}
	c.iniciado = true
	ctx, c.parar = context.WithCancel(ctx)
	feito := make(chan struct{})
	c.feito = feito
	go c.laco(ctx, feito)
}

// Parar espera a captura em curso terminar a página atual.
func (c *Captador) Parar() {
	c.mu.Lock()
	parar, feito := c.parar, c.feito
	c.parar, c.feito, c.iniciado = nil, nil, false
	c.mu.Unlock()
	if parar != nil {
		parar()
		<-feito
	}
}

// Acordar pede uma rodada agora (ex.: a internet voltou).
func (c *Captador) Acordar() {
	select {
	case c.acordar <- struct{}{}:
	default:
	}
}

// GovernoForaAte: até quando o captador espera o governo voltar (zero = não está esperando).
func (c *Captador) GovernoForaAte() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cfg.Agora().After(c.foraAte) {
		return time.Time{}
	}
	return c.foraAte
}

func (c *Captador) laco(ctx context.Context, feito chan struct{}) {
	defer close(feito)
	espera := c.cfg.Inicio
	for {
		select {
		case <-ctx.Done():
			return
		case <-c.acordar:
		case <-time.After(espera):
		}
		espera = c.rodada(ctx)
	}
}

// rodada captura os clientes vencidos e diz quanto esperar até a próxima.
func (c *Captador) rodada(ctx context.Context) time.Duration {
	if c.cfg.Pausa() != "" {
		return c.cfg.Ocioso
	}
	if c.cfg.Conexao != nil && !c.cfg.Conexao.Online() {
		return c.cfg.Ocioso
	}
	if !c.GovernoForaAte().IsZero() {
		return c.cfg.Ocioso
	}
	alvos, err := c.cfg.Alvos(ctx)
	if err != nil {
		return c.cfg.Ocioso
	}
	espera := c.cfg.Ocioso
	for _, alvo := range alvos {
		if ctx.Err() != nil {
			return espera
		}
		// Um "Buscar agora" deste cliente em curso: a rodada pula ele.
		trava := c.trava(alvo.ClienteID)
		if !trava.TryLock() {
			continue
		}
		est, err := c.cfg.Repositorio.EstadoCaptura(ctx, alvo.ClienteID, alvo.Ambiente)
		intervalo := c.cfg.Intervalo
		if est.Erro != "" {
			intervalo = c.cfg.IntervaloAposErro
		}
		if err != nil || c.cfg.Agora().Sub(est.UltimaTentativa) < intervalo {
			trava.Unlock()
			continue
		}
		r, err := c.capturarERegistrar(ctx, alvo)
		trava.Unlock()
		switch {
		case err == nil && r.Mais:
			espera = min(espera, time.Minute) // ainda há documentos: volta logo
		case err != nil && c.cfg.GovernoFora(err):
			return c.cfg.Ocioso // governo fora: os outros clientes esperam também
		case err != nil && c.cfg.Conexao != nil && !c.cfg.Conexao.Online():
			return c.cfg.Ocioso // a internet caiu no meio: espera voltar
		}
	}
	return espera
}

// Capturar busca agora as notas de um cliente, até esvaziar (ou o limite de
// páginas): o botão "Buscar agora". Duas capturas do mesmo cliente nunca rodam
// juntas: se a rodada automática está nele, espera ela terminar.
func (c *Captador) Capturar(ctx context.Context, alvo Alvo) (Resultado, error) {
	trava := c.trava(alvo.ClienteID)
	trava.Lock()
	defer trava.Unlock()
	return c.capturarERegistrar(ctx, alvo)
}

// capturarERegistrar faz a captura (com a trava do cliente) e anota a tentativa.
func (c *Captador) capturarERegistrar(ctx context.Context, alvo Alvo) (Resultado, error) {
	r, err := c.capturar(ctx, alvo)
	gravar := context.WithoutCancel(ctx)
	msg, contar := "", true
	if err != nil {
		msg = err.Error()
		switch {
		case c.cfg.GovernoFora(err):
			// Governo fora do ar: não conta como tentativa; a rodada volta a
			// este cliente quando a espera passar.
			c.mu.Lock()
			c.foraAte = c.cfg.Agora().Add(c.cfg.EsperaGovernoFora)
			c.mu.Unlock()
			contar = false
		case c.cfg.Conexao != nil && c.cfg.Conexao.SemInternet(gravar, err):
			contar = false // sem internet: tenta de novo quando voltar
		}
	}
	if contar {
		_ = c.cfg.Repositorio.RegistrarCaptura(gravar, alvo.ClienteID, alvo.Ambiente, c.cfg.Agora(), msg)
	}
	c.cfg.Notificar(Evento{ClienteID: alvo.ClienteID, Novos: r.Novos, Erro: msg})
	return r, err
}

func (c *Captador) capturar(ctx context.Context, alvo Alvo) (Resultado, error) {
	var r Resultado
	est, err := c.cfg.Repositorio.EstadoCaptura(ctx, alvo.ClienteID, alvo.Ambiente)
	if err != nil {
		return r, err
	}
	fonte, err := alvo.Abrir(ctx)
	if err != nil {
		return r, err
	}
	ultimo := est.UltimoNSU
	for pagina := 0; pagina < c.cfg.Paginas; pagina++ {
		if ctx.Err() != nil {
			return r, ctx.Err()
		}
		lote, err := fonte.Buscar(ctx, ultimo)
		if err != nil {
			return r, err
		}
		// Só o que vem depois do último NSU (se o governo repetir o último, para).
		var docs []Recebido
		for _, d := range lote.Documentos {
			if d.NSU > ultimo {
				docs = append(docs, Preparar(d, alvo.Documento))
			}
		}
		if len(docs) == 0 {
			return r, nil
		}
		maior := lote.MaiorNSU()
		novos, err := c.cfg.Repositorio.GuardarLote(context.WithoutCancel(ctx), alvo.ClienteID, alvo.Ambiente, docs, maior)
		if err != nil {
			return r, fmt.Errorf("guardar as notas recebidas: %w", err)
		}
		r.Novos += novos
		ultimo = maior
	}
	r.Mais = true
	return r, nil
}

func (c *Captador) trava(clienteID int64) *sync.Mutex {
	c.mu.Lock()
	defer c.mu.Unlock()
	t, ok := c.travas[clienteID]
	if !ok {
		t = &sync.Mutex{}
		c.travas[clienteID] = t
	}
	return t
}
