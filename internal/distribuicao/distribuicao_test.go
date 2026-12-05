package distribuicao

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/ambiente"
)

const nfseExemplo = `<?xml version="1.0" encoding="UTF-8"?>
<NFSe xmlns="http://www.sped.fazenda.gov.br/nfse" versao="1.01"><infNFSe Id="NFS35138012211222333000181000000000050126111234567891">
<nNFSe>501</nNFSe><dhProc>2026-12-01T10:30:00-03:00</dhProc>
<emit><CNPJ>11222333000181</CNPJ><xNome>FORNECEDOR LTDA</xNome></emit>
<valores><vLiq>350.00</vLiq></valores>
<DPS versao="1.01"><infDPS Id="DPS351380121122233300018100001000000000000501"><tpAmb>2</tpAmb><dhEmi>2026-12-01T10:29:00-03:00</dhEmi>
<serie>1</serie><nDPS>501</nDPS><dCompet>2026-11-30</dCompet><tpEmit>1</tpEmit><cLocEmi>3513801</cLocEmi>
<prest><CNPJ>11222333000181</CNPJ></prest>
<toma><CNPJ>45544321000101</CNPJ><xNome>SALÃO DA ANA</xNome></toma>
<interm><CPF>52998224725</CPF><xNome>MARIA</xNome></interm>
<serv><cServ><cTribNac>060101</cTribNac><xDescServ>Manutenção</xDescServ></cServ></serv>
<valores><vServPrest><vServ>350.00</vServ></vServPrest></valores></infDPS></DPS></infNFSe></NFSe>`

func TestLerNFSeEPapel(t *testing.T) {
	r, err := LerNFSe([]byte(nfseExemplo))
	if err != nil {
		t.Fatal(err)
	}
	if r.ChaveAcesso != "35138012211222333000181000000000050126111234567891" || r.Numero != "501" || r.Valor != 350_00 {
		t.Fatalf("resumo: %+v", r)
	}
	if r.Prestador.Nome != "FORNECEDOR LTDA" || r.Tomador.Nome != "SALÃO DA ANA" || r.Competencia.Format("2006-01-02") != "2026-11-30" {
		t.Fatalf("pessoas e datas: %+v", r)
	}
	casos := map[string]Papel{"11.222.333/0001-81": Prestador, "45544321000101": Tomador, "529.982.247-25": Intermediario, "00000000000191": SemPapel}
	for doc, papel := range casos {
		if got := r.PapelDe(doc); got != papel {
			t.Errorf("PapelDe(%s) = %q, esperado %q", doc, got, papel)
		}
	}
	if _, err := LerNFSe([]byte("<DPS/>")); err == nil {
		t.Fatal("XML sem infNFSe deveria falhar")
	}
}

func TestPrepararEvento(t *testing.T) {
	x := []byte(`<evento><infEvento><pedRegEvento><infPedReg><chNFSe>CHAVE1</chNFSe><e101101><xDesc>Cancelamento</xDesc></e101101></infPedReg></pedRegEvento></infEvento></evento>`)
	r := Preparar(Documento{NSU: 9, Tipo: DocEvento, XML: x}, "45544321000101")
	if r.NotaDoEvento != "CHAVE1" || r.TipoEvento != "101101" || r.Situacao != Cancelada || r.Erro != "" {
		t.Fatalf("evento: %+v", r)
	}
	// XML ilegível: guarda mesmo assim, com o erro.
	r = Preparar(Documento{NSU: 10, Tipo: DocNFSe, ChaveAcesso: "X", XML: []byte("lixo")}, "1")
	if r.Erro == "" || r.Resumo != nil || r.ChaveAcesso != "X" {
		t.Fatalf("ilegível: %+v", r)
	}
	if s, ok := SituacaoDoEvento("e105102"); !ok || s != Substituida {
		t.Fatal("105102 é substituição")
	}
	if _, ok := SituacaoDoEvento("202201"); ok {
		t.Fatal("manifestação do tomador não muda a situação")
	}
}

// fonteFalsa devolve os documentos em páginas de 2.
type fonteFalsa struct {
	mu       sync.Mutex
	docs     []Documento
	chamadas int
	erro     error
}

func (f *fonteFalsa) Buscar(_ context.Context, ultimo int64) (Lote, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.chamadas++
	if f.erro != nil {
		return Lote{}, f.erro
	}
	var l Lote
	for _, d := range f.docs {
		if d.NSU > ultimo && len(l.Documentos) < 2 {
			l.Documentos = append(l.Documentos, d)
		}
	}
	return l, nil
}

func (f *fonteFalsa) Consultar(context.Context, int64) (*Documento, error) {
	return nil, ErrNaoEncontrado
}

// repositorioFalso guarda na memória.
type repositorioFalso struct {
	mu     sync.Mutex
	estado Estado
	docs   map[int64]Recebido
}

func (r *repositorioFalso) EstadoCaptura(context.Context, int64, ambiente.Ambiente) (Estado, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.estado, nil
}

func (r *repositorioFalso) GuardarLote(_ context.Context, _ int64, _ ambiente.Ambiente, docs []Recebido, ultimo int64) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	novos := 0
	for _, d := range docs {
		if _, ja := r.docs[d.NSU]; !ja {
			r.docs[d.NSU] = d
			novos++
		}
	}
	r.estado.UltimoNSU = max(r.estado.UltimoNSU, ultimo)
	return novos, nil
}

func (r *repositorioFalso) RegistrarCaptura(_ context.Context, _ int64, _ ambiente.Ambiente, quando time.Time, erro string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.estado.UltimaTentativa, r.estado.Erro = quando, erro
	if erro == "" {
		r.estado.UltimoSucesso = quando
	}
	return nil
}

func TestCapturarEsvaziaEGuardaUmaVez(t *testing.T) {
	fonte := &fonteFalsa{}
	for i := int64(1); i <= 5; i++ {
		fonte.docs = append(fonte.docs, Documento{NSU: i * 10, Tipo: DocNFSe, XML: []byte(nfseExemplo)})
	}
	repo := &repositorioFalso{docs: map[int64]Recebido{}}
	c := Novo(Config{Repositorio: repo, Paginas: 2})
	alvo := Alvo{ClienteID: 1, Documento: "45544321000101", Ambiente: ambiente.ProducaoRestrita,
		Abrir: func(context.Context) (Fonte, error) { return fonte, nil }}

	r, err := c.Capturar(context.Background(), alvo)
	if err != nil || r.Novos != 4 || !r.Mais {
		t.Fatalf("primeira (limite de 2 páginas): %+v %v", r, err)
	}
	r, err = c.Capturar(context.Background(), alvo)
	if err != nil || r.Novos != 1 || r.Mais {
		t.Fatalf("segunda: %+v %v", r, err)
	}
	if repo.estado.UltimoNSU != 50 || len(repo.docs) != 5 || repo.docs[10].Papel != Tomador {
		t.Fatalf("repositório: %+v %d", repo.estado, len(repo.docs))
	}
	r, _ = c.Capturar(context.Background(), alvo)
	if r.Novos != 0 {
		t.Fatalf("nada novo: %+v", r)
	}
}

func TestGovernoForaNaoContaTentativa(t *testing.T) {
	foraDoAr := errors.New("503")
	fonte := &fonteFalsa{erro: foraDoAr}
	repo := &repositorioFalso{docs: map[int64]Recebido{}}
	agora := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	c := Novo(Config{Repositorio: repo, GovernoFora: func(err error) bool { return errors.Is(err, foraDoAr) },
		Agora: func() time.Time { return agora }})
	alvo := Alvo{ClienteID: 1, Ambiente: ambiente.ProducaoRestrita, Abrir: func(context.Context) (Fonte, error) { return fonte, nil }}
	if _, err := c.Capturar(context.Background(), alvo); !errors.Is(err, foraDoAr) {
		t.Fatal(err)
	}
	if !repo.estado.UltimaTentativa.IsZero() {
		t.Fatal("governo fora do ar não conta como tentativa")
	}
	if c.GovernoForaAte().IsZero() {
		t.Fatal("o captador deveria esperar o governo voltar")
	}
	// Erro do cliente (ex.: sem procuração) conta: só tenta de novo no próximo intervalo.
	fonte.erro = ErrSemProcuracao
	_, _ = c.Capturar(context.Background(), alvo)
	if repo.estado.Erro == "" || repo.estado.UltimaTentativa.IsZero() {
		t.Fatalf("erro registrado: %+v", repo.estado)
	}
}

func TestRodadaRespeitaPausaEIntervalo(t *testing.T) {
	fonte := &fonteFalsa{docs: []Documento{{NSU: 1, Tipo: DocNFSe, XML: []byte(nfseExemplo)}}}
	repo := &repositorioFalso{docs: map[int64]Recebido{}}
	pausa := "outro computador é o ativo"
	var mu sync.Mutex
	alvos := func(context.Context) ([]Alvo, error) {
		return []Alvo{{ClienteID: 1, Ambiente: ambiente.ProducaoRestrita, Abrir: func(context.Context) (Fonte, error) { return fonte, nil }}}, nil
	}
	c := Novo(Config{Repositorio: repo, Alvos: alvos, Pausa: func() string { mu.Lock(); defer mu.Unlock(); return pausa }})
	c.rodada(context.Background())
	if fonte.chamadas != 0 {
		t.Fatal("com pausa não busca")
	}
	mu.Lock()
	pausa = ""
	mu.Unlock()
	c.rodada(context.Background())
	c.rodada(context.Background()) // dentro do intervalo: não busca de novo
	if fonte.chamadas != 2 {       // a primeira captura: uma página com o documento e outra vazia
		t.Fatalf("chamadas: %d", fonte.chamadas)
	}
	if len(repo.docs) != 1 {
		t.Fatal("documento guardado")
	}
}

func TestCapturaDoMesmoClienteNaoCruza(t *testing.T) {
	repo := &repositorioFalso{docs: map[int64]Recebido{}}
	c := Novo(Config{Repositorio: repo})
	var (
		mu             sync.Mutex
		juntas, maximo int
	)
	alvo := Alvo{ClienteID: 7, Ambiente: ambiente.ProducaoRestrita, Abrir: func(context.Context) (Fonte, error) {
		mu.Lock()
		juntas++
		maximo = max(maximo, juntas)
		mu.Unlock()
		time.Sleep(20 * time.Millisecond)
		mu.Lock()
		juntas--
		mu.Unlock()
		return &fonteFalsa{}, nil
	}}
	var wg sync.WaitGroup
	for range 3 {
		wg.Go(func() {
			if _, err := c.Capturar(context.Background(), alvo); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if maximo != 1 {
		t.Fatalf("capturas simultâneas do mesmo cliente: %d", maximo)
	}
}

// Depois de uma busca que falhou, a rodada tenta de novo no intervalo curto
// (não espera as 4 horas de uma busca que deu certo).
func TestRodadaTentaDeNovoMaisCedoDepoisDoErro(t *testing.T) {
	fonte := &fonteFalsa{erro: errors.New("recusada")}
	repo := &repositorioFalso{docs: map[int64]Recebido{}}
	var mu sync.Mutex
	agora := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
	relogio := func() time.Time { mu.Lock(); defer mu.Unlock(); return agora }
	andar := func(d time.Duration) { mu.Lock(); agora = agora.Add(d); mu.Unlock() }
	alvos := func(context.Context) ([]Alvo, error) {
		return []Alvo{{ClienteID: 1, Ambiente: ambiente.Producao, Abrir: func(context.Context) (Fonte, error) { return fonte, nil }}}, nil
	}
	c := Novo(Config{Repositorio: repo, Alvos: alvos, Agora: relogio, GovernoFora: func(error) bool { return false }})
	c.rodada(context.Background())
	if fonte.chamadas != 1 || repo.estado.Erro == "" {
		t.Fatalf("primeira busca falha: %d %q", fonte.chamadas, repo.estado.Erro)
	}
	andar(10 * time.Minute)
	c.rodada(context.Background())
	if fonte.chamadas != 1 {
		t.Fatal("antes do intervalo de erro não tenta")
	}
	fonte.mu.Lock()
	fonte.erro = nil
	fonte.mu.Unlock()
	andar(IntervaloAposErroPadrao)
	c.rodada(context.Background())
	if fonte.chamadas < 2 || repo.estado.Erro != "" {
		t.Fatalf("depois do intervalo de erro tenta de novo e acerta: %d %q", fonte.chamadas, repo.estado.Erro)
	}
}
