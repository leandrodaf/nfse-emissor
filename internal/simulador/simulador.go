// Package simulador é um governo falso: imita a Sefin Nacional e o ADN com
// mTLS, guarda as DPS recebidas pelo Id e deixa programar falhas.
//
// Usado pelos testes e, no perfil de desenvolvimento com
// NFSE_EMISSOR_SIMULAR=1, pelo próprio app: nada vai para o governo de verdade.
package simulador

import (
	"bytes"
	"compress/gzip"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/ambiente"
	"github.com/leandrodaf/nfse-emissor/internal/sefin"
)

// Comportamento de um POST /nfse.
type Comportamento int

const (
	Emitir        Comportamento = iota // gera a nota
	Rejeitar                           // rejeita com o código em CodigoRejeicao
	Falhar                             // HTTP 503, sem gerar nota
	GerarEPerder                       // gera a nota e responde 503 (resposta "perdida")
	RecusarAcesso                      // HTTP 403 (certificado recusado)
)

// Governo falso.
type Governo struct {
	srv    *httptest.Server
	raizes *x509.CertPool

	mu sync.Mutex
	// Roteiro: comportamento de cada POST, em ordem; depois do fim, Emitir.
	Roteiro []Comportamento
	// RoteiroEventos: comportamento de cada POST de evento (Emitir = registra).
	RoteiroEventos []Comportamento
	// Eventos registrados: chave de acesso + tipo → XML do pedido.
	Eventos        map[string][]byte
	CodigoRejeicao string
	// Atraso de cada POST (para medir concorrência).
	Atraso time.Duration
	// Relogio: quanto o relógio do "governo" está à frente do computador
	// (cabeçalho Date das respostas; zero = o mesmo). Mude com AjustarRelogio.
	relogio time.Duration

	Recebidos [][]byte          // XMLs recebidos em POST, em ordem
	Emitidas  map[string]string // Id da DPS → chave
	// NFSes: chave → XML da NFS-e gerada (para GET /nfse/{chave}).
	NFSes map[string][]byte
	Ordem []string // Ids na ordem em que foram emitidos

	emCurso    int
	MaxEmCurso int
	porCNPJ    map[string]int
	MaxPorCNPJ int
	Consultas  int // HEAD + GET em /dps

	// Distribuição de DF-e (ver distribuicao.go).
	dfe               []dfeSimulado
	ultimoNSU         int64
	inventadas        map[string]bool
	semInventar       bool
	recusarProcuracao bool
	falharDFe         int
	consultasDFe      int
}

var (
	reID          = regexp.MustCompile(`Id="(DPS[0-9A-Z]{42})"`)
	reChaveValida = regexp.MustCompile(`^[0-9]{6}[0-9A-Z]{14}[0-9]{30}$`)
	reSubstituida = regexp.MustCompile(`<chSubstda>([0-9A-Z]{50})</chSubstda>`)
)

// Tipos de evento que o simulador conhece.
const (
	eventoCancelamento             = "101101"
	eventoCancelamentoSubstituicao = "105102"
)

// Novo sobe o governo falso em 127.0.0.1 (exige certificado de cliente).
func Novo() *Governo {
	g := &Governo{Emitidas: map[string]string{}, NFSes: map[string][]byte{}, porCNPJ: map[string]int{}, CodigoRejeicao: "E0206",
		Eventos: map[string][]byte{}, inventadas: map[string]bool{}}
	g.srv = httptest.NewUnstartedServer(http.HandlerFunc(g.servir))
	g.srv.TLS = &tls.Config{ClientAuth: tls.RequireAnyClientCert}
	g.srv.StartTLS()
	g.raizes = x509.NewCertPool()
	g.raizes.AddCert(g.srv.Certificate())
	return g
}

// Fechar desliga o servidor.
func (g *Governo) Fechar() { g.srv.Close() }

// Opcoes do cliente sefin apontando para este governo.
func (g *Governo) Opcoes(a ambiente.Ambiente) sefin.Opcoes {
	return sefin.Opcoes{Ambiente: a, BaseURL: g.srv.URL + "/SefinNacional", BaseURLADN: g.srv.URL,
		RaizesServidor: g.raizes, Timeout: 5 * time.Second}
}

// Programar define o roteiro dos próximos POSTs.
func (g *Governo) Programar(c ...Comportamento) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.Roteiro = append(g.Roteiro, c...)
}

// LimparRoteiro descarta o que ainda falta do roteiro (os próximos POSTs emitem).
func (g *Governo) LimparRoteiro() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.Roteiro = nil
}

// DefinirRoteiroEventos troca o roteiro dos próximos POSTs de evento.
func (g *Governo) DefinirRoteiroEventos(c ...Comportamento) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.RoteiroEventos = append([]Comportamento(nil), c...)
}

// Copia devolve uma foto segura dos registros.
func (g *Governo) Copia() (recebidos [][]byte, emitidas map[string]string, ordem []string, maxEmCurso, maxPorCNPJ, consultas int) {
	g.mu.Lock()
	defer g.mu.Unlock()
	e := make(map[string]string, len(g.Emitidas))
	for k, v := range g.Emitidas {
		e[k] = v
	}
	return append([][]byte(nil), g.Recebidos...), e, append([]string(nil), g.Ordem...), g.MaxEmCurso, g.MaxPorCNPJ, g.Consultas
}

// MarcarEmitida simula uma nota que já existe no governo.
func (g *Governo) MarcarEmitida(id string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.Emitidas[id] = ChaveDe(id)
}

// ChaveDe gera, para o Id de uma DPS, uma chave de acesso no formato da NFS-e
// (50 posições): município (7) + ambiente gerador (1) + tipo de inscrição (1)
// + inscrição (14) + número da NFS-e (13) + ano e mês (4) + código (9) + DV (1).
func ChaveDe(id string) string {
	mun, tipo, insc := id[3:10], id[10:11], id[11:25]
	numero := id[len(id)-13:]
	codigo := 0
	for _, r := range id {
		codigo = (codigo*31 + int(r)) % 1_000_000_000
	}
	base := mun + "2" + tipo + insc + numero + "2611" + fmt.Sprintf("%09d", codigo)
	soma, peso := 0, 2
	for i := len(base) - 1; i >= 0; i-- {
		soma += int(base[i]-'0') * peso
		peso++
		if peso > 9 {
			peso = 2
		}
	}
	dv := 11 - soma%11
	if dv >= 10 {
		dv = 0
	}
	return base + fmt.Sprint(dv)
}

// AjustarRelogio põe o relógio do governo falso d à frente do computador.
func (g *Governo) AjustarRelogio(d time.Duration) {
	g.mu.Lock()
	g.relogio = d
	g.mu.Unlock()
}

func (g *Governo) servir(w http.ResponseWriter, r *http.Request) {
	g.mu.Lock()
	if g.relogio != 0 {
		w.Header().Set("Date", time.Now().Add(g.relogio).UTC().Format(http.TimeFormat))
	}
	g.mu.Unlock()
	if len(r.TLS.PeerCertificates) == 0 {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	switch {
	case r.Method == http.MethodPost && r.URL.Path == "/SefinNacional/nfse":
		g.post(w, r)
	case strings.HasPrefix(r.URL.Path, "/SefinNacional/nfse/") && strings.Contains(r.URL.Path, "/eventos"):
		g.eventos(w, r)
	case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/SefinNacional/nfse/"):
		chave := strings.TrimPrefix(r.URL.Path, "/SefinNacional/nfse/")
		g.mu.Lock()
		x, ok := g.NFSes[chave]
		g.mu.Unlock()
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"chaveAcesso": chave, "nfseXmlGZipB64": comprimir(x)})
	case strings.HasPrefix(r.URL.Path, "/SefinNacional/dps/"):
		id := strings.TrimPrefix(r.URL.Path, "/SefinNacional/dps/")
		g.mu.Lock()
		g.Consultas++
		chave, ok := g.Emitidas[id]
		g.mu.Unlock()
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if r.Method == http.MethodGet {
			_ = json.NewEncoder(w).Encode(map[string]string{"chaveAcesso": chave})
		}
	case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/contribuintes/DFe/"):
		g.distribuir(w, r)
	case strings.HasSuffix(r.URL.Path, "/convenio"):
		_, _ = w.Write([]byte(`{"parametrosConvenio":{"tipoConvenioDeserializationSetter":1,"aderenteAmbienteNacional":1,"aderenteEmissorNacional":1,"situacaoEmissaoPadraoContribuintesRFB":1,"aderenteMAN":0}}`))
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

// eventos: POST /nfse/{chave}/eventos e GET /nfse/{chave}/eventos/{tipo}/{seq}.
func (g *Governo) eventos(w http.ResponseWriter, r *http.Request) {
	partes := strings.Split(strings.TrimPrefix(r.URL.Path, "/SefinNacional/nfse/"), "/")
	chave := partes[0]
	g.mu.Lock()
	defer g.mu.Unlock()
	// O simulador guarda as notas só na memória: depois de reiniciar o app, ele
	// aceita qualquer chave bem formada como emitida (para o perfil dev seguir
	// coerente). Chave fora do formato é recusada como no governo.
	if !reChaveValida.MatchString(chave) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"erros":[{"Codigo":"E1800","Descricao":"NFS-e não encontrada"}]}`))
		return
	}
	if r.Method == http.MethodGet {
		if len(partes) < 3 {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		x, ok := g.Eventos[chave+partes[2]]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"eventoXmlGZipB64": comprimir(x)})
		return
	}
	var corpo struct{ PedidoRegistroEventoXmlGZipB64 string }
	_ = json.NewDecoder(r.Body).Decode(&corpo)
	b, _ := base64.StdEncoding.DecodeString(corpo.PedidoRegistroEventoXmlGZipB64)
	gz, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	pedido, _ := io.ReadAll(gz)
	tipo := eventoCancelamento
	acao := Emitir
	if len(g.RoteiroEventos) > 0 {
		acao, g.RoteiroEventos = g.RoteiroEventos[0], g.RoteiroEventos[1:]
	}
	_, ja := g.Eventos[chave+tipo]
	_, substituida := g.Eventos[chave+eventoCancelamentoSubstituicao]
	switch {
	case acao == Falhar:
		http.Error(w, "indisponível", http.StatusServiceUnavailable)
	case acao == GerarEPerder:
		g.Eventos[chave+tipo] = pedido
		http.Error(w, "indisponível", http.StatusServiceUnavailable)
	case acao == Rejeitar:
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"erros":[{"Codigo":"E0840","Descricao":"Prazo de cancelamento excedido (teste)"}]}`))
	case ja || substituida:
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"erros":[{"Codigo":"E0830","Descricao":"Evento já registrado para esta NFS-e"}]}`))
	default:
		g.Eventos[chave+tipo] = pedido
		g.registrarDFe(chave, "EVENTO", tipo, eventoSimulado(chave, tipo), g.atoresDaChave(chave)...)
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]string{"dataHoraProcessamento": time.Now().Format(time.RFC3339),
			"eventoXmlGZipB64": comprimir([]byte("<evento><chNFSe>" + chave + "</chNFSe><tpEvento>" + tipo + "</tpEvento></evento>"))})
	}
}

func comprimir(b []byte) string {
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	_, _ = zw.Write(b)
	_ = zw.Close()
	return base64.StdEncoding.EncodeToString(buf.Bytes())
}

func (g *Governo) post(w http.ResponseWriter, r *http.Request) {
	var corpo struct{ DPSXmlGZipB64 string }
	_ = json.NewDecoder(r.Body).Decode(&corpo)
	b, _ := base64.StdEncoding.DecodeString(corpo.DPSXmlGZipB64)
	gz, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	xml, _ := io.ReadAll(gz)
	m := reID.FindSubmatch(xml)
	if m == nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	id := string(m[1])
	cnpj := id[11:25]
	// Substituição: a DPS traz a chave da NFS-e substituída; ao gerar a nova,
	// o governo cancela a anterior (evento 105102).
	chSubst := ""
	if s := reSubstituida.FindSubmatch(xml); s != nil {
		chSubst = string(s[1])
	}

	g.mu.Lock()
	g.Recebidos = append(g.Recebidos, xml)
	acao := Emitir
	if len(g.Roteiro) > 0 {
		acao, g.Roteiro = g.Roteiro[0], g.Roteiro[1:]
	}
	g.emCurso++
	g.porCNPJ[cnpj]++
	g.MaxEmCurso = max(g.MaxEmCurso, g.emCurso)
	g.MaxPorCNPJ = max(g.MaxPorCNPJ, g.porCNPJ[cnpj])
	atraso := g.Atraso
	codigo := g.CodigoRejeicao
	g.mu.Unlock()

	time.Sleep(atraso)

	g.mu.Lock()
	g.emCurso--
	g.porCNPJ[cnpj]--
	_, jaExiste := g.Emitidas[id]
	// A nota a substituir não pode estar cancelada nem já substituída.
	substRecusada := false
	if chSubst != "" && !jaExiste {
		_, cancelada := g.Eventos[chSubst+eventoCancelamento]
		_, substituida := g.Eventos[chSubst+eventoCancelamentoSubstituicao]
		substRecusada = cancelada || substituida
	}
	gerou := (acao == Emitir || acao == GerarEPerder) && !jaExiste && !substRecusada
	if gerou {
		g.Emitidas[id] = ChaveDe(id)
		g.Ordem = append(g.Ordem, id)
		if chSubst != "" {
			ev := eventoSimulado(chSubst, eventoCancelamentoSubstituicao)
			g.Eventos[chSubst+eventoCancelamentoSubstituicao] = ev
			g.registrarDFe(chSubst, "EVENTO", eventoCancelamentoSubstituicao, ev, g.atoresDaChave(chSubst)...)
		}
	}
	chave := g.Emitidas[id]
	g.mu.Unlock()
	// A NFS-e gerada fica guardada (GET /nfse/{chave}), inclusive quando a
	// resposta "se perde" no caminho.
	if gerou {
		razao := ""
		if r.TLS != nil && len(r.TLS.PeerCertificates) > 0 {
			razao = razaoDoCertificado(r.TLS.PeerCertificates[0].Subject.CommonName)
		}
		if nota, err := nfseSimulada(xml, chave, razao, time.Now()); err == nil {
			g.mu.Lock()
			g.NFSes[chave] = nota
			g.registrarDFe(chave, "NFSE", "", nota, atoresDaNota(nota)...)
			g.mu.Unlock()
		}
	}

	switch {
	case acao == RecusarAcesso:
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`<html><head><title>403 - Forbidden: Access is denied.</title></head></html>`))
	case acao == Falhar || acao == GerarEPerder:
		http.Error(w, "indisponível", http.StatusServiceUnavailable)
	case jaExiste:
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"erros":[{"Codigo":"E0014","Descricao":"DPS já existe em uma NFS-e"}]}`))
	case substRecusada:
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"erros":[{"Codigo":"E9001","Descricao":"A NFS-e a ser substituída está cancelada ou já foi substituída (simulador)"}]}`))
	case acao == Rejeitar:
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]any{"erros": []map[string]string{{"Codigo": codigo, "Descricao": "Rejeição de teste"}}})
	default:
		razao := ""
		if r.TLS != nil && len(r.TLS.PeerCertificates) > 0 {
			razao = razaoDoCertificado(r.TLS.PeerCertificates[0].Subject.CommonName)
		}
		nota, err := nfseSimulada(xml, chave, razao, time.Now())
		if err != nil {
			http.Error(w, "DPS ilegível: "+err.Error(), http.StatusBadRequest)
			return
		}
		g.mu.Lock()
		g.NFSes[chave] = nota
		g.mu.Unlock()
		var buf bytes.Buffer
		zw := gzip.NewWriter(&buf)
		_, _ = zw.Write(nota)
		_ = zw.Close()
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]any{"idDps": id, "chaveAcesso": chave,
			"nfseXmlGZipB64": base64.StdEncoding.EncodeToString(buf.Bytes())})
	}
}
