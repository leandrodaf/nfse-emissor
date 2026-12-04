// Package assistente liga o Notefy a assistentes de IA (Claude e outros) pelo
// Model Context Protocol (MCP).
//
// Desenho de segurança:
//
//   - O servidor só escuta em 127.0.0.1, numa porta sorteada a cada vez que liga.
//   - Toda requisição precisa da chave (Bearer) sorteada na hora (32 bytes),
//     comparada em tempo constante. A chave e a porta ficam num arquivo da
//     pasta de dados com permissão 600 (só o usuário do computador lê).
//   - Host diferente de 127.0.0.1/localhost e qualquer Origin de navegador são
//     recusados (proteção contra DNS rebinding e páginas web maliciosas).
//   - "Desconectar todos" troca a chave: quem estava conectado cai na hora.
//   - Quem decide o que cada ferramenta pode fazer é o app (pacote aplicacao):
//     aqui só há transporte, chave e a ponte stdio.
package assistente

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// ArquivoConexao é o nome do arquivo (na pasta de dados) com porta e chave.
const ArquivoConexao = "assistente.json"

// Caminho do endpoint MCP no servidor local.
const caminhoMCP = "/mcp"

// Conexao é o que a ponte precisa para falar com o app aberto.
type Conexao struct {
	Porta int    `json:"porta"`
	Chave string `json:"chave"`
	PID   int    `json:"pid"`
}

// URL do endpoint MCP.
func (c Conexao) URL() string { return "http://127.0.0.1:" + strconv.Itoa(c.Porta) + caminhoMCP }

// Servidor HTTP local do MCP.
type Servidor struct {
	mu      sync.Mutex
	srv     *http.Server
	ln      net.Listener
	conexao Conexao
	arquivo string
}

// Ligar começa a escutar e grava o arquivo de conexão. mcpSrv é o servidor
// MCP já com as ferramentas do app.
func Ligar(mcpSrv *mcp.Server, pasta string) (*Servidor, error) {
	chave, err := novaChave()
	if err != nil {
		return nil, err
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("abrir a porta local do assistente: %w", err)
	}
	s := &Servidor{ln: ln, arquivo: filepath.Join(pasta, ArquivoConexao)}
	s.conexao = Conexao{Porta: ln.Addr().(*net.TCPAddr).Port, Chave: chave, PID: os.Getpid()}

	mh := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return mcpSrv },
		&mcp.StreamableHTTPOptions{SessionTimeout: 2 * time.Hour})
	mux := http.NewServeMux()
	mux.Handle(caminhoMCP, Proteger(chave, s.conexao.Porta, mh))
	s.srv = &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second}

	if err := gravarConexao(s.arquivo, s.conexao); err != nil {
		_ = ln.Close()
		return nil, err
	}
	go func() { _ = s.srv.Serve(ln) }()
	return s, nil
}

// Conexao atual (porta e chave).
func (s *Servidor) Conexao() Conexao {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.conexao
}

// Desligar fecha as conexões e apaga o arquivo de conexão.
func (s *Servidor) Desligar() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.srv == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_ = s.srv.Shutdown(ctx)
	_ = s.srv.Close()
	s.srv = nil
	// Só apaga se o arquivo ainda é deste processo (outro app pode ter ligado depois).
	if c, err := LerConexao(filepath.Dir(s.arquivo)); err == nil && c.Chave == s.conexao.Chave {
		_ = os.Remove(s.arquivo)
	}
}

// Proteger exige a chave, Host local e nenhuma Origin de navegador.
func Proteger(chave string, porta int, h http.Handler) http.Handler {
	hostsOK := map[string]bool{
		"127.0.0.1:" + strconv.Itoa(porta): true,
		"localhost:" + strconv.Itoa(porta): true,
	}
	esperado := []byte("Bearer " + chave)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !hostsOK[strings.ToLower(r.Host)] {
			http.Error(w, "host não permitido", http.StatusForbidden)
			return
		}
		// Um assistente de IA não manda Origin; um navegador sempre manda em
		// requisições entre sites. Página web nenhuma fala com o Notefy.
		if r.Header.Get("Origin") != "" || r.Header.Get("Sec-Fetch-Site") == "cross-site" {
			http.Error(w, "origem não permitida", http.StatusForbidden)
			return
		}
		if subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), esperado) != 1 {
			// Pausa curta: tentar adivinhar a chave fica inviável (e já é 256 bits).
			time.Sleep(200 * time.Millisecond)
			http.Error(w, "chave do assistente inválida: reconecte pelo Notefy", http.StatusUnauthorized)
			return
		}
		h.ServeHTTP(w, r)
	})
}

func novaChave() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// gravarConexao grava atomicamente com permissão 600.
func gravarConexao(arquivo string, c Conexao) error {
	b, err := json.Marshal(c)
	if err != nil {
		return err
	}
	tmp := arquivo + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return fmt.Errorf("gravar a conexão do assistente: %w", err)
	}
	if err := os.Rename(tmp, arquivo); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("gravar a conexão do assistente: %w", err)
	}
	return nil
}

// ErrAppFechado: não há Notefy aberto com o assistente ligado.
var ErrAppFechado = errors.New("o Notefy não está aberto com o assistente ligado")

// LerConexao lê porta e chave do app aberto.
func LerConexao(pasta string) (Conexao, error) {
	var c Conexao
	b, err := os.ReadFile(filepath.Join(pasta, ArquivoConexao))
	if errors.Is(err, os.ErrNotExist) {
		return c, ErrAppFechado
	}
	if err != nil {
		return c, err
	}
	if err := json.Unmarshal(b, &c); err != nil || c.Porta == 0 || c.Chave == "" {
		return c, errors.New("arquivo de conexão do assistente inválido")
	}
	return c, nil
}
