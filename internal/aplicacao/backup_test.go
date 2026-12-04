package aplicacao

import (
	"context"
	"crypto/x509"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/ambiente"
	"github.com/leandrodaf/nfse-emissor/internal/backup"
	"github.com/leandrodaf/nfse-emissor/internal/cert/icpbrasil"
	"github.com/leandrodaf/nfse-emissor/internal/cofre"
	"github.com/leandrodaf/nfse-emissor/internal/sefin"
	"github.com/leandrodaf/nfse-emissor/internal/store"
)

var kdfLeve = backup.KDF{Memoria: 1024, Iteracoes: 1, Paralelo: 1}

func esperar(t *testing.T, oque string, cond func() bool) {
	t.Helper()
	limite := time.Now().Add(10 * time.Second)
	for time.Now().Before(limite) {
		if cond() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("esperando: %s", oque)
}

func copiasNa(t *testing.T, pasta string) []string {
	t.Helper()
	l, _ := filepath.Glob(filepath.Join(pasta, "*"+backup.Extensao))
	return l
}

func TestBackupERestauracao(t *testing.T) {
	var deslocamento atomic.Int64
	c := novoCenarioEmissao(t, func(cfg *Config) {
		cfg.KDFBackup = &kdfLeve
		cfg.IntervaloGuardiao = 20 * time.Millisecond
		cfg.Agora = func() time.Time { return time.Now().Add(time.Duration(deslocamento.Load())) }
	})
	id := c.clientePronto(t)
	c.emitir(t, id, "85,00")
	pasta := t.TempDir()

	if s := c.app.StatusBackup(); s.Configurado || !s.Alerta {
		t.Fatalf("sem backup: %+v", s)
	}
	r := c.app.ConfigurarBackup("curta", "curta", "pasta", "/nao/existe")
	if r.OK || r.Erros["senha"] == "" || r.Erros["pasta"] == "" {
		t.Fatalf("erros: %+v", r)
	}
	if r := c.app.ConfigurarBackup("senha mestra boa", "senha mestra boa", "pasta", pasta); r.OK || !strings.Contains(r.Erros["senha"], "diferente da senha mestra") {
		t.Fatalf("igual à mestra: %+v", r)
	}
	if r := c.app.ConfigurarBackup("senha de backup boa", "outra coisa!!", "pasta", pasta); r.OK || r.Erros["confirmacao"] == "" {
		t.Fatalf("confirmação: %+v", r)
	}
	if r := c.app.ConfigurarBackup("senha de backup boa", "senha de backup boa", "pasta", pasta); !r.OK {
		t.Fatalf("configurar: %+v", r)
	}
	if l := copiasNa(t, pasta); len(l) != 1 {
		t.Fatalf("primeira cópia: %v", l)
	}
	s := c.app.StatusBackup()
	if !s.Configurado || s.Alerta || !strings.HasPrefix(s.Texto, "Último backup: hoje ") {
		t.Fatalf("status: %+v", s)
	}
	// Teste de restauração do mês e cópia guardada.
	esperar(t, "teste de restauração", func() bool {
		tb, _ := c.app.Backup()
		return strings.HasPrefix(tb.Teste, "Teste de restauração: ok")
	})
	arquivoBackup, _ := os.ReadFile(copiasNa(t, pasta)[0])

	// Notas emitidas DEPOIS da cópia: a restauração precisa pular os números delas.
	c.emitir(t, id, "85,00", "90,00")
	esperar(t, "as três notas emitidas", func() bool {
		h, _ := c.app.Historico(FiltroHistorico{ClienteID: id})
		return h != nil && h.Quantidade == 3
	})
	// Um dia depois o guardião faz a cópia diária sozinho.
	deslocamento.Store(int64(25 * time.Hour))
	esperar(t, "cópia diária", func() bool { return len(copiasNa(t, pasta)) == 2 })
	if s := c.app.StatusBackup(); s.Alerta {
		t.Fatalf("depois da cópia diária: %+v", s)
	}

	// ---- Computador novo ----
	cliID, _ := c.app.banco.BuscarCliente(context.Background(), id)
	Encerrar(c.app)
	_ = c.app.cfg.Cofre.Apagar() // cofre do sistema vazio, como num computador novo
	novo := Nova(Config{
		Versao: "teste", ArquivoBanco: filepath.Join(t.TempDir(), "nfse.db"),
		Cofre:       cofre.NovoParaTeste("nfse-emissor-teste"),
		ICP:         icpbrasil.NovoConjunto([]*x509.Certificate{c.cadeia.Raiz}, nil),
		OpcoesSefin: func(a ambiente.Ambiente) sefin.Opcoes { return c.gov.Opcoes(a) },
		KDFBackup:   &kdfLeve, IntervaloGuardiao: 20 * time.Millisecond, OciosoFila: 50 * time.Millisecond,
		EsperasFila: []time.Duration{20 * time.Millisecond}, IntervaloIncerta: 20 * time.Millisecond,
	})
	Iniciar(novo, context.Background())
	defer Encerrar(novo)
	b64 := base64.StdEncoding.EncodeToString(arquivoBackup)
	if info := novo.LerBackup(b64); !info.OK || info.Clientes != 1 || info.Notas != 1 {
		t.Fatalf("cabeçalho: %+v", info)
	}
	if r := novo.RestaurarBackup(b64, "senha errada!!!", "senha mestra boa"); r.OK || r.Erros["senhaBackup"] == "" {
		t.Fatalf("senha de backup errada: %+v", r)
	}
	if r := novo.RestaurarBackup(b64, "senha de backup boa", "mestra errada!!"); r.OK || r.Erros["senhaMestra"] == "" {
		t.Fatalf("senha mestra errada: %+v", r)
	}
	if r := novo.RestaurarBackup(b64, "senha de backup boa", "senha mestra boa"); !r.OK {
		t.Fatalf("restaurar: %+v", r)
	}
	if e := novo.Estado(); !e.CofreAberto {
		t.Fatalf("depois de restaurar o app abre: %+v", e)
	}
	// O guardião confere a numeração com o governo e libera a emissão.
	esperar(t, "reconciliação", func() bool { return novo.Estado().Aviso == "" })
	prox, err := novo.banco.ProximoNumero(context.Background(), cliID.CNPJ, cliID.Municipio, cliID.Serie)
	if err != nil || prox != 4 {
		t.Fatalf("próximo número depois da reconciliação: %d %v (as notas 2 e 3 foram emitidas depois da cópia)", prox, err)
	}
	// Série própria deste computador: o antigo segue na série 1, este passa
	// para a 2 (números nunca colidem). Repetir a reconciliação não muda de novo.
	novoCli, _ := novo.banco.BuscarCliente(context.Background(), id)
	if novoCli.Serie != cliID.Serie+1 {
		t.Fatalf("série depois da restauração: %d (antes %d)", novoCli.Serie, cliID.Serie)
	}
	if p, _ := novo.banco.ProximoNumero(context.Background(), novoCli.CNPJ, novoCli.Municipio, novoCli.Serie); p != 1 {
		t.Fatalf("série nova começa do 1: %d", p)
	}
	if err := novo.reconciliar(context.Background()); err != nil {
		t.Fatal(err)
	}
	if de2, _ := novo.banco.BuscarCliente(context.Background(), id); de2.Serie != novoCli.Serie {
		t.Fatalf("a série só muda uma vez por restauração: %d", de2.Serie)
	}
	// As notas 2 e 3 voltaram ao histórico, trazidas do governo, com valor,
	// tomador e o XML da NFS-e (dá para ver o PDF).
	h, err := novo.Historico(FiltroHistorico{ClienteID: id})
	if err != nil || h.Quantidade != 3 {
		t.Fatalf("histórico depois da reconciliação: %+v %v", h, err)
	}
	var trazidas int
	for _, it := range h.Itens {
		n, _ := novo.banco.BuscarNota(context.Background(), it.NotaID)
		if n.Mensagem == store.MensagemTrazidaDoGoverno {
			trazidas++
			if n.DPSNumero < 2 || n.ChaveAcesso == "" || n.TomadorNome != "Maria Souza" {
				t.Fatalf("nota trazida: %+v", n)
			}
			if _, _, err := novo.pdfDaNota(it.NotaID); err != nil {
				t.Fatalf("PDF da nota trazida: %v", err)
			}
		}
	}
	if trazidas != 2 {
		t.Fatalf("2 notas trazidas do governo: %d", trazidas)
	}
	// O certificado restaurado funciona (a chave do cofre veio no backup).
	if _, err := novo.abrirCertificado(context.Background(), id); err != nil {
		t.Fatalf("certificado restaurado: %v", err)
	}
	if r := novo.RestaurarBackup(b64, "senha de backup boa", "senha mestra boa"); r.OK {
		t.Fatal("com cofre já criado não restaura por cima")
	}
}
