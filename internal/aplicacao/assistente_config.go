package aplicacao

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/leandrodaf/nfse-emissor/internal/ambiente"
	"github.com/leandrodaf/nfse-emissor/internal/resumo"
)

// Configuração do Notefy pela conversa: o assistente cadastra clientes,
// serviços, planos e e-mails. O que envolve senha ou certificado ele não
// faz: abre a tela certa no Notefy (abrir_no_notefy) e a contadora digita lá.

// EventoAbrir pede à tela que abra um lugar do app (com o motivo).
const EventoAbrir = "assistente:abrir"

// AberturaTela é o que a tela recebe em EventoAbrir.
type AberturaTela struct {
	Tela      string `json:"tela"`      // nome da tela (navegacao.ts)
	ClienteID int64  `json:"clienteId"` // 0 = sem cliente
	Aba       string `json:"aba"`       // aba do cadastro do cliente
	Secao     string `json:"secao"`     // seção das Configurações
	Motivo    string `json:"motivo"`    // o que o assistente pediu para fazer ali
}

// destinosApp: o que o assistente pode abrir no Notefy.
var destinosApp = map[string]AberturaTela{
	"certificado":    {Tela: "cadastro", Aba: "certificado"},
	"cadastro":       {Tela: "cadastro", Aba: "dados"},
	"tributacao":     {Tela: "cadastro", Aba: "tributacao"},
	"servicos":       {Tela: "cadastro", Aba: "servicos"},
	"honorario":      {Tela: "cadastro", Aba: "honorario"},
	"emails_cliente": {Tela: "cadastro", Aba: "emails"},
	"lancar":         {Tela: "lancar"},
	"revisao":        {Tela: "revisao"},
	"resultado":      {Tela: "resultado"},
	"email":          {Tela: "configuracoes", Secao: "email"},
	"backup":         {Tela: "configuracoes", Secao: "backup"},
	"google":         {Tela: "configuracoes", Secao: "google"},
	"senha_mestra":   {Tela: "configuracoes", Secao: "senha"},
	"ambiente":       {Tela: "configuracoes", Secao: "ambiente"},
	"assistente":     {Tela: "configuracoes", Secao: "assistente"},
	"honorarios":     {Tela: "honorarios"},
	"clientes":       {Tela: "clientes"},
}

var (
	ferramentasGuia       = []string{"guia_configuracao", "ver_cliente", "abrir_no_notefy", "simular_plano"}
	ferramentasConfigurar = []string{"salvar_cliente", "salvar_servico", "remover_servico", "salvar_plano_honorario",
		"salvar_preferencias_email", "salvar_modelo_email", "testar_conexao", "mudar_ambiente"}
)

// ---------- Guia (qualquer nível) ----------

type itemGuia struct {
	Item  string `json:"item"`
	Feito bool   `json:"feito"`
	Como  string `json:"como,omitempty"`
}

type clienteGuia struct {
	ID          int64    `json:"cliente_id"`
	RazaoSocial string   `json:"razao_social"`
	Ambiente    string   `json:"ambiente"`
	Pronto      bool     `json:"pronto_para_emitir"`
	Pendencias  []string `json:"pendencias"`
	Certificado string   `json:"certificado"`
	Servicos    int      `json:"servicos"`
	Honorario   string   `json:"honorario"`
	Resumos     string   `json:"resumos_por_email"`
}

type entradaAbrir struct {
	Destino   string `json:"destino" jsonschema:"certificado | cadastro | tributacao | servicos | honorario | emails_cliente | lancar | revisao | resultado (estes pedem cliente_id) · email | backup | google | senha_mestra | ambiente | assistente | honorarios | clientes"`
	ClienteID int64  `json:"cliente_id,omitempty"`
	Motivo    string `json:"motivo" jsonschema:"o que a contadora deve fazer lá, em uma frase (aparece no Notefy)"`
}

type entradaSimular struct {
	Plano planoIA `json:"plano"`
	Notas int     `json:"notas" jsonschema:"quantas notas no mês"`
}

type planoIA struct {
	Vigencia         string `json:"vigencia,omitempty" jsonschema:"mês em que começa a valer, AAAA-MM"`
	ValorAte         string `json:"valor_por_nota,omitempty" jsonschema:"R$ por nota na primeira faixa (ou em todas, sem limite)"`
	Limite           string `json:"limite_faixa,omitempty" jsonschema:"até quantas notas vale a primeira faixa; 0 = uma faixa só"`
	ValorAcima       string `json:"valor_acima,omitempty" jsonschema:"R$ por nota acima do limite"`
	Mensalidade      string `json:"mensalidade,omitempty" jsonschema:"valor fixo por mês"`
	Minimo           string `json:"minimo,omitempty" jsonschema:"valor mínimo do mês"`
	CanceladasContam bool   `json:"canceladas_contam,omitempty"`
	UsaPadrao        bool   `json:"usa_padrao_do_escritorio,omitempty" jsonschema:"o cliente segue o plano padrão do escritório"`
}

func (p planoIA) form() PlanoForm {
	return PlanoForm{Vigencia: p.Vigencia, ValorAte: p.ValorAte, Limite: p.Limite, ValorAcima: p.ValorAcima,
		Mensalidade: p.Mensalidade, Minimo: p.Minimo, CanceladasContam: p.CanceladasContam, UsaPadrao: p.UsaPadrao}
}

func (s *servidorMCP) registrarGuia() {
	a := s.app
	leitura := &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: bool_(false)}

	mcp.AddTool(s.srv, &mcp.Tool{Name: "guia_configuracao", Title: "O que falta configurar", Annotations: leitura,
		Description: "Lista o que falta para o escritório e cada cliente estarem prontos (conta de e-mail, backup, certificado, serviços, honorário, resumos por e-mail) e o próximo passo de cada um. Use para conduzir a configuração."},
		func(_ context.Context, req *mcp.CallToolRequest, _ semEntrada) (*mcp.CallToolResult, any, error) {
			if err := s.conferir(NivelConsultar, false); err != nil {
				return nil, nil, err
			}
			g, err := s.guia()
			if err != nil {
				return nil, nil, err
			}
			s.registrar(req, "Consultou o guia de configuração", fmt.Sprintf("%d passo(s)", len(g["proximos_passos"].([]string))), true)
			return nil, g, nil
		})

	mcp.AddTool(s.srv, &mcp.Tool{Name: "ver_cliente", Title: "Ver cadastro do cliente", Annotations: leitura,
		Description: "Cadastro completo do cliente: dados, tributação, certificado, serviços (com códigos fiscais), plano de honorário e preferências de e-mail."},
		func(_ context.Context, req *mcp.CallToolRequest, in entradaCliente) (*mcp.CallToolResult, any, error) {
			if err := s.conferir(NivelConsultar, false); err != nil {
				return nil, nil, err
			}
			d, err := s.clienteCompleto(in.ClienteID)
			if err != nil {
				return nil, nil, err
			}
			s.registrar(req, "Viu o cadastro", fmt.Sprint(in.ClienteID), true)
			return nil, d, nil
		})

	mcp.AddTool(s.srv, &mcp.Tool{Name: "abrir_no_notefy", Title: "Abrir uma tela no Notefy", Annotations: &mcp.ToolAnnotations{OpenWorldHint: bool_(false), IdempotentHint: true},
		Description: "Traz o Notefy para a frente já na tela certa, com um aviso do que fazer. Use para tudo que pede senha ou arquivo (importar certificado, conta de e-mail, backup, Google) e quando a contadora quiser ver algo no app."},
		func(_ context.Context, req *mcp.CallToolRequest, in entradaAbrir) (*mcp.CallToolResult, any, error) {
			if err := s.conferir(NivelConsultar, false); err != nil {
				return nil, nil, err
			}
			ab, ok := destinosApp[in.Destino]
			if !ok {
				return nil, nil, fmt.Errorf("destino desconhecido: %q", in.Destino)
			}
			if ab.Tela == "cadastro" || ab.Tela == "lancar" || ab.Tela == "revisao" || ab.Tela == "resultado" {
				if _, err := a.banco.BuscarCliente(a.ctx, in.ClienteID); err != nil {
					return nil, nil, errors.New("informe o cliente_id (de listar_clientes)")
				}
				ab.ClienteID = in.ClienteID
			}
			ab.Motivo = limitar(in.Motivo, 200)
			if a.cfg.Eventos == nil {
				return nil, nil, errors.New("o Notefy não está com a janela aberta")
			}
			a.cfg.Eventos(EventoAbrir, ab)
			s.registrar(req, "Abriu no Notefy: "+in.Destino, in.Motivo, true)
			return nil, map[string]any{"aberto": true, "proximo_passo": "Avise a contadora que o Notefy está aberto na tela certa. Quando ela disser que terminou, confira com guia_configuracao."}, nil
		})

	mcp.AddTool(s.srv, &mcp.Tool{Name: "simular_plano", Title: "Simular honorário", Annotations: leitura,
		Description: "Calcula quanto um plano de honorário cobraria num mês com N notas, sem gravar nada."},
		func(_ context.Context, req *mcp.CallToolRequest, in entradaSimular) (*mcp.CallToolResult, any, error) {
			if err := s.conferir(NivelConsultar, false); err != nil {
				return nil, nil, err
			}
			r := a.SimularPlano(in.Plano.form(), in.Notas)
			if !r.OK {
				return nil, nil, errors.New(errosTexto(r.Erros))
			}
			s.registrar(req, "Simulou honorário", r.Frase, true)
			return nil, r, nil
		})
}

func (s *servidorMCP) guia() (map[string]any, error) {
	a := s.app
	ctx := a.ctx
	var passos []string
	escritorio := []itemGuia{}
	conta, _, err := a.contaEmail(ctx)
	if err != nil {
		return nil, err
	}
	if a.google != nil {
		feito := a.google.ContaAtual() != nil
		escritorio = append(escritorio, itemGuia{Item: "Conta Google (e-mail e backup no Drive num clique)", Feito: feito,
			Como: "abrir_no_notefy destino=google (o login é no navegador)"})
	}
	escritorio = append(escritorio, itemGuia{Item: "Conta de e-mail para os resumos", Feito: conta.Configurada(),
		Como: "abrir_no_notefy destino=email (a senha de app é digitada no Notefy)"})
	escritorio = append(escritorio, itemGuia{Item: "Backup automático criptografado", Feito: a.statusBackup(ctx).Configurado,
		Como: "abrir_no_notefy destino=backup (a senha do backup é digitada no Notefy)"})
	if tp, err := a.PlanoPadrao(); err == nil {
		escritorio = append(escritorio, itemGuia{Item: "Plano de honorário padrão do escritório (opcional)", Feito: len(tp.Planos) > 0,
			Como: "salvar_plano_honorario com cliente_id=0"})
	}
	for _, it := range escritorio {
		if !it.Feito && !strings.Contains(it.Item, "opcional") {
			passos = append(passos, "Escritório: "+it.Item+" → "+it.Como)
		}
	}

	lista, err := a.ListarClientes("")
	if err != nil {
		return nil, err
	}
	cls := make([]clienteGuia, 0, len(lista))
	for _, c := range lista {
		cli, servicos, _, err := a.dadosCliente(ctx, c.ID)
		if err != nil {
			return nil, err
		}
		g := clienteGuia{ID: c.ID, RazaoSocial: c.RazaoSocial, Ambiente: a.infoAmbiente(cli.Ambiente).Rotulo,
			Pronto: c.Pronto, Pendencias: c.Pendencias, Certificado: c.Certificado.Texto, Servicos: len(servicos)}
		if h, err := a.HonorarioDoCliente(c.ID); err == nil {
			switch {
			case h.MesAtual != "":
				g.Honorario = h.MesAtual
			case h.PadraoFrase != "":
				g.Honorario = "segue o padrão do escritório: " + h.PadraoFrase
			default:
				g.Honorario = "sem plano"
			}
		}
		if e, err := a.EmailsDoCliente(c.ID); err == nil {
			if strings.TrimSpace(e.Form.Destinos) == "" {
				g.Resumos = "não configurado"
			} else {
				g.Resumos = e.Form.Destinos + " (" + e.Form.Quando + ")"
			}
		}
		for _, p := range c.Pendencias {
			passos = append(passos, c.RazaoSocial+": "+p+" → "+comoResolver(p))
		}
		if c.Pronto && cli.Ambiente != ambiente.Producao {
			passos = append(passos, c.RazaoSocial+": pronto em TESTES. Depois de uma nota de teste emitida com sucesso (ou, com a produção restrita do município fora do ar, de testar_conexao ambiente=producao OK), pode ir para produção → mudar_ambiente (a contadora confirma no Notefy)")
		}
		cls = append(cls, g)
	}
	if len(lista) == 0 {
		passos = append(passos, "Nenhum cliente cadastrado → salvar_cliente com CNPJ, razão social e regime")
	}
	if len(passos) == 0 {
		passos = append(passos, "Tudo configurado. Dá para lançar notas.")
	}
	return map[string]any{"escritorio": escritorio, "clientes": cls, "proximos_passos": passos}, nil
}

// comoResolver traduz uma pendência do cliente na ferramenta certa.
func comoResolver(p string) string {
	l := strings.ToLower(p)
	switch {
	case strings.Contains(l, "certificado"):
		return "abrir_no_notefy destino=certificado (o .pfx e a senha são escolhidos no Notefy) e depois testar_conexao"
	case strings.Contains(l, "serviço") || strings.Contains(l, "servico") || strings.Contains(l, "nbs"):
		return "salvar_servico (confirme os códigos fiscais com a contadora)"
	default:
		return "salvar_cliente ou abrir_no_notefy destino=cadastro"
	}
}

func (s *servidorMCP) clienteCompleto(clienteID int64) (map[string]any, error) {
	a := s.app
	d, err := a.ObterCliente(clienteID)
	if err != nil {
		return nil, err
	}
	out := map[string]any{"cliente_id": clienteID, "cadastro": d.Form, "ambiente": d.Ambiente.Rotulo,
		"certificado": d.Certificado, "servicos": d.Servicos, "pendencias": d.Pendencias}
	if h, err := a.HonorarioDoCliente(clienteID); err == nil {
		out["honorario"] = map[string]any{"planos": h.Planos, "mes_atual": h.MesAtual, "padrao_do_escritorio": h.PadraoFrase}
	}
	if e, err := a.EmailsDoCliente(clienteID); err == nil {
		out["preferencias_email"] = e.Form
	}
	return out, nil
}

func errosTexto(e map[string]string) string {
	if len(e) == 0 {
		return "dados inválidos"
	}
	var l []string
	for k, v := range e {
		l = append(l, nomeCampoConfig(k)+": "+v)
	}
	slices.Sort(l)
	return strings.Join(l, "; ")
}

func nomeCampoConfig(k string) string {
	nomes := map[string]string{"cnpj": "CNPJ", "razaoSocial": "razão social", "inscricaoMunicipal": "inscrição municipal",
		"percentualTributosSN": "% de tributos do Simples", "proximoNumero": "próximo número", "codigoTributacaoNacional": "código de tributação nacional",
		"codigoNBS": "NBS", "valorPadrao": "valor padrão", "valorAte": "valor por nota", "valorAcima": "valor acima do limite",
		"limite": "limite da faixa", "cIndOp": "indicador de operação (IBS/CBS)", "cst": "CST (IBS/CBS)", "cClassTrib": "classificação tributária (IBS/CBS)"}
	if n, ok := nomes[k]; ok {
		return n
	}
	return k
}

// ---------- Configuração (nível configurar) ----------

type entradaCliente2 struct {
	ClienteID            int64   `json:"cliente_id,omitempty" jsonschema:"0 ou vazio = cliente novo"`
	CNPJ                 *string `json:"cnpj,omitempty"`
	RazaoSocial          *string `json:"razao_social,omitempty"`
	InscricaoMunicipal   *string `json:"inscricao_municipal,omitempty"`
	Email                *string `json:"email,omitempty" jsonschema:"e-mail do dono da empresa"`
	Telefone             *string `json:"telefone,omitempty"`
	Municipio            *string `json:"municipio,omitempty" jsonschema:"código IBGE do município (7 dígitos); vazio = o padrão do app"`
	Regime               *string `json:"regime,omitempty" jsonschema:"mei | meepp"`
	Apuracao             *string `json:"apuracao,omitempty" jsonschema:"só ME/EPP: 1 tudo pelo Simples · 2 federais pelo Simples, ISS por fora · 3 federais e ISS por fora"`
	PercentualTributosSN *string `json:"percentual_tributos_sn,omitempty" jsonschema:"só ME/EPP: % aproximado dos tributos do Simples"`
	Serie                *string `json:"serie,omitempty"`
	ProximoNumero        *string `json:"proximo_numero,omitempty" jsonschema:"próximo número da DPS (só se ela já emitia em outro sistema)"`
}

type entradaServico struct {
	ClienteID                int64   `json:"cliente_id"`
	ServicoID                int64   `json:"servico_id,omitempty" jsonschema:"0 = serviço novo"`
	Apelido                  *string `json:"apelido,omitempty" jsonschema:"nome curto usado no dia a dia (ex.: Corte)"`
	CodigoTributacaoNacional *string `json:"codigo_tributacao_nacional,omitempty" jsonschema:"6 dígitos (cTribNac)"`
	CodigoNBS                *string `json:"codigo_nbs,omitempty" jsonschema:"9 dígitos"`
	Descricao                *string `json:"descricao,omitempty" jsonschema:"descrição padrão que vai na nota"`
	ValorPadrao              *string `json:"valor_padrao,omitempty" jsonschema:"R$, ex.: 85,00"`
	Padrao                   *bool   `json:"padrao,omitempty" jsonschema:"serviço usado quando a nota não diz qual"`
	CIndOp                   *string `json:"c_ind_op,omitempty" jsonschema:"IBS/CBS: indicador de operação (os três juntos ou nenhum)"`
	CST                      *string `json:"cst,omitempty"`
	CClassTrib               *string `json:"c_class_trib,omitempty"`
}

type entradaRemoverServico struct {
	ClienteID int64  `json:"cliente_id"`
	ServicoID int64  `json:"servico_id"`
	Motivo    string `json:"motivo"`
}

type entradaPlano struct {
	ClienteID int64   `json:"cliente_id" jsonschema:"0 = plano padrão do escritório"`
	Plano     planoIA `json:"plano"`
}

type entradaPreferencias struct {
	ClienteID  int64   `json:"cliente_id"`
	Destinos   *string `json:"destinos,omitempty" jsonschema:"e-mails do dono da empresa, separados por vírgula"`
	Quando     *string `json:"quando,omitempty" jsonschema:"lote (a cada lote) | diario (uma vez por dia) | fechamento (só no fechamento do mês)"`
	Anexos     *bool   `json:"anexos_pdf,omitempty"`
	XMLs       *bool   `json:"xmls,omitempty"`
	Automatico *bool   `json:"automatico,omitempty" jsonschema:"envia sem a contadora conferir antes"`
	Pix        *string `json:"pix,omitempty" jsonschema:"chave Pix do escritório para o honorário"`
}

type entradaModelo struct {
	Tipo    string `json:"tipo" jsonschema:"lote | diario | fechamento"`
	Assunto string `json:"assunto" jsonschema:"vazio junto com corpo vazio = volta ao modelo de fábrica"`
	Corpo   string `json:"corpo" jsonschema:"texto com campos como {cliente}, {mes}, {total}"`
}

type entradaTestarConexao struct {
	ClienteID int64  `json:"cliente_id" jsonschema:"id do cliente (prestador), de listar_clientes"`
	Ambiente  string `json:"ambiente,omitempty" jsonschema:"vazio = o ambiente atual do cliente · producao · testes. Só consulta, não troca o ambiente do cliente nem emite"`
}

type entradaAmbiente struct {
	ClienteID int64 `json:"cliente_id"`
	Producao  bool  `json:"producao" jsonschema:"true = passar para produção; false = voltar para testes"`
}

func set(dst *string, v *string) {
	if v != nil {
		*dst = *v
	}
}

func (s *servidorMCP) registrarConfiguracao() {
	a := s.app
	escrita := &mcp.ToolAnnotations{OpenWorldHint: bool_(false), DestructiveHint: bool_(false), IdempotentHint: true}

	mcp.AddTool(s.srv, &mcp.Tool{Name: "salvar_cliente", Title: "Cadastrar ou editar cliente", Annotations: escrita,
		Description: "Cria um cliente (prestador) ou altera só os campos informados. Mostre antes à contadora o que vai gravar. Certificado não entra aqui: use abrir_no_notefy destino=certificado."},
		func(_ context.Context, req *mcp.CallToolRequest, in entradaCliente2) (*mcp.CallToolResult, any, error) {
			if err := s.conferir(NivelConfigurar, true); err != nil {
				return nil, nil, err
			}
			f := a.NovoCliente()
			if in.ClienteID != 0 {
				d, err := a.ObterCliente(in.ClienteID)
				if err != nil {
					return nil, nil, err
				}
				f = d.Form
			} else if in.CNPJ == nil || in.RazaoSocial == nil {
				return nil, nil, errors.New("cliente novo: informe ao menos CNPJ e razão social")
			}
			for dst, v := range map[*string]*string{&f.CNPJ: in.CNPJ, &f.RazaoSocial: in.RazaoSocial, &f.InscricaoMunicipal: in.InscricaoMunicipal,
				&f.Email: in.Email, &f.Telefone: in.Telefone, &f.Municipio: in.Municipio, &f.Regime: in.Regime, &f.Apuracao: in.Apuracao,
				&f.PercentualTributosSN: in.PercentualTributosSN, &f.Serie: in.Serie, &f.ProximoNumero: in.ProximoNumero} {
				set(dst, v)
			}
			r := a.SalvarCliente(f)
			if !r.OK {
				msg := r.Erro
				if len(r.Erros) > 0 {
					msg = errosTexto(r.Erros)
				}
				s.registrar(req, "Cadastro recusado", msg, false)
				return nil, nil, errors.New("não salvei: " + msg)
			}
			acao := "Cliente alterado pelo assistente de IA"
			if in.ClienteID == 0 {
				acao = "Cliente cadastrado pelo assistente de IA"
			}
			_ = a.auditar(a.ctx, a.usuarioAuditoria(req), acao, r.ID, 0, f.RazaoSocial)
			s.registrar(req, acao, f.RazaoSocial, true)
			d, err := s.clienteCompleto(r.ID)
			if err != nil {
				return nil, nil, err
			}
			return nil, map[string]any{"ok": true, "cliente": d, "proximo_passo": proximoDoCliente(d)}, nil
		})

	mcp.AddTool(s.srv, &mcp.Tool{Name: "salvar_servico", Title: "Cadastrar ou editar serviço", Annotations: escrita,
		Description: "Cria um serviço do cliente ou altera só os campos informados. Códigos fiscais: sugira, explique de onde tirou e só salve depois do ok da contadora."},
		func(_ context.Context, req *mcp.CallToolRequest, in entradaServico) (*mcp.CallToolResult, any, error) {
			if err := s.conferir(NivelConfigurar, true); err != nil {
				return nil, nil, err
			}
			d, err := a.ObterCliente(in.ClienteID)
			if err != nil {
				return nil, nil, err
			}
			f := ServicoForm{}
			if in.ServicoID != 0 {
				i := slices.IndexFunc(d.Servicos, func(x ServicoForm) bool { return x.ID == in.ServicoID })
				if i < 0 {
					return nil, nil, errors.New("esse serviço não é deste cliente")
				}
				f = d.Servicos[i]
			}
			for dst, v := range map[*string]*string{&f.Apelido: in.Apelido, &f.CodigoTributacaoNacional: in.CodigoTributacaoNacional,
				&f.CodigoNBS: in.CodigoNBS, &f.Descricao: in.Descricao, &f.ValorPadrao: in.ValorPadrao,
				&f.CIndOp: in.CIndOp, &f.CST: in.CST, &f.CClassTrib: in.CClassTrib} {
				set(dst, v)
			}
			if in.Padrao != nil {
				f.Padrao = *in.Padrao
			}
			r := a.SalvarServico(in.ClienteID, f)
			if !r.OK {
				msg := r.Erro
				if len(r.Erros) > 0 {
					msg = errosTexto(r.Erros)
				}
				s.registrar(req, "Serviço recusado", msg, false)
				return nil, nil, errors.New("não salvei: " + msg)
			}
			_ = a.auditar(a.ctx, a.usuarioAuditoria(req), "Serviço salvo pelo assistente de IA", in.ClienteID, 0,
				fmt.Sprintf("%s (cTribNac %s, NBS %s)", f.Apelido, f.CodigoTributacaoNacional, f.CodigoNBS))
			s.registrar(req, "Salvou serviço", f.Apelido, true)
			c, err := s.clienteCompleto(in.ClienteID)
			if err != nil {
				return nil, nil, err
			}
			return nil, map[string]any{"ok": true, "servico_id": r.ID, "cliente": c, "proximo_passo": proximoDoCliente(c)}, nil
		})

	mcp.AddTool(s.srv, &mcp.Tool{Name: "remover_servico", Title: "Remover serviço", Annotations: &mcp.ToolAnnotations{OpenWorldHint: bool_(false), DestructiveHint: bool_(true)},
		Description: "Apaga um serviço do cadastro do cliente (as notas já emitidas não mudam). Peça antes a concordância da contadora."},
		func(_ context.Context, req *mcp.CallToolRequest, in entradaRemoverServico) (*mcp.CallToolResult, any, error) {
			if err := s.conferir(NivelConfigurar, true); err != nil {
				return nil, nil, err
			}
			if strings.TrimSpace(in.Motivo) == "" {
				return nil, nil, errors.New("informe o motivo")
			}
			if r := a.RemoverServico(in.ClienteID, in.ServicoID); !r.OK {
				return nil, nil, errors.New(r.Erro)
			}
			_ = a.auditar(a.ctx, a.usuarioAuditoria(req), "Serviço removido pelo assistente de IA", in.ClienteID, 0, limitar(in.Motivo, 200))
			s.registrar(req, "Removeu serviço", in.Motivo, true)
			return nil, map[string]any{"ok": true}, nil
		})

	mcp.AddTool(s.srv, &mcp.Tool{Name: "salvar_plano_honorario", Title: "Salvar plano de honorário", Annotations: escrita,
		Description: "Grava o plano de honorário de um cliente (ou o padrão do escritório com cliente_id=0) a partir de uma vigência AAAA-MM. Simule antes com simular_plano e mostre o resultado."},
		func(_ context.Context, req *mcp.CallToolRequest, in entradaPlano) (*mcp.CallToolResult, any, error) {
			if err := s.conferir(NivelConfigurar, true); err != nil {
				return nil, nil, err
			}
			var r Resultado
			if in.ClienteID == 0 {
				r = a.SalvarPlanoPadrao(in.Plano.form())
			} else {
				r = a.SalvarPlano(in.ClienteID, in.Plano.form())
			}
			if !r.OK {
				msg := r.Erro
				if len(r.Erros) > 0 {
					msg = errosTexto(r.Erros)
				}
				return nil, nil, errors.New("não salvei: " + msg)
			}
			sim := a.SimularPlano(in.Plano.form(), 30)
			_ = a.auditar(a.ctx, a.usuarioAuditoria(req), "Plano de honorário salvo pelo assistente de IA", in.ClienteID, 0, sim.Frase)
			s.registrar(req, "Salvou plano de honorário", sim.Frase, true)
			return nil, map[string]any{"ok": true, "plano": sim.Frase}, nil
		})

	mcp.AddTool(s.srv, &mcp.Tool{Name: "salvar_preferencias_email", Title: "Resumos por e-mail do cliente", Annotations: escrita,
		Description: "Configura para quem e quando o Notefy manda o resumo das notas e do honorário ao dono da empresa (só os campos informados mudam)."},
		func(_ context.Context, req *mcp.CallToolRequest, in entradaPreferencias) (*mcp.CallToolResult, any, error) {
			if err := s.conferir(NivelConfigurar, true); err != nil {
				return nil, nil, err
			}
			t, err := a.EmailsDoCliente(in.ClienteID)
			if err != nil {
				return nil, nil, err
			}
			f := t.Form
			if f.Quando == "" {
				f.Quando = resumo.Lote
			}
			set(&f.Destinos, in.Destinos)
			set(&f.Quando, in.Quando)
			set(&f.Pix, in.Pix)
			for dst, v := range map[*bool]*bool{&f.Anexos: in.Anexos, &f.XMLs: in.XMLs, &f.Automatico: in.Automatico} {
				if v != nil {
					*dst = *v
				}
			}
			r := a.SalvarPreferenciasEmail(in.ClienteID, f)
			if !r.OK {
				msg := r.Erro
				if len(r.Erros) > 0 {
					msg = errosTexto(r.Erros)
				}
				return nil, nil, errors.New("não salvei: " + msg)
			}
			s.registrar(req, "Salvou preferências de e-mail", f.Destinos, true)
			aviso := ""
			if !t.ContaConfigurada {
				aviso = "A conta de e-mail do escritório ainda não está configurada: os resumos só saem depois disso (abrir_no_notefy destino=email)."
			}
			return nil, map[string]any{"ok": true, "preferencias": f, "aviso": aviso}, nil
		})

	mcp.AddTool(s.srv, &mcp.Tool{Name: "salvar_modelo_email", Title: "Modelo de e-mail", Annotations: escrita,
		Description: "Muda o texto de um tipo de e-mail ao dono da empresa (lote, diario, fechamento). Campos entre chaves são preenchidos pelo Notefy; o app recusa campos desconhecidos."},
		func(_ context.Context, req *mcp.CallToolRequest, in entradaModelo) (*mcp.CallToolResult, any, error) {
			if err := s.conferir(NivelConfigurar, true); err != nil {
				return nil, nil, err
			}
			r := a.SalvarModeloEmail(in.Tipo, in.Assunto, in.Corpo)
			if !r.OK {
				msg := r.Erro
				if len(r.Erros) > 0 {
					msg = errosTexto(r.Erros)
				}
				modelos, _ := a.ModelosEmail()
				return nil, nil, fmt.Errorf("não salvei: %s (campos aceitos: %v)", msg, camposDoModelo(modelos, in.Tipo))
			}
			_ = a.auditar(a.ctx, a.usuarioAuditoria(req), "Modelo de e-mail salvo pelo assistente de IA", 0, 0, in.Tipo)
			s.registrar(req, "Salvou modelo de e-mail", in.Tipo, true)
			return nil, map[string]any{"ok": true}, nil
		})

	mcp.AddTool(s.srv, &mcp.Tool{Name: "testar_conexao", Title: "Testar conexão com o governo", Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: bool_(true)},
		Description: "Conecta no ambiente do cliente com o certificado dele e consulta o convênio do município. Não emite nada. Use depois que a contadora importar o certificado. Com ambiente=producao testa a produção sem trocar o ambiente do cliente (útil quando a produção restrita do município está fora do ar)."},
		func(_ context.Context, req *mcp.CallToolRequest, in entradaTestarConexao) (*mcp.CallToolResult, any, error) {
			if err := s.conferir(NivelConfigurar, true); err != nil {
				return nil, nil, err
			}
			var r ResultadoConexao
			switch strings.TrimSpace(strings.ToLower(in.Ambiente)) {
			case "":
				r = a.TestarConexao(in.ClienteID)
			case "producao", "produção":
				r = a.testarConexaoEm(in.ClienteID, ambiente.Producao)
			case "testes", "producao_restrita", "produção restrita":
				r = a.testarConexaoEm(in.ClienteID, ambiente.ProducaoRestrita)
			default:
				return nil, nil, errors.New("ambiente: use producao ou testes (ou deixe vazio para o ambiente do cliente)")
			}
			s.registrar(req, "Testou a conexão", r.Titulo, r.OK)
			return nil, r, nil
		})

	mcp.AddTool(s.srv, &mcp.Tool{Name: "mudar_ambiente", Title: "Trocar ambiente (testes ↔ produção)", Annotations: &mcp.ToolAnnotations{OpenWorldHint: bool_(false), DestructiveHint: bool_(true)},
		Description: "Pede para passar o cliente para PRODUÇÃO (notas com valor fiscal) ou voltar para testes. Sempre abre uma janela de confirmação no Notefy; a contadora decide lá."},
		func(ctx context.Context, req *mcp.CallToolRequest, in entradaAmbiente) (*mcp.CallToolResult, any, error) {
			if err := s.conferir(NivelConfigurar, true); err != nil {
				return nil, nil, err
			}
			cli, err := a.banco.BuscarCliente(a.ctx, in.ClienteID)
			if err != nil {
				return nil, nil, err
			}
			if (cli.Ambiente == ambiente.Producao) == in.Producao {
				return nil, map[string]any{"trocado": false, "aviso": "o cliente já está nesse ambiente"}, nil
			}
			teste, _, err := a.banco.NotasPorAmbiente(a.ctx, in.ClienteID)
			if err != nil {
				return nil, nil, err
			}
			motivo, pode := a.podeMudarAmbiente(a.ctx, cli, in.Producao, teste)
			if !pode {
				return nil, nil, errors.New("ainda não dá: " + motivo)
			}
			destino := a.infoAmbiente(ambiente.ProducaoRestrita)
			texto := "Voltar " + cli.RazaoSocial + " para TESTES?"
			if in.Producao {
				destino = InfoAmbiente{Codigo: ambiente.Producao.Codigo(), Rotulo: "Produção", Producao: true}
				texto = "Passar " + cli.RazaoSocial + " para PRODUÇÃO?"
			}
			p := a.criarPedido(PedidoEmissao{Tipo: PedidoDeAmbiente, ParaProducao: in.Producao, ClienteID: in.ClienteID,
				Cliente: cli.RazaoSocial, Assistente: nomeAssistente(req), Ambiente: destino, Notas: []NotaLinha{},
				Confirmacao: texto, Motivo: motivo}, "")
			_ = a.auditar(a.ctx, a.usuarioAuditoria(req), "Assistente de IA pediu troca de ambiente (aguardando confirmação no app)", in.ClienteID, 0, texto)
			s.registrar(req, "Pediu troca de ambiente", texto, true)
			return s.esperarPedido(ctx, p)
		})
}

func camposDoModelo(modelos []ModeloForm, tipo string) []string {
	for _, m := range modelos {
		if m.Tipo == tipo {
			return m.Campos
		}
	}
	return nil
}

// proximoDoCliente: o que falta, já dizendo qual ferramenta usar.
func proximoDoCliente(d map[string]any) string {
	pend, _ := d["pendencias"].([]string)
	if len(pend) == 0 {
		return "Cliente pronto para emitir (em testes, até a contadora pedir produção)."
	}
	var l []string
	for _, p := range pend {
		l = append(l, p+" → "+comoResolver(p))
	}
	return strings.Join(l, "\n")
}
