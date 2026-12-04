// Package recorrencia tem os modelos de notas recorrentes do cliente (o
// aluguel, a mensalidade, a consultoria de todo mês) e as regras que decidem,
// para um mês de competência, quais rascunhos gerar.
//
// Regra da casa: o modelo só cria RASCUNHO. A emissão continua passando pela
// Revisão e pela confirmação de sempre; nada sai sozinho para o governo.
//
// Idempotência: cada (modelo, competência) gera no máximo uma vez. Gerar de
// novo não duplica, e o rascunho gerado que a contadora apagou não volta
// sozinho no mesmo mês (a decisão fica registrada; só volta se ela pedir).
//
// Não acessa banco nem rede: o armazenamento é a porta Repositorio (desktop:
// SQLite no store; a versão web passa a dela).
package recorrencia

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/leandrodaf/nfse-emissor/internal/clientes"
	"github.com/leandrodaf/nfse-emissor/internal/dps"
	"github.com/leandrodaf/nfse-emissor/internal/notas"
)

// UltimoDia: o modelo vence no último dia do mês (28, 29, 30 ou 31).
const UltimoDia = 0

// DiaMaximo: dias fixos vão de 1 a 28 (existem em todo mês).
const DiaMaximo = 28

// MesesAnteriores: além do mês atual, a geração aceita os dois anteriores
// (os mesmos meses do seletor de competência do Lançar notas).
const MesesAnteriores = 2

// Modelo de nota recorrente de um cliente.
type Modelo struct {
	ID        int64
	ClienteID int64
	// Nome que a contadora reconhece ("Aluguel da sala 3"); aparece na revisão
	// e no histórico como "recorrente: <nome>".
	Nome         string
	TomadorDoc   string
	TomadorNome  string
	TomadorEmail string
	// ServicoID 0 = serviço padrão do cliente.
	ServicoID int64
	Valor     dps.Centavos
	// Descricao com marcadores ({mes}, {ano}, {competencia}); vazia = a
	// descrição padrão do serviço.
	Descricao string
	// Dia do mês: 1 a 28, ou UltimoDia.
	Dia int
	// Inicio e Fim: primeiro dia do mês (Fim zero = sem fim).
	Inicio time.Time
	Fim    time.Time
	// Ativo: pausado não gera (nem avisa).
	Ativo bool
	// ProfissionalCNPJ: salão-parceiro, o profissional da nota (vazio = nenhum).
	ProfissionalCNPJ string
}

// Contexto do cadastro para validar o modelo.
type Contexto struct {
	Cliente       clientes.Cliente
	Servicos      []clientes.Servico
	Profissionais []clientes.Profissional
	Agora         time.Time
}

// Normalizar limpa e valida o modelo. Os nomes dos campos são os da tela.
// O tomador, o valor, a descrição e o profissional seguem as mesmas regras do
// rascunho (notas.Nota.Normalizar): o modelo nunca gera uma nota que a tela
// recusaria.
func (m *Modelo) Normalizar(c Contexto) clientes.ErrosCampo {
	erros := clientes.ErrosCampo{}
	m.Nome = strings.Join(strings.Fields(m.Nome), " ")
	switch {
	case m.Nome == "":
		erros["nome"] = "dê um nome ao modelo (ex.: Aluguel da sala 3)"
	case utf8.RuneCountInString(m.Nome) > 80:
		erros["nome"] = "o nome tem até 80 caracteres"
	}
	if m.Dia != UltimoDia && (m.Dia < 1 || m.Dia > DiaMaximo) {
		erros["dia"] = "escolha um dia de 1 a 28 ou o último dia do mês"
	}
	if m.Inicio.IsZero() {
		erros["inicio"] = "informe o mês de início (mm/aaaa)"
	} else {
		m.Inicio = Mes(m.Inicio)
	}
	if !m.Fim.IsZero() {
		m.Fim = Mes(m.Fim)
		if !m.Inicio.IsZero() && m.Fim.Before(m.Inicio) {
			erros["fim"] = "o último mês não pode ser antes do início"
		}
	}
	if m.ServicoID != 0 {
		achou := false
		for _, s := range c.Servicos {
			achou = achou || s.ID == m.ServicoID
		}
		if !achou {
			erros["servicoId"] = "escolha um serviço cadastrado neste cliente"
		}
	} else if len(c.Servicos) == 0 {
		erros["servicoId"] = "cadastre um serviço na aba Serviços antes"
	}
	if marcas := MarcadoresDesconhecidos(m.Descricao); len(marcas) > 0 {
		erros["descricao"] = fmt.Sprintf("marcador desconhecido %s: use {mes}, {ano} ou {competencia}", strings.Join(marcas, ", "))
	}
	// O resto é a regra do rascunho, aplicada à nota que o modelo gera.
	exemplo := m.nota(Mes(c.Agora))
	exemplo.DataServico = notas.Dia(c.Agora)
	if e := exemplo.Normalizar(c.Agora); e != nil {
		for campo, msg := range e {
			if campo == "dataServico" {
				continue
			}
			if _, ja := erros[campo]; !ja {
				erros[campo] = msg
			}
		}
	}
	m.TomadorDoc, m.TomadorNome, m.TomadorEmail = exemplo.TomadorDoc, exemplo.TomadorNome, exemplo.TomadorEmail
	m.ProfissionalCNPJ = exemplo.ProfissionalCNPJ
	m.Descricao = strings.TrimSpace(m.Descricao)
	if m.ProfissionalCNPJ != "" && erros["profissionalCnpj"] == "" {
		switch {
		case !c.Cliente.SalaoParceiro:
			erros["profissionalCnpj"] = "o cliente não é salão-parceiro (ligue na aba Tributação)"
		case !profissionalCadastrado(m.ProfissionalCNPJ, c.Profissionais):
			erros["profissionalCnpj"] = "escolha um profissional cadastrado na aba Tributação"
		}
	}
	if len(erros) > 0 {
		return erros
	}
	return nil
}

func profissionalCadastrado(cnpj string, profs []clientes.Profissional) bool {
	for _, p := range profs {
		if p.CNPJ == cnpj {
			return true
		}
	}
	return false
}

// Mes devolve o primeiro dia do mês (competência), no fuso de Brasília.
func Mes(t time.Time) time.Time { return notas.Competencia(t) }

// LerCompetencia lê "AAAA-MM".
func LerCompetencia(s string) (time.Time, error) {
	t, err := time.ParseInLocation("2006-01", strings.TrimSpace(s), dps.FusoBrasilia)
	if err != nil {
		return time.Time{}, errors.New("competência inválida (use AAAA-MM)")
	}
	return t, nil
}

// Chave da competência no banco ("AAAA-MM").
func Chave(comp time.Time) string { return Mes(comp).Format("2006-01") }

// CompetenciaPermitida: o mês atual ou um dos dois anteriores. Mês futuro
// daria data de serviço futura; mês muito antigo não aparece no seletor.
func CompetenciaPermitida(comp, agora time.Time) error {
	c, atual := Mes(comp), Mes(agora)
	if c.After(atual) {
		return errors.New("não dá para gerar notas de um mês que ainda não começou")
	}
	if c.Before(atual.AddDate(0, -MesesAnteriores, 0)) {
		return errors.New("escolha o mês atual ou um dos dois anteriores")
	}
	return nil
}

// ValeEm diz se o modelo está na vigência na competência (ignora pausa).
func (m Modelo) ValeEm(comp time.Time) bool {
	c := Mes(comp)
	if c.Before(Mes(m.Inicio)) {
		return false
	}
	return m.Fim.IsZero() || !c.After(Mes(m.Fim))
}

// DataEm é a data do serviço da nota gerada na competência.
func (m Modelo) DataEm(comp time.Time) time.Time {
	c := Mes(comp)
	ultimo := c.AddDate(0, 1, -1)
	if m.Dia == UltimoDia || m.Dia > ultimo.Day() {
		return ultimo
	}
	return time.Date(c.Year(), c.Month(), m.Dia, 0, 0, 0, 0, dps.FusoBrasilia)
}

// TextoDia: "dia 10" ou "último dia".
func (m Modelo) TextoDia() string {
	if m.Dia == UltimoDia {
		return "último dia"
	}
	return "dia " + strconv.Itoa(m.Dia)
}

// Nota é o rascunho que o modelo gera na competência (descrição expandida).
func (m Modelo) Nota(comp time.Time) notas.Nota {
	n := m.nota(comp)
	n.DataServico = m.DataEm(comp)
	return n
}

func (m Modelo) nota(comp time.Time) notas.Nota {
	return notas.Nota{ClienteID: m.ClienteID, Valor: m.Valor, ServicoID: m.ServicoID,
		Descricao: ExpandirDescricao(m.Descricao, comp), TomadorDoc: m.TomadorDoc, TomadorNome: m.TomadorNome,
		TomadorEmail: m.TomadorEmail, ProfissionalCNPJ: m.ProfissionalCNPJ, Origem: notas.OrigemManual}
}

var nomesMeses = [...]string{"janeiro", "fevereiro", "março", "abril", "maio", "junho", "julho", "agosto",
	"setembro", "outubro", "novembro", "dezembro"}

// NomeMes: "novembro".
func NomeMes(comp time.Time) string { return nomesMeses[Mes(comp).Month()-1] }

// Marcadores aceitos na descrição.
var Marcadores = []string{"{mes}", "{ano}", "{competencia}"}

// ExpandirDescricao troca {mes} (novembro), {ano} (2026) e {competencia} (11/2026).
func ExpandirDescricao(texto string, comp time.Time) string {
	c := Mes(comp)
	return strings.NewReplacer("{mes}", NomeMes(c), "{ano}", strconv.Itoa(c.Year()),
		"{competencia}", c.Format("01/2006")).Replace(texto)
}

var reMarcador = regexp.MustCompile(`\{[^{}]*\}`)

// MarcadoresDesconhecidos lista os {…} da descrição que não são marcadores.
func MarcadoresDesconhecidos(texto string) []string {
	var fora []string
	for _, m := range reMarcador.FindAllString(texto, -1) {
		conhecido := false
		for _, ok := range Marcadores {
			conhecido = conhecido || m == ok
		}
		if !conhecido {
			fora = append(fora, m)
		}
	}
	return fora
}

// Situacao da geração de um modelo numa competência.
type Situacao string

const (
	// Gerada: o rascunho existe (ou já virou nota).
	Gerada Situacao = "gerada"
	// Apagada: o rascunho gerado foi apagado; não gera de novo sozinho no mês.
	Apagada Situacao = "apagada"
)

// Geracao registra que o modelo gerou na competência (a trava de idempotência).
type Geracao struct {
	ModeloID    int64
	ClienteID   int64
	Competencia string // AAAA-MM
	NomeModelo  string
	NotaID      int64 // 0 depois que o rascunho foi apagado
	Situacao    Situacao
	GeradaEm    time.Time
	Usuario     string
}

// Decisao do que fazer com um modelo numa competência.
type Decisao string

const (
	Gerar          Decisao = "gerar"
	JaGerada       Decisao = "ja_gerada"
	RascunhoApagou Decisao = "rascunho_apagado"
	Pausado        Decisao = "pausado"
	ForaDaVigencia Decisao = "fora_da_vigencia"
	AindaNaoVenceu Decisao = "ainda_nao_venceu"
)

// Decidir: gera só modelo ativo, na vigência, que já venceu (a data do
// serviço não pode ser futura) e que ainda não gerou nesta competência.
func Decidir(m Modelo, comp, agora time.Time, g *Geracao) Decisao {
	switch {
	case g != nil && g.Situacao == Apagada:
		return RascunhoApagou
	case g != nil:
		return JaGerada
	case !m.Ativo:
		return Pausado
	case !m.ValeEm(comp):
		return ForaDaVigencia
	case m.DataEm(comp).After(notas.Dia(agora)):
		return AindaNaoVenceu
	}
	return Gerar
}

// Explicar a decisão para a tela ("Aluguel: já gerado em novembro/2026").
func Explicar(d Decisao, m Modelo, comp time.Time) string {
	mes := NomeMes(comp) + "/" + strconv.Itoa(Mes(comp).Year())
	switch d {
	case Gerar:
		return m.Nome + ": rascunho gerado para " + mes
	case JaGerada:
		return m.Nome + ": já gerado em " + mes + " (nada duplicado)"
	case RascunhoApagou:
		return m.Nome + ": o rascunho de " + mes + " foi apagado; não gera de novo sozinho"
	case Pausado:
		return m.Nome + ": pausado"
	case ForaDaVigencia:
		return m.Nome + ": fora da vigência em " + mes
	case AindaNaoVenceu:
		return m.Nome + ": vence no " + m.TextoDia() + " (ainda não chegou)"
	}
	return m.Nome
}

// Repositorio é a porta de armazenamento dos modelos e das gerações.
type Repositorio interface {
	ModelosDoCliente(ctx context.Context, clienteID int64) ([]Modelo, error)
	// ModelosAtivos de todos os clientes (lembrete do dia e "gerar sozinho").
	ModelosAtivos(ctx context.Context) ([]Modelo, error)
	SalvarModelo(ctx context.Context, m *Modelo) error
	RemoverModelo(ctx context.Context, clienteID, id int64) error
	// Geracoes da competência (AAAA-MM), por modelo. clienteID 0 = todos.
	Geracoes(ctx context.Context, clienteID int64, competencia string) (map[int64]Geracao, error)
	// GerarRascunho grava o rascunho e a trava (modelo, competência) na mesma
	// transação. Devolve false (sem gravar nada) se a trava já existia.
	GerarRascunho(ctx context.Context, g Geracao, n *notas.Nota) (bool, error)
	// LiberarApagada tira a trava de um rascunho apagado (gerar de novo, a pedido).
	LiberarApagada(ctx context.Context, modeloID int64, competencia string) error
	// NomesPorNota: nota → nome do modelo que a gerou (clienteID 0 = todos).
	NomesPorNota(ctx context.Context, clienteID int64) (map[int64]string, error)
	GerarSozinho(ctx context.Context, clienteID int64) (bool, error)
	DefinirGerarSozinho(ctx context.Context, clienteID int64, ligado bool) error
}

// Item do resultado de uma geração.
type Item struct {
	Modelo  Modelo
	Decisao Decisao
	NotaID  int64
	Texto   string
}

// Resultado de gerar uma competência.
type Resultado struct {
	Competencia time.Time
	Itens       []Item
}

// Geradas conta os rascunhos criados agora.
func (r Resultado) Geradas() int {
	n := 0
	for _, it := range r.Itens {
		if it.Decisao == Gerar {
			n++
		}
	}
	return n
}

// GerarRascunhos cria os rascunhos devidos da competência para os modelos dados.
// Corrida (dois cliques, dois computadores): a trava do repositório decide e
// quem chega depois vira "já gerado".
func GerarRascunhos(ctx context.Context, repo Repositorio, modelos []Modelo, comp, agora time.Time, usuario string) (Resultado, error) {
	comp = Mes(comp)
	r := Resultado{Competencia: comp}
	if err := CompetenciaPermitida(comp, agora); err != nil {
		return r, err
	}
	feitas := map[int64]map[int64]Geracao{} // cliente → modelo → geração
	for _, m := range modelos {
		if _, ok := feitas[m.ClienteID]; !ok {
			g, err := repo.Geracoes(ctx, m.ClienteID, Chave(comp))
			if err != nil {
				return r, err
			}
			feitas[m.ClienteID] = g
		}
		var g *Geracao
		if x, ok := feitas[m.ClienteID][m.ID]; ok {
			g = &x
		}
		it := Item{Modelo: m, Decisao: Decidir(m, comp, agora, g)}
		if g != nil {
			it.NotaID = g.NotaID
		}
		if it.Decisao == Gerar {
			n := m.Nota(comp)
			if e := n.Normalizar(agora); e != nil {
				return r, fmt.Errorf("%s: %w", m.Nome, e)
			}
			ok, err := repo.GerarRascunho(ctx, Geracao{ModeloID: m.ID, ClienteID: m.ClienteID, Competencia: Chave(comp),
				NomeModelo: m.Nome, Situacao: Gerada, GeradaEm: agora, Usuario: usuario}, &n)
			if err != nil {
				return r, err
			}
			if ok {
				it.NotaID = n.ID
			} else {
				it.Decisao = JaGerada
			}
		}
		it.Texto = Explicar(it.Decisao, m, comp)
		r.Itens = append(r.Itens, it)
	}
	return r, nil
}

// Devido: ativo, na vigência, já venceu e ainda não gerou (o lembrete do dia).
func Devido(m Modelo, comp, agora time.Time, g *Geracao) bool {
	return Decidir(m, comp, agora, g) == Gerar
}
