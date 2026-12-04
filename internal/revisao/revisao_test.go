package revisao

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/ambiente"
	"github.com/leandrodaf/nfse-emissor/internal/clientes"
	"github.com/leandrodaf/nfse-emissor/internal/dps"
	"github.com/leandrodaf/nfse-emissor/internal/notas"
)

var agora = time.Date(2026, 11, 15, 12, 0, 0, 0, dps.FusoBrasilia)

func contexto() Contexto {
	return Contexto{
		Cliente:     clientes.Cliente{CNPJ: "11222333000181", RazaoSocial: "Salão X", Email: "x@example.com", Regime: dps.MEI},
		Servicos:    []clientes.Servico{{ID: 1, Apelido: "Corte", Descricao: "Corte de cabelo", CodigoNBS: "126011100", Padrao: true}},
		Certificado: &clientes.Certificado{CNPJ: "11222333000181", ValidoDe: agora.AddDate(-1, 0, 0), ValidoAte: agora.AddDate(1, 0, 0)},
		Agora:       agora,
		MediaValor:  31000, QtdHistorico: 30,
		NomePorDocumento: map[string]string{}, Existentes: map[string]int{},
	}
}

func nota(dia int, valor dps.Centavos) notas.Nota {
	return notas.Nota{ID: int64(dia), DataServico: time.Date(2026, 11, dia, 0, 0, 0, 0, dps.FusoBrasilia), Valor: valor,
		TomadorDoc: "52998224725", TomadorNome: "Maria Souza"}
}

func codigos(v []Verificacao, nivel Nivel) []string {
	var c []string
	for _, x := range v {
		if x.Nivel == nivel {
			c = append(c, x.Codigo)
		}
	}
	return c
}

func TestNotaLimpaEstaPronta(t *testing.T) {
	v := Verificar(nota(3, 30000), contexto())
	if s := SituacaoDe(v, nil); s != Pronta || len(v) != 0 {
		t.Fatalf("nota normal: %s %+v", s, v)
	}
}

func TestBloqueios(t *testing.T) {
	c := contexto()
	c.Certificado = nil
	v := Verificar(nota(3, 30000), c)
	if SituacaoDe(v, nil) != Bloqueada || !strings.Contains(v[0].Mensagem, "falta o certificado") {
		t.Fatalf("sem certificado: %+v", v)
	}
	n := nota(20, 0) // futura e sem valor
	n.TomadorDoc = "111"
	v = Verificar(n, contexto())
	if len(codigos(v, Bloqueia)) < 3 {
		t.Fatalf("dados inválidos: %+v", v)
	}
	n = nota(3, 100)
	n.ServicoID = 99
	if v := Verificar(n, contexto()); codigos(v, Bloqueia)[0] != "servico" {
		t.Fatalf("serviço apagado: %+v", v)
	}
}

func TestPerguntasEConfirmacao(t *testing.T) {
	c := contexto()
	n := nota(3, 250000) // 8x a média
	v := Verificar(n, c)
	if SituacaoDe(v, nil) != Pendente {
		t.Fatalf("valor alto deveria perguntar: %+v", v)
	}
	if !strings.Contains(v[0].Mensagem, "R$ 2.500,00, 8 vezes a média de Salão X (R$ 310,00)") {
		t.Fatalf("mensagem: %s", v[0].Mensagem)
	}
	respondidas := map[string]bool{v[0].Chave: true}
	if SituacaoDe(v, respondidas) != Pronta {
		t.Fatal("respondida, a nota fica pronta")
	}
	// Mudou o valor: a resposta antiga não vale mais.
	n.Valor = 300000
	if SituacaoDe(Verificar(n, c), respondidas) != Pendente {
		t.Fatal("dados mudaram: a pergunta volta")
	}
}

func TestDuplicataNomeEEmpresa(t *testing.T) {
	c := contexto()
	a, b := nota(3, 8500), nota(3, 8500)
	b.ID = 99
	c.Lote = []notas.Nota{a, b}
	if v := Verificar(a, c); !strings.Contains(strings.Join(codigos(v, Pergunta), ","), "duplicata") {
		t.Fatalf("duplicata no lote: %+v", v)
	}
	c.Lote = nil
	c.Existentes[ChaveDuplicata(a)] = 1
	c.NomePorDocumento["52998224725"] = "Mariana Lima"
	v := Verificar(a, c)
	todas := strings.Join(codigos(v, Pergunta), ",")
	if !strings.Contains(todas, "duplicata") || !strings.Contains(todas, "nome_diferente") {
		t.Fatalf("duplicata emitida e nome diferente: %+v", v)
	}
	// Sem CPF não é duplicata (dois cortes iguais no mesmo dia são normais), mas avisa.
	anon := nota(3, 30000)
	anon.TomadorDoc, anon.TomadorNome = "", ""
	v = Verificar(anon, contexto())
	if len(codigos(v, Pergunta)) != 0 || codigos(v, Avisa)[0] != "sem_tomador" {
		t.Fatalf("sem tomador: %+v", v)
	}
	emp := nota(3, 30000)
	emp.TomadorDoc, emp.TomadorNome = "12ABC34501DE35", "Empresa Y"
	if v := Verificar(emp, contexto()); codigos(v, Pergunta)[0] != "tomador_empresa" {
		t.Fatalf("tomador empresa: %+v", v)
	}
}

func TestRetroativaImportacaoEAvisos(t *testing.T) {
	c := contexto()
	c.Cliente.Email = ""
	c.Certificado.ValidoAte = agora.AddDate(0, 0, 10)
	n := notas.Nota{DataServico: time.Date(2026, 10, 30, 0, 0, 0, 0, dps.FusoBrasilia), Valor: 30000, Descricao: "Serviço",
		AlertasImportacao: []string{"Na linha 3, '1.200' foi lido como R$ 1.200,00. Está certo?"}}
	v := Verificar(n, c)
	p := strings.Join(codigos(v, Pergunta), ",")
	a := strings.Join(codigos(v, Avisa), ",")
	if !strings.Contains(p, "importacao") || !strings.Contains(p, "retroativa") {
		t.Fatalf("perguntas: %s", p)
	}
	for _, cod := range []string{"certificado", "sem_tomador", "sem_email", "descricao"} {
		if !strings.Contains(a, cod) {
			t.Errorf("faltou aviso %s: %s", cod, a)
		}
	}
	for _, x := range v {
		if x.Codigo == "retroativa" && !strings.Contains(x.Mensagem, "outubro em novembro") {
			t.Fatalf("mensagem retroativa: %s", x.Mensagem)
		}
	}
}

func TestIBSCBSNaDataDoServico(t *testing.T) {
	c := contexto()
	c.Agora = time.Date(2026, 12, 15, 12, 0, 0, 0, dps.FusoBrasilia)
	c.Servicos[0].CodigoTributacaoNacional, c.Servicos[0].CodigoNBS = "060101", "126021000"
	c.Servicos[0].CIndOp, c.Servicos[0].CST, c.Servicos[0].CClassTrib = "030103", "000", "000001"
	n := nota(3, 30000)
	n.DataServico = time.Date(2026, 12, 5, 0, 0, 0, 0, dps.FusoBrasilia)
	// 05/12: o cIndOp 030103 ainda vale.
	if v := Verificar(n, c); len(codigos(v, Bloqueia)) != 0 || len(codigos(v, Avisa)) != 0 {
		t.Fatalf("antes da troca de tabela: %+v", v)
	}
	// 10/12: saiu da tabela em 07/12 → bloqueia, explicando.
	n.DataServico = time.Date(2026, 12, 10, 0, 0, 0, 0, dps.FusoBrasilia)
	v := Verificar(n, c)
	if b := codigos(v, Bloqueia); len(b) != 1 || b[0] != "ibscbs" || !strings.Contains(v[0].Mensagem, "valeu até 06/12/2026") {
		t.Fatalf("depois da troca: %+v", v)
	}
	// Códigos válidos mas fora do Anexo VIII para o serviço: só aviso.
	c.Servicos[0].CIndOp, c.Servicos[0].CST, c.Servicos[0].CClassTrib = "100301", "200", "200052"
	v = Verificar(n, c)
	if len(codigos(v, Bloqueia)) != 0 || !slices.Contains(codigos(v, Avisa), "ibscbs") {
		t.Fatalf("fora do Anexo VIII: %+v", v)
	}
}

// Primeira emissão em produção: a primeira nota do lote sai; as outras
// perguntam (o recomendado é conferir uma no portal antes do resto).
func TestPrimeiraEmissaoEmProducao(t *testing.T) {
	c := contexto()
	c.Cliente.Ambiente = ambiente.Producao
	c.Lote = []notas.Nota{nota(3, 30000), nota(4, 31000), nota(5, 32000)}
	if v := Verificar(c.Lote[0], c); slices.Contains(codigos(v, Pergunta), "primeira_producao") {
		t.Fatalf("a primeira do lote sai sem pergunta: %+v", v)
	}
	v := Verificar(c.Lote[1], c)
	if !slices.Contains(codigos(v, Pergunta), "primeira_producao") || !strings.Contains(v[0].Mensagem, "primeira emissão em PRODUÇÃO de Salão X") {
		t.Fatalf("as outras perguntam: %+v", v)
	}
	if SituacaoDe(v, map[string]bool{v[0].Chave: true}) != Pronta {
		t.Fatal("respondida, fica pronta")
	}
	for nome, ajuste := range map[string]func(*Contexto){
		"já emitiu em produção": func(x *Contexto) { x.NotasEmProducao = 1 },
		"em testes":             func(x *Contexto) { x.Cliente.Ambiente = ambiente.ProducaoRestrita },
		"lote de uma nota":      func(x *Contexto) { x.Lote = x.Lote[1:2] },
	} {
		x := c
		ajuste(&x)
		if v := Verificar(c.Lote[1], x); slices.Contains(codigos(v, Pergunta), "primeira_producao") {
			t.Fatalf("%s: não pergunta: %+v", nome, v)
		}
	}
}

// Lote muito maior que o normal do cliente: pergunta uma vez, na primeira nota.
func TestLoteMuitoMaiorQueONormal(t *testing.T) {
	c := contexto()
	c.MediaPorMes = 4
	for i := range 12 {
		c.Lote = append(c.Lote, nota(1+i%10, 30000+dps.Centavos(i)))
		c.Lote[i].ID = int64(100 + i)
	}
	v := Verificar(c.Lote[0], c)
	if !slices.Contains(codigos(v, Pergunta), "lote_grande") || !strings.Contains(strings.Join(mensagens(v), " "), "12 notas") {
		t.Fatalf("lote de 12 com média de 4 por mês: %+v", v)
	}
	if v := Verificar(c.Lote[1], c); slices.Contains(codigos(v, Pergunta), "lote_grande") {
		t.Fatal("só na primeira nota do lote")
	}
	c.MediaPorMes = 5 // 12 < 3×5
	if v := Verificar(c.Lote[0], c); slices.Contains(codigos(v, Pergunta), "lote_grande") {
		t.Fatal("dentro do normal não pergunta")
	}
}

func mensagens(v []Verificacao) []string {
	var m []string
	for _, x := range v {
		m = append(m, x.Mensagem)
	}
	return m
}

// Faturamento do ano chegando ao alerta do limite do regime (spec: "Com este
// lote, o cliente chega a 85% do limite anual. Seguir?").
func TestLimiteAnual(t *testing.T) {
	c := contexto() // MEI: limite R$ 81.000,00, alerta em 80%
	c.Lote = []notas.Nota{nota(3, 100000), nota(4, 100000)}
	c.FaturadoNoAno = 6_300_000 // R$ 63.000,00 + R$ 2.000,00 do lote = 80,2%
	v := Verificar(c.Lote[0], c)
	if !slices.Contains(codigos(v, Pergunta), "limite_anual") || !strings.Contains(strings.Join(mensagens(v), " "), "chega a 80% do limite anual (R$ 81.000,00)") {
		t.Fatalf("80%% do limite: %+v", v)
	}
	if v := Verificar(c.Lote[1], c); slices.Contains(codigos(v, Pergunta), "limite_anual") {
		t.Fatal("pergunta uma vez, na primeira nota do lote")
	}
	c.FaturadoNoAno = 6_000_000 // 76,5%
	if v := Verificar(c.Lote[0], c); slices.Contains(codigos(v, Pergunta), "limite_anual") {
		t.Fatal("abaixo do alerta não pergunta")
	}
	c.Cliente.AlertaLimite = 70 // alerta configurado pelo cliente
	if v := Verificar(c.Lote[0], c); !slices.Contains(codigos(v, Pergunta), "limite_anual") {
		t.Fatal("alerta do cliente em 70%")
	}
	c.FaturadoNoAno = 8_000_000 // passa do limite
	v = Verificar(c.Lote[0], c)
	if !strings.Contains(strings.Join(mensagens(v), " "), "PASSA do limite anual (R$ 81.000,00): chega a R$ 82.000,00 no ano (101%)") {
		t.Fatalf("acima do limite: %+v", mensagens(v))
	}
	c.Cliente.LimiteAnual = 100_000_00 // limite próprio (ex.: proporcional) de R$ 100.000,00
	if pct, _, _ := PassaDoAlerta(c); pct != 82 {
		t.Fatalf("limite próprio: %d%%", pct)
	}
	// Nota de outro ano não entra na soma do ano.
	c = contexto()
	c.FaturadoNoAno = 6_400_000
	velha := nota(3, 500000)
	velha.DataServico = velha.DataServico.AddDate(-1, 0, 0)
	c.Lote = []notas.Nota{velha}
	if pct, total, _ := PassaDoAlerta(c); total != 6_400_000 || pct != 79 {
		t.Fatalf("nota do ano passado: %d %d", pct, total)
	}
}

// A substituta avisa que a anterior será cancelada, não é duplicata da nota
// que substitui e não soma com ela no limite do ano.
func TestSubstituta(t *testing.T) {
	c := contexto()
	original := nota(3, 30000)
	original.ID = 100
	c.Existentes[ChaveDuplicata(original)] = 1
	c.Substituidas = map[int64]Substituida{100: {Nota: original, Numero: 41}}
	sub := nota(3, 30000)
	sub.SubstituiNotaID = 100
	v := Verificar(sub, c)
	if p := codigos(v, Pergunta); slices.Contains(p, "duplicata") {
		t.Fatalf("substituta não é duplicata da original: %+v", v)
	}
	var aviso string
	for _, x := range v {
		if x.Codigo == "substituicao" {
			aviso = x.Mensagem
		}
	}
	if x := "Esta nota substitui a nº 41; quando for emitida, a anterior é cancelada pelo governo"; aviso != x {
		t.Fatalf("aviso: %q", aviso)
	}
	if SituacaoDe(v, nil) != Pronta {
		t.Fatalf("aviso não trava: %+v", v)
	}
	// Uma terceira nota igual continua sendo duplicata.
	c.Existentes[ChaveDuplicata(original)] = 2
	if p := codigos(Verificar(sub, c), Pergunta); !slices.Contains(p, "duplicata") {
		t.Fatal("outra nota igual é duplicata")
	}
	// Original que deixou de estar ativa: bloqueia.
	c.Substituidas = nil
	if b := codigos(Verificar(sub, c), Bloqueia); !slices.Contains(b, "substituicao") {
		t.Fatal("original inativa deveria bloquear")
	}
	// Limite do ano: a original sai quando a substituta entra.
	c = contexto()
	c.Cliente.Regime = dps.MEI
	c.FaturadoNoAno = 30000
	c.Substituidas = map[int64]Substituida{100: {Nota: original, Numero: 41}}
	c.Lote = []notas.Nota{sub}
	if _, total, _ := PassaDoAlerta(c); total != 30000 {
		t.Fatalf("total do ano com a substituta: %d", total)
	}
}
