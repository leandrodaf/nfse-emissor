package aplicacao

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Notas recorrentes pelo assistente de IA: consultar os modelos (nível
// consultar) e gerar os rascunhos de um mês (nível lançar). Gerar nunca emite:
// os rascunhos seguem o fluxo de sempre (revisar_lote → contadora → emissão).

type entradaGerarRecorrentes struct {
	ClienteID   int64  `json:"cliente_id" jsonschema:"id do cliente (prestador), de listar_clientes"`
	Competencia string `json:"competencia,omitempty" jsonschema:"mês de competência em AAAA-MM (o atual ou um dos dois anteriores); se a contadora não disse, PERGUNTE"`
	Motivo      string `json:"motivo,omitempty" jsonschema:"o pedido da contadora, nas palavras dela (fica no registro de uso)"`
}

func (s *servidorMCP) registrarRecorrentesConsulta() {
	a := s.app
	leitura := &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: bool_(false)}

	mcp.AddTool(s.srv, &mcp.Tool{Name: "listar_recorrentes", Title: "Listar notas recorrentes", Annotations: leitura,
		Description: "Mostra os modelos de notas recorrentes do cliente (tomador, valor, serviço, dia do mês, vigência, pausado ou ativo) e como está o mês atual (gerado, falta gerar, vence dia X)."},
		func(_ context.Context, req *mcp.CallToolRequest, in entradaCliente) (*mcp.CallToolResult, any, error) {
			if err := s.conferir(NivelConsultar, false); err != nil {
				return nil, nil, err
			}
			t, err := a.Recorrentes(in.ClienteID)
			if err != nil {
				return nil, nil, err
			}
			modelos := make([]map[string]any, 0, len(t.Modelos))
			for _, m := range t.Modelos {
				modelos = append(modelos, map[string]any{"modelo_id": m.Form.ID, "nome": m.Form.Nome, "resumo": m.Resumo,
					"tomador": m.Tomador, "valor": m.Form.Valor, "descricao": m.Form.Descricao, "descricao_mes_atual": m.DescricaoMes,
					"vigencia": m.Vigencia, "situacao": m.Situacao, "mes_atual": m.MesAtual})
			}
			comps := make([]string, 0, 3)
			for _, c := range a.competencias() {
				comps = append(comps, c.Valor)
			}
			s.registrar(req, "Listou recorrentes", fmt.Sprintf("cliente %d: %d modelo(s)", in.ClienteID, len(modelos)), true)
			return nil, map[string]any{"modelos": modelos, "gerar_sozinho_no_dia": t.GerarSozinho, "competencias_permitidas": comps,
				"observacao": "Modelos só se cadastram e alteram no app (aba Recorrentes do cliente). Gerar cria rascunhos; nada é emitido sem a revisão."}, nil
		})
}

func (s *servidorMCP) registrarRecorrentesLancar() {
	a := s.app
	escrita := &mcp.ToolAnnotations{OpenWorldHint: bool_(false), DestructiveHint: bool_(false), IdempotentHint: true}

	mcp.AddTool(s.srv, &mcp.Tool{Name: "gerar_recorrentes", Title: "Gerar notas recorrentes (rascunho)", Annotations: escrita,
		Description: "Cria os rascunhos dos modelos recorrentes do cliente para um mês de competência. Nada é emitido. Repetir não duplica; rascunho que a contadora apagou no mês não volta. Devolve a revisão do lote."},
		func(_ context.Context, req *mcp.CallToolRequest, in entradaGerarRecorrentes) (*mcp.CallToolResult, any, error) {
			if err := s.conferir(NivelLancar, true); err != nil {
				return nil, nil, err
			}
			if strings.TrimSpace(in.Competencia) == "" {
				comps := make([]string, 0, 3)
				for _, c := range a.competencias() {
					comps = append(comps, c.Valor+" ("+c.Rotulo+")")
				}
				return nil, nil, errors.New("falta o mês: pergunte à contadora de qual competência gerar (" + strings.Join(comps, ", ") + ") e chame de novo com competencia=AAAA-MM")
			}
			r, err := a.gerarRecorrentes(a.ctx, in.ClienteID, in.Competencia, a.usuarioAuditoria(req), "Rascunho recorrente gerado pelo assistente de IA")
			if err != nil {
				s.registrar(req, "Geração de recorrentes recusada", err.Error(), false)
				return nil, nil, err
			}
			rev, err := s.revisaoIA(in.ClienteID, req)
			if err != nil {
				return nil, nil, err
			}
			s.registrar(req, "Gerou recorrentes", fmt.Sprintf("%s: %s %s", rev.Cliente, r.Mensagem, limitar(in.Motivo, 80)), true)
			return nil, map[string]any{"geradas": r.Geradas, "nota_ids": r.NotaIDs, "mensagem": r.Mensagem, "detalhes": r.Detalhes,
				"revisao": rev}, nil
		})
}
