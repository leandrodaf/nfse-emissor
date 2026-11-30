// Package rtc traz as tabelas oficiais da Reforma Tributária do Consumo (IBS e
// CBS) que a NFS-e usa, com vigência: CST, cClassTrib, indicador de operação
// (cIndOp) e a ligação item da LC 116 × NBS × cIndOp × cClassTrib (Anexo VIII
// do leiaute da NFS-e).
//
// Os dados vêm da Calculadora de Tributos da Receita Federal (licença MIT) e
// ficam embutidos em tabelas.json.gz, gerado por cmd/tabelasrtc
// (scripts/atualizar-tabelas-rtc.sh). Nada aqui acessa a rede.
package rtc

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"
)

// Vigencia em datas "AAAA-MM-DD"; Fim vazio = sem fim.
type Vigencia struct {
	Inicio string `json:"inicio"`
	Fim    string `json:"fim,omitempty"`
}

// Vale diz se a vigência cobre o dia d (no calendário de Brasília).
func (v Vigencia) Vale(d time.Time) bool {
	dia := d.In(fuso).Format("2006-01-02")
	return dia >= v.Inicio && (v.Fim == "" || dia <= v.Fim)
}

// CST do IBS e da CBS.
type CST struct {
	Codigo    string `json:"cst"`
	Descricao string `json:"descricao"`
	Vigencia
}

// Classificacao é um cClassTrib aplicável à NFS-e.
type Classificacao struct {
	Codigo       string  `json:"cClassTrib"`
	Descricao    string  `json:"descricao"`
	CST          string  `json:"cst"`
	Nomenclatura string  `json:"nomenclatura,omitempty"`
	TipoAliquota string  `json:"tipoAliquota"`
	ReducaoCBS   float64 `json:"reducaoCBS,omitempty"`
	ReducaoIBS   float64 `json:"reducaoIBS,omitempty"`
	Vigencia
}

// Indicador de operação (cIndOp): diz o local de incidência do IBS/CBS.
type Indicador struct {
	Codigo          string `json:"cIndOp"`
	LocalIncidencia string `json:"localIncidencia"`
	TipoOperacao    string `json:"tipoOperacao,omitempty"`
	Vigencia
}

// Ligacao do Anexo VIII: para um item da LC 116 e uma NBS, a combinação
// cIndOp × cClassTrib admitida.
type Ligacao struct {
	ItemLC116          string `json:"lc116"`
	NBS                string `json:"nbs"`
	CIndOp             string `json:"cIndOp"`
	CClassTrib         string `json:"cClassTrib"`
	Onerosa            bool   `json:"onerosa"`
	AdquirenteExterior bool   `json:"adqExterior,omitempty"`
	Vigencia
}

// ItemLC116 da lista de serviços (ex.: "6.01", "99.05.01").
type ItemLC116 struct {
	Codigo    string `json:"codigo"`
	Descricao string `json:"descricao"`
}

// NBS: Nomenclatura Brasileira de Serviços (9 dígitos).
type NBS struct {
	Codigo    string `json:"nbs"`
	Descricao string `json:"descricao"`
	Vigencia
}

// Origem das tabelas embutidas.
type Origem struct {
	Commit     string `json:"commit,omitempty"`
	VersaoBase string `json:"versaoBase"`
	DataBase   string `json:"dataBase"`
}

// Tabelas completas.
type Tabelas struct {
	Origem         Origem          `json:"origem"`
	CST            []CST           `json:"cst"`
	Classificacoes []Classificacao `json:"classificacoes"`
	Indicadores    []Indicador     `json:"indicadores"`
	Servicos       []Ligacao       `json:"servicos"`
	LC116          []ItemLC116     `json:"lc116"`
	NBS            []NBS           `json:"nbs"`
}

var fuso = func() *time.Location {
	if l, err := time.LoadLocation("America/Sao_Paulo"); err == nil {
		return l
	}
	return time.FixedZone("BRT", -3*3600)
}()

//go:embed tabelas.json.gz
var embutidas []byte

var (
	uma     sync.Once
	oficial *Tabelas
)

// Oficiais devolve as tabelas embutidas no app. Os testes garantem que o
// arquivo embutido é legível e coerente, por isso aqui um erro é pânico.
func Oficiais() *Tabelas {
	uma.Do(func() {
		t, err := Ler(embutidas)
		if err != nil {
			panic("rtc: tabelas embutidas ilegíveis: " + err.Error())
		}
		oficial = t
	})
	return oficial
}

// Ler decodifica um tabelas.json.gz e confere a coerência.
func Ler(gz []byte) (*Tabelas, error) {
	zr, err := gzip.NewReader(bytes.NewReader(gz))
	if err != nil {
		return nil, err
	}
	var t Tabelas
	if err := json.NewDecoder(zr).Decode(&t); err != nil {
		return nil, err
	}
	if err := t.Conferir(); err != nil {
		return nil, err
	}
	return &t, nil
}

// Conferir valida o formato dos códigos e se toda ligação aponta para
// cIndOp e cClassTrib existentes.
func (t *Tabelas) Conferir() error {
	var erros []error
	if len(t.CST) == 0 || len(t.Classificacoes) == 0 || len(t.Indicadores) == 0 || len(t.Servicos) == 0 {
		return errors.New("tabelas vazias")
	}
	cst, class, ind := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, c := range t.CST {
		if !digitos(c.Codigo, 3) {
			erros = append(erros, fmt.Errorf("CST %q", c.Codigo))
		}
		cst[c.Codigo] = true
	}
	for _, c := range t.Classificacoes {
		if !digitos(c.Codigo, 6) || !cst[c.CST] {
			erros = append(erros, fmt.Errorf("cClassTrib %q (CST %q)", c.Codigo, c.CST))
		}
		class[c.Codigo] = true
	}
	for _, i := range t.Indicadores {
		if !digitos(i.Codigo, 6) {
			erros = append(erros, fmt.Errorf("cIndOp %q", i.Codigo))
		}
		ind[i.Codigo] = true
	}
	for _, s := range t.Servicos {
		if !digitos(s.NBS, 9) || !ind[s.CIndOp] || !class[s.CClassTrib] {
			erros = append(erros, fmt.Errorf("ligação %s/%s → %s/%s", s.ItemLC116, s.NBS, s.CIndOp, s.CClassTrib))
		}
	}
	return errors.Join(erros...)
}

// Classificacao vigente no dia d.
func (t *Tabelas) Classificacao(codigo string, d time.Time) (Classificacao, bool) {
	return vigente(t.Classificacoes, d, func(c Classificacao) bool { return c.Codigo == codigo })
}

// Indicador vigente no dia d.
func (t *Tabelas) Indicador(codigo string, d time.Time) (Indicador, bool) {
	return vigente(t.Indicadores, d, func(i Indicador) bool { return i.Codigo == codigo })
}

// SituacaoTributaria (CST) vigente no dia d.
func (t *Tabelas) SituacaoTributaria(codigo string, d time.Time) (CST, bool) {
	return vigente(t.CST, d, func(c CST) bool { return c.Codigo == codigo })
}

// DescricaoNBS vigente no dia d.
func (t *Tabelas) DescricaoNBS(codigo string, d time.Time) (NBS, bool) {
	return vigente(t.NBS, d, func(n NBS) bool { return n.Codigo == codigo })
}

// vigente devolve a última versão que vale em d (as tabelas vêm ordenadas por início).
func vigente[T interface{ vale(time.Time) bool }](lista []T, d time.Time, eh func(T) bool) (T, bool) {
	var achado T
	ok := false
	for _, x := range lista {
		if eh(x) && x.vale(d) {
			achado, ok = x, true
		}
	}
	return achado, ok
}

func (v Vigencia) vale(d time.Time) bool { return v.Vale(d) }

// ItemDoCodigoTributacao converte o cTribNac (6 dígitos: item, subitem e desdobro) no item
// da LC 116 usado nas tabelas: "060101" → "6.01"; "990501" → "99.05.01".
func ItemDoCodigoTributacao(cTribNac string) string {
	if !digitos(cTribNac, 6) {
		return ""
	}
	if cTribNac[:2] == "99" {
		return "99." + cTribNac[2:4] + "." + cTribNac[4:6]
	}
	return strings.TrimLeft(cTribNac[:2], "0") + "." + cTribNac[2:4]
}

// Sugestao de preenchimento do grupo IBS/CBS para um serviço.
type Sugestao struct {
	CIndOp          string `json:"cIndOp"`
	LocalIncidencia string `json:"localIncidencia"`
	TipoOperacao    string `json:"tipoOperacao,omitempty"`
	CST             string `json:"cst"`
	DescricaoCST    string `json:"descricaoCST"`
	CClassTrib      string `json:"cClassTrib"`
	DescricaoClass  string `json:"descricaoClassificacao"`
	// NBS da ligação (útil quando a sugestão foi pedida sem NBS).
	NBS string `json:"nbs"`
	// ValeAte: último dia em que a combinação vale ("AAAA-MM-DD"); vazio = sem fim previsto.
	ValeAte string `json:"valeAte,omitempty"`
}

// Sugerir lista as combinações cIndOp × cClassTrib que o Anexo VIII admite
// no dia d para o serviço (cTribNac e, se houver, a NBS), considerando
// prestação onerosa a adquirente no país, que é o caso do app. Sem NBS, a
// lista cobre todas as NBS do item da LC 116 (sem repetir combinação).
func (t *Tabelas) Sugerir(cTribNac, nbs string, d time.Time) []Sugestao {
	item := ItemDoCodigoTributacao(cTribNac)
	if item == "" {
		return nil
	}
	var r []Sugestao
	visto := map[string]bool{}
	for _, l := range t.Servicos {
		if l.ItemLC116 != item || (nbs != "" && l.NBS != nbs) || !l.Onerosa || l.AdquirenteExterior || !l.Vale(d) {
			continue
		}
		chave := l.CIndOp + "/" + l.CClassTrib
		if nbs != "" {
			chave += "/" + l.NBS
		}
		if visto[chave] {
			continue
		}
		c, okC := t.Classificacao(l.CClassTrib, d)
		i, okI := t.Indicador(l.CIndOp, d)
		if !okC || !okI {
			continue
		}
		visto[chave] = true
		s := Sugestao{CIndOp: i.Codigo, LocalIncidencia: i.LocalIncidencia, TipoOperacao: i.TipoOperacao,
			CST: c.CST, CClassTrib: c.Codigo, DescricaoClass: c.Descricao, NBS: l.NBS,
			ValeAte: primeiroFim(l.Fim, i.Fim, c.Fim)}
		if st, ok := t.SituacaoTributaria(c.CST, d); ok {
			s.DescricaoCST = st.Descricao
		}
		r = append(r, s)
	}
	slices.SortStableFunc(r, func(a, b Sugestao) int {
		return strings.Compare(a.CIndOp+a.CClassTrib+a.NBS, b.CIndOp+b.CClassTrib+b.NBS)
	})
	return r
}

// Problema encontrado na conferência de um grupo IBS/CBS.
type Problema struct {
	Campo string // "cIndOp", "cst" ou "cClassTrib"
	// Grave: o governo recusaria (código inexistente, fora da vigência ou CST
	// incompatível). Sem Grave é só aviso (combinação fora do Anexo VIII).
	Grave    bool
	Mensagem string
}

// ConferirServico checa, para o dia d, os códigos informados de um serviço.
func (t *Tabelas) ConferirServico(cTribNac, nbs, cIndOp, cst, cClassTrib string, d time.Time) []Problema {
	var p []Problema
	dia := d.In(fuso).Format("02/01/2006")
	i, okI := t.Indicador(cIndOp, d)
	if !okI {
		p = append(p, Problema{"cIndOp", true, t.foraDeVigencia("indicador de operação", cIndOp, dia)})
	}
	c, okC := t.Classificacao(cClassTrib, d)
	if !okC {
		p = append(p, Problema{"cClassTrib", true, t.foraDeVigencia("classificação tributária", cClassTrib, dia)})
	}
	if _, ok := t.SituacaoTributaria(cst, d); !ok {
		p = append(p, Problema{"cst", true, fmt.Sprintf("CST %s não existe para a NFS-e em %s", cst, dia)})
	} else if okC && c.CST != cst {
		p = append(p, Problema{"cst", true, fmt.Sprintf("a classificação %s exige o CST %s, não %s", cClassTrib, c.CST, cst)})
	}
	if okI && okC {
		achou := false
		for _, s := range t.Sugerir(cTribNac, nbs, d) {
			if s.CIndOp == i.Codigo && s.CClassTrib == c.Codigo {
				achou = true
				break
			}
		}
		if !achou {
			p = append(p, Problema{"cIndOp", false, fmt.Sprintf(
				"a combinação indicador %s × classificação %s não está prevista no Anexo VIII para este serviço em %s", cIndOp, cClassTrib, dia)})
		}
	}
	return p
}

// foraDeVigencia explica por que o código não vale no dia: inexistente, já
// encerrado (até quando valeu) ou ainda futuro (a partir de quando vale).
func (t *Tabelas) foraDeVigencia(nome, codigo, dia string) string {
	msg := fmt.Sprintf("%s %s não vale em %s", nome, codigo, dia)
	var vs []Vigencia
	switch nome {
	case "indicador de operação":
		for _, x := range t.Indicadores {
			if x.Codigo == codigo {
				vs = append(vs, x.Vigencia)
			}
		}
	default:
		for _, x := range t.Classificacoes {
			if x.Codigo == codigo {
				vs = append(vs, x.Vigencia)
			}
		}
	}
	if len(vs) == 0 {
		return msg + " (código inexistente para a NFS-e)"
	}
	u := vs[len(vs)-1]
	if u.Fim != "" && u.Fim < dataISO(dia) {
		return msg + " (valeu até " + br(u.Fim) + ")"
	}
	return msg + " (vale a partir de " + br(u.Inicio) + ")"
}

func dataISO(br string) string {
	if d, err := time.Parse("02/01/2006", br); err == nil {
		return d.Format("2006-01-02")
	}
	return br
}

func br(iso string) string {
	if d, err := time.Parse("2006-01-02", iso); err == nil {
		return d.Format("02/01/2006")
	}
	return iso
}

func digitos(s string, n int) bool {
	if len(s) != n {
		return false
	}
	for i := range len(s) {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// primeiroFim é o fim mais próximo entre vigências (vazio = sem fim).
func primeiroFim(fins ...string) string {
	r := ""
	for _, f := range fins {
		if f != "" && (r == "" || f < r) {
			r = f
		}
	}
	return r
}
