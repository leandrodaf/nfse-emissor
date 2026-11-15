package store

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/leandrodaf/nfse-emissor/internal/ambiente"
)

const (
	cnpj      = "11222333000181"
	municipio = "3513801"
)

var reserva = Reserva{Ambiente: ambiente.ProducaoRestrita, CNPJ: cnpj, Municipio: municipio, Serie: 1}

func abrir(t *testing.T, caminho string) *Store {
	t.Helper()
	s, err := Abrir(context.Background(), caminho)
	if err != nil {
		t.Fatalf("Abrir: %v", err)
	}
	t.Cleanup(func() { s.Fechar() })
	return s
}

func idPara(serie int, numero int64) string {
	return fmt.Sprintf("DPS%s2%s%05d%015d", municipio, cnpj, serie, numero)
}

func montadorOK(numero int64) (string, []byte, error) {
	return idPara(1, numero), fmt.Appendf(nil, "<DPS n=\"%d\"/>", numero), nil
}

func TestReservarSequencial(t *testing.T) {
	s := abrir(t, filepath.Join(t.TempDir(), "nfse.db"))
	ctx := context.Background()
	for esperado := int64(1); esperado <= 3; esperado++ {
		r, err := s.Reservar(ctx, reserva, montadorOK)
		if err != nil {
			t.Fatal(err)
		}
		if r.Numero != esperado || r.Estado != Assinada || r.ID != idPara(1, esperado) {
			t.Fatalf("reserva %d: %+v", esperado, r)
		}
	}
}

// Se a montagem/assinatura falhar, o número não é consumido.
func TestFalhaNaMontagemNaoConsomeNumero(t *testing.T) {
	s := abrir(t, filepath.Join(t.TempDir(), "nfse.db"))
	ctx := context.Background()
	_, err := s.Reservar(ctx, reserva, func(int64) (string, []byte, error) {
		return "", nil, errors.New("senha do certificado incorreta")
	})
	if err == nil {
		t.Fatal("esperava o erro da montagem")
	}
	r, err := s.Reservar(ctx, reserva, montadorOK)
	if err != nil || r.Numero != 1 {
		t.Fatalf("o número 1 deveria continuar livre: %+v, %v", r, err)
	}
}

func TestIdQueNaoBateComAReserva(t *testing.T) {
	s := abrir(t, filepath.Join(t.TempDir(), "nfse.db"))
	_, err := s.Reservar(context.Background(), reserva, func(n int64) (string, []byte, error) {
		return idPara(1, n+1), []byte("<x/>"), nil
	})
	if err == nil || !strings.Contains(err.Error(), "não corresponde") {
		t.Fatalf("esperava recusa do Id, veio %v", err)
	}
}

// Muitas goroutines e duas conexões independentes (como dois processos)
// reservando ao mesmo tempo: nenhum número repetido, nenhum buraco.
func TestReservasConcorrentes(t *testing.T) {
	caminho := filepath.Join(t.TempDir(), "nfse.db")
	a := abrir(t, caminho)
	b := abrir(t, caminho)
	const total = 60

	var (
		wg      sync.WaitGroup
		mu      sync.Mutex
		numeros []int64
		erros   []error
	)
	for i := range total {
		s := a
		if i%2 == 1 {
			s = b
		}
		wg.Go(func() {
			r, err := s.Reservar(context.Background(), reserva, montadorOK)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				erros = append(erros, err)
				return
			}
			numeros = append(numeros, r.Numero)
		})
	}
	wg.Wait()
	if len(erros) > 0 {
		t.Fatalf("%d reservas falharam; primeira: %v", len(erros), erros[0])
	}
	slices.Sort(numeros)
	for i, n := range numeros {
		if n != int64(i+1) {
			t.Fatalf("numeração com repetição ou buraco: %v", numeros)
		}
	}
}

func TestCicloDeEstados(t *testing.T) {
	s := abrir(t, filepath.Join(t.TempDir(), "nfse.db"))
	ctx := context.Background()
	r, err := s.Reservar(ctx, reserva, montadorOK)
	if err != nil {
		t.Fatal(err)
	}

	if err := s.MudarEstado(ctx, r.ID, Assinada, Emitida, "x"); !errors.Is(err, ErrTransicao) {
		t.Fatalf("assinada → emitida deveria ser recusada, veio %v", err)
	}
	if err := s.MudarEstado(ctx, r.ID, Assinada, Enviando, ""); err != nil {
		t.Fatal(err)
	}
	// Segundo trabalhador tentando pegar a mesma nota: nada muda.
	if err := s.MudarEstado(ctx, r.ID, Assinada, Enviando, ""); !errors.Is(err, ErrEstadoMudou) {
		t.Fatalf("segunda pegada deveria falhar, veio %v", err)
	}
	if err := s.MudarEstado(ctx, r.ID, Enviando, Incerta, ""); err != nil {
		t.Fatal(err)
	}
	if err := s.MudarEstado(ctx, r.ID, Incerta, Emitida, ""); err == nil {
		t.Fatal("emitida sem chave de acesso deveria ser recusada")
	}
	if err := s.MudarEstado(ctx, r.ID, Incerta, Emitida, "CHAVE123"); err != nil {
		t.Fatal(err)
	}
	final, err := s.Buscar(ctx, r.ID)
	if err != nil {
		t.Fatal(err)
	}
	if final.Estado != Emitida || final.ChaveAcesso != "CHAVE123" || final.Versao != 4 {
		t.Fatalf("estado final inesperado: %+v", final)
	}
	if err := s.MudarEstado(ctx, "DPS000", Assinada, Enviando, ""); !errors.Is(err, ErrNaoEncontrada) {
		t.Fatalf("Id inexistente: %v", err)
	}
}

func TestCorrecaoDeRejeitadaUsaMesmoID(t *testing.T) {
	s := abrir(t, filepath.Join(t.TempDir(), "nfse.db"))
	ctx := context.Background()
	r, _ := s.Reservar(ctx, reserva, montadorOK)

	if err := s.Corrigir(ctx, r.ID, []byte("<novo/>")); !errors.Is(err, ErrEstadoMudou) {
		t.Fatalf("só rejeitada pode ser corrigida, veio %v", err)
	}
	_ = s.MudarEstado(ctx, r.ID, Assinada, Enviando, "")
	_ = s.MudarEstado(ctx, r.ID, Enviando, Rejeitada, "")
	if err := s.Corrigir(ctx, r.ID, []byte("<novo/>")); err != nil {
		t.Fatal(err)
	}
	c, _ := s.Buscar(ctx, r.ID)
	if c.ID != r.ID || c.Numero != r.Numero || c.Estado != Assinada || string(c.XMLAssinado) != "<novo/>" {
		t.Fatalf("correção deveria manter Id e número: %+v", c)
	}
}

// Última linha de defesa: mesmo com SQL direto, o banco recusa.
func TestTravasNoBanco(t *testing.T) {
	s := abrir(t, filepath.Join(t.TempDir(), "nfse.db"))
	ctx := context.Background()
	r, _ := s.Reservar(ctx, reserva, montadorOK)
	_ = s.MudarEstado(ctx, r.ID, Assinada, Enviando, "")

	casos := map[string]string{
		"apagar DPS":             `DELETE FROM dps`,
		"trocar número":          `UPDATE dps SET numero = 99`,
		"trocar XML enviado":     `UPDATE dps SET xml_assinado = x'00'`,
		"DPS duplicada":          fmt.Sprintf(`INSERT INTO dps (id, ambiente, cnpj, municipio, serie, numero, estado, xml_assinado, criado_em, atualizado_em) VALUES ('%s', 2, '%s', '%s', 1, 1, 'assinada', x'00', '', '')`, idPara(1, 1), cnpj, municipio),
		"mesmo número, outro Id": fmt.Sprintf(`INSERT INTO dps (id, ambiente, cnpj, municipio, serie, numero, estado, xml_assinado, criado_em, atualizado_em) VALUES ('%s', 2, '%s', '%s', 1, 1, 'assinada', x'00', '', '')`, strings.Repeat("9", 45), cnpj, municipio),
		"estado desconhecido":    `UPDATE dps SET estado = 'cancelada'`,
		"apagar histórico":       `DELETE FROM tentativas_dps`,
		"alterar histórico":      `UPDATE tentativas_dps SET resultado = 'x'`,
	}
	if err := s.RegistrarTentativa(ctx, r.ID, "incerta", "timeout"); err != nil {
		t.Fatal(err)
	}
	for nome, sqlTexto := range casos {
		t.Run(nome, func(t *testing.T) {
			if _, err := s.db.ExecContext(ctx, sqlTexto); err == nil {
				t.Fatalf("o banco deveria recusar: %s", sqlTexto)
			}
		})
	}
}

func TestMigracaoIdempotente(t *testing.T) {
	caminho := filepath.Join(t.TempDir(), "nfse.db")
	abrir(t, caminho).Fechar()
	s := abrir(t, caminho)
	arquivos, _ := fs.Glob(migracoes, "migracoes/*.sql")
	var n int
	if err := s.db.QueryRow(`SELECT count(*) FROM versoes_schema`).Scan(&n); err != nil || n != len(arquivos) {
		t.Fatalf("versões aplicadas = %d, esperado %d (%v)", n, len(arquivos), err)
	}
}

func TestRecusaPastaSincronizada(t *testing.T) {
	for _, c := range []string{
		`G:\Meu Drive\nfse.db`, `/home/x/Google Drive/nfse.db`, `C:\Users\x\OneDrive\nfse.db`, `/Users/x/Dropbox/nfse.db`,
	} {
		if _, err := Abrir(context.Background(), c); !errors.Is(err, ErrPastaSincronada) {
			t.Errorf("%s: esperava recusa, veio %v", c, err)
		}
	}
}

func TestRegistrarNFSe(t *testing.T) {
	s := abrir(t, filepath.Join(t.TempDir(), "nfse.db"))
	ctx := context.Background()
	r, _ := s.Reservar(ctx, reserva, montadorOK)
	if err := s.RegistrarNFSe(ctx, r.ID, Assinada, "CHAVE", []byte("<NFSe/>")); !errors.Is(err, ErrTransicao) {
		t.Fatalf("assinada → emitida deveria ser recusada, veio %v", err)
	}
	_ = s.MudarEstado(ctx, r.ID, Assinada, Enviando, "")
	if err := s.RegistrarNFSe(ctx, r.ID, Enviando, "CHAVE", []byte("<NFSe/>")); err != nil {
		t.Fatal(err)
	}
	e, _ := s.Buscar(ctx, r.ID)
	if e.Estado != Emitida || e.ChaveAcesso != "CHAVE" || string(e.NFSeXML) != "<NFSe/>" {
		t.Fatalf("NFS-e não registrada: %+v", e)
	}
}

func TestURIDoArquivo(t *testing.T) {
	casos := map[string]string{
		"/home/ana/nfse.db":                 "file:///home/ana/nfse.db",
		"/Users/João Silva/Library/nfse.db": "file:///Users/Jo%C3%A3o%20Silva/Library/nfse.db",
	}
	for entrada, want := range casos {
		if got := uriDoArquivo(entrada); got != want {
			t.Errorf("uriDoArquivo(%q) = %q, esperado %q", entrada, got, want)
		}
	}
}

// Pasta com espaço e acento (comum em nomes de usuário no Windows e no macOS).
func TestCaminhoComEspacoEAcento(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "Escritório da Ana")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	s := abrir(t, filepath.Join(dir, "nfse.db"))
	if _, err := s.Reservar(context.Background(), reserva, montadorOK); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "nfse.db")); err != nil {
		t.Fatalf("o banco deveria estar na pasta pedida: %v", err)
	}
}

func TestCopiaConsistente(t *testing.T) {
	s, cli := comCliente(t)
	ctx := context.Background()
	_ = s.SalvarNota(ctx, notaDe(cli, 3, 100))
	destino := filepath.Join(t.TempDir(), "copia.db")
	if err := s.CopiaConsistente(ctx, destino); err != nil {
		t.Fatal(err)
	}
	c, err := Abrir(ctx, destino)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Fechar()
	if err := c.Integro(ctx); err != nil {
		t.Fatal(err)
	}
	if n, _, err := c.Contagens(ctx); err != nil || n != 1 {
		t.Fatalf("contagens: %d %v", n, err)
	}
}
