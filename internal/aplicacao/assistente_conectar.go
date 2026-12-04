package aplicacao

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/leandrodaf/nfse-emissor/internal/acesso"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Conectar o Notefy aos assistentes de IA com um clique: o app escreve a
// configuração MCP de cada um (guardando uma cópia do arquivo antes) e mostra
// quando o assistente falou de verdade com o Notefy ("testado"). Na edição da
// loja ele não escreve nada: mostra o trecho para copiar (assistente_loja.go).

// nivelAtinge diz se o nível tem ao menos o poder do mínimo.
func nivelAtinge(nivel, minimo string) bool {
	return slices.Index(niveisAssistente, nivel) >= slices.Index(niveisAssistente, minimo)
}

func podeEmitir(nivel string) bool { return nivelAtinge(nivel, NivelEmitir) }

// AppAssistente é um cartão "Conectar" na tela.
type AppAssistente struct {
	Chave     string `json:"chave"`
	Nome      string `json:"nome"`
	Descricao string `json:"descricao"`
	Instalado bool   `json:"instalado"`
	Conectado bool   `json:"conectado"`
	// Desatualizado: a configuração aponta para outro lugar (o Notefy mudou de pasta).
	Desatualizado bool `json:"desatualizado"`
	// Testado: quando o assistente falou com o Notefy pela última vez ("" = nunca).
	Testado string `json:"testado"`
	// DepoisDeConectar: o que fazer para valer (ex.: reabrir o app).
	DepoisDeConectar string `json:"depoisDeConectar"`
	// Manual: na edição da loja, o trecho para a pessoa colar (nil fora dela).
	Manual *ConexaoManual `json:"manual,omitempty"`
}

// formatos de configuração.
const (
	fmtJSON = "json" // {"mcpServers": {...}}
	fmtTOML = "toml" // [mcp_servers.nome]
)

type appMCP struct {
	chave, nome, descricao, depois string
	arquivo                        string
	formato                        string
	// instalado: o app existe neste computador.
	instalado func() bool
	// cli: comando que registra o servidor (Claude Code); vazio = escreve o arquivo.
	cli string
	// clientes: nomes que o app informa ao conectar (clientInfo.name), para o "testado".
	clientes []string
	// abrir: onde a pessoa acha o arquivo (conexão manual, edição da loja).
	abrir string
}

// Pastas do usuário (variáveis para os testes).
var (
	pastaInicio = os.UserHomeDir
	pastaConfig = os.UserConfigDir
	sistema     = runtime.GOOS
)

func existe(caminho string) bool {
	_, err := os.Stat(caminho)
	return err == nil
}

// procurarComando acha um programa no PATH (variável para os testes).
var procurarComando = exec.LookPath

func temComando(nome string) bool {
	_, err := procurarComando(nome)
	return err == nil
}

// appsMCP lista os assistentes conhecidos e onde cada um guarda os servidores MCP.
func appsMCP() []appMCP { return appsMCPCom(pastaInicio) }

// appsMCPCom é o appsMCP a partir de outra pasta do usuário (edição da loja:
// a de verdade, fora do contêiner do App Sandbox).
func appsMCPCom(inicio func() (string, error)) []appMCP {
	home, _ := inicio()
	cfg, _ := pastaConfig()
	claudeDesktop := filepath.Join(cfg, "Claude", "claude_desktop_config.json")
	switch sistema {
	case "darwin":
		claudeDesktop = filepath.Join(home, "Library", "Application Support", "Claude", "claude_desktop_config.json")
	case "windows":
		if d := os.Getenv("APPDATA"); d != "" {
			claudeDesktop = filepath.Join(d, "Claude", "claude_desktop_config.json")
		}
	}
	codexHome := os.Getenv("CODEX_HOME")
	if codexHome == "" {
		codexHome = filepath.Join(home, ".codex")
	}
	chatgptInstalado := func() bool {
		switch sistema {
		case "darwin":
			return existe("/Applications/ChatGPT.app") || existe(filepath.Join(home, "Applications", "ChatGPT.app"))
		case "windows":
			return existe(filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs", "ChatGPT")) ||
				existe(filepath.Join(os.Getenv("LOCALAPPDATA"), "Packages", "OpenAI.ChatGPT-Desktop_2p2nqsd0c76g0"))
		}
		return false
	}
	return []appMCP{
		{chave: "claude-desktop", nome: "Claude Desktop", formato: fmtJSON, arquivo: claudeDesktop,
			descricao: "O app do Claude para computador. O jeito mais fácil.",
			depois:    "Feche o Claude Desktop por completo e abra de novo.",
			instalado: func() bool { return existe(filepath.Dir(claudeDesktop)) },
			clientes:  []string{"claude-ai", "claude desktop"},
			abrir:     "No Claude Desktop, abra Configurações (Settings) → Desenvolvedor (Developer) → Editar configuração (Edit Config): é o arquivo abaixo."},
		{chave: "chatgpt-codex", nome: "ChatGPT Desktop e Codex", formato: fmtTOML, arquivo: filepath.Join(codexHome, "config.toml"),
			descricao: "O app do ChatGPT para computador e o Codex usam a mesma configuração.",
			depois:    "Feche o ChatGPT (ou o Codex) por completo e abra de novo.",
			instalado: func() bool { return existe(codexHome) || chatgptInstalado() || temComando("codex") },
			clientes:  []string{"codex", "chatgpt", "openai"},
			abrir:     "Abra (ou crie) o arquivo abaixo num editor de texto."},
		{chave: "claude-code", nome: "Claude Code", formato: fmtJSON, arquivo: filepath.Join(home, ".claude.json"), cli: "claude",
			descricao: "O Claude no terminal e nos editores (VS Code, JetBrains).",
			depois:    "Abra uma conversa nova no Claude Code.",
			instalado: func() bool { return temComando("claude") || existe(filepath.Join(home, ".claude.json")) },
			clientes:  []string{"claude-code"},
			abrir:     "Abra o Terminal e rode o comando abaixo: ele registra o Notefy no Claude Code."},
		{chave: "cursor", nome: "Cursor", formato: fmtJSON, arquivo: filepath.Join(home, ".cursor", "mcp.json"),
			descricao: "Editor com IA.",
			depois:    "Reabra o Cursor e ligue o Notefy em Settings → MCP, se pedir.",
			instalado: func() bool { return existe(filepath.Join(home, ".cursor")) },
			clientes:  []string{"cursor"},
			abrir:     "No Cursor, abra Settings → MCP → Add new global MCP server: é o arquivo abaixo."},
	}
}

// appsAssistente monta os cartões (instalados primeiro).
func (a *App) appsAssistente() []AppAssistente {
	if a.cfg.Loja {
		return a.appsAssistenteNaLoja()
	}
	nome, exe := nomeServidorMCP(a.cfg.Perfil), executavel()
	var lista []AppAssistente
	for _, ap := range appsMCP() {
		x := AppAssistente{Chave: ap.chave, Nome: ap.nome, Descricao: ap.descricao, DepoisDeConectar: ap.depois, Instalado: ap.instalado()}
		if cmd, ok := comandoConfigurado(ap, nome); ok {
			x.Conectado = true
			x.Desatualizado = cmd != exe
		}
		x.Testado = a.testadoEm(ap.chave)
		lista = append(lista, x)
	}
	slices.SortStableFunc(lista, func(p, q AppAssistente) int {
		switch {
		case p.Instalado == q.Instalado:
			return 0
		case p.Instalado:
			return -1
		}
		return 1
	})
	return lista
}

// testadoEm: quando o assistente falou com o Notefy pela última vez ("" = nunca).
func (a *App) testadoEm(chave string) string {
	if v, _ := a.banco.Configuracao(a.ctx, "assistente.visto."+chave); v != "" {
		if t, err := time.Parse(time.RFC3339, v); err == nil {
			return quandoFoi(t)
		}
	}
	return ""
}

func quandoFoi(t time.Time) string {
	d := time.Since(t)
	switch {
	case d < 2*time.Minute:
		return "agora há pouco"
	case d < time.Hour:
		return fmt.Sprintf("há %d minutos", int(d.Minutes()))
	case d < 24*time.Hour:
		return "hoje às " + t.In(time.Local).Format("15:04")
	}
	return "em " + t.In(time.Local).Format("02/01/2006")
}

// marcarVisto: o assistente falou com o Notefy (vira o selo "testado").
func (a *App) marcarVisto(clientInfo string) {
	n := strings.ToLower(clientInfo)
	for _, ap := range appsMCP() {
		for _, c := range ap.clientes {
			// "claude-ai" não pode casar com "claude-code" e vice-versa: compara o nome exato ou o prefixo.
			if n == c || strings.HasPrefix(n, c) {
				_ = a.banco.DefinirConfiguracao(a.ctx, "assistente.visto."+ap.chave, time.Now().UTC().Format(time.RFC3339))
				return
			}
		}
	}
}

// ConectarAssistente escreve a configuração do Notefy no assistente escolhido.
func (a *App) ConectarAssistente(chave string) Resultado {
	if err := a.exigir(acesso.Configurar); err != nil {
		return falha(err)
	}
	if err := a.pronto(); err != nil {
		return falha(err)
	}
	if a.cfg.Loja {
		return falha(errConfigDeOutrosAppsNaLoja)
	}
	i := slices.IndexFunc(appsMCP(), func(x appMCP) bool { return x.chave == chave })
	if i < 0 {
		return falha(errors.New("assistente desconhecido"))
	}
	ap := appsMCP()[i]
	nome, exe, perfil := nomeServidorMCP(a.cfg.Perfil), executavel(), a.cfg.Perfil
	var err error
	switch {
	case ap.cli != "" && temComando(ap.cli):
		err = conectarPorCLI(ap.cli, nome, exe, perfil)
	case ap.formato == fmtTOML:
		err = gravarTOML(ap.arquivo, nome, exe, perfil)
	default:
		err = gravarJSON(ap.arquivo, nome, exe, perfil)
	}
	if err != nil {
		return falha(err)
	}
	_ = a.auditar(a.ctx, a.nomeDeQuem(), "Conectou o assistente "+ap.nome+" ao Notefy", 0, 0, ap.arquivo)
	return Resultado{OK: true}
}

// DesconectarAssistente tira o Notefy da configuração do assistente.
func (a *App) DesconectarAssistente(chave string) Resultado {
	if err := a.exigir(acesso.Configurar); err != nil {
		return falha(err)
	}
	if err := a.pronto(); err != nil {
		return falha(err)
	}
	if a.cfg.Loja {
		return falha(errConfigDeOutrosAppsNaLoja)
	}
	i := slices.IndexFunc(appsMCP(), func(x appMCP) bool { return x.chave == chave })
	if i < 0 {
		return falha(errors.New("assistente desconhecido"))
	}
	ap := appsMCP()[i]
	nome := nomeServidorMCP(a.cfg.Perfil)
	var err error
	switch {
	case ap.cli != "" && temComando(ap.cli):
		err = exec.Command(ap.cli, "mcp", "remove", "--scope", "user", nome).Run()
	case ap.formato == fmtTOML:
		err = removerTOML(ap.arquivo, nome)
	default:
		err = removerJSON(ap.arquivo, nome)
	}
	if err != nil {
		return falha(err)
	}
	_ = a.auditar(a.ctx, a.nomeDeQuem(), "Desconectou o assistente "+ap.nome+" do Notefy", 0, 0, ap.arquivo)
	return Resultado{OK: true}
}

// ---------- Formatos ----------

// guardarCopia salva o arquivo original ao lado antes da primeira mudança.
func guardarCopia(arq string, b []byte) {
	copia := arq + ".antes-do-notefy"
	if !existe(copia) {
		_ = os.WriteFile(copia, b, 0o600)
	}
}

func lerJSON(arq string) (map[string]any, []byte, error) {
	cfg := map[string]any{}
	b, err := os.ReadFile(arq)
	if errors.Is(err, os.ErrNotExist) {
		return cfg, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	if strings.TrimSpace(string(b)) == "" {
		return cfg, b, nil
	}
	if err := json.Unmarshal(b, &cfg); err != nil {
		return nil, nil, fmt.Errorf("a configuração em %s está com erro: não mexi nela", arq)
	}
	return cfg, b, nil
}

func escreverJSON(arq string, cfg map[string]any, original []byte) error {
	if err := os.MkdirAll(filepath.Dir(arq), 0o700); err != nil {
		return err
	}
	if original != nil {
		guardarCopia(arq, original)
	}
	b, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return escreverAtomico(arq, append(b, '\n'))
}

func escreverAtomico(arq string, b []byte) error {
	modo := os.FileMode(0o600)
	if st, err := os.Stat(arq); err == nil {
		modo = st.Mode().Perm()
	}
	tmp := arq + ".notefy-tmp"
	if err := os.WriteFile(tmp, b, modo); err != nil {
		return err
	}
	return os.Rename(tmp, arq)
}

func gravarJSON(arq, nome, exe, perfil string) error {
	cfg, original, err := lerJSON(arq)
	if err != nil {
		return err
	}
	servidores, _ := cfg["mcpServers"].(map[string]any)
	if servidores == nil {
		servidores = map[string]any{}
	}
	servidores[nome] = entradaMCP(exe, perfil)
	cfg["mcpServers"] = servidores
	return escreverJSON(arq, cfg, original)
}

func removerJSON(arq, nome string) error {
	cfg, original, err := lerJSON(arq)
	if err != nil || original == nil {
		return err
	}
	servidores, _ := cfg["mcpServers"].(map[string]any)
	if servidores == nil || servidores[nome] == nil {
		return nil
	}
	delete(servidores, nome)
	return escreverJSON(arq, cfg, original)
}

// tomlTexto escreve uma string básica do TOML (aspas e barras escapadas).
func tomlTexto(s string) string { return strconv.Quote(s) }

func blocoTOML(nome, exe, perfil string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "[mcp_servers.%s]\ncommand = %s\nargs = [\"mcp\"]\n", nome, tomlTexto(exe))
	if perfil != "" {
		fmt.Fprintf(&b, "\n[mcp_servers.%s.env]\nNFSE_EMISSOR_PERFIL = %s\n", nome, tomlTexto(perfil))
	}
	return b.String()
}

// semBlocoTOML tira as tabelas [mcp_servers.nome] e [mcp_servers.nome.*].
func semBlocoTOML(texto, nome string) string {
	var out []string
	dentro := false
	for _, l := range strings.Split(texto, "\n") {
		t := strings.TrimSpace(l)
		if strings.HasPrefix(t, "[") {
			cab := strings.Trim(t, "[] ")
			dentro = cab == "mcp_servers."+nome || strings.HasPrefix(cab, "mcp_servers."+nome+".")
		}
		if !dentro {
			out = append(out, l)
		}
	}
	return strings.TrimRight(strings.Join(out, "\n"), "\n")
}

func gravarTOML(arq, nome, exe, perfil string) error {
	b, err := os.ReadFile(arq)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(arq), 0o700); err != nil {
		return err
	}
	if b != nil {
		guardarCopia(arq, b)
	}
	texto := semBlocoTOML(string(b), nome)
	if texto != "" {
		texto += "\n\n"
	}
	return escreverAtomico(arq, []byte(texto+blocoTOML(nome, exe, perfil)))
}

func removerTOML(arq, nome string) error {
	b, err := os.ReadFile(arq)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	guardarCopia(arq, b)
	return escreverAtomico(arq, []byte(semBlocoTOML(string(b), nome)+"\n"))
}

// comandoConfigurado diz se o assistente já tem o Notefy e para qual executável.
func comandoConfigurado(ap appMCP, nome string) (string, bool) {
	if ap.formato == fmtTOML {
		b, err := os.ReadFile(ap.arquivo)
		if err != nil {
			return "", false
		}
		dentro := false
		for _, l := range strings.Split(string(b), "\n") {
			t := strings.TrimSpace(l)
			if strings.HasPrefix(t, "[") {
				dentro = strings.Trim(t, "[] ") == "mcp_servers."+nome
				continue
			}
			if dentro && strings.HasPrefix(t, "command") {
				_, v, _ := strings.Cut(t, "=")
				if s, err := strconv.Unquote(strings.TrimSpace(v)); err == nil {
					return s, true
				}
				return strings.Trim(strings.TrimSpace(v), `"'`), true
			}
		}
		return "", false
	}
	cfg, _, err := lerJSON(ap.arquivo)
	if err != nil {
		return "", false
	}
	servidores, _ := cfg["mcpServers"].(map[string]any)
	e, _ := servidores[nome].(map[string]any)
	if e == nil {
		return "", false
	}
	cmd, _ := e["command"].(string)
	return cmd, true
}

// conectarPorCLI usa o próprio "claude mcp add" (o Claude Code reescreve o
// ~/.claude.json o tempo todo; mexer no arquivo com ele aberto é arriscado).
func conectarPorCLI(cli, nome, exe, perfil string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	_ = exec.CommandContext(ctx, cli, "mcp", "remove", "--scope", "user", nome).Run()
	args := []string{"mcp", "add", "--scope", "user"}
	if perfil != "" {
		args = append(args, "-e", "NFSE_EMISSOR_PERFIL="+perfil)
	}
	args = append(args, nome, "--", exe, "mcp")
	if out, err := exec.CommandContext(ctx, cli, args...).CombinedOutput(); err != nil {
		return fmt.Errorf("o Claude Code recusou: %s", strings.TrimSpace(string(out)))
	}
	return nil
}
