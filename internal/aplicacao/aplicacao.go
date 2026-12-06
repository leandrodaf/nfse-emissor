// Package aplicacao é a camada que o frontend chama (via Wails).
//
// Regra do projeto: o frontend só mostra e coleta texto. Toda decisão —
// validação, regime, formatação de valores, situação do certificado, o que
// falta para emitir — acontece aqui ou nos pacotes de domínio. As respostas já
// vêm prontas para exibir (textos em português, valores formatados) e os
// erros de formulário vêm por campo, com o mesmo nome do campo na tela.
package aplicacao

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/acesso"
	"github.com/leandrodaf/nfse-emissor/internal/ambiente"
	"github.com/leandrodaf/nfse-emissor/internal/atualizacao"
	"github.com/leandrodaf/nfse-emissor/internal/backup"
	"github.com/leandrodaf/nfse-emissor/internal/biometria"
	"github.com/leandrodaf/nfse-emissor/internal/carteiro"
	"github.com/leandrodaf/nfse-emissor/internal/cert/icpbrasil"
	"github.com/leandrodaf/nfse-emissor/internal/cofre"
	"github.com/leandrodaf/nfse-emissor/internal/conexao"
	"github.com/leandrodaf/nfse-emissor/internal/email"
	"github.com/leandrodaf/nfse-emissor/internal/fila"
	"github.com/leandrodaf/nfse-emissor/internal/google"
	"github.com/leandrodaf/nfse-emissor/internal/sefin"
	"github.com/leandrodaf/nfse-emissor/internal/store"
)

// Nome do app na tela. Os nomes internos (pasta de dados, cofre do sistema,
// binário) continuam "nfse-emissor": trocá-los faria o app perder o cofre e
// os dados de quem já usa.
const (
	NomeApp  = "Notefy"
	Autor    = "Leandro Ferreira"
	AutorURL = "https://github.com/leandrodaf"
)

// Config da aplicação. Os campos opcionais existem para os testes.
type Config struct {
	Versao string
	// Perfil separa dados e cofre (ex.: "dev" para desenvolvimento); vazio = uso real.
	Perfil       string
	ArquivoBanco string // vazio = pasta padrão do sistema
	Cofre        *cofre.Cofre
	Agora        func() time.Time
	ICP          *icpbrasil.Conjunto                  // nil = ACs reais da ICP-Brasil
	OpcoesSefin  func(ambiente.Ambiente) sefin.Opcoes // nil = URLs reais do ambiente
	// RotuloAmbiente substitui o texto da faixa de ambiente (ex.: simulador local).
	RotuloAmbiente string
	// Eventos manda avisos para a tela em tempo real (no app: runtime.EventsEmit).
	Eventos func(nome string, dados any)
	// SalvarArquivo abre o "salvar como" e grava o conteúdo; devolve o caminho
	// escolhido ("" se cancelado). No app: diálogo nativo do Wails.
	SalvarArquivo func(nomeSugerido string, conteudo []byte) (string, error)
	// Tempos da fila (zero = padrão da spec). Os testes usam tempos curtos.
	// EnviarEmail substitui o envio SMTP (perfil dev: caixa de saída simulada).
	EnviarEmail func(ctx context.Context, c email.Conta, m email.Mensagem) error
	// EnviarEmailTeste: envio do "e-mail de teste" (vai só para o próprio
	// remetente). nil = EnviarEmail. No simulador ele sai de verdade, para
	// conferir a conta, enquanto os resumos aos clientes ficam simulados.
	EnviarEmailTeste func(ctx context.Context, c email.Conta, m email.Mensagem) error
	// TLSEmail: autoridades para o servidor de e-mail (nil = as do sistema; os testes passam a sua).
	TLSEmail     *tls.Config
	EsperasEmail []time.Duration
	// Google: credenciais do app no Google Cloud (vazio = sem "Entrar com Google").
	Google google.Credenciais
	// GoogleEndpoints: endereços do Google (zero = reais; os testes usam um falso).
	GoogleEndpoints google.Endpoints
	// AbrirNavegador abre um endereço no navegador do sistema (login do Google).
	AbrirNavegador func(url string) error
	// Biometria (Touch ID). nil = a do sistema (só existe no macOS); os testes usam uma falsa.
	Biometria Biometria
	// UltimaVersao busca a última release publicada (no app:
	// atualizacao.Ultima no GitHub). nil = sem aviso de versão nova (testes).
	UltimaVersao func(ctx context.Context) (atualizacao.Release, error)
	// Loja: edição da Mac App Store / Microsoft Store (no app: edicao.Loja,
	// build com -tags loja). A loja atualiza (sem aviso de versão nova nem
	// link para baixar) e o "Conectar" do assistente não escreve na
	// configuração de outros apps: mostra o trecho para copiar.
	Loja bool
	// SondarConexao confere se há internet (no app: conexao.SondarTCP). nil =
	// sem monitor (sempre "com internet"; os testes usam assim ou um falso).
	SondarConexao func(ctx context.Context) error
	// EscolherPasta abre o seletor de pasta do sistema ("" se cancelado).
	EscolherPasta func(titulo string) (string, error)
	// KDFBackup substitui o Argon2 da senha de backup (os testes usam um leve).
	KDFBackup *backup.KDF
	// IntervaloGuardiao: de quanto em quanto tempo o backup automático confere (padrão 1 min).
	IntervaloGuardiao time.Duration
	EsperasFila       []time.Duration
	IntervaloIncerta  time.Duration
	OciosoFila        time.Duration
	// Notas recebidas (distribuição do ADN): espera antes da primeira busca
	// depois de destravar (padrão 1 min) e intervalo entre buscas de um
	// mesmo cliente (padrão distribuicao.IntervaloPadrao).
	InicioRecebidas    time.Duration
	IntervaloRecebidas time.Duration
	// Sessao diz quem está usando (porta acesso.Sessao). nil = SessaoLocal
	// (desktop: uma pessoa por vez). A versão web passa a dela.
	Sessao acesso.Sessao
}

// Biometria pede a digital ao sistema.
type Biometria interface {
	Disponivel() bool
	Autenticar(motivo string) error
}

type biometriaDoSistema struct{}

func (biometriaDoSistema) Disponivel() bool               { return biometria.Disponivel() }
func (biometriaDoSistema) Autenticar(motivo string) error { return biometria.Autenticar(motivo) }

// App é o serviço exposto ao frontend. Seguro para várias goroutines (o
// Wails chama cada método numa goroutine própria).
type App struct {
	cfg    Config
	sessao acesso.Sessao
	// trocarSenha: a pessoa da sessão entrou com senha definida por um administrador.
	trocarSenha atomic.Bool
	relogio     relogio
	ativo       computadorAtivo
	ctx         context.Context
	iniciar     sync.Once
	banco       *store.Store
	pasta       string // pasta dos dados (banco)
	erroBanco   error

	filaMu sync.Mutex
	fila   *fila.Fila
	// honMu serializa fechamento e ajustes de honorário.
	honMu sync.Mutex

	// Carteiro (fila de e-mails) e preparador dos resumos.
	carteiroMu      sync.Mutex
	carteiro        *carteiro.Carteiro
	sinalResumos    chan struct{}
	pararPreparador context.CancelFunc
	preparadorFeito chan struct{}
	resumosMu       sync.Mutex

	// Backup automático (guardião) e restauração.
	caminhoBanco string
	backupMu     sync.Mutex
	backupPedido atomic.Int64 // hora (UnixNano) do pedido de backup depois de lote/fechamento
	// decisaoBackupMu: configurar (que já faz a primeira cópia) e a rodada do
	// guardião não se cruzam. Sem isso o guardião decidia "não há cópia ainda"
	// enquanto a primeira saía, e fazia outra logo em seguida.
	decisaoBackupMu sync.Mutex
	guardiaoMu      sync.Mutex
	pararGuardiao   context.CancelFunc
	guardiaoFeito   chan struct{}

	google *google.Google // nil = build sem login do Google

	// producaoTestada: hora do último teste de conexão OK em produção, por
	// cliente. Substitui a nota de teste na troca para produção quando a
	// produção restrita do município está fora do ar. Só na memória.
	producaoTestadaMu sync.Mutex
	producaoTestada   map[int64]time.Time

	conexao *conexao.Monitor // nil = sem monitor

	// Assistente de IA (MCP): servidor local, pedidos de emissão e painel.
	assist estadoAssistente

	// Notas recebidas: captador da distribuição do ADN.
	recebidas estadoRecebidas
}

// Nova cria a aplicação; o banco é aberto em Iniciar.
func Nova(cfg Config) *App {
	if cfg.Agora == nil {
		cfg.Agora = time.Now
	}
	if cfg.Cofre == nil {
		cfg.Cofre = cofre.Novo(cfg.Perfil)
	}
	if cfg.Biometria == nil {
		cfg.Biometria = biometriaDoSistema{}
	}
	if cfg.EnviarEmail == nil {
		cfg.EnviarEmail = func(ctx context.Context, c email.Conta, m email.Mensagem) error {
			return email.Enviar(ctx, c, m, cfg.TLSEmail)
		}
	}
	if cfg.OpcoesSefin == nil {
		cfg.OpcoesSefin = func(a ambiente.Ambiente) sefin.Opcoes { return sefin.Opcoes{Ambiente: a} }
	}
	if cfg.Sessao == nil {
		cfg.Sessao = &acesso.SessaoLocal{}
	}
	a := &App{cfg: cfg, sessao: cfg.Sessao, ctx: context.Background()}
	if cfg.SondarConexao != nil {
		a.conexao = conexao.Novo(conexao.Opcoes{Sondar: cfg.SondarConexao, AoMudar: a.aoMudarConexao})
	}
	if cfg.Google.Disponivel() {
		a.google = google.Novo(cfg.Google, cfg.GoogleEndpoints, nil)
	}
	return a
}

// Iniciar abre o banco. O Wails chama no startup; os testes chamam direto.
// É função (e não método) para não ser exposta ao frontend pelo Wails, que
// publica todos os métodos exportados de App.
func Iniciar(a *App, ctx context.Context) {
	a.iniciar.Do(func() {
		a.ctx = ctx
		caminho := a.cfg.ArquivoBanco
		if caminho == "" {
			dir, err := PastaDados(a.cfg.Perfil)
			if err != nil {
				a.erroBanco = err
				return
			}
			caminho = filepath.Join(dir, "nfse.db")
		}
		if err := os.MkdirAll(filepath.Dir(caminho), 0o700); err != nil {
			a.erroBanco = fmt.Errorf("criar a pasta de dados: %w", err)
			return
		}
		a.pasta, a.caminhoBanco = filepath.Dir(caminho), caminho
		a.banco, a.erroBanco = store.Abrir(ctx, caminho)
		if a.conexao != nil {
			a.conexao.Iniciar(ctx)
		}
		if a.erroBanco == nil {
			// Cancelamento que estava sendo enviado quando o app fechou: incerto.
			a.erroBanco = a.banco.RecuperarEventos(ctx)
		}
		if a.erroBanco == nil {
			// O assistente escuta mesmo com o app bloqueado: assim ele avisa
			// "destrave o Notefy" em vez de parecer quebrado.
			a.ligarAssistenteSeConfigurado()
		}
	})
}

// Encerrar para a fila, fecha o banco e apaga a chave do cofre da memória.
func Encerrar(a *App) {
	a.desligarAssistente()
	if a.conexao != nil {
		a.conexao.Parar()
	}
	a.pararCaptador()
	a.desligarGuardiao()
	a.pararCarteiro()
	a.pararFila()
	a.cfg.Cofre.Fechar()
	if a.banco != nil {
		_ = a.banco.Fechar()
	}
}

// PastaDados é onde ficam o banco e os dados do app, sempre numa pasta LOCAL
// (nunca sincronizada): Windows %LOCALAPPDATA%, macOS ~/Library/Application
// Support, Linux $XDG_DATA_HOME ou ~/.local/share.
func PastaDados(perfil string) (string, error) {
	var base string
	switch runtime.GOOS {
	case "windows":
		base = os.Getenv("LOCALAPPDATA")
	case "darwin":
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		base = filepath.Join(home, "Library", "Application Support")
	default:
		base = os.Getenv("XDG_DATA_HOME")
		if base == "" {
			home, err := os.UserHomeDir()
			if err != nil {
				return "", err
			}
			base = filepath.Join(home, ".local", "share")
		}
	}
	if base == "" {
		return "", errors.New("não foi possível achar a pasta de dados do usuário")
	}
	nome := "nfse-emissor"
	if perfil != "" {
		nome += "-" + perfil
	}
	return filepath.Join(base, nome), nil
}

// PerfilValido aceita só letras minúsculas, dígitos e hífen (vira nome de pasta).
func PerfilValido(perfil string) bool {
	if len(perfil) > 20 {
		return false
	}
	for _, r := range perfil {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '-' {
			return false
		}
	}
	return true
}

// ErrCofreFechado é devolvido por qualquer operação com dados antes da senha mestra.
var ErrCofreFechado = errors.New("o app está bloqueado: digite a senha mestra")

// pronto confere banco aberto e cofre destrancado.
func (a *App) pronto() error {
	if a.erroBanco != nil {
		return fmt.Errorf("o banco de dados não abriu: %w", a.erroBanco)
	}
	if a.banco == nil {
		return errors.New("o app ainda está iniciando")
	}
	if !a.cfg.Cofre.Aberto() {
		return ErrCofreFechado
	}
	return nil
}
