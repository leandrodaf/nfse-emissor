package main

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/cert/certteste"
	"github.com/leandrodaf/nfse-emissor/internal/store"
	"github.com/leandrodaf/nfse-emissor/internal/xmlsig"
)

// governoFalso guarda as DPS recebidas e responde como a Sefin.
type governoFalso struct {
	mu        sync.Mutex
	emitidas  map[string]string
	recebidas [][]byte
	falhar    int // quantos POST seguidos respondem 503
}

func (g *governoFalso) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if len(r.TLS.PeerCertificates) == 0 {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	switch {
	case r.Method == http.MethodPost && r.URL.Path == "/SefinNacional/nfse":
		var corpo struct{ DPSXmlGZipB64 string }
		_ = json.NewDecoder(r.Body).Decode(&corpo)
		b, _ := base64.StdEncoding.DecodeString(corpo.DPSXmlGZipB64)
		gz, _ := gzip.NewReader(bytes.NewReader(b))
		xml, _ := io.ReadAll(gz)
		g.recebidas = append(g.recebidas, xml)
		if g.falhar > 0 {
			g.falhar--
			http.Error(w, "fora do ar", http.StatusServiceUnavailable)
			return
		}
		i := strings.Index(string(xml), `Id="`) + 4
		id := string(xml[i : i+45])
		chave := "CHAVE-" + id[len(id)-6:]
		g.emitidas[id] = chave
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]any{"idDps": id, "chaveAcesso": chave})
	case strings.HasPrefix(r.URL.Path, "/SefinNacional/dps/"):
		chave, ok := g.emitidas[strings.TrimPrefix(r.URL.Path, "/SefinNacional/dps/")]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if r.Method == http.MethodGet {
			_ = json.NewEncoder(w).Encode(map[string]string{"chaveAcesso": chave})
		}
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

type cenario struct {
	t      *testing.T
	gov    *governoFalso
	url    string
	deps   dependencias
	pfx    string
	banco  string
	cadeia *certteste.Cadeia
}

func novoCenario(t *testing.T) *cenario {
	t.Helper()
	gov := &governoFalso{emitidas: map[string]string{}}
	srv := httptest.NewUnstartedServer(gov)
	srv.TLS = &tls.Config{ClientAuth: tls.RequireAnyClientCert}
	srv.StartTLS()
	t.Cleanup(srv.Close)
	raizes := x509.NewCertPool()
	raizes.AddCert(srv.Certificate())

	c := certteste.Nova(t, certteste.Opcoes{})
	dir := t.TempDir()
	pfx := filepath.Join(dir, "empresa.pfx")
	if err := os.WriteFile(pfx, c.PFX, 0o600); err != nil {
		t.Fatal(err)
	}
	return &cenario{
		t: t, gov: gov, url: srv.URL + "/SefinNacional", pfx: pfx, cadeia: c,
		banco: filepath.Join(dir, "provadps.db"),
		deps: dependencias{
			icp: c.ICP, raizesServidor: raizes, agora: time.Now,
			lerSenha: func() (string, error) { return certteste.Senha, nil },
		},
	}
}

func (c *cenario) rodar(args ...string) (int, string, string) {
	c.t.Helper()
	base := []string{"--pfx", c.pfx, "--banco", c.banco, "--url-base", c.url}
	var out, errOut bytes.Buffer
	code := executar(context.Background(), append(base, args...), &out, &errOut, c.deps)
	return code, out.String(), errOut.String()
}

func (c *cenario) registro(id string) *store.Registro {
	c.t.Helper()
	s, err := store.Abrir(context.Background(), c.banco)
	if err != nil {
		c.t.Fatal(err)
	}
	defer s.Fechar()
	r, err := s.Buscar(context.Background(), id)
	if err != nil {
		c.t.Fatal(err)
	}
	return r
}

func idDaSaida(t *testing.T, stderr string) string {
	t.Helper()
	i := strings.Index(stderr, "DPS DPS")
	if i < 0 {
		t.Fatalf("Id não encontrado na saída:\n%s", stderr)
	}
	return stderr[i+4 : i+4+45]
}

func TestSemEnviarNaoTocaNaRede(t *testing.T) {
	c := novoCenario(t)
	code, out, errOut := c.rodar("--regime", "mei", "--valor", "85,00",
		"--tomador-doc", "529.982.247-25", "--tomador-nome", "Maria da Silva")
	if code != 0 {
		t.Fatalf("código %d\n%s", code, errOut)
	}
	if len(c.gov.recebidas) != 0 || len(c.gov.emitidas) != 0 {
		t.Fatal("sem --enviar nada pode ir para a rede")
	}
	if !strings.Contains(out, "<vServ>85.00</vServ>") || !strings.Contains(out, "<Signature") {
		t.Fatalf("o XML assinado deveria sair no stdout:\n%s", out)
	}
	if _, err := xmlsig.Verificar([]byte(strings.TrimSpace(out))); err != nil {
		t.Fatalf("o XML mostrado deve ser exatamente o assinado: %v", err)
	}
	if !strings.Contains(errOut, "Nada foi enviado") {
		t.Fatalf("faltou o aviso de que nada foi enviado:\n%s", errOut)
	}
	if r := c.registro(idDaSaida(t, errOut)); r.Estado != store.Assinada || r.Numero != 1 {
		t.Fatalf("DPS deveria estar gravada como assinada, número 1: %+v", r)
	}
}

func TestEnviarMEEPP(t *testing.T) {
	c := novoCenario(t)
	code, _, errOut := c.rodar("--regime", "me-epp", "--apuracao", "1", "--ptottribsn", "6,00", "--enviar")
	if code != 0 {
		t.Fatalf("código %d\n%s", code, errOut)
	}
	id := idDaSaida(t, errOut)
	r := c.registro(id)
	if r.Estado != store.Emitida || r.ChaveAcesso == "" {
		t.Fatalf("DPS deveria estar emitida: %+v", r)
	}
	if !bytes.Equal(c.gov.recebidas[0], r.XMLAssinado) {
		t.Fatal("o governo deve receber exatamente o XML gravado")
	}
}

// Falha sem resposta → incerta; reenvio usa o MESMO Id e o MESMO XML.
func TestIncertaEReenvioComMesmoID(t *testing.T) {
	c := novoCenario(t)
	c.gov.falhar = 1
	code, _, errOut := c.rodar("--enviar")
	if code == 0 {
		t.Fatal("o primeiro envio deveria falhar")
	}
	id := idDaSaida(t, errOut)
	if !strings.Contains(errOut, "--reenviar "+id) {
		t.Fatalf("deveria orientar o reenvio com o mesmo Id:\n%s", errOut)
	}
	if r := c.registro(id); r.Estado != store.Incerta {
		t.Fatalf("estado deveria ser incerta: %s", r.Estado)
	}

	code, _, errOut = c.rodar("--reenviar", id, "--enviar")
	if code != 0 {
		t.Fatalf("reenvio falhou: %s", errOut)
	}
	if len(c.gov.recebidas) != 2 || !bytes.Equal(c.gov.recebidas[0], c.gov.recebidas[1]) {
		t.Fatal("o reenvio deve mandar exatamente o mesmo XML")
	}
	if r := c.registro(id); r.Estado != store.Emitida || r.Numero != 1 {
		t.Fatalf("depois do reenvio: %+v", r)
	}

	// Uma DPS nova pega o número 2: o 1 nunca é reaproveitado.
	_, _, errOut = c.rodar()
	if novo := idDaSaida(t, errOut); !strings.HasSuffix(novo, "000000000000002") {
		t.Fatalf("próximo número deveria ser 2: %s", novo)
	}
}

// Se o governo já tem a nota (o envio chegou, a resposta se perdeu), não envia de novo.
func TestJaEmitidaNoGovernoNaoReenvia(t *testing.T) {
	c := novoCenario(t)
	_, _, errOut := c.rodar()
	id := idDaSaida(t, errOut)
	c.gov.emitidas[id] = "CHAVE-QUE-JA-EXISTIA"

	code, _, errOut := c.rodar("--reenviar", id, "--enviar")
	if code != 0 {
		t.Fatalf("código %d\n%s", code, errOut)
	}
	if len(c.gov.recebidas) != 0 {
		t.Fatal("não deveria haver POST: a DPS já tinha virado nota")
	}
	if r := c.registro(id); r.Estado != store.Emitida || r.ChaveAcesso != "CHAVE-QUE-JA-EXISTIA" {
		t.Fatalf("deveria registrar a nota existente: %+v", r)
	}
}

func TestErrosDeUso(t *testing.T) {
	c := novoCenario(t)
	if code, _, _ := c.rodar("--regime", "lucro-real"); code != 1 {
		t.Fatalf("regime inválido deveria falhar com código 1, veio %d", code)
	}
	if code, _, errOut := c.rodar("--cnpj", "12.ABC.345/01DE-35"); code != 1 || !strings.Contains(errOut, "diferente do CNPJ") {
		t.Fatalf("CNPJ diferente do certificado deveria falhar:\n%s", errOut)
	}
	c.deps.lerSenha = func() (string, error) { return "errada", nil }
	if code, _, errOut := c.rodar(); code != 1 || !strings.Contains(errOut, "senha do certificado incorreta") {
		t.Fatalf("senha errada:\n%s", errOut)
	}
	var out, errOut bytes.Buffer
	if code := executar(context.Background(), nil, &out, &errOut, c.deps); code != 2 {
		t.Fatalf("sem --pfx deveria ser erro de uso (2), veio %d", code)
	}
}

func TestLerCentesimos(t *testing.T) {
	bons := map[string]int64{"85": 8500, "85,5": 8550, "85,50": 8550, "85.50": 8550, "R$ 1,00": 100, "0,01": 1}
	for s, want := range bons {
		if got, err := lerCentesimos(s); err != nil || got != want {
			t.Errorf("%q = %d, %v; esperado %d", s, got, err, want)
		}
	}
	for _, s := range []string{"1.234,56", "1,234", "abc", "", "-5", "10,"} {
		if _, err := lerCentesimos(s); err == nil {
			t.Errorf("%q deveria ser recusado", s)
		}
	}
}
