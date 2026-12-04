package assistente

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// OpcoesPonte configuram a ponte stdio ↔ app.
type OpcoesPonte struct {
	// Pasta de dados do perfil (onde o app grava assistente.json).
	Pasta string
	// AbrirApp abre o Notefy quando ele está fechado (nil = não abre).
	AbrirApp func() error
	// Espera máxima pelo app abrir (padrão 45 s).
	Espera time.Duration
	// Local: lado do assistente (nil = stdin/stdout).
	Local mcp.Transport
}

// Ponte liga o assistente (stdio) ao Notefy aberto (HTTP local com chave).
//
// Os clientes de MCP mais comuns (Claude Desktop, Claude Code, Cursor…)
// iniciam um programa e falam por stdin/stdout. A ponte é esse programa: ela
// só repassa as mensagens, sem interpretar nada. Toda regra fica no app.
func Ponte(ctx context.Context, op OpcoesPonte) error {
	c, err := esperarApp(ctx, op)
	if err != nil {
		return err
	}
	remoto := &mcp.StreamableClientTransport{
		Endpoint:   c.URL(),
		HTTPClient: &http.Client{Transport: comChave{chave: c.Chave}},
		MaxRetries: 3,
	}
	local := op.Local
	if local == nil {
		local = &mcp.StdioTransport{}
	}
	ladoApp, err := remoto.Connect(ctx)
	if err != nil {
		return fmt.Errorf("conectar ao Notefy: %w", err)
	}
	defer ladoApp.Close()
	ladoIA, err := local.Connect(ctx)
	if err != nil {
		return err
	}
	defer ladoIA.Close()

	erros := make(chan error, 2)
	go func() { erros <- repassar(ctx, ladoIA, ladoApp) }()
	go func() { erros <- repassar(ctx, ladoApp, ladoIA) }()
	select {
	case err = <-erros:
	case <-ctx.Done():
		err = ctx.Err()
	}
	if errors.Is(err, mcp.ErrConnectionClosed) || errors.Is(err, context.Canceled) {
		return nil
	}
	return err
}

func repassar(ctx context.Context, de, para mcp.Connection) error {
	for {
		msg, err := de.Read(ctx)
		if err != nil {
			return err
		}
		if err := para.Write(ctx, msg); err != nil {
			return err
		}
	}
}

// esperarApp lê a conexão; com o app fechado, abre e espera ele ficar pronto.
func esperarApp(ctx context.Context, op OpcoesPonte) (Conexao, error) {
	if c, err := LerConexao(op.Pasta); err == nil && escutando(c) {
		return c, nil
	}
	if op.AbrirApp == nil {
		return Conexao{}, ErrAppFechado
	}
	if err := op.AbrirApp(); err != nil {
		return Conexao{}, fmt.Errorf("abrir o Notefy: %w", err)
	}
	espera := op.Espera
	if espera == 0 {
		espera = 45 * time.Second
	}
	limite := time.Now().Add(espera)
	for time.Now().Before(limite) {
		select {
		case <-ctx.Done():
			return Conexao{}, ctx.Err()
		case <-time.After(300 * time.Millisecond):
		}
		if c, err := LerConexao(op.Pasta); err == nil && escutando(c) {
			return c, nil
		}
	}
	return Conexao{}, errors.New("o Notefy não ligou o assistente a tempo: abra o app e confira em Configurações → Assistente de IA")
}

// escutando descarta arquivo velho (app fechou sem apagar).
func escutando(c Conexao) bool {
	conn, err := net.DialTimeout("tcp", "127.0.0.1:"+strconv.Itoa(c.Porta), time.Second)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

// comChave põe a chave em toda requisição ao app.
type comChave struct{ chave string }

func (t comChave) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+t.chave)
	return http.DefaultTransport.RoundTrip(r)
}
