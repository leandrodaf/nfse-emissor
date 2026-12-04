package aplicacao

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/ambiente"
	"github.com/leandrodaf/nfse-emissor/internal/assistente"
	"github.com/leandrodaf/nfse-emissor/internal/formato"
	"github.com/leandrodaf/nfse-emissor/internal/revisao"
)

// Assistente de IA (MCP): a contadora cola uma conversa no Claude (ou outro
// assistente) e ele lança, revisa e — conforme a configuração — emite as notas.
//
// Camadas de proteção, da mais externa para a mais interna:
//  1. Desligado por padrão; liga nas Configurações.
//  2. Porta só local + chave sorteada + bloqueio de navegador (pacote assistente).
//  3. App bloqueado (senha mestra) = assistente não vê nem faz nada.
//  4. Nível de acesso: só consultar, lançar rascunhos ou também emitir. O
//     assistente nem enxerga as ferramentas acima do nível.
//  5. Mesmas verificações da tela: bloqueios nunca são pulados, perguntas da
//     revisão precisam das palavras da usuária, a revisão é refeita na hora
//     de emitir e o "código da revisão" garante que sai exatamente o lote que
//     a usuária viu.
//  6. Emissão: confirmada numa janela do próprio app (padrão) ou no chat. No
//     chat, se o assistente sabe perguntar direto à pessoa (elicitation do MCP),
//     é ela quem digita a quantidade — a IA não tem como responder por ela.
//     Acima do teto de valor a confirmação volta sempre para o app.
//  7. Limite de ritmo, registro de uso (auditoria) com as palavras da usuária
//     e "desconectar todos" (troca a chave na hora).

// Evento que a tela escuta para abrir a janela de confirmação do assistente.
const EventoAssistente = "assistente:pedido"

// Níveis de acesso do assistente.
const (
	NivelConsultar = "consultar"
	NivelLancar    = "lancar"
	NivelEmitir    = "emitir"
	// NivelConfigurar: também cadastra clientes, serviços, planos e e-mails.
	// Senhas e certificados nunca passam pelo chat (o assistente abre a tela).
	NivelConfigurar = "configurar"
)

// niveisAssistente em ordem crescente de poder.
var niveisAssistente = []string{NivelConsultar, NivelLancar, NivelEmitir, NivelConfigurar}

// Onde a emissão pedida pelo assistente é confirmada.
const (
	EmissaoNoApp  = "app"
	EmissaoNoChat = "chat"
)

const (
	cfgAssistLigado  = "assistente.ligado"
	cfgAssistNivel   = "assistente.nivel"
	cfgAssistEmissao = "assistente.emissao"
	cfgAssistTeto    = "assistente.teto" // centavos; 0 = sem teto

	// Teto padrão para confirmar no chat: acima disso, sempre no app.
	tetoPadrao = 500000 // R$ 5.000,00
	// Quanto tempo um pedido de emissão espera a confirmação no app.
	validadePedido = 30 * time.Minute
)

// ConfigAssistente como a tela edita.
type ConfigAssistente struct {
	Ligado  bool   `json:"ligado"`
	Nivel   string `json:"nivel"`
	Emissao string `json:"emissao"`
	// Teto em reais ("5.000,00"); acima dele a confirmação é sempre no app. "" = sem teto.
	Teto string `json:"teto"`
}

type configAssist struct {
	ligado  bool
	nivel   string
	emissao string
	teto    int64
}

func (a *App) lerConfigAssistente(ctx context.Context) (configAssist, error) {
	c := configAssist{nivel: NivelEmitir, emissao: EmissaoNoApp, teto: tetoPadrao}
	v, err := a.banco.Configuracao(ctx, cfgAssistLigado)
	if err != nil {
		return c, err
	}
	c.ligado = v == "1"
	if v, _ := a.banco.Configuracao(ctx, cfgAssistNivel); slices.Contains(niveisAssistente, v) {
		c.nivel = v
	}
	if v, _ := a.banco.Configuracao(ctx, cfgAssistEmissao); v == EmissaoNoChat {
		c.emissao = v
	}
	if v, _ := a.banco.Configuracao(ctx, cfgAssistTeto); v != "" {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil && n >= 0 {
			c.teto = n
		}
	}
	return c, nil
}

// estado do assistente dentro do App.
type estadoAssistente struct {
	mu       sync.Mutex
	servidor *assistente.Servidor
	mcp      *servidorMCP
	pedidos  map[string]*pedidoEmissao
	// emitirMu serializa conferência + enfileiramento das emissões do assistente.
	emitirMu sync.Mutex
}

// ---------- Liga e desliga ----------

// ligarAssistenteSeConfigurado: no início, liga se estava ligado.
func (a *App) ligarAssistenteSeConfigurado() {
	if a.banco == nil {
		return
	}
	c, err := a.lerConfigAssistente(a.ctx)
	if err != nil || !c.ligado {
		return
	}
	_ = a.ligarAssistente(c)
}

func (a *App) ligarAssistente(c configAssist) error {
	a.assist.mu.Lock()
	defer a.assist.mu.Unlock()
	if a.assist.mcp == nil {
		a.assist.mcp = novoServidorMCP(a)
	}
	a.assist.mcp.aplicarNivel(c.nivel)
	if a.assist.servidor != nil {
		return nil
	}
	s, err := assistente.Ligar(a.assist.mcp.srv, a.pasta)
	if err != nil {
		return err
	}
	a.assist.servidor = s
	return nil
}

func (a *App) desligarAssistente() {
	a.assist.mu.Lock()
	s := a.assist.servidor
	a.assist.servidor = nil
	pedidos := a.assist.pedidos
	a.assist.pedidos = nil
	a.assist.mu.Unlock()
	for _, p := range pedidos {
		p.decidir(decisaoPedido{erro: "o assistente foi desligado no app"})
	}
	if s != nil {
		s.Desligar()
	}
	a.avisarAssistente()
}

// ---------- Tela: Configurações → Assistente de IA ----------

// TelaAssistente é a seção do assistente nas Configurações.
type TelaAssistente struct {
	Config ConfigAssistente `json:"config"`
	// Rodando: servidor local escutando.
	Rodando bool `json:"rodando"`
	// Como conectar (prontos para copiar).
	ComandoClaudeCode string `json:"comandoClaudeCode"`
	ConfigJSON        string `json:"configJson"`
	// ClaudeDesktop: o app do Claude está instalado (dá para conectar com um clique).
	ClaudeDesktop          bool   `json:"claudeDesktop"`
	ClaudeDesktopConectado bool   `json:"claudeDesktopConectado"`
	Conectados             []AssistenteConectado `json:"conectados"`
	Atividade              []AtividadeAssistente `json:"atividade"`
	Niveis                 []Opcao               `json:"niveis"`
	Emissoes               []Opcao               `json:"emissoes"`
	// Exemplo de mensagem para colar no assistente.
	Exemplo string `json:"exemplo"`
}

// AssistenteConectado é um assistente que falou com o app nesta sessão.
type AssistenteConectado struct {
	Nome        string `json:"nome"`
	UltimoUso   string `json:"ultimoUso"`
	Ferramentas int    `json:"ferramentas"`
}

// AtividadeAssistente é uma linha do que o assistente fez.
type AtividadeAssistente struct {
	Quando     string `json:"quando"`
	Assistente string `json:"assistente"`
	Acao       string `json:"acao"`
	Detalhe    string `json:"detalhe"`
	Ok         bool   `json:"ok"`
}

// Assistente monta a seção das Configurações.
func (a *App) Assistente() (*TelaAssistente, error) {
	if err := a.pronto(); err != nil {
		return nil, err
	}
	c, err := a.lerConfigAssistente(a.ctx)
	if err != nil {
		return nil, err
	}
	t := &TelaAssistente{
		Config: ConfigAssistente{Ligado: c.ligado, Nivel: c.nivel, Emissao: c.emissao},
		Niveis: []Opcao{
			{Valor: NivelConsultar, Rotulo: "Só consultar (clientes, notas, fila)"},
			{Valor: NivelLancar, Rotulo: "Consultar e lançar rascunhos"},
			{Valor: NivelEmitir, Rotulo: "Lançar e pedir emissão"},
			{Valor: NivelConfigurar, Rotulo: "Tudo, inclusive configurar"},
		},
		Emissoes: []Opcao{
			{Valor: EmissaoNoApp, Rotulo: "Confirmar numa janela do Notefy (mais seguro)"},
			{Valor: EmissaoNoChat, Rotulo: "Confirmar no próprio chat"},
		},
		Conectados: []AssistenteConectado{}, Atividade: []AtividadeAssistente{},
		Exemplo: "Lança as notas dessa conversa no Notefy:\n\n[cole aqui a conversa do WhatsApp]",
	}
	if c.teto > 0 {
		t.Config.Teto = formato.Decimal(c.teto)
	}
	a.assist.mu.Lock()
	t.Rodando = a.assist.servidor != nil
	m := a.assist.mcp
	a.assist.mu.Unlock()
	if m != nil {
		t.Conectados, t.Atividade = m.painel()
	}
	exe, perfil := executavel(), a.cfg.Perfil
	t.ComandoClaudeCode = comandoClaudeCode(nomeServidorMCP(perfil), exe, perfil)
	t.ConfigJSON = configJSON(nomeServidorMCP(perfil), exe, perfil)
	if arq := arquivoClaudeDesktop(); arq != "" {
		if _, err := os.Stat(filepath.Dir(arq)); err == nil {
			t.ClaudeDesktop = true
			t.ClaudeDesktopConectado = claudeDesktopTem(arq, nomeServidorMCP(perfil))
		}
	}
	return t, nil
}

// SalvarAssistente grava a configuração e liga/desliga o servidor. Passar a
// confirmar emissões no chat é a opção menos protegida: pede a senha mestra.
func (a *App) SalvarAssistente(f ConfigAssistente, senhaMestra string) Resultado {
	if err := a.pronto(); err != nil {
		return falha(err)
	}
	atual, err := a.lerConfigAssistente(a.ctx)
	if err != nil {
		return falha(err)
	}
	if !slices.Contains(niveisAssistente, f.Nivel) {
		return errosCampo(map[string]string{"nivel": "escolha o que o assistente pode fazer"})
	}
	if f.Emissao != EmissaoNoApp && f.Emissao != EmissaoNoChat {
		return errosCampo(map[string]string{"emissao": "escolha onde confirmar a emissão"})
	}
	var teto int64
	if s := strings.TrimSpace(f.Teto); s != "" {
		v, err := formato.LerCentesimos(s)
		if err != nil || v < 0 {
			return errosCampo(map[string]string{"teto": "valor inválido (ex.: 5.000,00)"})
		}
		teto = v
	}
	afrouxou := f.Ligado && podeEmitir(f.Nivel) && f.Emissao == EmissaoNoChat &&
		(atual.emissao != EmissaoNoChat || !podeEmitir(atual.nivel) || (teto == 0 && atual.teto != 0) || teto > atual.teto && atual.teto != 0)
	if afrouxou {
		if senhaMestra == "" {
			return errosCampo(map[string]string{"senha": "confirmar emissões no chat é menos protegido: digite a senha mestra"})
		}
		if err := a.cfg.Cofre.ConferirSenha(senhaMestra); err != nil {
			return errosCampo(map[string]string{"senha": err.Error()})
		}
	}
	ligado := "0"
	if f.Ligado {
		ligado = "1"
	}
	for k, v := range map[string]string{cfgAssistLigado: ligado, cfgAssistNivel: f.Nivel,
		cfgAssistEmissao: f.Emissao, cfgAssistTeto: strconv.FormatInt(teto, 10)} {
		if err := a.banco.DefinirConfiguracao(a.ctx, k, v); err != nil {
			return falha(err)
		}
	}
	_ = a.banco.Auditar(a.ctx, usuarioDoSistema(), "Configurou o assistente de IA", 0, 0,
		fmt.Sprintf("ligado=%v nível=%s emissão=%s teto=%s", f.Ligado, f.Nivel, f.Emissao, formato.Reais(teto)))
	if !f.Ligado {
		a.desligarAssistente()
		return Resultado{OK: true}
	}
	if err := a.ligarAssistente(configAssist{ligado: true, nivel: f.Nivel, emissao: f.Emissao, teto: teto}); err != nil {
		return falha(err)
	}
	return Resultado{OK: true}
}

// DesconectarAssistentes troca a chave: todo assistente conectado cai na hora
// (a ponte relê a chave nova na próxima vez que o assistente iniciar).
func (a *App) DesconectarAssistentes() Resultado {
	if err := a.pronto(); err != nil {
		return falha(err)
	}
	c, err := a.lerConfigAssistente(a.ctx)
	if err != nil {
		return falha(err)
	}
	a.desligarAssistente()
	a.assist.mu.Lock()
	a.assist.mcp = nil // esquece sessões e atividade
	a.assist.mu.Unlock()
	_ = a.banco.Auditar(a.ctx, usuarioDoSistema(), "Desconectou todos os assistentes de IA (chave trocada)", 0, 0, "")
	if c.ligado {
		if err := a.ligarAssistente(c); err != nil {
			return falha(err)
		}
	}
	return Resultado{OK: true}
}

// ConectarClaudeDesktop acrescenta o Notefy ao claude_desktop_config.json
// (guarda uma cópia do arquivo antes). O Claude Desktop precisa ser reaberto.
func (a *App) ConectarClaudeDesktop() Resultado {
	if err := a.pronto(); err != nil {
		return falha(err)
	}
	arq := arquivoClaudeDesktop()
	if arq == "" {
		return falha(errors.New("não encontrei o Claude Desktop neste computador"))
	}
	if err := os.MkdirAll(filepath.Dir(arq), 0o700); err != nil {
		return falha(err)
	}
	cfg := map[string]any{}
	if b, err := os.ReadFile(arq); err == nil && len(strings.TrimSpace(string(b))) > 0 {
		if err := json.Unmarshal(b, &cfg); err != nil {
			return falha(errors.New("o arquivo de configuração do Claude Desktop está com erro: não mexi nele"))
		}
		_ = os.WriteFile(arq+".antes-do-notefy", b, 0o600)
	}
	servidores, _ := cfg["mcpServers"].(map[string]any)
	if servidores == nil {
		servidores = map[string]any{}
	}
	servidores[nomeServidorMCP(a.cfg.Perfil)] = entradaMCP(executavel(), a.cfg.Perfil)
	cfg["mcpServers"] = servidores
	b, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return falha(err)
	}
	if err := os.WriteFile(arq, b, 0o600); err != nil {
		return falha(err)
	}
	_ = a.banco.Auditar(a.ctx, usuarioDoSistema(), "Conectou o Claude Desktop ao assistente", 0, 0, arq)
	return Resultado{OK: true}
}

// nivelAtinge diz se o nível tem ao menos o poder do mínimo.
func nivelAtinge(nivel, minimo string) bool {
	return slices.Index(niveisAssistente, nivel) >= slices.Index(niveisAssistente, minimo)
}

func podeEmitir(nivel string) bool { return nivelAtinge(nivel, NivelEmitir) }

func nomeServidorMCP(perfil string) string {
	if perfil == "" {
		return "notefy"
	}
	return "notefy-" + perfil
}

func executavel() string {
	exe, err := os.Executable()
	if err != nil {
		return "nfse-emissor"
	}
	if r, err := filepath.EvalSymlinks(exe); err == nil {
		exe = r
	}
	return exe
}

func entradaMCP(exe, perfil string) map[string]any {
	e := map[string]any{"command": exe, "args": []string{"mcp"}}
	if perfil != "" {
		e["env"] = map[string]string{"NFSE_EMISSOR_PERFIL": perfil}
	}
	return e
}

func configJSON(nome, exe, perfil string) string {
	b, _ := json.MarshalIndent(map[string]any{"mcpServers": map[string]any{nome: entradaMCP(exe, perfil)}}, "", "  ")
	return string(b)
}

func comandoClaudeCode(nome, exe, perfil string) string {
	env := ""
	if perfil != "" {
		env = " -e NFSE_EMISSOR_PERFIL=" + perfil
	}
	return fmt.Sprintf("claude mcp add --scope user%s %s -- %q mcp", env, nome, exe)
}

// arquivoClaudeDesktop: onde o Claude Desktop guarda os servidores MCP.
func arquivoClaudeDesktop() string {
	switch runtime.GOOS {
	case "darwin":
		home, err := os.UserHomeDir()
		if err != nil {
			return ""
		}
		return filepath.Join(home, "Library", "Application Support", "Claude", "claude_desktop_config.json")
	case "windows":
		if d := os.Getenv("APPDATA"); d != "" {
			return filepath.Join(d, "Claude", "claude_desktop_config.json")
		}
		return ""
	default:
		d, err := os.UserConfigDir()
		if err != nil {
			return ""
		}
		return filepath.Join(d, "Claude", "claude_desktop_config.json")
	}
}

func claudeDesktopTem(arq, nome string) bool {
	b, err := os.ReadFile(arq)
	if err != nil {
		return false
	}
	var cfg struct {
		MCPServers map[string]json.RawMessage `json:"mcpServers"`
	}
	return json.Unmarshal(b, &cfg) == nil && cfg.MCPServers[nome] != nil
}

// ---------- Pedidos de emissão (confirmação no app) ----------

// Tipos de pedido do assistente.
const (
	PedidoDeEmissao = "emissao"
	PedidoDeAmbiente = "ambiente"
)

// PedidoEmissao é o que a janela de confirmação mostra: uma emissão ou a
// troca de ambiente de um cliente (testes ↔ produção).
type PedidoEmissao struct {
	ID          string       `json:"id"`
	Tipo        string       `json:"tipo"`
	// ParaProducao: no pedido de ambiente, true = passar para produção.
	ParaProducao bool `json:"paraProducao"`
	ClienteID   int64        `json:"clienteId"`
	Cliente     string       `json:"cliente"`
	Assistente  string       `json:"assistente"`
	Ambiente    InfoAmbiente `json:"ambiente"`
	Notas       []NotaLinha  `json:"notas"`
	Quantidade  int          `json:"quantidade"`
	Total       string       `json:"total"`
	Motivo      string       `json:"motivo"` // por que veio para o app (ex.: acima do teto)
	CriadoEm    string       `json:"criadoEm"`
	ExpiraEm    string       `json:"expiraEm"`
	Confirmacao string       `json:"confirmacao"`
	// ExigeDigitar: em produção, a pessoa digita a quantidade (como na revisão).
	ExigeDigitar bool `json:"exigeDigitar"`
}

type decisaoPedido struct {
	emissao ResultadoEmissao
	recusou bool
	erro    string
}

type pedidoEmissao struct {
	tela   PedidoEmissao
	codigo string
	expira time.Time
	feito  chan struct{}
	once   sync.Once
	res    decisaoPedido
}

func (p *pedidoEmissao) decidir(d decisaoPedido) {
	p.once.Do(func() {
		p.res = d
		close(p.feito)
	})
}

// PedidosDoAssistente lista os pedidos de emissão esperando a pessoa.
func (a *App) PedidosDoAssistente() []PedidoEmissao {
	lista := []PedidoEmissao{}
	if a.pronto() != nil {
		return lista
	}
	a.limparPedidosVencidos()
	a.assist.mu.Lock()
	defer a.assist.mu.Unlock()
	for _, p := range a.assist.pedidos {
		lista = append(lista, p.tela)
	}
	slices.SortFunc(lista, func(x, y PedidoEmissao) int { return strings.Compare(x.CriadoEm, y.CriadoEm) })
	return lista
}

// DecidirPedido: a pessoa confirma (ou recusa) na janela do app. Em produção
// quantidadeDigitada tem de bater com o número de notas.
func (a *App) DecidirPedido(id string, aprovar bool, quantidadeDigitada int) ResultadoEmissao {
	if err := a.pronto(); err != nil {
		return ResultadoEmissao{Erro: err.Error()}
	}
	a.assist.mu.Lock()
	p := a.assist.pedidos[id]
	a.assist.mu.Unlock()
	if p == nil {
		return ResultadoEmissao{Erro: "esse pedido não existe mais (expirou ou já foi decidido)"}
	}
	usuario := usuarioDoSistema()
	if !aprovar {
		_ = a.banco.Auditar(a.ctx, usuario, "Recusou o pedido do assistente", p.tela.ClienteID, 0,
			p.tela.Assistente+" · "+p.tela.Confirmacao)
		a.encerrarPedido(id, decisaoPedido{recusou: true})
		return ResultadoEmissao{OK: true}
	}
	if p.tela.Tipo == PedidoDeAmbiente {
		r := a.MudarAmbiente(p.tela.ClienteID, p.tela.ParaProducao)
		if r.OK {
			_ = a.banco.Auditar(a.ctx, usuario, "Troca de ambiente confirmada no app (pedido do assistente)", p.tela.ClienteID, 0, p.tela.Confirmacao)
		}
		res := ResultadoEmissao{OK: r.OK, Erro: r.Erro}
		a.encerrarPedido(id, decisaoPedido{emissao: res, erro: r.Erro})
		return res
	}
	if p.tela.ExigeDigitar && quantidadeDigitada != p.tela.Quantidade {
		return ResultadoEmissao{Erro: fmt.Sprintf("para emitir em PRODUÇÃO, digite a quantidade de notas: %d", p.tela.Quantidade)}
	}
	r := a.emitirConferido(p.tela.ClienteID, p.codigo, p.tela.Quantidade,
		usuario+" (no app, a pedido de "+p.tela.Assistente+")")
	a.encerrarPedido(id, decisaoPedido{emissao: r, erro: r.Erro})
	return r
}

func (a *App) encerrarPedido(id string, d decisaoPedido) {
	a.assist.mu.Lock()
	p := a.assist.pedidos[id]
	delete(a.assist.pedidos, id)
	a.assist.mu.Unlock()
	if p != nil {
		p.decidir(d)
	}
	a.avisarAssistente()
}

func (a *App) limparPedidosVencidos() {
	agora := time.Now()
	var vencidos []string
	a.assist.mu.Lock()
	for id, p := range a.assist.pedidos {
		if agora.After(p.expira) {
			vencidos = append(vencidos, id)
		}
	}
	a.assist.mu.Unlock()
	for _, id := range vencidos {
		a.encerrarPedido(id, decisaoPedido{erro: "o pedido expirou sem confirmação no app"})
	}
}

func (a *App) criarPedido(tela PedidoEmissao, codigo string) *pedidoEmissao {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	agora := time.Now()
	tela.ID = hex.EncodeToString(b)
	tela.CriadoEm = agora.Format(time.RFC3339)
	tela.ExpiraEm = agora.Add(validadePedido).In(time.Local).Format("15:04")
	p := &pedidoEmissao{tela: tela, codigo: codigo, expira: agora.Add(validadePedido), feito: make(chan struct{})}
	a.assist.mu.Lock()
	if a.assist.pedidos == nil {
		a.assist.pedidos = map[string]*pedidoEmissao{}
	}
	// Um pedido de cada tipo por cliente: o novo substitui o anterior.
	var antigos []string
	for id, x := range a.assist.pedidos {
		if x.tela.ClienteID == tela.ClienteID && x.tela.Tipo == tela.Tipo {
			antigos = append(antigos, id)
		}
	}
	a.assist.pedidos[tela.ID] = p
	a.assist.mu.Unlock()
	for _, id := range antigos {
		a.encerrarPedido(id, decisaoPedido{erro: "substituído por um pedido mais novo do mesmo cliente"})
	}
	a.avisarAssistente()
	return p
}

func (a *App) pedido(id string) *pedidoEmissao {
	a.assist.mu.Lock()
	defer a.assist.mu.Unlock()
	return a.assist.pedidos[id]
}

func (a *App) avisarAssistente() {
	if a.cfg.Eventos != nil {
		a.cfg.Eventos(EventoAssistente, nil)
	}
}

// ---------- Emissão conferida ----------

// codigoRevisao é a impressão digital das notas prontas: muda se qualquer
// nota, valor, tomador, serviço ou o ambiente mudar.
func codigoRevisao(itens []itemInterno, amb ambiente.Ambiente) (string, []int64) {
	h := sha256.New()
	fmt.Fprintf(h, "amb=%s\n", amb.Codigo())
	var ids []int64
	for _, it := range itens {
		if it.situacao != revisao.Pronta {
			continue
		}
		n := it.nota
		ids = append(ids, n.ID)
		fmt.Fprintf(h, "%d|%s|%d|%d|%q|%s|%q|%q\n", n.ID, n.DataServico.Format("2006-01-02"), n.Valor,
			n.ServicoID, n.Descricao, n.TomadorDoc, n.TomadorNome, n.TomadorEmail)
	}
	return strings.ToUpper(hex.EncodeToString(h.Sum(nil))[:10]), ids
}

// emitirConferido refaz a revisão e só enfileira se as notas prontas forem
// exatamente as do código (nada mudou desde que a pessoa viu o resumo).
func (a *App) emitirConferido(clienteID int64, codigo string, quantidade int, usuario string) ResultadoEmissao {
	a.assist.emitirMu.Lock()
	defer a.assist.emitirMu.Unlock()
	if aviso := a.reconciliacaoPendente(a.ctx); aviso != "" {
		return ResultadoEmissao{Erro: aviso}
	}
	itens, cli, err := a.revisar(a.ctx, clienteID)
	if err != nil {
		return ResultadoEmissao{Erro: err.Error()}
	}
	atual, ids := codigoRevisao(itens, cli.Ambiente)
	if len(ids) == 0 {
		return ResultadoEmissao{Erro: "nenhuma nota pronta para emitir (responda as perguntas ou corrija os bloqueios)"}
	}
	if !strings.EqualFold(strings.TrimSpace(codigo), atual) {
		return ResultadoEmissao{Erro: "as notas mudaram desde a revisão (código diferente): revise de novo e mostre o resumo atualizado"}
	}
	if quantidade != len(ids) {
		return ResultadoEmissao{Erro: fmt.Sprintf("a quantidade confirmada (%d) não bate com as notas prontas (%d)", quantidade, len(ids))}
	}
	k, err := a.banco.Enfileirar(a.ctx, clienteID, ids)
	if err != nil {
		return ResultadoEmissao{Erro: err.Error()}
	}
	for _, id := range ids {
		_ = a.banco.Auditar(a.ctx, usuario, "Emissão confirmada (assistente de IA)", clienteID, id, a.infoAmbiente(cli.Ambiente).Rotulo)
	}
	a.acordarFila()
	return ResultadoEmissao{OK: true, Enfileiradas: k}
}
