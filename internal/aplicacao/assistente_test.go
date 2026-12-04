package aplicacao

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/leandrodaf/nfse-emissor/internal/assistente"
	"github.com/leandrodaf/nfse-emissor/internal/cert/certteste"
)

// conectarIA liga um cliente MCP de verdade ao servidor local do app.
func conectarIA(t *testing.T, c *cenarioEmissao, elicit func(*mcp.ElicitParams) *mcp.ElicitResult) *mcp.ClientSession {
	t.Helper()
	con, err := assistente.LerConexao(c.app.pasta)
	if err != nil {
		t.Fatal(err)
	}
	op := &mcp.ClientOptions{}
	if elicit != nil {
		op.ElicitationHandler = func(_ context.Context, r *mcp.ElicitRequest) (*mcp.ElicitResult, error) {
			return elicit(r.Params), nil
		}
	}
	cli := mcp.NewClient(&mcp.Implementation{Name: "claude-teste"}, op)
	s, err := cli.Connect(context.Background(), &mcp.StreamableClientTransport{Endpoint: con.URL(),
		HTTPClient: &http.Client{Transport: chaveTeste{con.Chave}}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

type chaveTeste struct{ chave string }

func (c chaveTeste) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+c.chave)
	return http.DefaultTransport.RoundTrip(r)
}

// chamar chama a ferramenta e devolve o JSON (ou o texto do erro).
func chamar(t *testing.T, s *mcp.ClientSession, nome string, args any) (map[string]any, string) {
	t.Helper()
	r, err := s.CallTool(context.Background(), &mcp.CallToolParams{Name: nome, Arguments: args})
	if err != nil {
		t.Fatalf("%s: %v", nome, err)
	}
	var texto strings.Builder
	for _, c := range r.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			texto.WriteString(tc.Text)
		}
	}
	if r.IsError {
		return nil, texto.String()
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(texto.String()), &m); err != nil {
		t.Fatalf("%s: resposta não é JSON: %s", nome, texto.String())
	}
	return m, ""
}

func nomesFerramentas(t *testing.T, s *mcp.ClientSession) []string {
	t.Helper()
	r, err := s.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var nomes []string
	for _, f := range r.Tools {
		nomes = append(nomes, f.Name)
	}
	return nomes
}

func ligar(t *testing.T, c *cenarioEmissao, f ConfigAssistente, senha string) {
	t.Helper()
	if r := c.app.SalvarAssistente(f, senha); !r.OK {
		t.Fatalf("ligar assistente: %+v", r)
	}
}

func notaMaria(valor string) map[string]any {
	return map[string]any{"data_servico": hoje(), "valor": valor, "tomador_doc": "529.982.247-25",
		"tomador_nome": "Maria Souza", "trecho_original": "Maria fez corte hj, " + valor}
}

func TestAssistenteSeguranca(t *testing.T) {
	c := novoCenarioEmissao(t)
	if _, err := assistente.LerConexao(c.app.pasta); err == nil {
		t.Fatal("desligado por padrão: não pode haver arquivo de conexão")
	}
	ligar(t, c, ConfigAssistente{Ligado: true, Nivel: NivelConsultar, Emissao: EmissaoNoApp}, "")
	con, err := assistente.LerConexao(c.app.pasta)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		if st, _ := os.Stat(filepath.Join(c.app.pasta, assistente.ArquivoConexao)); st.Mode().Perm() != 0o600 {
			t.Fatalf("permissão do arquivo: %v", st.Mode().Perm())
		}
	}
	corpo := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`
	for nome, ajuste := range map[string]func(*http.Request){
		"sem chave":      func(*http.Request) {},
		"chave errada":   func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+strings.Repeat("0", 64)) },
		"de um site":     func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+con.Chave); r.Header.Set("Origin", "https://site.mal") },
		"host diferente": func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+con.Chave); r.Host = "evil.com" },
	} {
		req, _ := http.NewRequest(http.MethodPost, con.URL(), strings.NewReader(corpo))
		req.Header.Set("Content-Type", "application/json")
		ajuste(req)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized && resp.StatusCode != http.StatusForbidden {
			t.Fatalf("%s: deveria recusar, veio %d", nome, resp.StatusCode)
		}
	}

	s := conectarIA(t, c, nil)
	nomes := strings.Join(nomesFerramentas(t, s), " ")
	if !strings.Contains(nomes, "listar_clientes") || strings.Contains(nomes, "lancar_notas") || strings.Contains(nomes, "emitir_notas") {
		t.Fatalf("nível consultar só vê consulta: %s", nomes)
	}

	// Emitir pelo chat é o modo menos protegido: exige a senha mestra.
	if r := c.app.SalvarAssistente(ConfigAssistente{Ligado: true, Nivel: NivelEmitir, Emissao: EmissaoNoChat}, ""); r.OK || r.Erros["senha"] == "" {
		t.Fatalf("sem senha: %+v", r)
	}
	if r := c.app.SalvarAssistente(ConfigAssistente{Ligado: true, Nivel: NivelEmitir, Emissao: EmissaoNoChat}, "errada errada"); r.OK {
		t.Fatalf("senha errada: %+v", r)
	}
	ligar(t, c, ConfigAssistente{Ligado: true, Nivel: NivelEmitir, Emissao: EmissaoNoChat, Teto: "5.000,00"}, "senha mestra boa")
	if nomes := strings.Join(nomesFerramentas(t, s), " "); !strings.Contains(nomes, "emitir_notas") {
		t.Fatalf("subiu o nível, as ferramentas aparecem na mesma conexão: %s", nomes)
	}

	// App bloqueado: o assistente não vê nada.
	c.app.Bloquear()
	if _, erro := chamar(t, s, "listar_clientes", map[string]any{}); !strings.Contains(erro, "bloqueado") {
		t.Fatalf("bloqueado: %q", erro)
	}
	if r := c.app.AbrirCofre("senha mestra boa"); !r.OK {
		t.Fatal(r)
	}

	// Desconectar todos: a chave muda e a sessão antiga cai.
	if r := c.app.DesconectarAssistentes(); !r.OK {
		t.Fatal(r)
	}
	nova, _ := assistente.LerConexao(c.app.pasta)
	if nova.Chave == con.Chave {
		t.Fatal("a chave deveria mudar")
	}
	if _, err := s.CallTool(context.Background(), &mcp.CallToolParams{Name: "estado_notefy", Arguments: map[string]any{}}); err == nil {
		t.Fatal("sessão antiga deveria cair")
	}

	// Desligar apaga o arquivo.
	ligar(t, c, ConfigAssistente{Ligado: false, Nivel: NivelEmitir, Emissao: EmissaoNoApp}, "")
	if _, err := assistente.LerConexao(c.app.pasta); err == nil {
		t.Fatal("desligado: arquivo deveria sumir")
	}
}

func TestAssistenteLancaRevisaEmiteComJanelaNoApp(t *testing.T) {
	c := novoCenarioEmissao(t)
	id := c.clientePronto(t)
	ligar(t, c, ConfigAssistente{Ligado: true, Nivel: NivelEmitir, Emissao: EmissaoNoApp}, "")
	s := conectarIA(t, c, nil)

	if m, erro := chamar(t, s, "listar_clientes", map[string]any{"busca": "salão"}); erro != "" || len(m["clientes"].([]any)) != 1 {
		t.Fatalf("listar: %v %s", m, erro)
	}

	// Tudo ou nada: uma nota ruim (CPF inválido, serviço inexistente) e nada entra.
	_, erro := chamar(t, s, "lancar_notas", map[string]any{"cliente_id": id, "chave_lote": "zap-1", "notas": []any{
		notaMaria("85,00"),
		map[string]any{"data_servico": hoje(), "valor": "90", "tomador_doc": "111.111.111-11", "tomador_nome": "João", "servico": "Escova"},
	}})
	if !strings.Contains(erro, "nenhuma nota foi gravada") || !strings.Contains(erro, "Nota 2") || !strings.Contains(erro, "'Escova' não existe") {
		t.Fatalf("lote ruim: %q", erro)
	}
	if l, _ := c.app.Lancamento(id); len(l.Rascunhos) != 0 {
		t.Fatal("nada deveria ter sido gravado")
	}

	lote := map[string]any{"cliente_id": id, "chave_lote": "zap-2", "notas": []any{notaMaria("85,00"),
		map[string]any{"data_servico": hoje(), "valor": "120,00", "servico": "corte"}}}
	m, erro := chamar(t, s, "lancar_notas", lote)
	if erro != "" || m["lancadas"].(float64) != 2 {
		t.Fatalf("lançar: %v %s", m, erro)
	}
	// O assistente repetiu o mesmo lote: não duplica.
	if m, _ := chamar(t, s, "lancar_notas", lote); m["ja_lancado"] != true {
		t.Fatalf("repetido: %v", m)
	}
	if l, _ := c.app.Lancamento(id); len(l.Rascunhos) != 2 {
		t.Fatalf("rascunhos: %d", len(l.Rascunhos))
	}

	// Tomador conhecido só aparece depois de emitido; por ora, revisão.
	rev, _ := chamar(t, s, "revisar_lote", map[string]any{"cliente_id": id})
	codigo, _ := rev["codigo_revisao"].(string)
	if rev["prontas"].(float64) != 2 || codigo == "" || !strings.Contains(rev["proximo_passo"].(string), codigo) {
		t.Fatalf("revisão: %v", rev)
	}

	// Código velho (a nota mudou depois da revisão): recusa.
	notaID := int64(m["nota_ids"].([]any)[1].(float64))
	if _, erro := chamar(t, s, "corrigir_rascunho", map[string]any{"cliente_id": id, "nota_id": notaID, "valor": "130,00", "motivo": "ela corrigiu"}); erro != "" {
		t.Fatal(erro)
	}
	if _, erro := chamar(t, s, "emitir_notas", map[string]any{"cliente_id": id, "codigo_revisao": codigo, "quantidade": 2, "palavras_da_contadora": "pode"}); !strings.Contains(erro, "mudaram") {
		t.Fatalf("código velho: %q", erro)
	}
	rev, _ = chamar(t, s, "revisar_lote", map[string]any{"cliente_id": id})
	codigo = rev["codigo_revisao"].(string)

	// Janela no app: a ferramenta espera; a pessoa confirma no Notefy.
	resp := make(chan map[string]any, 1)
	go func() {
		m, erro := chamar(t, s, "emitir_notas", map[string]any{"cliente_id": id, "codigo_revisao": codigo, "quantidade": 2, "palavras_da_contadora": "pode emitir"})
		if erro != "" {
			m = map[string]any{"erro": erro}
		}
		resp <- m
	}()
	var pedidos []PedidoEmissao
	for i := 0; i < 100 && len(pedidos) == 0; i++ {
		time.Sleep(20 * time.Millisecond)
		pedidos = c.app.PedidosDoAssistente()
	}
	if len(pedidos) != 1 || pedidos[0].Quantidade != 2 || pedidos[0].Assistente != "claude-teste" || pedidos[0].Total != "R$ 215,00" {
		t.Fatalf("pedido: %+v", pedidos)
	}
	if r := c.app.DecidirPedido(pedidos[0].ID, true, 0); !r.OK || r.Enfileiradas != 2 {
		t.Fatalf("decidir: %+v", r)
	}
	if m := <-resp; m["emitido"] != true {
		t.Fatalf("resposta da emissão: %v", m)
	}
	esperarEmitidas(t, c, id, 2)

	// Agora a Maria é tomadora conhecida.
	tm, _ := chamar(t, s, "buscar_tomadores", map[string]any{"cliente_id": id, "busca": "maria"})
	if tom := tm["tomadores"].([]any); len(tom) != 1 || tom[0].(map[string]any)["cpf_cnpj"] != "529.982.247-25" {
		t.Fatalf("tomadores: %v", tm)
	}
	if tm, _ := chamar(t, s, "buscar_tomadores", map[string]any{"cliente_id": id, "busca": "joão"}); len(tm["tomadores"].([]any)) != 0 {
		t.Fatalf("busca por nome não pode trazer todos: %v", tm)
	}
	if atv, _ := c.app.Assistente(); len(atv.Atividade) == 0 || len(atv.Conectados) != 1 {
		t.Fatalf("painel: %+v", atv)
	}
}

func esperarEmitidas(t *testing.T, c *cenarioEmissao, id int64, n int) {
	t.Helper()
	for i := 0; i < 300; i++ {
		if r, err := c.app.ResultadoLote(id); err == nil && r.Emitidas == n {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	r, _ := c.app.ResultadoLote(id)
	t.Fatalf("esperava %d emitidas: %+v", n, r)
}

func TestAssistenteConfirmaNoChat(t *testing.T) {
	c := novoCenarioEmissao(t)
	id := c.clientePronto(t)
	ligar(t, c, ConfigAssistente{Ligado: true, Nivel: NivelEmitir, Emissao: EmissaoNoChat, Teto: "100,00"}, "senha mestra boa")

	// Cliente que sabe perguntar à pessoa: ela digita a quantidade.
	digitado := 0
	s := conectarIA(t, c, func(p *mcp.ElicitParams) *mcp.ElicitResult {
		if !strings.Contains(p.Message, "Emitir") {
			return &mcp.ElicitResult{Action: "decline"}
		}
		return &mcp.ElicitResult{Action: "accept", Content: map[string]any{"quantidade": digitado}}
	})
	if _, erro := chamar(t, s, "lancar_notas", map[string]any{"cliente_id": id, "chave_lote": "a", "notas": []any{notaMaria("85,00")}}); erro != "" {
		t.Fatal(erro)
	}
	rev, _ := chamar(t, s, "revisar_lote", map[string]any{"cliente_id": id})
	args := map[string]any{"cliente_id": id, "codigo_revisao": rev["codigo_revisao"], "quantidade": 1}

	// A pessoa digitou outra quantidade: nada sai (a IA não responde por ela).
	digitado = 7
	if m, erro := chamar(t, s, "emitir_notas", args); m["emitido"] != false {
		t.Fatalf("quantidade errada: %v %s", m, erro)
	}
	digitado = 1
	if m, erro := chamar(t, s, "emitir_notas", args); m["emitido"] != true {
		t.Fatalf("confirmado: %v %s", m, erro)
	}
	esperarEmitidas(t, c, id, 1)

	// Acima do teto, mesmo no modo chat, a confirmação vai para a janela do app.
	esperaDecisao = 50 * time.Millisecond
	t.Cleanup(func() { esperaDecisao = 90 * time.Second })
	if _, erro := chamar(t, s, "lancar_notas", map[string]any{"cliente_id": id, "chave_lote": "b", "notas": []any{notaMaria("250,00")}}); erro != "" {
		t.Fatal(erro)
	}
	rev, _ = chamar(t, s, "revisar_lote", map[string]any{"cliente_id": id})
	m, erro := chamar(t, s, "emitir_notas", map[string]any{"cliente_id": id, "codigo_revisao": rev["codigo_revisao"], "quantidade": 1})
	if m["aguardando"] != true || erro != "" {
		t.Fatalf("acima do teto deveria esperar o app: %v %s", m, erro)
	}
	p := c.app.PedidosDoAssistente()
	if len(p) != 1 || !strings.Contains(p[0].Motivo, "teto") {
		t.Fatalf("pedido: %+v", p)
	}
	if r := c.app.DecidirPedido(p[0].ID, false, 0); !r.OK {
		t.Fatal(r)
	}
	if _, erro := chamar(t, s, "acompanhar_pedido", map[string]any{"pedido_id": p[0].ID}); !strings.Contains(erro, "não encontrado") {
		t.Fatalf("pedido recusado some: %q", erro)
	}
}

func TestAssistenteSemPerguntaDiretaExigePalavras(t *testing.T) {
	c := novoCenarioEmissao(t)
	id := c.clientePronto(t)
	ligar(t, c, ConfigAssistente{Ligado: true, Nivel: NivelEmitir, Emissao: EmissaoNoChat}, "senha mestra boa")
	s := conectarIA(t, c, nil)
	if _, erro := chamar(t, s, "lancar_notas", map[string]any{"cliente_id": id, "chave_lote": "a", "notas": []any{notaMaria("85,00")}}); erro != "" {
		t.Fatal(erro)
	}
	rev, _ := chamar(t, s, "revisar_lote", map[string]any{"cliente_id": id})
	args := map[string]any{"cliente_id": id, "codigo_revisao": rev["codigo_revisao"], "quantidade": 1}
	if _, erro := chamar(t, s, "emitir_notas", args); !strings.Contains(erro, "palavras_da_contadora") {
		t.Fatalf("sem palavras: %q", erro)
	}
	args["palavras_da_contadora"] = "pode emitir"
	if m, erro := chamar(t, s, "emitir_notas", args); m["emitido"] != true {
		t.Fatalf("com palavras: %v %s", m, erro)
	}
}

func TestPonteStdio(t *testing.T) {
	c := novoCenarioEmissao(t)
	ligar(t, c, ConfigAssistente{Ligado: true, Nivel: NivelConsultar, Emissao: EmissaoNoApp}, "")
	ladoPonte, ladoIA := mcp.NewInMemoryTransports()
	ctx, cancelar := context.WithCancel(context.Background())
	feito := make(chan error, 1)
	go func() { feito <- assistente.Ponte(ctx, assistente.OpcoesPonte{Pasta: c.app.pasta, Local: ladoPonte}) }()
	cli := mcp.NewClient(&mcp.Implementation{Name: "claude-desktop"}, nil)
	s, err := cli.Connect(context.Background(), ladoIA, nil)
	if err != nil {
		t.Fatal(err)
	}
	if m, erro := chamar(t, s, "estado_notefy", map[string]any{}); erro != "" || m["destravado"] != true {
		t.Fatalf("pela ponte: %v %s", m, erro)
	}
	if s.InitializeResult().Instructions == "" {
		t.Fatal("as regras da casa vão no initialize")
	}
	_ = s.Close()
	cancelar()
	<-feito

	// App fechado e sem como abrir: erro claro.
	ligar(t, c, ConfigAssistente{Ligado: false, Nivel: NivelConsultar, Emissao: EmissaoNoApp}, "")
	if err := assistente.Ponte(context.Background(), assistente.OpcoesPonte{Pasta: c.app.pasta}); err == nil {
		t.Fatal("sem app deveria falhar")
	}
}

func TestAssistenteConfiguraOSistema(t *testing.T) {
	c := novoCenarioEmissao(t)
	ligar(t, c, ConfigAssistente{Ligado: true, Nivel: NivelEmitir, Emissao: EmissaoNoApp}, "")
	s := conectarIA(t, c, nil)
	nomes := strings.Join(nomesFerramentas(t, s), " ")
	if !strings.Contains(nomes, "guia_configuracao") || !strings.Contains(nomes, "abrir_no_notefy") || strings.Contains(nomes, "salvar_cliente") {
		t.Fatalf("sem o nível configurar, só o guia: %s", nomes)
	}
	ligar(t, c, ConfigAssistente{Ligado: true, Nivel: NivelConfigurar, Emissao: EmissaoNoApp}, "")

	g, _ := chamar(t, s, "guia_configuracao", map[string]any{})
	if passos := g["proximos_passos"].([]any); !strings.Contains(passos[len(passos)-1].(string), "Nenhum cliente") {
		t.Fatalf("guia vazio: %v", g)
	}

	// Cliente novo pela conversa.
	if _, erro := chamar(t, s, "salvar_cliente", map[string]any{"razao_social": "Salão da Ana"}); !strings.Contains(erro, "CNPJ") {
		t.Fatalf("sem CNPJ: %q", erro)
	}
	if _, erro := chamar(t, s, "salvar_cliente", map[string]any{"cnpj": "11.222.333/0001-00", "razao_social": "X"}); !strings.Contains(erro, "não salvei") {
		t.Fatalf("CNPJ inválido: %q", erro)
	}
	m, erro := chamar(t, s, "salvar_cliente", map[string]any{"cnpj": "11.222.333/0001-81", "razao_social": "Salão da Ana", "regime": "mei"})
	if erro != "" || !strings.Contains(m["proximo_passo"].(string), "abrir_no_notefy destino=certificado") {
		t.Fatalf("cadastro: %v %s", m, erro)
	}
	id := int64(m["cliente"].(map[string]any)["cliente_id"].(float64))

	// Edição parcial: só o e-mail muda.
	m, _ = chamar(t, s, "salvar_cliente", map[string]any{"cliente_id": id, "email": "ana@example.com"})
	cad := m["cliente"].(map[string]any)["cadastro"].(map[string]any)
	if cad["email"] != "ana@example.com" || cad["razaoSocial"] != "Salão da Ana" {
		t.Fatalf("edição parcial: %v", cad)
	}

	if _, erro := chamar(t, s, "salvar_servico", map[string]any{"cliente_id": id, "apelido": "Corte",
		"codigo_tributacao_nacional": "060101", "codigo_nbs": "126011100", "descricao": "Corte de cabelo", "valor_padrao": "85,00"}); erro != "" {
		t.Fatal(erro)
	}

	// Certificado: o assistente abre a tela; a contadora importa lá.
	if m, erro := chamar(t, s, "abrir_no_notefy", map[string]any{"destino": "certificado", "cliente_id": id, "motivo": "Importe o certificado A1 do Salão da Ana"}); erro != "" || m["aberto"] != true {
		t.Fatalf("abrir: %v %s", m, erro)
	}
	c.mu.Lock()
	abriu := slices.Contains(c.eventos, EventoAbrir)
	c.mu.Unlock()
	if !abriu {
		t.Fatal("a tela deveria receber o pedido de abrir")
	}
	if rc := c.app.ImportarCertificado(id, b64(c.cadeia.PFX), certteste.Senha); !rc.OK {
		t.Fatal(rc)
	}

	mes := time.Now().Format("2006-01")
	if _, erro := chamar(t, s, "simular_plano", map[string]any{"plano": map[string]any{"valor_por_nota": "5,00", "limite_faixa": "30", "valor_acima": "3,00"}, "notas": 40}); erro != "" {
		t.Fatal(erro)
	}
	if _, erro := chamar(t, s, "salvar_plano_honorario", map[string]any{"cliente_id": 0, "plano": map[string]any{"vigencia": mes, "valor_por_nota": "5,00", "limite_faixa": "30", "valor_acima": "3,00"}}); erro != "" {
		t.Fatal(erro)
	}
	if _, erro := chamar(t, s, "salvar_preferencias_email", map[string]any{"cliente_id": id, "destinos": "ana@example.com", "quando": "lote"}); erro != "" {
		t.Fatal(erro)
	}

	// Produção só depois de uma nota de teste, e sempre confirmada no app.
	if _, erro := chamar(t, s, "mudar_ambiente", map[string]any{"cliente_id": id, "producao": true}); !strings.Contains(erro, "ainda não dá") {
		t.Fatalf("sem nota de teste: %q", erro)
	}
	if _, erro := chamar(t, s, "lancar_notas", map[string]any{"cliente_id": id, "chave_lote": "t", "notas": []any{notaMaria("85,00")}}); erro != "" {
		t.Fatal(erro)
	}
	rev, _ := chamar(t, s, "revisar_lote", map[string]any{"cliente_id": id})
	go func() {
		_, _ = s.CallTool(context.Background(), &mcp.CallToolParams{Name: "emitir_notas", Arguments: map[string]any{"cliente_id": id, "codigo_revisao": rev["codigo_revisao"], "quantidade": 1}})
	}()
	aprovarPedido(t, c, PedidoDeEmissao)
	esperarEmitidas(t, c, id, 1)

	resp := make(chan map[string]any, 1)
	go func() {
		m, erro := chamar(t, s, "mudar_ambiente", map[string]any{"cliente_id": id, "producao": true})
		if erro != "" {
			m = map[string]any{"erro": erro}
		}
		resp <- m
	}()
	aprovarPedido(t, c, PedidoDeAmbiente)
	if m := <-resp; m["trocado"] != true {
		t.Fatalf("troca de ambiente: %v", m)
	}
	g, _ = chamar(t, s, "guia_configuracao", map[string]any{})
	if cl := g["clientes"].([]any)[0].(map[string]any); cl["ambiente"] != "PRODUÇÃO" && !strings.Contains(strings.ToLower(cl["ambiente"].(string)), "produ") {
		t.Fatalf("ambiente: %v", cl)
	}
}

func aprovarPedido(t *testing.T, c *cenarioEmissao, tipo string) {
	t.Helper()
	for i := 0; i < 200; i++ {
		for _, p := range c.app.PedidosDoAssistente() {
			if p.Tipo == tipo {
				if r := c.app.DecidirPedido(p.ID, true, p.Quantidade); !r.OK {
					t.Fatalf("decidir %s: %+v", tipo, r)
				}
				return
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("nenhum pedido de %s apareceu", tipo)
}
