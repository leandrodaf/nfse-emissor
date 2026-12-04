package recorrencia

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/clientes"
	"github.com/leandrodaf/nfse-emissor/internal/dps"
	"github.com/leandrodaf/nfse-emissor/internal/notas"
)

func dia(a int, m time.Month, d int) time.Time {
	return time.Date(a, m, d, 12, 0, 0, 0, dps.FusoBrasilia)
}

func modelo() Modelo {
	return Modelo{ID: 1, ClienteID: 7, Nome: "Aluguel", TomadorDoc: "52998224725", TomadorNome: "Maria Souza",
		Valor: 150000, Descricao: "Aluguel de {mes}/{ano} ({competencia})", Dia: 10, Inicio: dia(2026, 10, 1), Ativo: true}
}

func TestDataEmEUltimoDia(t *testing.T) {
	m := modelo()
	m.Dia = UltimoDia
	if d := m.DataEm(dia(2027, 2, 15)); d.Day() != 28 {
		t.Fatalf("último dia de fevereiro: %v", d)
	}
	if d := m.DataEm(dia(2028, 2, 3)); d.Day() != 29 {
		t.Fatalf("ano bissexto: %v", d)
	}
	m.Dia = 28
	if d := m.DataEm(dia(2026, 11, 30)); d.Format("2006-01-02") != "2026-11-28" {
		t.Fatalf("dia 28: %v", d)
	}
}

func TestVigenciaEDescricao(t *testing.T) {
	m := modelo()
	m.Fim = dia(2026, 12, 1)
	for comp, vale := range map[time.Time]bool{dia(2026, 9, 1): false, dia(2026, 10, 31): true, dia(2026, 12, 5): true, dia(2027, 1, 1): false} {
		if m.ValeEm(comp) != vale {
			t.Fatalf("vigência em %v: esperava %v", comp, vale)
		}
	}
	if got := ExpandirDescricao(m.Descricao, dia(2026, 11, 3)); got != "Aluguel de novembro/2026 (11/2026)" {
		t.Fatalf("descrição: %q", got)
	}
	if fora := MarcadoresDesconhecidos("de {mes} e {cliente} e {Ano}"); strings.Join(fora, " ") != "{cliente} {Ano}" {
		t.Fatalf("marcadores: %v", fora)
	}
}

func TestDecidir(t *testing.T) {
	m := modelo()
	nov := dia(2026, 11, 1)
	casos := []struct {
		nome  string
		m     func(Modelo) Modelo
		agora time.Time
		g     *Geracao
		quer  Decisao
	}{
		{"venceu", nil, dia(2026, 11, 10), nil, Gerar},
		{"ainda não chegou o dia", nil, dia(2026, 11, 9), nil, AindaNaoVenceu},
		{"mês passado já venceu", nil, dia(2026, 12, 1), nil, Gerar},
		{"já gerada", nil, dia(2026, 11, 20), &Geracao{Situacao: Gerada}, JaGerada},
		{"rascunho apagado", nil, dia(2026, 11, 20), &Geracao{Situacao: Apagada}, RascunhoApagou},
		{"pausado", func(m Modelo) Modelo { m.Ativo = false; return m }, dia(2026, 11, 20), nil, Pausado},
		{"antes do início", func(m Modelo) Modelo { m.Inicio = dia(2026, 12, 1); return m }, dia(2026, 11, 20), nil, ForaDaVigencia},
	}
	for _, c := range casos {
		x := m
		if c.m != nil {
			x = c.m(m)
		}
		if got := Decidir(x, nov, c.agora, c.g); got != c.quer {
			t.Errorf("%s: %s, esperava %s", c.nome, got, c.quer)
		}
	}
}

func TestCompetenciaPermitida(t *testing.T) {
	agora := dia(2026, 12, 4)
	if err := CompetenciaPermitida(dia(2027, 1, 1), agora); err == nil {
		t.Fatal("mês futuro")
	}
	if err := CompetenciaPermitida(dia(2026, 9, 1), agora); err == nil {
		t.Fatal("três meses atrás")
	}
	if err := CompetenciaPermitida(dia(2026, 10, 1), agora); err != nil {
		t.Fatal(err)
	}
}

func TestNormalizar(t *testing.T) {
	c := Contexto{Cliente: clientes.Cliente{ID: 7}, Servicos: []clientes.Servico{{ID: 3, Apelido: "Sala"}}, Agora: dia(2026, 11, 20)}
	m := Modelo{Nome: "  ", TomadorDoc: "111.111.111-11", Valor: 0, Dia: 31, ServicoID: 9, Descricao: "{cliente}",
		Inicio: dia(2026, 11, 1), Fim: dia(2026, 10, 1), ProfissionalCNPJ: "11.222.333/0001-81"}
	e := m.Normalizar(c)
	for _, campo := range []string{"nome", "tomadorDoc", "valor", "dia", "servicoId", "descricao", "fim", "profissionalCnpj"} {
		if e[campo] == "" {
			t.Errorf("faltou erro em %s: %v", campo, e)
		}
	}
	m = modelo()
	m.ServicoID, m.TomadorDoc, m.TomadorEmail = 3, "529.982.247-25", " maria@example.com "
	if e := m.Normalizar(c); e != nil {
		t.Fatal(e)
	}
	if m.TomadorDoc != "52998224725" || m.TomadorEmail != "maria@example.com" {
		t.Fatalf("normalizado: %+v", m)
	}
	// Salão-parceiro: só profissional cadastrado.
	c.Cliente.SalaoParceiro = true
	c.Profissionais = []clientes.Profissional{{CNPJ: "11222333000181", Cota: 6000}}
	m.ProfissionalCNPJ = "11.444.777/0001-61"
	if e := m.Normalizar(c); !strings.Contains(e["profissionalCnpj"], "cadastrado") {
		t.Fatalf("profissional: %v", e)
	}
	m.ProfissionalCNPJ = "11.222.333/0001-81"
	if e := m.Normalizar(c); e != nil {
		t.Fatal(e)
	}
}

// repoFalso guarda em memória, com a mesma trava (modelo, competência).
type repoFalso struct {
	Repositorio
	geracoes map[string]Geracao
	notas    []notas.Nota
}

func (r *repoFalso) Geracoes(_ context.Context, clienteID int64, comp string) (map[int64]Geracao, error) {
	m := map[int64]Geracao{}
	for _, g := range r.geracoes {
		if g.Competencia == comp && g.ClienteID == clienteID {
			m[g.ModeloID] = g
		}
	}
	return m, nil
}

func (r *repoFalso) GerarRascunho(_ context.Context, g Geracao, n *notas.Nota) (bool, error) {
	chave := fmt.Sprint(g.Competencia, "|", g.ModeloID)
	if _, ja := r.geracoes[chave]; ja {
		return false, nil
	}
	n.ID = int64(len(r.notas) + 1)
	g.NotaID = n.ID
	r.geracoes[chave] = g
	r.notas = append(r.notas, *n)
	return true, nil
}

func TestGerarRascunhosIdempotente(t *testing.T) {
	r := &repoFalso{geracoes: map[string]Geracao{}}
	pausado := modelo()
	pausado.ID, pausado.Nome, pausado.Ativo = 2, "Pausado", false
	ctx, agora := context.Background(), dia(2026, 11, 20)
	res, err := GerarRascunhos(ctx, r, []Modelo{modelo(), pausado}, dia(2026, 11, 1), agora, "Ana")
	if err != nil || res.Geradas() != 1 || len(r.notas) != 1 {
		t.Fatalf("primeira: %+v %v", res, err)
	}
	n := r.notas[0]
	if n.Descricao != "Aluguel de novembro/2026 (11/2026)" || n.DataServico.Day() != 10 || n.Valor != 150000 || n.TomadorNome != "Maria Souza" {
		t.Fatalf("nota gerada: %+v", n)
	}
	res, err = GerarRascunhos(ctx, r, []Modelo{modelo()}, dia(2026, 11, 1), agora, "Ana")
	if err != nil || res.Geradas() != 0 || res.Itens[0].Decisao != JaGerada || len(r.notas) != 1 {
		t.Fatalf("segunda não duplica: %+v %v", res, err)
	}
	if _, err := GerarRascunhos(ctx, r, []Modelo{modelo()}, dia(2027, 1, 1), agora, "Ana"); err == nil {
		t.Fatal("competência futura")
	}
}
