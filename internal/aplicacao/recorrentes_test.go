package aplicacao

import (
	"strings"
	"testing"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/dps"
)

// Relógio fixo: 20/11/2026 (o seletor oferece novembro, outubro e setembro).
func cenarioRecorrentes(t *testing.T) (*cenarioEmissao, int64) {
	t.Helper()
	agora := time.Date(2026, 11, 20, 12, 0, 0, 0, dps.FusoBrasilia)
	c := novoCenarioEmissao(t, func(cfg *Config) { cfg.Agora = func() time.Time { return agora } })
	f := c.app.NovoCliente()
	f.CNPJ, f.RazaoSocial = "11.222.333/0001-81", "Salão da Ana"
	r := c.app.SalvarCliente(f)
	if !r.OK {
		t.Fatal(r)
	}
	if rs := c.app.SalvarServico(r.ID, ServicoForm{Apelido: "Sala", CodigoTributacaoNacional: "060101",
		CodigoNBS: "126011100", Descricao: "Locação de espaço"}); !rs.OK {
		t.Fatal(rs)
	}
	return c, r.ID
}

func TestRecorrentesGeraUmaVezPorMes(t *testing.T) {
	c, id := cenarioRecorrentes(t)

	// Erros por campo, com os nomes da tela.
	r := c.app.SalvarModeloRecorrente(id, ModeloRecorrenteForm{Nome: "", Valor: "abc", Dia: "", Inicio: "13/2026",
		TomadorDoc: "111.111.111-11", Descricao: "de {cliente}", Ativo: true})
	for _, campo := range []string{"nome", "valor", "dia", "inicio", "tomadorDoc", "descricao"} {
		if r.Erros[campo] == "" {
			t.Errorf("faltou erro em %s: %+v", campo, r.Erros)
		}
	}

	tela, err := c.app.Recorrentes(id)
	if err != nil || tela.Novo.Inicio != "11/2026" || tela.Novo.Dia != "ultimo" || len(tela.Dias) != 29 || len(tela.Profissionais) != 0 {
		t.Fatalf("tela vazia: %+v %v", tela, err)
	}
	novo := tela.Novo
	novo.Nome, novo.Valor, novo.Dia = "Aluguel da sala 3", "1.500,00", "10"
	novo.TomadorDoc, novo.TomadorNome = "529.982.247-25", "Maria Souza"
	novo.Descricao, novo.Inicio = "Aluguel referente a {mes}/{ano}", "10/2026"
	if r := c.app.SalvarModeloRecorrente(id, novo); !r.OK {
		t.Fatalf("salvar: %+v", r)
	}
	dia25 := novo
	dia25.Nome, dia25.Dia, dia25.Descricao = "Consultoria", "25", ""
	if r := c.app.SalvarModeloRecorrente(id, dia25); !r.OK {
		t.Fatalf("salvar: %+v", r)
	}
	tela, _ = c.app.Recorrentes(id)
	if len(tela.Modelos) != 2 || tela.Modelos[0].Form.Nome != "Aluguel da sala 3" ||
		tela.Modelos[0].DescricaoMes != "Aluguel referente a novembro/2026" || !strings.Contains(tela.Modelos[0].MesAtual, "falta gerar") ||
		!strings.Contains(tela.Modelos[1].MesAtual, "vence no dia 25") || tela.Modelos[0].Resumo != "Todo dia 10 · R$ 1.500,00 · Sala" {
		t.Fatalf("modelos: %+v", tela.Modelos)
	}

	// Lançar notas: o botão diz quantos faltam em cada mês.
	l, _ := c.app.Lancamento(id)
	if l.Competencias[0].Recorrentes != "Gerar recorrentes de novembro (1 pendente)" ||
		l.Competencias[1].Recorrentes != "Gerar recorrentes de outubro (2 pendentes)" {
		t.Fatalf("rótulos: %+v", l.Competencias)
	}

	g := c.app.GerarRecorrentes(id, "2026-11")
	if !g.OK || g.Geradas != 1 || len(g.NotaIDs) != 1 || !strings.Contains(strings.Join(g.Detalhes, " "), "vence no dia 25") {
		t.Fatalf("gerar: %+v", g)
	}
	if g := c.app.GerarRecorrentes(id, "2026-11"); !g.OK || g.Geradas != 0 || !strings.Contains(strings.Join(g.Detalhes, " "), "já gerado") {
		t.Fatalf("de novo não duplica: %+v", g)
	}
	l, _ = c.app.Lancamento(id)
	if len(l.Rascunhos) != 1 || l.Rascunhos[0].DataServico != "10/11/2026" || l.Rascunhos[0].Descricao != "Aluguel referente a novembro/2026" ||
		l.Competencias[0].Recorrentes != "Gerar recorrentes de novembro" {
		t.Fatalf("rascunho: %+v / %+v", l.Rascunhos, l.Competencias[0])
	}

	// A revisão mostra de onde veio.
	rev, err := c.app.Revisao(id)
	if err != nil || len(rev.Itens) != 1 || rev.Itens[0].Nota.Recorrente != "recorrente: Aluguel da sala 3" {
		t.Fatalf("revisão: %+v %v", rev, err)
	}

	// Apagou o rascunho: não volta sozinho no mesmo mês; volta a pedido.
	if r := c.app.RemoverNota(id, g.NotaIDs[0]); !r.OK {
		t.Fatal(r)
	}
	if g := c.app.GerarRecorrentes(id, "2026-11"); g.Geradas != 0 || !strings.Contains(strings.Join(g.Detalhes, " "), "foi apagado") {
		t.Fatalf("apagado não volta: %+v", g)
	}
	tela, _ = c.app.Recorrentes(id)
	if !tela.Modelos[0].PodeGerarDeNovo {
		t.Fatalf("pode gerar de novo: %+v", tela.Modelos[0])
	}
	if g := c.app.GerarRecorrenteDeNovo(id, tela.Modelos[0].Form.ID, "2026-11"); !g.OK || g.Geradas != 1 {
		t.Fatalf("gerar de novo: %+v", g)
	}

	// Mês passado: tudo já venceu (data no dia do modelo de outubro).
	if g := c.app.GerarRecorrentes(id, "2026-10"); g.Geradas != 2 {
		t.Fatalf("outubro: %+v", g)
	}
	if g := c.app.GerarRecorrentes(id, "2026-12"); g.OK || !strings.Contains(g.Erro, "não começou") {
		t.Fatalf("mês futuro: %+v", g)
	}

	// Pausado não gera nem conta no botão.
	if r := c.app.PausarModeloRecorrente(id, tela.Modelos[1].Form.ID, false); !r.OK {
		t.Fatal(r)
	}
	if g := c.app.GerarRecorrentes(id, "2026-09"); g.Geradas != 0 {
		t.Fatalf("setembro (antes do início): %+v", g)
	}
	tela, _ = c.app.Recorrentes(id)
	if tela.Modelos[1].Situacao != "Pausado" {
		t.Fatalf("pausado: %+v", tela.Modelos[1])
	}
}

func TestRecorrentesAvisoDoDiaEGerarSozinho(t *testing.T) {
	c, id := cenarioRecorrentes(t)
	f := ModeloRecorrenteForm{Nome: "Mensalidade", Valor: "300,00", Dia: "5", Inicio: "11/2026", ServicoID: "0",
		TomadorNome: "Escola Alfa", Ativo: true}
	if r := c.app.SalvarModeloRecorrente(id, f); !r.OK {
		t.Fatal(r)
	}
	avisos, err := c.app.AvisosDoDia()
	if err != nil || len(avisos) != 1 || avisos[0].Tela != "lancar" || avisos[0].ClienteID != id ||
		!strings.Contains(avisos[0].Texto, "1 nota recorrente de novembro/2026 para gerar (Mensalidade)") {
		t.Fatalf("aviso: %+v %v", avisos, err)
	}
	if l, _ := c.app.Lancamento(id); len(l.Rascunhos) != 0 {
		t.Fatal("só avisa: nada foi gerado")
	}

	// Gerar sozinho no dia: cria o rascunho (nunca emite) e avisa.
	if r := c.app.DefinirGerarSozinho(id, true); !r.OK {
		t.Fatal(r)
	}
	if err := c.app.banco.DefinirConfiguracao(c.app.ctx, cfgAvisosDoDia, ""); err != nil {
		t.Fatal(err)
	}
	avisos, _ = c.app.AvisosDoDia()
	if len(avisos) != 1 || !strings.Contains(avisos[0].Texto, "1 rascunho recorrente criado de novembro/2026") {
		t.Fatalf("gerado sozinho: %+v", avisos)
	}
	l, _ := c.app.Lancamento(id)
	if len(l.Rascunhos) != 1 || l.Rascunhos[0].ValorExibicao != "R$ 300,00" {
		t.Fatalf("rascunho: %+v", l.Rascunhos)
	}
	if s, _ := c.app.SituacaoDaFila(); s.NaFila != 0 {
		t.Fatal("nada vai para a fila sozinho")
	}
}

func TestRecorrentesPermissoes(t *testing.T) {
	c, id := cenarioRecorrentes(t)
	if r := c.app.SalvarPessoa(PessoaForm{Nome: "Bia", Login: "bia", Papel: "operador", Ativo: true, Senha: "senha inicial", Confirmacao: "senha inicial"}); !r.OK {
		t.Fatal(r)
	}
	c.app.Bloquear()
	if r := c.app.Entrar("bia", "senha inicial"); !r.OK {
		t.Fatal(r)
	}
	if r := c.app.TrocarMinhaSenha("senha inicial", "senha da bia", "senha da bia"); !r.OK {
		t.Fatal(r)
	}
	// Operador gera (lançar) mas não cria modelo (cadastro do cliente).
	if r := c.app.SalvarModeloRecorrente(id, ModeloRecorrenteForm{Nome: "X"}); !strings.Contains(r.Erro, "não pode") {
		t.Fatalf("operador e modelo: %+v", r)
	}
	if g := c.app.GerarRecorrentes(id, "2026-11"); strings.Contains(g.Erro, "não pode") || !strings.Contains(g.Erro, "não tem modelos") {
		t.Fatalf("operador gera: %+v", g)
	}
}

func TestRecorrentesPeloAssistente(t *testing.T) {
	c, id := cenarioRecorrentes(t)
	if r := c.app.SalvarModeloRecorrente(id, ModeloRecorrenteForm{Nome: "Aluguel", Valor: "1.500,00", Dia: "10", Inicio: "11/2026",
		ServicoID: "0", TomadorNome: "Maria Souza", TomadorDoc: "529.982.247-25", Ativo: true}); !r.OK {
		t.Fatal(r)
	}
	ligar(t, c, ConfigAssistente{Ligado: true, Nivel: NivelConsultar, Emissao: EmissaoNoApp}, "")
	s := conectarIA(t, c, nil)
	m, erro := chamar(t, s, "listar_recorrentes", map[string]any{"cliente_id": id})
	if erro != "" || len(m["modelos"].([]any)) != 1 || strings.Contains(strings.Join(nomesFerramentas(t, s), " "), "gerar_recorrentes") {
		t.Fatalf("consulta: %v %s", m, erro)
	}

	ligar(t, c, ConfigAssistente{Ligado: true, Nivel: NivelLancar, Emissao: EmissaoNoApp}, "")
	if _, erro := chamar(t, s, "gerar_recorrentes", map[string]any{"cliente_id": id}); !strings.Contains(erro, "falta o mês") {
		t.Fatalf("sem competência pergunta: %q", erro)
	}
	m, erro = chamar(t, s, "gerar_recorrentes", map[string]any{"cliente_id": id, "competencia": "2026-11", "motivo": "gera as de novembro"})
	if erro != "" || m["geradas"].(float64) != 1 {
		t.Fatalf("gerar: %v %s", m, erro)
	}
	rev := m["revisao"].(map[string]any)
	if nota := rev["notas"].([]any)[0].(map[string]any); nota["recorrente"] != "recorrente: Aluguel" {
		t.Fatalf("revisão: %v", rev)
	}
	notaID := int64(m["nota_ids"].([]any)[0].(float64))
	if m, _ := chamar(t, s, "gerar_recorrentes", map[string]any{"cliente_id": id, "competencia": "2026-11"}); m["geradas"].(float64) != 0 {
		t.Fatalf("repetido não duplica: %v", m)
	}
	regs, _ := c.app.banco.RegistrosDaNota(c.app.ctx, notaID)
	if len(regs) != 1 || !strings.Contains(regs[0].Usuario, "via claude-teste") {
		t.Fatalf("registro de uso: %+v", regs)
	}
}
