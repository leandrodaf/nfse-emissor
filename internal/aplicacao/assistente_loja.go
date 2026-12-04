package aplicacao

import (
	"errors"
	"os"
	"os/user"
	"strings"
)

// Assistente de IA na edição da loja (Mac App Store e Microsoft Store).
//
// A Apple não aceita app que escreve na configuração de outros apps (regra
// 2.5.2; e o App Sandbox nem deixa), e no MSIX da Microsoft Store um arquivo
// novo criado em %APPDATA% fica virtualizado: o Claude Desktop não o veria.
// Por isso, na loja, "Conectar" não escreve nada: mostra o trecho exato, o
// arquivo onde colar e os passos. O resto do assistente (servidor local,
// níveis, confirmação, atividade, "Funcionando") é igual.

// errConfigDeOutrosAppsNaLoja: Conectar/Desconectar na edição da loja.
var errConfigDeOutrosAppsNaLoja = errors.New(`na edição da loja o Notefy não mexe na configuração de outros apps: use "Como conectar" e cole o trecho no assistente`)

// Formatos da conexão manual.
const fmtComando = "comando" // comando para rodar no Terminal (Claude Code)

// AliasMSIX é o apelido de execução (uap5:AppExecutionAlias) declarado em
// build/windows/msix/AppxManifest.xml. No MSIX o .exe fica em
// C:\Program Files\WindowsApps\…, que outros apps não podem executar; o
// apelido fica em %LOCALAPPDATA%\Microsoft\WindowsApps e esse pode.
const AliasMSIX = "notefy.exe"

// ConexaoManual: o que a pessoa copia e onde cola (edição da loja).
type ConexaoManual struct {
	// Formato: "json", "toml" ou "comando".
	Formato string `json:"formato"`
	// Arquivo onde colar ("" quando é um comando no Terminal).
	Arquivo string `json:"arquivo"`
	// Trecho exato para copiar.
	Trecho string `json:"trecho"`
	// Passos, em ordem.
	Passos []string `json:"passos"`
	// Remover: como tirar o Notefy do assistente depois.
	Remover string `json:"remover"`
}

// pastaInicioReal: a pasta do usuário de verdade. No App Sandbox do macOS o
// HOME aponta para o contêiner do app (~/Library/Containers/<id>/Data); a
// conta do sistema (getpwuid) continua dizendo /Users/<nome>, que é onde os
// outros assistentes guardam a configuração. Variável para os testes.
var pastaInicioReal = func() (string, error) {
	if u, err := user.Current(); err == nil && u.HomeDir != "" {
		return u.HomeDir, nil
	}
	return os.UserHomeDir()
}

// executavelParaAssistente: o comando que o assistente vai iniciar ("<exe> mcp").
func (a *App) executavelParaAssistente() string {
	exe := executavel()
	if a.cfg.Loja {
		return comandoNaLoja(exe, sistema, os.Getenv("LOCALAPPDATA"))
	}
	return exe
}

// comandoNaLoja troca o .exe do pacote MSIX pelo apelido de execução.
func comandoNaLoja(exe, so, localAppData string) string {
	if so == "windows" && localAppData != "" && strings.Contains(strings.ToLower(exe), `\windowsapps\`) {
		return strings.TrimRight(localAppData, `\`) + `\Microsoft\WindowsApps\` + AliasMSIX
	}
	return exe
}

// appsAssistenteNaLoja monta os cartões sem ler nem escrever arquivos de
// outros apps: todos aparecem (não dá para saber o que está instalado de
// dentro do sandbox) e "conectado" é quem já falou com o Notefy.
func (a *App) appsAssistenteNaLoja() []AppAssistente {
	nome, exe := nomeServidorMCP(a.cfg.Perfil), a.executavelParaAssistente()
	var lista []AppAssistente
	for _, ap := range appsMCPCom(pastaInicioReal) {
		x := AppAssistente{Chave: ap.chave, Nome: ap.nome, Descricao: ap.descricao, DepoisDeConectar: ap.depois, Instalado: true,
			Manual: conexaoManual(ap, nome, exe, a.cfg.Perfil)}
		x.Testado = a.testadoEm(ap.chave)
		x.Conectado = x.Testado != ""
		lista = append(lista, x)
	}
	return lista
}

// conexaoManual monta o trecho e os passos de um assistente.
func conexaoManual(ap appMCP, nome, exe, perfil string) *ConexaoManual {
	if ap.cli != "" {
		return &ConexaoManual{Formato: fmtComando, Trecho: comandoClaudeCode(nome, exe, perfil),
			Passos:  []string{ap.abrir, ap.depois},
			Remover: "Para desconectar, rode no Terminal: claude mcp remove --scope user " + nome}
	}
	if ap.formato == fmtTOML {
		return &ConexaoManual{Formato: fmtTOML, Arquivo: ap.arquivo, Trecho: blocoTOML(nome, exe, perfil),
			Passos: []string{ap.abrir,
				"Cole o trecho no fim do arquivo. Se já houver um bloco [mcp_servers." + nome + "], troque-o por este.",
				"Salve o arquivo. " + ap.depois},
			Remover: "Para desconectar, apague do arquivo o bloco [mcp_servers." + nome + "] (e o [mcp_servers." + nome + ".env], se houver)."}
	}
	return &ConexaoManual{Formato: fmtJSON, Arquivo: ap.arquivo, Trecho: configJSON(nome, exe, perfil),
		Passos: []string{ap.abrir,
			`Se o arquivo estiver vazio (ou não existir), cole o trecho inteiro. Se ele já tiver "mcpServers", cole só a entrada "` + nome + `" dentro dele, separada das outras por vírgula.`,
			"Salve o arquivo. " + ap.depois},
		Remover: `Para desconectar, apague a entrada "` + nome + `" de "mcpServers" no mesmo arquivo.`}
}
