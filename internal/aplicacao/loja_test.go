package aplicacao

import (
	"context"
	"encoding/json"
	"io/fs"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/leandrodaf/nfse-emissor/internal/atualizacao"
	"github.com/leandrodaf/nfse-emissor/internal/edicao"
)

// Edição da loja: a loja atualiza. Nada de consultar o GitHub, aviso do dia
// ou "Baixar"; Estado e Configurações → Sobre dizem a edição.
func TestEdicaoDaLojaSemAvisoDeVersao(t *testing.T) {
	var consultas atomic.Int32
	c := novoCenarioEmissao(t, func(cfg *Config) {
		cfg.Versao, cfg.Loja = "1.2.0", true
		cfg.UltimaVersao = func(context.Context) (atualizacao.Release, error) {
			consultas.Add(1)
			return atualizacao.Release{Versao: "9.0.0", URL: "https://github.com/x/releases/tag/v9.0.0"}, nil
		}
	})
	tela, err := c.app.Configuracoes()
	if err != nil {
		t.Fatal(err)
	}
	if tela.Atualizacao.Nova != "" || tela.Atualizacao.URL != "" || tela.Edicao != edicao.NomeLoja {
		t.Fatalf("configurações: %+v / edição %q", tela.Atualizacao, tela.Edicao)
	}
	l, err := c.app.AvisosDoDia()
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range l {
		if a.Tela == "atualizacao" {
			t.Fatalf("aviso de versão nova na loja: %+v", a)
		}
	}
	if consultas.Load() != 0 {
		t.Fatalf("a edição da loja consultou o GitHub %d vezes", consultas.Load())
	}
	if e := c.app.Estado(); e.Edicao != edicao.NomeLoja {
		t.Fatalf("estado: %q", e.Edicao)
	}
}

// Fora da loja (padrão), nada muda: sem rótulo de edição.
func TestEdicaoForaDaLoja(t *testing.T) {
	c := novoCenarioEmissao(t)
	if tela, _ := c.app.Configuracoes(); tela.Edicao != "" {
		t.Fatalf("edição: %q", tela.Edicao)
	}
	if e := c.app.Estado(); e.Edicao != "" {
		t.Fatalf("estado: %q", e.Edicao)
	}
	if tela, _ := c.app.Assistente(); tela.Loja || tela.Apps[0].Manual != nil {
		t.Fatalf("assistente fora da loja: %+v", tela.Apps[0])
	}
}

// Na loja, "Conectar" não escreve em lugar nenhum: mostra o trecho exato, o
// arquivo (na pasta do usuário de verdade, fora do contêiner) e os passos.
func TestAssistenteNaLojaNaoEscreveConfigDeOutrosApps(t *testing.T) {
	conteiner := casaFalsa(t) // HOME do sandbox
	real := t.TempDir()       // /Users/<nome>
	velho := pastaInicioReal
	pastaInicioReal = func() (string, error) { return real, nil }
	t.Cleanup(func() { pastaInicioReal = velho })
	sistema = "darwin"

	c := novoCenarioEmissao(t, func(cfg *Config) { cfg.Loja = true })
	tela, err := c.app.Assistente()
	if err != nil {
		t.Fatal(err)
	}
	if !tela.Loja || len(tela.Apps) != 4 {
		t.Fatalf("tela: loja=%v, %d apps", tela.Loja, len(tela.Apps))
	}
	porChave := map[string]AppAssistente{}
	for _, ap := range tela.Apps {
		if ap.Manual == nil || ap.Manual.Trecho == "" || len(ap.Manual.Passos) < 2 || ap.Manual.Remover == "" {
			t.Fatalf("%s sem conexão manual: %+v", ap.Nome, ap.Manual)
		}
		if !ap.Instalado || ap.Conectado {
			t.Fatalf("%s: na loja todos aparecem e ninguém está conectado antes de falar com o Notefy: %+v", ap.Nome, ap)
		}
		porChave[ap.Chave] = ap
	}

	desk := porChave["claude-desktop"].Manual
	if desk.Formato != "json" || desk.Arquivo != filepath.Join(real, "Library", "Application Support", "Claude", "claude_desktop_config.json") {
		t.Fatalf("Claude Desktop: %+v", desk)
	}
	var cfg map[string]map[string]map[string]any
	if err := json.Unmarshal([]byte(desk.Trecho), &cfg); err != nil || cfg["mcpServers"]["notefy"]["command"] != executavel() {
		t.Fatalf("trecho JSON: %s (%v)", desk.Trecho, err)
	}
	codex := porChave["chatgpt-codex"].Manual
	if codex.Formato != "toml" || codex.Arquivo != filepath.Join(real, ".codex", "config.toml") || !strings.HasPrefix(codex.Trecho, "[mcp_servers.notefy]\n") {
		t.Fatalf("Codex: %+v", codex)
	}
	code := porChave["claude-code"].Manual
	if code.Formato != "comando" || code.Arquivo != "" || !strings.HasPrefix(code.Trecho, "claude mcp add --scope user notefy -- ") {
		t.Fatalf("Claude Code: %+v", code)
	}
	if porChave["cursor"].Manual.Arquivo != filepath.Join(real, ".cursor", "mcp.json") {
		t.Fatalf("Cursor: %+v", porChave["cursor"].Manual)
	}

	for _, chave := range []string{"claude-desktop", "chatgpt-codex", "claude-code", "cursor"} {
		if r := c.app.ConectarAssistente(chave); r.OK || !strings.Contains(r.Erro, "edição da loja") {
			t.Fatalf("Conectar %s na loja: %+v", chave, r)
		}
		if r := c.app.DesconectarAssistente(chave); r.OK {
			t.Fatalf("Desconectar %s na loja: %+v", chave, r)
		}
	}
	for _, pasta := range []string{conteiner, real} {
		_ = filepath.WalkDir(pasta, func(p string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() {
				t.Errorf("a edição da loja escreveu %s", p)
			}
			return nil
		})
	}

	// "Funcionando" vem de o assistente ter falado com o Notefy.
	c.app.marcarVisto("claude-ai")
	tela, _ = c.app.Assistente()
	for _, ap := range tela.Apps {
		if ap.Conectado != (ap.Chave == "claude-desktop") || (ap.Testado != "") != ap.Conectado {
			t.Fatalf("depois de falar: %+v", ap)
		}
	}
}

// MSIX: o .exe dentro de WindowsApps vira o apelido de execução.
func TestComandoNaLoja(t *testing.T) {
	local := `C:\Users\ana\AppData\Local`
	casos := []struct{ exe, so, quer string }{
		{`C:\Program Files\WindowsApps\Notefy_1.6.1.0_x64__abc\nfse-emissor.exe`, "windows", local + `\Microsoft\WindowsApps\notefy.exe`},
		{`C:\Program Files\Notefy\nfse-emissor.exe`, "windows", `C:\Program Files\Notefy\nfse-emissor.exe`},
		{"/Applications/Notefy.app/Contents/MacOS/nfse-emissor", "darwin", "/Applications/Notefy.app/Contents/MacOS/nfse-emissor"},
	}
	for _, c := range casos {
		if got := comandoNaLoja(c.exe, c.so, local); got != c.quer {
			t.Errorf("comandoNaLoja(%q) = %q, quer %q", c.exe, got, c.quer)
		}
	}
}
