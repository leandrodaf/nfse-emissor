package sefin_test

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/cert"
	"github.com/leandrodaf/nfse-emissor/internal/cert/certteste"
	"github.com/leandrodaf/nfse-emissor/internal/sefin"
)

const idDPS = "DPS351380121122233300018100001000000000000042"

// sefinFalsa imita a Sefin Nacional: exige certificado de cliente (mTLS),
// guarda as DPS recebidas pelo Id e responde como o governo.
type sefinFalsa struct {
	t        *testing.T
	mu       sync.Mutex
	emitidas map[string]string // Id da DPS → chave de acesso
	recebido [][]byte
	cnpjs    []string
	resposta func(w http.ResponseWriter, xml []byte) bool // devolve true se respondeu
	relogio  time.Duration                                // quanto o relógio do "governo" está adiantado
}

func (s *sefinFalsa) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if len(r.TLS.PeerCertificates) == 0 {
		http.Error(w, "sem certificado de cliente", http.StatusForbidden)
		return
	}
	s.mu.Lock()
	s.cnpjs = append(s.cnpjs, r.TLS.PeerCertificates[0].Subject.CommonName)
	if s.relogio != 0 {
		w.Header().Set("Date", time.Now().Add(s.relogio).UTC().Format(http.TimeFormat))
	}
	s.mu.Unlock()

	switch {
	case r.Method == http.MethodPost && r.URL.Path == "/SefinNacional/nfse":
		var corpo struct {
			DPS string `json:"dpsXmlGZipB64"`
		}
		if err := json.NewDecoder(r.Body).Decode(&corpo); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		xml := descompactar(s.t, corpo.DPS)
		s.mu.Lock()
		s.recebido = append(s.recebido, xml)
		s.mu.Unlock()
		if s.resposta != nil && s.resposta(w, xml) {
			return
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		if _, ja := s.emitidas[idDPS]; ja {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"tipoAmbiente":2,"idDPS":"` + idDPS + `","erros":[{"Codigo":"E0014","Descricao":"Conjunto de Série, Número, Código do Município Emissor e CNPJ/CPF informado nesta DPS já existe em uma NFS-e gerada a partir de uma DPS enviada anteriormente."}]}`))
			return
		}
		chave := "35138012211222333000181000000000000042261100000000"
		s.emitidas[idDPS] = chave
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"tipoAmbiente": 2, "versaoAplicativo": "SefinNacional_1.0", "dataHoraProcessamento": "2026-11-15T10:30:05-03:00",
			"idDps": idDPS, "chaveAcesso": chave, "nfseXmlGZipB64": compactar(s.t, []byte("<NFSe>ok</NFSe>")),
		})
	case r.URL.Path == "/parametrizacao/3513801/convenio":
		_, _ = w.Write([]byte(`{"mensagem":null,"parametrosConvenio":{"tipoConvenioDeserializationSetter":1,"aderenteAmbienteNacional":1,"aderenteEmissorNacional":0,"situacaoEmissaoPadraoContribuintesRFB":1,"aderenteMAN":0,"permiteAproveitametoDeCreditos":null}}`))
	case strings.HasPrefix(r.URL.Path, "/parametrizacao/"):
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"mensagem":"Convênio não encontrado para o município."}`))
	case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/SefinNacional/nfse/"):
		chave := strings.TrimPrefix(r.URL.Path, "/SefinNacional/nfse/")
		switch chave {
		case chaveComXML:
			_ = json.NewEncoder(w).Encode(map[string]string{"chaveAcesso": chave, "nfseXmlGZipB64": compactar(s.t, []byte("<NFSe>ok</NFSe>"))})
		case chaveSemXML:
			_ = json.NewEncoder(w).Encode(map[string]string{"chaveAcesso": chave})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	case strings.HasPrefix(r.URL.Path, "/SefinNacional/dps/"):
		id := strings.TrimPrefix(r.URL.Path, "/SefinNacional/dps/")
		s.mu.Lock()
		chave, ok := s.emitidas[id]
		s.mu.Unlock()
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if r.Method == http.MethodHead {
			w.WriteHeader(http.StatusOK)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"chaveAcesso": chave})
	default:
		http.NotFound(w, r)
	}
}

func novoAmbiente(t *testing.T) (*sefinFalsa, *sefin.Cliente) {
	t.Helper()
	falsa := &sefinFalsa{t: t, emitidas: map[string]string{}}
	srv := httptest.NewUnstartedServer(falsa)
	srv.TLS = &tls.Config{ClientAuth: tls.RequireAnyClientCert}
	srv.StartTLS()
	t.Cleanup(srv.Close)

	c := certteste.Nova(t, certteste.Opcoes{})
	a, err := cert.Abrir(c.PFX, certteste.Senha)
	if err != nil {
		t.Fatal(err)
	}
	raizes := x509.NewCertPool()
	raizes.AddCert(srv.Certificate())
	cli, err := sefin.Novo(a.TLS(), sefin.Opcoes{
		BaseURL: srv.URL + "/SefinNacional", BaseURLADN: srv.URL, RaizesServidor: raizes, Timeout: 2 * time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	return falsa, cli
}

func TestEmitirSucessoEConsultas(t *testing.T) {
	falsa, cli := novoAmbiente(t)
	ctx := context.Background()
	xml := []byte(`<?xml version="1.0" encoding="UTF-8"?><DPS>assinada</DPS>`)

	if existe, err := cli.DPSExiste(ctx, idDPS); err != nil || existe {
		t.Fatalf("antes de emitir: existe=%v err=%v", existe, err)
	}
	if _, err := cli.ConsultarDPS(ctx, idDPS); !errors.Is(err, sefin.ErrDPSNaoEncontrada) {
		t.Fatalf("antes de emitir: esperava não encontrada, veio %v", err)
	}

	e, err := cli.Emitir(ctx, xml)
	if err != nil {
		t.Fatalf("Emitir: %v", err)
	}
	if e.ChaveAcesso == "" || e.IDDPS != idDPS || string(e.NFSeXML) != "<NFSe>ok</NFSe>" {
		t.Fatalf("resposta incompleta: %+v", e)
	}
	if !bytes.Equal(falsa.recebido[0], xml) {
		t.Fatal("o servidor deve receber exatamente o XML enviado (gzip + base64)")
	}
	if !strings.Contains(falsa.cnpjs[0], "11222333000181") {
		t.Fatalf("o certificado do cliente deve ir na conexão (mTLS), veio %q", falsa.cnpjs[0])
	}

	if existe, err := cli.DPSExiste(ctx, idDPS); err != nil || !existe {
		t.Fatalf("depois de emitir: existe=%v err=%v", existe, err)
	}
	chave, err := cli.ConsultarDPS(ctx, idDPS)
	if err != nil || chave != e.ChaveAcesso {
		t.Fatalf("ConsultarDPS = %q, %v", chave, err)
	}
}

// Reenviar a mesma DPS depois de autorizada deve dar E0014, nunca outra nota.
func TestReenvioDaMesmaDPS(t *testing.T) {
	_, cli := novoAmbiente(t)
	xml := []byte("<DPS/>")
	if _, err := cli.Emitir(context.Background(), xml); err != nil {
		t.Fatal(err)
	}
	_, err := cli.Emitir(context.Background(), xml)
	var rej *sefin.Rejeicao
	if !errors.As(err, &rej) || !rej.Tem("E0014") {
		t.Fatalf("esperava rejeição E0014, veio %v", err)
	}
	if !strings.Contains(err.Error(), "E0014") {
		t.Fatalf("mensagem deveria trazer o código: %v", err)
	}
}

func TestClassificacaoDeFalhas(t *testing.T) {
	casos := []struct {
		nome     string
		resposta func(w http.ResponseWriter, xml []byte) bool
		confere  func(t *testing.T, err error)
	}{
		{
			nome: "rejeição de schema",
			resposta: func(w http.ResponseWriter, _ []byte) bool {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"erros":[{"codigo":"E1235","descricao":"Falha no esquema XML do DF-e.","complemento":"serie"}]}`))
				return true
			},
			confere: func(t *testing.T, err error) {
				var rej *sefin.Rejeicao
				if !errors.As(err, &rej) || !rej.Tem("E1235") || rej.Mensagens[0].Complemento != "serie" {
					t.Fatalf("esperava rejeição E1235, veio %v", err)
				}
			},
		},
		{
			nome: "erro único em objeto",
			resposta: func(w http.ResponseWriter, _ []byte) bool {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"erro":{"Codigo":"E0008","Descricao":"dhEmi posterior ao processamento"}}`))
				return true
			},
			confere: func(t *testing.T, err error) {
				var rej *sefin.Rejeicao
				if !errors.As(err, &rej) || !rej.Tem("E0008") {
					t.Fatalf("esperava rejeição E0008, veio %v", err)
				}
			},
		},
		{
			nome: "E999 é falha do servidor",
			resposta: func(w http.ResponseWriter, _ []byte) bool {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"erros":[{"Codigo":"E999","Descricao":"Erro não catalogado"}]}`))
				return true
			},
			confere: func(t *testing.T, err error) {
				var srv *sefin.ErroServidor
				if !errors.As(err, &srv) {
					t.Fatalf("E999 deveria virar ErroServidor (tentar de novo), veio %v", err)
				}
			},
		},
		{
			nome: "HTTP 503",
			resposta: func(w http.ResponseWriter, _ []byte) bool {
				http.Error(w, "indisponível", http.StatusServiceUnavailable)
				return true
			},
			confere: func(t *testing.T, err error) {
				var srv *sefin.ErroServidor
				if !errors.As(err, &srv) || srv.Status != 503 {
					t.Fatalf("esperava ErroServidor 503, veio %v", err)
				}
			},
		},
		{
			nome: "sucesso com corpo ilegível vira incerta",
			resposta: func(w http.ResponseWriter, _ []byte) bool {
				w.WriteHeader(http.StatusCreated)
				_, _ = w.Write([]byte(`não é json`))
				return true
			},
			confere: func(t *testing.T, err error) {
				if !errors.Is(err, sefin.ErrSemResposta) {
					t.Fatalf("2xx ilegível deveria ser incerta, veio %v", err)
				}
			},
		},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			falsa, cli := novoAmbiente(t)
			falsa.resposta = c.resposta
			_, err := cli.Emitir(context.Background(), []byte("<DPS/>"))
			c.confere(t, err)
		})
	}
}

// Sem resposta dentro do prazo: a nota fica "incerta" (ErrSemResposta).
func TestTimeoutViraIncerta(t *testing.T) {
	falsa, cli := novoAmbiente(t)
	liberar := make(chan struct{})
	t.Cleanup(func() { close(liberar) })
	falsa.resposta = func(http.ResponseWriter, []byte) bool {
		<-liberar
		return true
	}
	ctx, cancelar := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancelar()
	_, err := cli.Emitir(ctx, []byte("<DPS/>"))
	if !errors.Is(err, sefin.ErrSemResposta) {
		t.Fatalf("esperava ErrSemResposta, veio %v", err)
	}
}

func TestSemCertificadoDeCliente(t *testing.T) {
	if _, err := sefin.Novo(tls.Certificate{}, sefin.Opcoes{}); err == nil {
		t.Fatal("cliente sem certificado deveria ser recusado")
	}
	c := certteste.Nova(t, certteste.Opcoes{})
	a, _ := cert.Abrir(c.PFX, certteste.Senha)
	if _, err := sefin.Novo(a.TLS(), sefin.Opcoes{BaseURL: "http://inseguro"}); err == nil {
		t.Fatal("URL sem https deveria ser recusada")
	}
}

func TestIDInvalidoNemChegaNaRede(t *testing.T) {
	falsa, cli := novoAmbiente(t)
	if _, err := cli.DPSExiste(context.Background(), "DPS123"); err == nil {
		t.Fatal("Id inválido deveria ser recusado")
	}
	if len(falsa.cnpjs) != 0 {
		t.Fatal("nenhuma chamada deveria ter sido feita")
	}
}

// O cliente é usado por vários trabalhadores ao mesmo tempo (goroutines).
func TestConsultasConcorrentes(t *testing.T) {
	falsa, cli := novoAmbiente(t)
	falsa.emitidas[idDPS] = "chave"
	var falhas atomic.Int32
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			if ok, err := cli.DPSExiste(context.Background(), idDPS); err != nil || !ok {
				falhas.Add(1)
			}
		})
	}
	wg.Wait()
	if n := falhas.Load(); n > 0 {
		t.Fatalf("%d consultas concorrentes falharam", n)
	}
}

func compactar(t *testing.T, b []byte) string {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	_, _ = gz.Write(b)
	_ = gz.Close()
	return base64.StdEncoding.EncodeToString(buf.Bytes())
}

func descompactar(t *testing.T, s string) []byte {
	t.Helper()
	dados, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		t.Fatalf("base64: %v", err)
	}
	gz, err := gzip.NewReader(bytes.NewReader(dados))
	if err != nil {
		t.Fatalf("gzip: %v", err)
	}
	b, _ := io.ReadAll(gz)
	return b
}

// Resposta real da Sefin sem certificado aceito: página HTML 403 do IIS.
// Não é rejeição da DPS (nada foi processado).
func TestAcessoNegadoNaoEhRejeicao(t *testing.T) {
	falsa, cli := novoAmbiente(t)
	pagina := `<!DOCTYPE html><html><head><title>403 - Forbidden: Access is denied.</title></head><body></body></html>`
	falsa.resposta = func(w http.ResponseWriter, _ []byte) bool {
		w.Header().Set("Content-Type", "text/html")
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(pagina))
		return true
	}
	_, err := cli.Emitir(context.Background(), []byte("<DPS/>"))
	var rej *sefin.Rejeicao
	if !errors.Is(err, sefin.ErrAcessoNegado) || errors.As(err, &rej) {
		t.Fatalf("403 deveria ser ErrAcessoNegado e não Rejeicao, veio %v", err)
	}
	if !strings.Contains(err.Error(), "403 - Forbidden") || strings.Contains(err.Error(), "<html") {
		t.Fatalf("mensagem deveria trazer só o título da página: %v", err)
	}
}

func TestConsultarConvenio(t *testing.T) {
	_, cli := novoAmbiente(t)
	c, err := cli.ConsultarConvenio(context.Background(), "3513801")
	if err != nil {
		t.Fatal(err)
	}
	if c.TipoConvenioTexto() != "pleno" || c.AderenteAmbienteNacional != 1 || c.AderenteEmissorNacional.String() != "não" {
		t.Fatalf("convênio: %+v", c)
	}
	if _, err := cli.ConsultarConvenio(context.Background(), "9999999"); !errors.Is(err, sefin.ErrSemConvenio) ||
		!strings.Contains(err.Error(), "Convênio não encontrado") {
		t.Fatalf("município sem convênio: %v", err)
	}
	if _, err := cli.ConsultarConvenio(context.Background(), "35"); err == nil {
		t.Fatal("código IBGE inválido deveria ser recusado antes da rede")
	}
}

// Como o ADN real: o servidor exige certificado de uma AC que ele conhece e
// derruba o handshake TLS. Nada foi enviado: é acesso negado, não "incerta".
func TestCertificadoRecusadoNoHandshake(t *testing.T) {
	outraAC := certteste.Nova(t, certteste.Opcoes{})
	aceitas := x509.NewCertPool()
	aceitas.AddCert(outraAC.Raiz)
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {}))
	// TLS 1.2: a recusa do certificado acontece dentro do handshake e o alerta
	// chega sempre. No 1.3 ela vem depois e disputa com o fechamento da
	// conexão ("connection reset"), o que deixava o teste instável.
	srv.TLS = &tls.Config{ClientAuth: tls.RequireAndVerifyClientCert, ClientCAs: aceitas, MaxVersion: tls.VersionTLS12}
	srv.StartTLS()
	t.Cleanup(srv.Close)

	c := certteste.Nova(t, certteste.Opcoes{})
	a, _ := cert.Abrir(c.PFX, certteste.Senha)
	raizes := x509.NewCertPool()
	raizes.AddCert(srv.Certificate())
	cli, err := sefin.Novo(a.TLS(), sefin.Opcoes{BaseURL: srv.URL, BaseURLADN: srv.URL, RaizesServidor: raizes, Timeout: 2 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	_, err = cli.ConsultarConvenio(context.Background(), "3513801")
	if !errors.Is(err, sefin.ErrAcessoNegado) || errors.Is(err, sefin.ErrSemResposta) {
		t.Fatalf("esperava ErrAcessoNegado, veio %v", err)
	}
	_, err = cli.Emitir(context.Background(), []byte("<DPS/>"))
	if !errors.Is(err, sefin.ErrAcessoNegado) {
		t.Fatalf("emitir com certificado recusado: esperava ErrAcessoNegado, veio %v", err)
	}
}

// Servidor com certificado que este computador não confia.
func TestServidorNaoConfiavel(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {}))
	t.Cleanup(srv.Close)
	c := certteste.Nova(t, certteste.Opcoes{})
	a, _ := cert.Abrir(c.PFX, certteste.Senha)
	cli, _ := sefin.Novo(a.TLS(), sefin.Opcoes{BaseURL: srv.URL, BaseURLADN: srv.URL, Timeout: 2 * time.Second})
	_, err := cli.ConsultarConvenio(context.Background(), "3513801")
	if err == nil || !strings.Contains(err.Error(), "não é confiável") || errors.Is(err, sefin.ErrSemResposta) {
		t.Fatalf("esperava erro de servidor não confiável, veio %v", err)
	}
}

// O relógio do computador é comparado com o do governo a cada resposta.
func TestDiferencaDeRelogio(t *testing.T) {
	falsa, cli := novoAmbiente(t)
	if _, ok := cli.DiferencaRelogio(); ok {
		t.Fatal("sem resposta, sem medida")
	}
	if _, err := cli.ConsultarConvenio(context.Background(), "3513801"); err != nil {
		t.Fatal(err)
	}
	if d, ok := cli.DiferencaRelogio(); !ok || d.Abs() > 2*time.Second {
		t.Fatalf("relógios iguais: %v %v", d, ok)
	}
	// Governo 3 minutos à frente: este computador está 3 minutos atrasado.
	falsa.mu.Lock()
	falsa.relogio = 3 * time.Minute
	falsa.mu.Unlock()
	if _, err := cli.DPSExiste(context.Background(), idDPS); err != nil {
		t.Fatal(err)
	}
	if d, _ := cli.DiferencaRelogio(); d > -3*time.Minute+2*time.Second || d < -3*time.Minute-2*time.Second || d.Abs() <= sefin.LimiteRelogio {
		t.Fatalf("3 minutos atrasado: %v", d)
	}
}

// Porta fechada: a conexão nem abre. É "governo inacessível" (nada enviado),
// e continua sendo "sem resposta" para quem só conhece esse erro.
func TestGovernoInacessivel(t *testing.T) {
	c := certteste.Nova(t, certteste.Opcoes{})
	a, err := cert.Abrir(c.PFX, certteste.Senha)
	if err != nil {
		t.Fatal(err)
	}
	cli, err := sefin.Novo(a.TLS(), sefin.Opcoes{BaseURL: "https://127.0.0.1:1/SefinNacional", BaseURLADN: "https://127.0.0.1:1", Timeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	_, err = cli.DPSExiste(context.Background(), idDPS)
	if !errors.Is(err, sefin.ErrInacessivel) || !errors.Is(err, sefin.ErrSemResposta) {
		t.Fatalf("porta fechada: %v", err)
	}
	// Timeout é outra coisa: pode ter chegado ao governo (incerta), não é "fora do ar".
	falsa, cli2 := novoAmbiente(t)
	falsa.resposta = func(w http.ResponseWriter, _ []byte) bool { time.Sleep(3 * time.Second); return false }
	if _, err := cli2.Emitir(context.Background(), []byte("<DPS/>")); errors.Is(err, sefin.ErrInacessivel) || !errors.Is(err, sefin.ErrSemResposta) {
		t.Fatalf("timeout: %v", err)
	}
}
