package aplicacao

import (
	"archive/zip"
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/cert/certteste"
	"github.com/leandrodaf/nfse-emissor/internal/cert/icpbrasil"
	"github.com/leandrodaf/nfse-emissor/internal/xmlsig"
)

// confiarTambem põe a raiz de outra cadeia de teste entre as ACs aceitas.
func confiarTambem(c *certteste.Cadeia) func(*Config) {
	return func(cfg *Config) {
		cfg.ICP = icpbrasil.NovoConjunto(append(cfg.ICP.Raizes(), c.Raiz), nil)
	}
}

func (c *cenarioEmissao) esperarEmitidas(t *testing.T, id int64, n int) {
	t.Helper()
	limite := time.Now().Add(10 * time.Second)
	for time.Now().Before(limite) {
		if res, _ := c.app.ResultadoLote(id); res != nil && res.Emitidas == n {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	res, _ := c.app.ResultadoLote(id)
	t.Fatalf("esperava %d emitidas: %+v", n, res)
}

func TestNotasRecebidasPeloCertificadoDoCliente(t *testing.T) {
	c := novoCenarioEmissao(t)
	id := c.clientePronto(t)

	tela, err := c.app.NotasRecebidas(FiltroRecebidas{ClienteID: id})
	if err != nil || tela.Quantidade != 0 || !tela.Captura.PodeBuscar || tela.Captura.Cor != "cinza" {
		t.Fatalf("antes de buscar: %+v %v", tela, err)
	}
	r := c.app.BuscarNotasRecebidas(id)
	if !r.OK || !strings.Contains(r.Mensagem, "5 documentos novos") {
		t.Fatalf("buscar: %+v", r)
	}
	tela, err = c.app.NotasRecebidas(FiltroRecebidas{ClienteID: id})
	if err != nil || tela.Quantidade != 4 || tela.ForaDoNotefy != 1 || tela.Captura.Cor != "verde" {
		t.Fatalf("depois de buscar: %+v %v", tela, err)
	}
	var cancelada, fora *ItemRecebida
	for i, it := range tela.Itens {
		switch {
		case it.Situacao == "Cancelada":
			cancelada = &tela.Itens[i]
		case it.Aviso == "Emitida fora do Notefy":
			fora = &tela.Itens[i]
		}
	}
	if cancelada == nil || cancelada.Papel != "Tomador" || fora == nil || fora.Papel != "Prestador" {
		t.Fatalf("itens: %+v", tela.Itens)
	}
	if !strings.Contains(strings.Join(tela.Totais, " | "), "Como tomador: 2 notas · R$ 830,00") || tela.AvisoFora == "" {
		t.Fatalf("totais: %v / %s", tela.Totais, tela.AvisoFora)
	}
	if so, _ := c.app.NotasRecebidas(FiltroRecebidas{ClienteID: id, Papel: "prestador"}); so.Quantidade != 1 {
		t.Fatalf("filtro por papel: %+v", so)
	}
	// Buscar de novo não duplica.
	if r := c.app.BuscarNotasRecebidas(id); !r.OK || r.Mensagem != "Nenhuma nota nova." {
		t.Fatalf("segunda busca: %+v", r)
	}

	// A nota emitida pelo Notefy também chega na distribuição, mas não é "fora do Notefy".
	if r := c.app.SalvarNota(id, NotaLinha{DataServico: hoje(), Valor: "60,00", ServicoID: "0"}); !r.OK {
		t.Fatal(r)
	}
	if r := c.app.Emitir(id, 0); !r.OK {
		t.Fatal(r)
	}
	c.esperarEmitidas(t, id, 1)
	if r := c.app.BuscarNotasRecebidas(id); !r.OK || !strings.Contains(r.Mensagem, "1 documento novo") {
		t.Fatalf("depois de emitir: %+v", r)
	}
	tela, _ = c.app.NotasRecebidas(FiltroRecebidas{ClienteID: id, Papel: "prestador"})
	if tela.Quantidade != 2 || tela.ForaDoNotefy != 1 {
		t.Fatalf("a nota do Notefy não é fora do Notefy: %+v", tela.Itens)
	}

	// PDF (DANFSe do XML recebido), XML e exportação do mês.
	if v := c.app.VerPDFRecebida(id, fora.ID); !v.OK || v.Base64 == "" {
		t.Fatalf("PDF: %+v", v.Erro)
	}
	if v := c.app.VerPDFRecebida(id+99, fora.ID); v.OK {
		t.Fatal("nota de outro cliente não abre")
	}
	if r := c.app.SalvarXMLRecebida(id, fora.ID); !r.OK || !bytes.Contains(c.salvo, []byte("<NFSe")) {
		t.Fatalf("XML: %+v", r)
	}
	if r := c.app.ExportarRecebidas(FiltroRecebidas{ClienteID: id}); !r.OK {
		t.Fatalf("exportar: %+v", r)
	}
	z, err := zip.NewReader(bytes.NewReader(c.salvo), int64(len(c.salvo)))
	if err != nil {
		t.Fatal(err)
	}
	nomes := map[string]bool{}
	eventos := 0
	for _, f := range z.File {
		nomes[f.Name] = true
		if strings.HasPrefix(f.Name, "xml/Evento-101101-") {
			eventos++
		}
	}
	if !nomes["notas-recebidas.csv"] || len(z.File) != 7 || eventos != 1 {
		t.Fatalf("zip: %v", nomes)
	}
}

func TestProcuracaoComCertificadoDoEscritorio(t *testing.T) {
	escritorio := certteste.Nova(t, certteste.Opcoes{CPF: "52998224725", Nome: "MARIA CONTADORA"})
	c := novoCenarioEmissao(t, confiarTambem(escritorio))
	f := c.app.NovoCliente()
	f.CNPJ, f.RazaoSocial = "45.544.321/0001-95", "Barbearia do Zé"
	rc := c.app.SalvarCliente(f)
	if !rc.OK {
		t.Fatal(rc)
	}
	id := rc.ID
	if rs := c.app.SalvarServico(id, ServicoForm{Apelido: "Corte", CodigoTributacaoNacional: "060101",
		CodigoNBS: "126011100", Descricao: "Corte de cabelo"}); !rs.OK {
		t.Fatal(rs)
	}

	// Sem certificado do escritório a procuração não pode ser escolhida.
	if r := c.app.SalvarAcessoAoGoverno(id, AcessoGovernoForm{Modo: "procuracao"}); r.Erros["modo"] == "" {
		t.Fatalf("sem certificado do escritório: %+v", r)
	}
	// O e-CPF do escritório não serve como certificado de cliente, mas serve como procurador.
	if r := c.app.ImportarCertificado(id, b64(escritorio.PFX), certteste.Senha); r.OK {
		t.Fatal("e-CPF não é certificado de cliente")
	}
	if r := c.app.ImportarCertificadoEscritorio(b64(escritorio.PFX), "errada"); r.OK || len(r.Falhas) == 0 {
		t.Fatalf("senha errada: %+v", r)
	}
	if r := c.app.ImportarCertificadoEscritorio(b64(escritorio.PFX), certteste.Senha); !r.OK {
		t.Fatalf("importar do escritório: %+v", r)
	}
	te, err := c.app.CertificadoDoEscritorio()
	if err != nil || te.Certificado == nil || te.Certificado.Tipo != "e-CPF" || te.Certificado.Documento != "529.982.247-25" || te.Certificado.Selo.Cor != "verde" {
		t.Fatalf("tela do escritório: %+v %v", te, err)
	}
	if r := c.app.SalvarAcessoAoGoverno(id, AcessoGovernoForm{Modo: "procuracao"}); !r.OK {
		t.Fatalf("procuração: %+v", r)
	}
	ac, _ := c.app.AcessoAoGoverno(id)
	if ac.Form.Modo != "procuracao" || ac.Form.EmitirPorProcuracao || !ac.PodeTestar || !strings.Contains(ac.Aviso, "certificado dele") {
		t.Fatalf("acesso: %+v", ac)
	}
	// Só a distribuição: emitir ainda pede o certificado do cliente.
	if d, _ := c.app.ObterCliente(id); !strings.Contains(strings.Join(d.Pendencias, " "), "falta o certificado") {
		t.Fatalf("pendências: %+v", d.Pendencias)
	}

	// Sem a procuração no governo: o teste de conexão e a busca dizem o que falta.
	c.gov.RecusarProcuracao(true)
	if r := c.app.TestarConexao(id); r.OK || !strings.Contains(strings.Join(r.Detalhes, " "), "procuração eletrônica") {
		t.Fatalf("teste sem procuração: %+v", r)
	}
	if r := c.app.BuscarNotasRecebidas(id); r.OK || !strings.Contains(r.Erro, "procuração") {
		t.Fatalf("busca sem procuração: %+v", r)
	}
	c.gov.RecusarProcuracao(false)
	if r := c.app.TestarConexao(id); !r.OK || !strings.Contains(strings.Join(r.Detalhes, " "), "Procuração aceita") {
		t.Fatalf("teste com procuração: %+v", r)
	}
	if r := c.app.BuscarNotasRecebidas(id); !r.OK {
		t.Fatalf("busca pela procuração: %+v", r)
	}
	if tela, _ := c.app.NotasRecebidas(FiltroRecebidas{ClienteID: id}); tela.Quantidade != 4 {
		t.Fatalf("notas pela procuração: %+v", tela)
	}

	// Emitir por procuração (em teste): a DPS sai assinada pelo escritório.
	if r := c.app.SalvarAcessoAoGoverno(id, AcessoGovernoForm{Modo: "procuracao", EmitirPorProcuracao: true}); !r.OK {
		t.Fatalf("emitir por procuração: %+v", r)
	}
	if d, _ := c.app.ObterCliente(id); len(d.Pendencias) != 0 || d.Certificado != nil {
		t.Fatalf("pronto pela procuração, sem certificado próprio: %+v", d)
	}
	lista, _ := c.app.ListarClientes("")
	if !strings.HasPrefix(lista[0].Certificado.Texto, "procuração") {
		t.Fatalf("selo: %+v", lista[0].Certificado)
	}
	if r := c.app.TestarConexao(id); !r.OK || !strings.Contains(strings.Join(r.Detalhes, " "), "DPS de teste assinada") {
		t.Fatalf("teste da emissão por procuração: %+v", r)
	}
	if r := c.app.SalvarNota(id, NotaLinha{DataServico: hoje(), Valor: "45,00", ServicoID: "0"}); !r.OK {
		t.Fatal(r)
	}
	if r := c.app.Emitir(id, 0); !r.OK {
		t.Fatal(r)
	}
	c.esperarEmitidas(t, id, 1)
	recebidos, _, _, _, _, _ := c.gov.Copia()
	usado, err := xmlsig.Verificar(recebidos[len(recebidos)-1])
	if err != nil || !usado.Equal(escritorio.Folha) {
		t.Fatalf("a DPS deveria sair assinada pelo escritório: %v", err)
	}

	// Com notas na fila não troca o certificado da emissão.
	c.app.PausarFila()
	if r := c.app.SalvarNota(id, NotaLinha{DataServico: hoje(), Valor: "46,00", ServicoID: "0"}); !r.OK {
		t.Fatal(r)
	}
	if r := c.app.Emitir(id, 0); !r.OK {
		t.Fatal(r)
	}
	if r := c.app.SalvarAcessoAoGoverno(id, AcessoGovernoForm{Modo: "procuracao"}); r.Erros["emitirPorProcuracao"] == "" {
		t.Fatalf("troca com nota na fila: %+v", r)
	}
}

func TestCaptadorEmSegundoPlano(t *testing.T) {
	c := novoCenarioEmissao(t, func(cfg *Config) { cfg.InicioRecebidas = 10 * time.Millisecond })
	id := c.clientePronto(t)
	// O cliente foi criado depois do destravar: acorda o captador como faz a tela ao importar.
	c.app.acordarCaptador()
	// As notas ficam gravadas um instante antes de o evento sair: espera os dois
	// (com a máquina ocupada, conferir o evento logo na primeira vez falhava à toa).
	limite := time.Now().Add(10 * time.Second)
	buscou := false
	for time.Now().Before(limite) {
		if tela, _ := c.app.NotasRecebidas(FiltroRecebidas{ClienteID: id}); tela != nil && tela.Quantidade == 4 {
			buscou = true
			c.mu.Lock()
			viu := strings.Contains(strings.Join(c.eventos, ","), EventoRecebidas)
			c.mu.Unlock()
			if viu {
				return
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	if buscou {
		t.Fatal("a tela deveria receber o evento das notas recebidas")
	}
	t.Fatal("o captador não buscou as notas sozinho")
}
