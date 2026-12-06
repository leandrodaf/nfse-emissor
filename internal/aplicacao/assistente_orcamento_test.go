package aplicacao

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/leandrodaf/nfse-emissor/internal/store"
)

// Orçamento de contexto do servidor MCP.
//
// Os clientes MCP põem no contexto do modelo, a cada mensagem, as instruções
// do servidor e o nome/descrição/esquema de todas as ferramentas visíveis.
// Estes tetos existem para ninguém aumentar esse custo sem perceber: se um
// teste falhar, enxugue o texto novo ou, se o aumento valer a pena, suba o
// teto aqui conscientemente.
//
// Valores medidos (bytes do JSON; tokens ≈ bytes/4):
//
//	                  antes (etapa 37)      depois (etapa 38)
//	instruções        2.882 (~720)          1.568 (~392)
//	ListTools:
//	  consultar (15)  8.978 (~2.244)        8.142 (~2.035)
//	  lancar    (24)  15.664 (~3.916)       13.996 (~3.499)
//	  emitir    (26)  17.068 (~4.267)       15.254 (~3.813)
//	  configurar(34)  24.601 (~6.150)       22.007 (~5.501)
//
// Os tetos ficam ~10% acima do "depois".
const tetoInstrucoes = 1725

var tetoFerramentas = map[string]int{
	NivelConsultar:  8960,
	NivelLancar:     15400,
	NivelEmitir:     16780,
	NivelConfigurar: 24210,
}

func TestAssistenteOrcamentoDeContexto(t *testing.T) {
	c := novoCenarioEmissao(t)
	for _, nivel := range []string{NivelConsultar, NivelLancar, NivelEmitir, NivelConfigurar} {
		ligar(t, c, ConfigAssistente{Ligado: true, Nivel: nivel, Emissao: EmissaoNoApp}, "")
		s := conectarIA(t, c, nil)

		instr := len(s.InitializeResult().Instructions)
		if instr > tetoInstrucoes {
			t.Errorf("instruções: %d bytes, teto %d", instr, tetoInstrucoes)
		}

		r, err := s.ListTools(context.Background(), nil)
		if err != nil {
			t.Fatal(err)
		}
		if r.NextCursor != "" {
			t.Fatalf("%s: a lista de ferramentas veio paginada; meça todas as páginas", nivel)
		}
		b, err := json.Marshal(r)
		if err != nil {
			t.Fatal(err)
		}
		if teto := tetoFerramentas[nivel]; len(b) > teto {
			t.Errorf("%s: ListTools com %d bytes (%d ferramentas), teto %d", nivel, len(b), len(r.Tools), teto)
		}
		t.Logf("%-10s instruções %5d B (~%4d tokens) · ListTools %6d B (~%5d tokens, %d ferramentas) · total ~%5d tokens/mensagem",
			nivel, instr, instr/4, len(b), len(b)/4, len(r.Tools), (instr+len(b))/4)
		_ = s.Close()
	}
}

// O go-sdk põe o JSON da resposta em content e de novo em structuredContent;
// o servidor tira a cópia. Isso só vale enquanto nenhuma ferramenta declara
// outputSchema (aí structuredContent passa a ser obrigatório).
func TestAssistenteRespostaSemCopia(t *testing.T) {
	c := novoCenarioEmissao(t)
	ligar(t, c, ConfigAssistente{Ligado: true, Nivel: NivelConfigurar, Emissao: EmissaoNoApp}, "")
	s := conectarIA(t, c, nil)
	r, err := s.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range r.Tools {
		if f.OutputSchema != nil {
			t.Fatalf("%s declara outputSchema: reveja semCopiaEstruturada antes", f.Name)
		}
	}
	res, err := s.CallTool(context.Background(), &mcp.CallToolParams{Name: "estado_notefy", Arguments: map[string]any{}})
	if err != nil {
		t.Fatal(err)
	}
	if res.StructuredContent != nil || len(res.Content) != 1 {
		t.Fatalf("resposta duplicada: structured=%v, %d conteúdo(s)", res.StructuredContent, len(res.Content))
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(res.Content[0].(*mcp.TextContent).Text), &m); err != nil || m["destravado"] != true {
		t.Fatalf("o JSON continua em content: %v %v", m, err)
	}
}

// Relatórios: listas com limite e "mais", sem campos vazios, CPF e e-mail
// mascarados. Onde o assistente age (buscar_tomadores, lançamento), o
// documento vem inteiro.
func TestAssistenteRespostasEnxutasEPrivadas(t *testing.T) {
	c := novoCenarioEmissao(t)
	id := c.clientePronto(t)
	ligar(t, c, ConfigAssistente{Ligado: true, Nivel: NivelEmitir, Emissao: EmissaoNoApp}, "")
	s := conectarIA(t, c, nil)

	m, erro := chamar(t, s, "lancar_notas", map[string]any{"cliente_id": id, "chave_lote": "a", "notas": []any{notaMaria("85,00"), notaMaria("90,00")}})
	if erro != "" {
		t.Fatal(erro)
	}
	if rev := m["revisao"].(map[string]any); rev["notas"].([]any)[0].(map[string]any)["tomador_doc"] != "529.982.247-25" {
		t.Fatalf("lançamento traz o documento inteiro: %v", rev)
	}
	rev, _ := chamar(t, s, "revisar_lote", map[string]any{"cliente_id": id})
	go func() {
		_, _ = s.CallTool(context.Background(), &mcp.CallToolParams{Name: "emitir_notas",
			Arguments: map[string]any{"cliente_id": id, "codigo_revisao": rev["codigo_revisao"], "quantidade": 2}})
	}()
	aprovarPedido(t, c, PedidoDeEmissao)
	esperarEmitidas(t, c, id, 2)

	h, erro := chamar(t, s, "historico_notas", map[string]any{"cliente_id": id, "limite": 1})
	if erro != "" {
		t.Fatal(erro)
	}
	notas := h["notas"].([]any)
	if len(notas) != 1 || h["mais"].(float64) != 1 || h["quantidade"].(float64) != 2 {
		t.Fatalf("histórico com limite: %v", h)
	}
	nota := notas[0].(map[string]any)
	if tom := nota["tomador"].(string); !strings.Contains(tom, "529.***.***-25") || strings.Contains(tom, "982") {
		t.Fatalf("CPF no histórico deveria vir mascarado: %q", tom)
	}
	if _, ok := nota["cliente"]; ok {
		t.Fatalf("filtrado por cliente, o nome não se repete: %v", nota)
	}
	if _, ok := h["canceladas"]; ok {
		t.Fatalf("sem canceladas, o campo some: %v", h)
	}
	if h, _ := chamar(t, s, "historico_notas", map[string]any{"limite": 500}); len(h["notas"].([]any)) != 2 {
		t.Fatalf("limite acima do máximo vale o máximo: %v", h)
	}

	tm, _ := chamar(t, s, "buscar_tomadores", map[string]any{"cliente_id": id})
	if tom := tm["tomadores"].([]any); len(tom) != 1 || tom[0].(map[string]any)["cpf_cnpj"] != "529.982.247-25" {
		t.Fatalf("buscar_tomadores traz o documento inteiro: %v", tm)
	}

	for i, estado := range []store.EstadoEmail{store.EmailEnviado, store.EmailEnviado, store.EmailPrevia} {
		e := &store.Email{Chave: "t" + strconv.Itoa(i), ClienteID: id, Tipo: "lote", Referencia: "r", Estado: estado,
			Para: "dono@empresa.com.br", Assunto: "Notas do dia", Corpo: "Resumo"}
		if err := c.app.banco.CriarEmail(c.app.ctx, e); err != nil {
			t.Fatal(err)
		}
	}
	em, erro := chamar(t, s, "emails_do_cliente", map[string]any{"cliente_id": id, "limite": 2})
	if erro != "" {
		t.Fatal(erro)
	}
	lista := em["emails"].([]any)
	if len(lista) != 2 || em["mais"].(float64) != 1 {
		t.Fatalf("e-mails com limite: %v", em)
	}
	for _, x := range lista {
		e := x.(map[string]any)
		if e["para"] != "d***@empresa.com.br" {
			t.Fatalf("destinatário deveria vir mascarado: %v", e)
		}
		if _, ok := e["mensagem"]; ok {
			t.Fatalf("mensagem vazia não vai: %v", e)
		}
	}
}

func TestEnxugarERecortar(t *testing.T) {
	m := enxugar(map[string]any{"a": "", "b": nil, "c": []string{}, "d": []string(nil), "e": map[string]any{},
		"f": 0, "g": false, "h": "x", "i": []int{1}})
	if len(m) != 4 || m["f"] != 0 || m["g"] != false || m["h"] != "x" {
		t.Fatalf("enxugar: %v", m)
	}
	l := []int{1, 2, 3, 4, 5}
	for _, c := range []struct{ pedido, n, mais int }{{0, 3, 2}, {2, 2, 3}, {10, 4, 1}, {-1, 3, 2}} {
		got, mais := recortar(l, c.pedido, 3, 4)
		if len(got) != c.n || mais != c.mais {
			t.Errorf("recortar(%d) = %d itens, mais %d", c.pedido, len(got), mais)
		}
	}
	if got, mais := recortar(l[:2], 0, 3, 4); len(got) != 2 || mais != 0 {
		t.Errorf("lista curta: %v %d", got, mais)
	}
}
