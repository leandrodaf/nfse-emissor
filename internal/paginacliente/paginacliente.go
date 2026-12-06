// Package paginacliente gera a "página do cliente": um único arquivo HTML,
// autocontido, com as notas fiscais de serviço que o escritório emitiu para a
// empresa num ano. A contadora salva o arquivo e manda ao dono da empresa,
// que abre no celular ou no computador (sem servidor, sem login).
//
// O pacote é puro: recebe os dados prontos (sem banco) e devolve os bytes do
// HTML. Tudo o que vem de dados passa pelo html/template (escapado); o CPF de
// tomador pessoa física sai mascarado, porque o arquivo sai do escritório.
package paginacliente

import (
	"bytes"
	_ "embed"
	"errors"
	"html/template"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/documento"
	"github.com/leandrodaf/nfse-emissor/internal/documentos"
	"github.com/leandrodaf/nfse-emissor/internal/dps"
	"github.com/leandrodaf/nfse-emissor/internal/formato"
)

// PortalOficial é o endereço do portal nacional da NFS-e, onde o dono vê e
// baixa todas as notas com a conta gov.br.
const PortalOficial = "https://www.nfse.gov.br"

// Situacao da nota na página.
type Situacao int

const (
	// Valida: a nota vale (entra nos totais).
	Valida Situacao = iota
	// Cancelada: cancelada no governo (fora dos totais).
	Cancelada
	// Substituida: cancelada por substituição (fora dos totais; a nova entra).
	Substituida
)

// Texto da situação para o dono da empresa.
func (s Situacao) Texto() string {
	switch s {
	case Cancelada:
		return "Cancelada"
	case Substituida:
		return "Substituída"
	default:
		return "Válida"
	}
}

// Nota é uma nota emitida.
type Nota struct {
	Numero      int64
	DataServico time.Time
	EmitidaEm   time.Time
	TomadorNome string
	// TomadorDoc: CPF ou CNPJ (com ou sem pontuação). O CPF sai mascarado.
	TomadorDoc  string
	Valor       dps.Centavos
	Situacao    Situacao
	ChaveAcesso string
	// Observacao curta (ex.: "Substitui a nº 41"); vazio = nenhuma.
	Observacao string
}

// Dados da página.
type Dados struct {
	PrestadorRazao string
	// PrestadorCNPJ com ou sem pontuação (a página mostra formatado).
	PrestadorCNPJ string
	// Escritorio: nome do escritório (vazio = não aparece).
	Escritorio string
	Ano        int
	Notas      []Nota
	// LimiteAnual de faturamento (0 = a página não mostra o uso do limite).
	LimiteAnual dps.Centavos
	// DAS: texto pronto da estimativa do DAS (vazio = não aparece).
	DAS      string
	GeradaEm time.Time
	// Teste: notas do ambiente de testes (faixa "sem valor fiscal" no topo).
	Teste bool
}

// Mes é uma linha da tabela por mês (pela data do serviço).
type Mes struct {
	Nome       string
	Quantidade int
	Total      dps.Centavos
}

// Resumo são as contas da página: só as notas válidas entram nos totais;
// canceladas e substituídas são contadas à parte.
type Resumo struct {
	Total            dps.Centavos
	Quantidade       int
	Canceladas       int
	Substituidas     int
	ValorForaDoTotal dps.Centavos
	// PercentualLimite: quanto do limite anual o total usa (0 sem limite).
	PercentualLimite int
	Meses            []Mes
}

var nomesMeses = [...]string{"Janeiro", "Fevereiro", "Março", "Abril", "Maio", "Junho", "Julho", "Agosto",
	"Setembro", "Outubro", "Novembro", "Dezembro"}

// Resumir faz as contas da página. A tabela por mês vai de janeiro até o
// último mês do ano com alguma nota (pela data do serviço).
func Resumir(d Dados) Resumo {
	var r Resumo
	var qtd [12]int
	var tot [12]dps.Centavos
	ultimo := -1
	for _, n := range d.Notas {
		m := int(n.DataServico.In(dps.FusoBrasilia).Month()) - 1
		if n.DataServico.In(dps.FusoBrasilia).Year() == d.Ano && m > ultimo {
			ultimo = m
		}
		switch n.Situacao {
		case Cancelada:
			r.Canceladas++
			r.ValorForaDoTotal += n.Valor
			continue
		case Substituida:
			r.Substituidas++
			r.ValorForaDoTotal += n.Valor
			continue
		}
		r.Quantidade++
		r.Total += n.Valor
		if n.DataServico.In(dps.FusoBrasilia).Year() == d.Ano {
			qtd[m]++
			tot[m] += n.Valor
		}
	}
	for m := 0; m <= ultimo; m++ {
		r.Meses = append(r.Meses, Mes{Nome: nomesMeses[m], Quantidade: qtd[m], Total: tot[m]})
	}
	if d.LimiteAnual > 0 {
		r.PercentualLimite = int(int64(r.Total) * 100 / int64(d.LimiteAnual))
	}
	return r
}

// Gerar devolve o HTML da página.
func Gerar(d Dados) ([]byte, error) {
	if d.Ano <= 0 {
		return nil, errors.New("página do cliente: ano inválido")
	}
	r := Resumir(d)
	v := visao{
		Titulo:      "Notas fiscais de serviço de " + strconv.Itoa(d.Ano),
		Empresa:     d.PrestadorRazao,
		CNPJ:        formato.CNPJ(documento.Limpar(d.PrestadorCNPJ)),
		Escritorio:  strings.TrimSpace(d.Escritorio),
		Ano:         d.Ano,
		GeradaEm:    dataHora(d.GeradaEm),
		Teste:       d.Teste,
		Total:       formato.Reais(int64(r.Total)),
		Quantidade:  plural(r.Quantidade, "nota válida", "notas válidas"),
		DAS:         d.DAS,
		Portal:      PortalOficial,
		ComLimite:   d.LimiteAnual > 0,
		Limite:      formato.Reais(int64(d.LimiteAnual)),
		Percentual:  r.PercentualLimite,
		Largura:     min(max(r.PercentualLimite, 0), 100),
		AcimaLimite: d.LimiteAnual > 0 && r.Total > d.LimiteAnual,
		Alerta:      r.PercentualLimite >= 80,
	}
	if r.Canceladas+r.Substituidas > 0 {
		var partes []string
		if r.Canceladas > 0 {
			partes = append(partes, plural(r.Canceladas, "cancelada", "canceladas"))
		}
		if r.Substituidas > 0 {
			partes = append(partes, plural(r.Substituidas, "substituída", "substituídas"))
		}
		v.ForaDoTotal = strings.Join(partes, " e ") + " (" + formato.Reais(int64(r.ValorForaDoTotal)) + "), fora do total"
	}
	for _, m := range r.Meses {
		v.Meses = append(v.Meses, linhaMes{Nome: m.Nome, Quantidade: m.Quantidade, Total: formato.Reais(int64(m.Total))})
	}
	notas := append([]Nota(nil), d.Notas...)
	sort.SliceStable(notas, func(i, j int) bool {
		if !notas[i].DataServico.Equal(notas[j].DataServico) {
			return notas[i].DataServico.After(notas[j].DataServico)
		}
		return notas[i].Numero > notas[j].Numero
	})
	for _, n := range notas {
		l := linhaNota{
			Numero:      strconv.FormatInt(n.Numero, 10),
			DataServico: formato.Data(n.DataServico),
			EmitidaEm:   formato.Data(n.EmitidaEm),
			Tomador:     tomador(n.TomadorNome, n.TomadorDoc),
			Valor:       formato.Reais(int64(n.Valor)),
			Situacao:    n.Situacao.Texto(),
			Classe:      [...]string{"valida", "cancelada", "substituida"}[n.Situacao],
			Fora:        n.Situacao != Valida,
			Observacao:  n.Observacao,
			Chave:       n.ChaveAcesso,
		}
		if n.ChaveAcesso != "" {
			l.Link = documentos.URLConsultaPublica + n.ChaveAcesso
		}
		v.Notas = append(v.Notas, l)
	}
	var b bytes.Buffer
	if err := modelo.Execute(&b, v); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// tomador: nome e documento (CPF mascarado; CNPJ completo).
func tomador(nome, doc string) string {
	nome = strings.TrimSpace(nome)
	d := documento.Limpar(doc)
	switch len(d) {
	case 11:
		d = documento.MascararCPF(d)
	case 14:
		d = formato.CNPJ(d)
	default:
		d = strings.TrimSpace(doc)
	}
	switch {
	case nome != "" && d != "":
		return nome + " · " + d
	case nome != "":
		return nome
	case d != "":
		return d
	}
	return "Consumidor não identificado"
}

func dataHora(t time.Time) string {
	if t.IsZero() {
		return "—"
	}
	return t.In(dps.FusoBrasilia).Format("02/01/2006 às 15:04")
}

func plural(n int, um, varios string) string {
	if n == 1 {
		return "1 " + um
	}
	return strconv.Itoa(n) + " " + varios
}

type visao struct {
	Titulo, Empresa, CNPJ, Escritorio string
	Ano                               int
	GeradaEm                          string
	Teste                             bool
	Total, Quantidade, ForaDoTotal    string
	DAS, Portal                       string
	ComLimite, AcimaLimite, Alerta    bool
	Limite                            string
	Percentual, Largura               int
	Meses                             []linhaMes
	Notas                             []linhaNota
}

type linhaMes struct {
	Nome       string
	Quantidade int
	Total      string
}

type linhaNota struct {
	Numero, DataServico, EmitidaEm, Tomador, Valor string
	Situacao, Classe, Observacao, Chave, Link      string
	Fora                                           bool
}

//go:embed pagina.html
var textoModelo string

var modelo = template.Must(template.New("pagina").Parse(textoModelo))
