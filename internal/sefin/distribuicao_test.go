package sefin_test

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/cert"
	"github.com/leandrodaf/nfse-emissor/internal/cert/certteste"
	"github.com/leandrodaf/nfse-emissor/internal/distribuicao"
	"github.com/leandrodaf/nfse-emissor/internal/sefin"
)

// adnDistribuicao imita GET /contribuintes/DFe/{NSU} do ADN com mTLS.
func adnDistribuicao(t *testing.T, responder func(w http.ResponseWriter, r *http.Request)) (*sefin.Cliente, *[]*url.URL) {
	t.Helper()
	var (
		mu      sync.Mutex
		pedidos []*url.URL
	)
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if len(r.TLS.PeerCertificates) == 0 {
			http.Error(w, "sem certificado de cliente", http.StatusForbidden)
			return
		}
		mu.Lock()
		pedidos = append(pedidos, r.URL)
		mu.Unlock()
		responder(w, r)
	}))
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
	cli, err := sefin.Novo(a.TLS(), sefin.Opcoes{BaseURL: srv.URL + "/SefinNacional", BaseURLADN: srv.URL,
		RaizesServidor: raizes, Timeout: 2 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	return cli, &pedidos
}

func TestDistribuicaoLoteVazioEProcuracao(t *testing.T) {
	xml := []byte("<NFSe><infNFSe Id=\"NFS123\"/></NFSe>")
	cli, pedidos := adnDistribuicao(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/contribuintes/DFe/0":
			// NSU como número e como texto; um XML só em base64 (sem gzip).
			_, _ = w.Write([]byte(`{"StatusProcessamento":"DOCUMENTOS_LOCALIZADOS","TipoConsulta":"Procuracao","LoteDFe":[
				{"NSU":7,"ChaveAcesso":"CH1","TipoDocumento":"NFSE","ArquivoXml":"` + compactar(t, xml) + `","DataHoraGeracao":"2026-12-01T10:00:00-03:00"},
				{"NSU":"8","ChaveAcesso":"CH1","TipoDocumento":"EVENTO","TipoEvento":101101,"ArquivoXml":"PGV2ZW50by8+","DataHoraGeracao":"2026-12-01T11:00:00"}]}`))
		case "/contribuintes/DFe/8":
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"StatusProcessamento":"NENHUM_DOCUMENTO_LOCALIZADO","Erros":[{"Codigo":"E2220","Descricao":"Nenhum documento localizado"}]}`))
		case "/contribuintes/DFe/99":
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"Erros":[{"Codigo":"E2245","Descricao":"Não há procuração da inscrição 45544321000101 para a inscrição 11222333000181."}]}`))
		default:
			w.WriteHeader(http.StatusServiceUnavailable)
		}
	})
	fonte := cli.Distribuicao("45.544.321/0001-01")
	ctx := context.Background()
	lote, err := fonte.Buscar(ctx, 0)
	if err != nil || len(lote.Documentos) != 2 || lote.MaiorNSU() != 8 {
		t.Fatalf("lote: %+v %v", lote, err)
	}
	d := lote.Documentos[0]
	if d.Tipo != distribuicao.DocNFSe || string(d.XML) != string(xml) || d.ChaveAcesso != "CH1" || d.GeradoEm.IsZero() {
		t.Fatalf("NFS-e: %+v", d)
	}
	if e := lote.Documentos[1]; e.Tipo != distribuicao.DocEvento || e.TipoEvento != "101101" || string(e.XML) != "<evento/>" {
		t.Fatalf("evento: %+v", e)
	}
	q := (*pedidos)[0].Query()
	if q.Get("cnpjConsulta") != "45544321000101" || q.Get("lote") != "true" {
		t.Fatalf("parâmetros: %v", q)
	}
	// Nada depois do último NSU: lote vazio, sem erro.
	if lote, err := fonte.Buscar(ctx, 8); err != nil || len(lote.Documentos) != 0 {
		t.Fatalf("vazio: %+v %v", lote, err)
	}
	if _, err := fonte.Buscar(ctx, 99); !errors.Is(err, distribuicao.ErrSemProcuracao) {
		t.Fatalf("sem procuração: %v", err)
	}
	if _, err := fonte.Buscar(ctx, 5); err == nil {
		t.Fatal("503 deveria falhar")
	} else if _, ok := errors.AsType[*sefin.ErroServidor](err); !ok {
		t.Fatalf("503 é erro do servidor: %v", err)
	}
	// Consulta de um NSU só.
	if _, err := fonte.Consultar(ctx, 8); !errors.Is(err, distribuicao.ErrNaoEncontrado) {
		t.Fatalf("consulta de NSU inexistente: %v", err)
	}
	if q := (*pedidos)[len(*pedidos)-1].Query(); q.Get("lote") != "false" {
		t.Fatalf("consulta de um NSU manda lote=false: %v", q)
	}
	// Sem cnpjConsulta o ADN recusa (desde 03/11/2026): nem chega a perguntar.
	antes := len(*pedidos)
	if _, err := cli.Distribuicao("").Buscar(ctx, 8); !errors.Is(err, sefin.ErrSemCNPJConsulta) {
		t.Fatalf("sem cnpjConsulta: %v", err)
	}
	if len(*pedidos) != antes {
		t.Fatal("sem cnpjConsulta não deveria chamar o ADN")
	}
}
