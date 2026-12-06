package fila

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/ambiente"
	"github.com/leandrodaf/nfse-emissor/internal/cert"
	"github.com/leandrodaf/nfse-emissor/internal/cert/certteste"
	"github.com/leandrodaf/nfse-emissor/internal/clientes"
	"github.com/leandrodaf/nfse-emissor/internal/dps"
	"github.com/leandrodaf/nfse-emissor/internal/notas"
	"github.com/leandrodaf/nfse-emissor/internal/sefin"
	"github.com/leandrodaf/nfse-emissor/internal/sefin/sefinteste"
	"github.com/leandrodaf/nfse-emissor/internal/simulador"
	"github.com/leandrodaf/nfse-emissor/internal/store"
)

type cenario struct {
	t      *testing.T
	banco  *store.Store
	gov    *sefinteste.Governo
	fila   *Fila
	cfg    Config // para reabrir o app com outra Fila no mesmo banco
	certs  map[int64]*cert.Certificado
	mu     sync.Mutex
	evento []Evento
}

func novoCenario(t *testing.T, ajustar func(*Config)) *cenario {
	t.Helper()
	banco, err := store.Abrir(context.Background(), filepath.Join(t.TempDir(), "nfse.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { banco.Fechar() })
	c := &cenario{t: t, banco: banco, gov: sefinteste.Novo(t), certs: map[int64]*cert.Certificado{}}
	cfg := Config{
		Banco: banco,
		Certificado: func(_ context.Context, id int64) (*cert.Certificado, error) {
			c.mu.Lock()
			defer c.mu.Unlock()
			return c.certs[id], nil
		},
		Sefin: func(cc *cert.Certificado, a ambiente.Ambiente) (*sefin.Cliente, error) {
			return sefin.Novo(cc.TLS(), c.gov.Opcoes(a))
		},
		VersaoAplicativo: "teste",
		Notificar: func(e Evento) {
			c.mu.Lock()
			c.evento = append(c.evento, e)
			c.mu.Unlock()
		},
		Esperas:          []time.Duration{20 * time.Millisecond, 20 * time.Millisecond},
		IntervaloIncerta: 20 * time.Millisecond,
		Ocioso:           50 * time.Millisecond,
	}
	if ajustar != nil {
		ajustar(&cfg)
	}
	c.cfg = cfg
	c.fila = Nova(cfg)
	return c
}

func (c *cenario) iniciar() {
	if err := c.fila.Iniciar(context.Background()); err != nil {
		c.t.Fatal(err)
	}
	c.t.Cleanup(c.fila.Parar)
}

// cliente cria um cliente MEI pronto (certificado e serviço padrão).
func (c *cenario) cliente(cnpj string) int64 {
	c.t.Helper()
	ctx := context.Background()
	cli := &clientes.Cliente{CNPJ: cnpj, RazaoSocial: "Cliente " + cnpj, Regime: dps.MEI}
	if e := cli.Normalizar(); e != nil {
		c.t.Fatal(e)
	}
	if err := c.banco.SalvarCliente(ctx, cli); err != nil {
		c.t.Fatal(err)
	}
	sv := &clientes.Servico{ClienteID: cli.ID, Apelido: "Corte", CodigoTributacaoNacional: "060101",
		CodigoNBS: "126011100", Descricao: "Corte de cabelo", Padrao: true}
	if err := c.banco.SalvarServico(ctx, sv); err != nil {
		c.t.Fatal(err)
	}
	cad := certteste.Nova(c.t, certteste.Opcoes{CNPJ: cnpj})
	cc, err := cert.Abrir(cad.PFX, certteste.Senha)
	if err != nil {
		c.t.Fatal(err)
	}
	c.mu.Lock()
	c.certs[cli.ID] = cc
	c.mu.Unlock()
	return cli.ID
}

func (c *cenario) lancar(clienteID int64, qtd int) []int64 {
	c.t.Helper()
	ctx := context.Background()
	var ids []int64
	for i := range qtd {
		n := &notas.Nota{ClienteID: clienteID, DataServico: notas.Dia(time.Now()), Valor: dps.Centavos(1000 + i)}
		if err := c.banco.SalvarNota(ctx, n); err != nil {
			c.t.Fatal(err)
		}
		ids = append(ids, n.ID)
	}
	if k, err := c.banco.Enfileirar(ctx, clienteID, ids); err != nil || k != qtd {
		c.t.Fatalf("enfileirar: %d %v", k, err)
	}
	c.fila.Acordar()
	return ids
}

// esperar até a condição valer (ou falhar o teste em 10 s).
func (c *cenario) esperar(oque string, cond func() bool) {
	c.t.Helper()
	limite := time.Now().Add(10 * time.Second)
	for time.Now().Before(limite) {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	c.t.Fatalf("tempo esgotado esperando: %s", oque)
}

func (c *cenario) nota(id int64) *store.NotaComDPS {
	c.t.Helper()
	n, err := c.banco.BuscarNota(context.Background(), id)
	if err != nil {
		c.t.Fatal(err)
	}
	return n
}

func (c *cenario) estado(id int64, e notas.Estado) func() bool {
	return func() bool { return c.nota(id).Estado == e }
}

func TestEmiteTudoNaOrdemEComLimiteDeConcorrencia(t *testing.T) {
	c := novoCenario(t, nil)
	c.gov.Atraso = 40 * time.Millisecond
	a := c.cliente("11222333000181")
	b := c.cliente("12ABC34501DE35")
	d := c.cliente("45997418000153")
	c.iniciar()
	idsA := c.lancar(a, 3)
	idsB := c.lancar(b, 2)
	idsD := c.lancar(d, 2)
	for _, id := range append(append(idsA, idsB...), idsD...) {
		c.esperar("nota emitida", c.estado(id, notas.Emitida))
	}
	_, emitidas, ordem, maxEmCurso, maxPorCNPJ, _ := c.gov.Copia()
	if len(emitidas) != 7 {
		t.Fatalf("emitidas: %d", len(emitidas))
	}
	if maxEmCurso > 2 || maxPorCNPJ > 1 {
		t.Fatalf("concorrência: no máximo 2 clientes e 1 por cliente; veio %d e %d", maxEmCurso, maxPorCNPJ)
	}
	// Cliente A: números 1, 2, 3 emitidos nessa ordem.
	var deA []string
	for _, id := range ordem {
		if strings.Contains(id, "11222333000181") {
			deA = append(deA, id[len(id)-3:])
		}
	}
	if strings.Join(deA, ",") != "001,002,003" {
		t.Fatalf("ordem do cliente A: %v", deA)
	}
	for i, id := range idsA {
		n := c.nota(id)
		if n.DPSNumero != int64(i+1) || n.ChaveAcesso == "" || !strings.HasPrefix(n.Mensagem, "Emitida") {
			t.Fatalf("nota %d: %+v", i, n)
		}
	}
}

// Resposta perdida: o governo gerou a nota mas o app não soube. Na próxima
// tentativa o app pergunta antes e só registra; nada é enviado de novo.
func TestRespostaPerdidaNaoDuplica(t *testing.T) {
	c := novoCenario(t, nil)
	cli := c.cliente("11222333000181")
	c.gov.Programar(sefinteste.GerarEPerder)
	c.iniciar()
	id := c.lancar(cli, 1)[0]
	c.esperar("emitida", c.estado(id, notas.Emitida))
	recebidos, emitidas, _, _, _, _ := c.gov.Copia()
	if len(recebidos) != 1 || len(emitidas) != 1 {
		t.Fatalf("deveria haver 1 envio e 1 nota; vieram %d e %d", len(recebidos), len(emitidas))
	}
}

// Falha de verdade (não gerou): depois de duas consultas negativas, reenvia o
// MESMO XML, com o mesmo número.
func TestFalhaReenviaMesmoXML(t *testing.T) {
	c := novoCenario(t, nil)
	cli := c.cliente("11222333000181")
	c.gov.Programar(sefinteste.Falhar)
	c.iniciar()
	id := c.lancar(cli, 1)[0]
	c.esperar("emitida", c.estado(id, notas.Emitida))
	recebidos, emitidas, _, _, _, consultas := c.gov.Copia()
	if len(recebidos) != 2 || !bytes.Equal(recebidos[0], recebidos[1]) || len(emitidas) != 1 {
		t.Fatalf("reenvio: %d envios, iguais=%v, %d notas", len(recebidos), len(recebidos) == 2 && bytes.Equal(recebidos[0], recebidos[1]), len(emitidas))
	}
	if consultas < 3 {
		t.Fatalf("deveria ter consultado antes de reenviar (consultas = %d)", consultas)
	}
	if c.nota(id).DPSNumero != 1 {
		t.Fatal("o número não pode mudar no reenvio")
	}
	if prox, _ := c.banco.ProximoNumero(context.Background(), "11222333000181", "3513801", 1); prox != 2 {
		t.Fatalf("nenhum número a mais pode ter sido gasto: próximo = %d", prox)
	}
}

// Governo fora do ar: tentativas esgotadas, a nota pede atenção; voltando
// para a fila, confere e emite com o mesmo número.
func TestTentativasEsgotadasViramAtencao(t *testing.T) {
	c := novoCenario(t, nil)
	cli := c.cliente("11222333000181")
	c.gov.Programar(sefinteste.Falhar, sefinteste.Falhar, sefinteste.Falhar, sefinteste.Falhar)
	c.iniciar()
	id := c.lancar(cli, 1)[0]
	c.esperar("atenção", c.estado(id, notas.Atencao))
	if !strings.Contains(c.nota(id).Mensagem, "Sem resposta do governo") {
		t.Fatalf("mensagem: %s", c.nota(id).Mensagem)
	}
	c.gov.LimparRoteiro()
	if k, _ := c.banco.Enfileirar(context.Background(), cli, []int64{id}); k != 1 {
		t.Fatal("voltar para a fila")
	}
	c.fila.Acordar()
	c.esperar("emitida", c.estado(id, notas.Emitida))
	if n := c.nota(id); n.DPSNumero != 1 {
		t.Fatalf("mesmo número: %d", n.DPSNumero)
	}
}

// Rejeição: volta para o rascunho com a explicação; corrigida, sai com o mesmo Id.
func TestRejeitadaVoltaECorrigeComMesmoNumero(t *testing.T) {
	c := novoCenario(t, nil)
	cli := c.cliente("11222333000181")
	c.gov.CodigoRejeicao = "E0206"
	c.gov.Programar(sefinteste.Rejeitar)
	c.iniciar()
	id := c.lancar(cli, 1)[0]
	c.esperar("rejeitada volta ao rascunho", c.estado(id, notas.Rascunho))
	n := c.nota(id)
	if !strings.Contains(n.Mensagem, "E0206") || !strings.Contains(n.Mensagem, "Corrija o CPF") || n.DPSEstado != store.Rejeitada {
		t.Fatalf("rejeição explicada: %+v", n)
	}
	idDPS := n.DPSID
	// Corrige o valor e manda de novo.
	nn := n.Nota
	nn.Valor = 4321
	if err := c.banco.SalvarNota(context.Background(), &nn); err != nil {
		t.Fatal(err)
	}
	_, _ = c.banco.Enfileirar(context.Background(), cli, []int64{id})
	c.fila.Acordar()
	c.esperar("emitida", c.estado(id, notas.Emitida))
	recebidos, _, _, _, _, _ := c.gov.Copia()
	if c.nota(id).DPSID != idDPS || !bytes.Contains(recebidos[len(recebidos)-1], []byte("<vServ>43.21</vServ>")) {
		t.Fatal("a correção sai com o mesmo Id e os dados novos")
	}
}

func TestCertificadoRecusadoPedeAtencao(t *testing.T) {
	c := novoCenario(t, nil)
	cli := c.cliente("11222333000181")
	c.gov.Programar(sefinteste.RecusarAcesso)
	c.iniciar()
	id := c.lancar(cli, 1)[0]
	c.esperar("atenção", c.estado(id, notas.Atencao))
	if !strings.Contains(c.nota(id).Mensagem, "recusou o certificado") {
		t.Fatalf("mensagem: %s", c.nota(id).Mensagem)
	}
}

func TestPausarERetomar(t *testing.T) {
	c := novoCenario(t, nil)
	cli := c.cliente("11222333000181")
	c.iniciar()
	if err := c.fila.Pausar(context.Background()); err != nil {
		t.Fatal(err)
	}
	id := c.lancar(cli, 1)[0]
	time.Sleep(200 * time.Millisecond)
	if c.nota(id).Estado != notas.NaFila {
		t.Fatal("pausada, nada sai")
	}
	if !c.fila.Situacao().Pausada {
		t.Fatal("situação deveria mostrar pausada")
	}
	_ = c.fila.Retomar(context.Background())
	c.esperar("emitida", c.estado(id, notas.Emitida))
}

// App fechou no meio do envio: ao abrir, a DPS "enviando" vira incerta e é
// conferida; se o governo já tem a nota, só registra.
func TestRecuperacaoAoAbrir(t *testing.T) {
	c := novoCenario(t, nil)
	cli := c.cliente("11222333000181")
	ctx := context.Background()
	n := &notas.Nota{ClienteID: cli, DataServico: notas.Dia(time.Now()), Valor: 1000}
	_ = c.banco.SalvarNota(ctx, n)
	_, _ = c.banco.Enfileirar(ctx, cli, []int64{n.ID})
	reg, err := c.banco.ReservarParaNota(ctx, n.ID, store.Reserva{Ambiente: ambiente.ProducaoRestrita,
		CNPJ: "11222333000181", Municipio: "3513801", Serie: 1},
		func(num int64) (string, []byte, error) {
			return dps.ID("3513801", "11222333000181", 1, num), []byte("<DPS/>"), nil
		})
	if err != nil {
		t.Fatal(err)
	}
	_ = c.banco.MudarEstado(ctx, reg.ID, store.Assinada, store.Enviando, "")
	c.gov.MarcarEmitida(reg.ID)

	c.iniciar()
	c.esperar("emitida", c.estado(n.ID, notas.Emitida))
	recebidos, _, _, _, _, _ := c.gov.Copia()
	if len(recebidos) != 0 {
		t.Fatal("não pode reenviar uma DPS que o governo já tem")
	}
}

func TestEventosParaATela(t *testing.T) {
	c := novoCenario(t, nil)
	cli := c.cliente("11222333000181")
	c.iniciar()
	id := c.lancar(cli, 1)[0]
	c.esperar("emitida", c.estado(id, notas.Emitida))
	// A nota é gravada como emitida antes de o evento sair: espera o evento.
	estadosDaNota := func() []string {
		c.mu.Lock()
		defer c.mu.Unlock()
		var l []string
		for _, e := range c.evento {
			if e.NotaID == id {
				l = append(l, e.Estado)
			}
		}
		return l
	}
	c.esperar("evento emitida", func() bool {
		l := estadosDaNota()
		return len(l) > 0 && l[len(l)-1] == "emitida"
	})
	estados := estadosDaNota()
	if strings.Join(estados, ",") != "assinando,enviando,emitida" {
		t.Fatalf("eventos: %v", estados)
	}
}

// Emitida no governo, mas a gravação local falhou: a DPS não pode ficar
// "enviando"; vira incerta (a próxima tentativa só consulta e registra).
func TestGravacaoFalhaDeixaIncerta(t *testing.T) {
	c := novoCenario(t, nil)
	cli := c.cliente("11222333000181")
	ctx := context.Background()
	// Força a falha: outra DPS já tem a chave que o governo vai devolver.
	idNota := dps.ID("3513801", "11222333000181", 1, 1)
	outra, err := c.banco.Reservar(ctx, store.Reserva{Ambiente: ambiente.ProducaoRestrita, CNPJ: "11222333000181",
		Municipio: "3513801", Serie: 2}, func(num int64) (string, []byte, error) {
		return dps.ID("3513801", "11222333000181", 2, num), []byte("<DPS/>"), nil
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = c.banco.MudarEstado(ctx, outra.ID, store.Assinada, store.Enviando, "")
	if err := c.banco.MudarEstado(ctx, outra.ID, store.Enviando, store.Emitida, simulador.ChaveDe(idNota)); err != nil {
		t.Fatal(err)
	}
	c.iniciar()
	id := c.lancar(cli, 1)[0]
	c.esperar("atenção", c.estado(id, notas.Atencao))
	n := c.nota(id)
	if n.DPSID != idNota || n.DPSEstado != store.Incerta || !strings.Contains(n.Mensagem, "foi emitida, mas não deu para gravar") {
		t.Fatalf("nota: %+v", n)
	}
	if recebidos, _, _, _, _, _ := c.gov.Copia(); len(recebidos) != 1 {
		t.Fatalf("um envio só: %d", len(recebidos))
	}
}
