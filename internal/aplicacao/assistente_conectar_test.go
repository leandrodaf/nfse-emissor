package aplicacao

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// casaFalsa troca a pasta do usuário por uma temporária (nada real é tocado).
func casaFalsa(t *testing.T) string {
	t.Helper()
	casa := t.TempDir()
	velhoInicio, velhoConfig, velhoSistema, velhoCmd := pastaInicio, pastaConfig, sistema, procurarComando
	pastaInicio = func() (string, error) { return casa, nil }
	pastaConfig = func() (string, error) { return filepath.Join(casa, ".config"), nil }
	sistema = "linux"
	procurarComando = func(string) (string, error) { return "", errors.New("sem") }
	t.Setenv("CODEX_HOME", "")
	t.Cleanup(func() {
		pastaInicio, pastaConfig, sistema, procurarComando = velhoInicio, velhoConfig, velhoSistema, velhoCmd
	})
	return casa
}

func TestTOMLDoCodexPreservaOResto(t *testing.T) {
	casa := casaFalsa(t)
	arq := filepath.Join(casa, ".codex", "config.toml")
	_ = os.MkdirAll(filepath.Dir(arq), 0o700)
	original := "model = \"gpt-5\"\n\n[mcp_servers.outro]\ncommand = \"x\"\n\n[mcp_servers.notefy]\ncommand = \"/velho/caminho\"\nargs = [\"mcp\"]\n\n[mcp_servers.notefy.env]\nA = \"1\"\n\n[profiles.rapido]\nmodel = \"o4\"\n"
	if err := os.WriteFile(arq, []byte(original), 0o600); err != nil {
		t.Fatal(err)
	}
	exe := `C:\Program Files\Notefy\notefy.exe`
	for range 2 { // conectar de novo não duplica
		if err := gravarTOML(arq, "notefy", exe, ""); err != nil {
			t.Fatal(err)
		}
	}
	b, _ := os.ReadFile(arq)
	s := string(b)
	if strings.Count(s, "[mcp_servers.notefy]") != 1 || strings.Contains(s, "/velho/caminho") || strings.Contains(s, "[mcp_servers.notefy.env]") {
		t.Fatalf("bloco do Notefy:\n%s", s)
	}
	for _, resto := range []string{`model = "gpt-5"`, "[mcp_servers.outro]", "[profiles.rapido]", `model = "o4"`} {
		if !strings.Contains(s, resto) {
			t.Fatalf("perdeu %q:\n%s", resto, s)
		}
	}
	ap := appsMCP()[1]
	if cmd, ok := comandoConfigurado(ap, "notefy"); !ok || cmd != exe {
		t.Fatalf("comando lido: %q %v", cmd, ok)
	}
	if c, _ := os.ReadFile(arq + ".antes-do-notefy"); string(c) != original {
		t.Fatal("deveria guardar a cópia do original")
	}
	if err := removerTOML(arq, "notefy"); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(arq); strings.Contains(string(b), "notefy") || !strings.Contains(string(b), "[profiles.rapido]") {
		t.Fatalf("remover:\n%s", b)
	}
}

func TestConectarAssistentes(t *testing.T) {
	casa := casaFalsa(t)
	c := novoCenarioEmissao(t)

	// Claude Desktop com outras configurações: tudo preservado.
	arq := filepath.Join(casa, ".config", "Claude", "claude_desktop_config.json")
	_ = os.MkdirAll(filepath.Dir(arq), 0o700)
	_ = os.WriteFile(arq, []byte(`{"tema":"escuro","mcpServers":{"outro":{"command":"x"}}}`), 0o600)
	apps, _ := c.app.Assistente()
	if apps.Apps[0].Chave != "claude-desktop" || !apps.Apps[0].Instalado || apps.Apps[0].Conectado {
		t.Fatalf("antes: %+v", apps.Apps)
	}
	if r := c.app.ConectarAssistente("claude-desktop"); !r.OK {
		t.Fatal(r)
	}
	var cfg map[string]any
	b, _ := os.ReadFile(arq)
	_ = json.Unmarshal(b, &cfg)
	srv := cfg["mcpServers"].(map[string]any)
	if cfg["tema"] != "escuro" || srv["outro"] == nil || srv["notefy"].(map[string]any)["args"].([]any)[0] != "mcp" {
		t.Fatalf("config: %s", b)
	}

	// Codex/ChatGPT sem arquivo ainda: cria. Cursor: JSON novo.
	if r := c.app.ConectarAssistente("chatgpt-codex"); !r.OK {
		t.Fatal(r)
	}
	if r := c.app.ConectarAssistente("cursor"); !r.OK {
		t.Fatal(r)
	}
	// Claude Code sem o comando "claude": escreve o ~/.claude.json.
	if r := c.app.ConectarAssistente("claude-code"); !r.OK {
		t.Fatal(r)
	}
	tela, _ := c.app.Assistente()
	for _, ap := range tela.Apps {
		if !ap.Conectado || ap.Desatualizado {
			t.Fatalf("%s deveria estar conectado: %+v", ap.Nome, ap)
		}
	}

	// Selo "testado": cada cliente marca só o seu app.
	c.app.marcarVisto("claude-code")
	tela, _ = c.app.Assistente()
	for _, ap := range tela.Apps {
		if (ap.Testado != "") != (ap.Chave == "claude-code") {
			t.Fatalf("testado errado: %+v", ap)
		}
	}

	if r := c.app.DesconectarAssistente("claude-desktop"); !r.OK {
		t.Fatal(r)
	}
	b, _ = os.ReadFile(arq)
	if strings.Contains(string(b), "notefy") || !strings.Contains(string(b), "outro") {
		t.Fatalf("desconectar: %s", b)
	}
	if r := c.app.ConectarAssistente("whatsapp"); r.OK {
		t.Fatal("assistente desconhecido")
	}
}
