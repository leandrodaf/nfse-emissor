package backup

import (
	"context"
	"errors"
	"testing"
	"time"
)

var kdfLeve = KDF{Memoria: 1024, Iteracoes: 1, Paralelo: 1}

func TestSelarEAbrir(t *testing.T) {
	if _, err := NovaChave("curta", kdfLeve); !errors.Is(err, ErrSenhaCurta) {
		t.Fatalf("senha curta: %v", err)
	}
	ch, err := NovaChave("senha de backup boa", kdfLeve)
	if err != nil {
		t.Fatal(err)
	}
	cab := Cabecalho{Criado: time.Date(2026, 11, 15, 18, 2, 0, 0, time.UTC), App: "teste", Clientes: 3, Notas: 42}
	arq, err := Selar(ch, cab, Conteudo{Banco: []byte("SQLite format 3\x00..."), Cofre: []byte(`{"v":1}`)})
	if err != nil {
		t.Fatal(err)
	}
	if c, _ := LerCabecalho(arq); c == nil || c.Notas != 42 || c.Clientes != 3 {
		t.Fatalf("cabeçalho: %+v", c)
	}
	conteudo, c2, err := Abrir("senha de backup boa", arq)
	if err != nil || string(conteudo.Cofre) != `{"v":1}` || c2.App != "teste" {
		t.Fatalf("abrir: %+v %v", conteudo, err)
	}
	if _, _, err := AbrirComChave(ch.Valor, arq); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Abrir("senha errada!!!", arq); !errors.Is(err, ErrSenhaErrada) {
		t.Fatalf("senha errada: %v", err)
	}
	// Mexer no cabeçalho (que vai em claro) invalida o arquivo.
	adulterado := append([]byte(nil), arq...)
	i := len(Magica) + 5
	adulterado[i] ^= 1
	if _, _, err := Abrir("senha de backup boa", adulterado); err == nil {
		t.Fatal("cabeçalho adulterado")
	}
	if _, err := LerCabecalho([]byte("qualquer coisa")); !errors.Is(err, ErrNaoEBackup) {
		t.Fatalf("não é backup: %v", err)
	}
	if n := NomeArquivo(cab.Criado); n != "nfse-backup-20261115-180200.nfsebak" {
		t.Fatal(n)
	}
	if d, ok := DataDoNome("nfse-backup-20261115-180200.nfsebak"); !ok || !d.Equal(cab.Criado) {
		t.Fatal(d)
	}
}

func TestRetencao(t *testing.T) {
	fuso := time.UTC
	var l []Copia
	// 90 dias de backup, dois por dia.
	ini := time.Date(2026, 8, 1, 10, 0, 0, 0, fuso)
	for d := range 90 {
		for h := range 2 {
			c := ini.AddDate(0, 0, d).Add(time.Duration(h) * 8 * time.Hour)
			l = append(l, Copia{Nome: NomeArquivo(c), Criado: c})
		}
	}
	apagar := ParaApagar(l, fuso)
	ficam := map[string]bool{}
	for _, c := range l {
		ficam[c.Nome] = true
	}
	for _, c := range apagar {
		delete(ficam, c.Nome)
	}
	// 30 dias (a mais recente de cada) + primeira de agosto, setembro, outubro (novembro e outubro já podem estar nos 30 dias).
	if len(ficam) < 30 || len(ficam) > 34 {
		t.Fatalf("ficam %d", len(ficam))
	}
	if !ficam[NomeArquivo(ini)] {
		t.Fatal("a primeira de agosto fica para sempre")
	}
	if !ficam[l[len(l)-1].Nome] {
		t.Fatal("a mais recente fica")
	}
	if len(ParaApagar(l[:1], fuso)) != 0 {
		t.Fatal("uma cópia só nunca é apagada")
	}
}

func TestPasta(t *testing.T) {
	p := Pasta{Caminho: t.TempDir()}
	if err := p.Conferir(); err != nil {
		t.Fatal(err)
	}
	if err := (Pasta{Caminho: "/nao/existe"}).Conferir(); err == nil {
		t.Fatal("pasta inexistente")
	}
	ctx := context.Background()
	nome := NomeArquivo(time.Now())
	if err := p.Enviar(ctx, nome, []byte("x")); err != nil {
		t.Fatal(err)
	}
	l, err := p.Listar(ctx)
	if err != nil || len(l) != 1 || l[0].Tamanho != 1 {
		t.Fatalf("listar: %+v %v", l, err)
	}
	if b, _ := p.Baixar(ctx, nome); string(b) != "x" {
		t.Fatal("baixar")
	}
	if err := p.Apagar(ctx, nome); err != nil {
		t.Fatal(err)
	}
}
