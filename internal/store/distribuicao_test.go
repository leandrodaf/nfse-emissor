package store

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/ambiente"
	"github.com/leandrodaf/nfse-emissor/internal/clientes"
	"github.com/leandrodaf/nfse-emissor/internal/distribuicao"
	"github.com/leandrodaf/nfse-emissor/internal/dps"
)

func recebida(nsu int64, chave string, papel distribuicao.Papel, valor dps.Centavos, comp string) distribuicao.Recebido {
	c, _ := time.ParseInLocation("2006-01-02", comp, dps.FusoBrasilia)
	return distribuicao.Recebido{
		Documento: distribuicao.Documento{NSU: nsu, ChaveAcesso: chave, Tipo: distribuicao.DocNFSe, XML: []byte("<NFSe>" + chave + "</NFSe>")},
		Papel:     papel, Situacao: distribuicao.Valida,
		Resumo: &distribuicao.Resumo{ChaveAcesso: chave, Numero: "1", Valor: valor, Competencia: c,
			Prestador: distribuicao.Pessoa{Documento: "45544321000101", Nome: "Fornecedor"},
			Tomador:   distribuicao.Pessoa{Documento: "11222333000181", Nome: "Salão da Ana"}},
	}
}

func TestNotasRecebidasIdempotentesESituacao(t *testing.T) {
	s := abrir(t, filepath.Join(t.TempDir(), "nfse.db"))
	ctx := context.Background()
	c := clienteMEI()
	if err := s.SalvarCliente(ctx, c); err != nil {
		t.Fatal(err)
	}
	amb := ambiente.ProducaoRestrita
	lote := []distribuicao.Recebido{
		recebida(3, "CH-A", distribuicao.Tomador, 350_00, "2026-12-01"),
		recebida(5, "CH-B", distribuicao.Tomador, 99_90, "2026-11-20"),
		recebida(6, "CH-C", distribuicao.Prestador, 120_00, "2026-12-02"),
	}
	n, err := s.GuardarLote(ctx, c.ID, amb, lote, 6)
	if err != nil || n != 3 {
		t.Fatalf("primeiro lote: %d %v", n, err)
	}
	// O mesmo lote de novo (resposta repetida): nada duplica; a mesma chave em outro NSU também não.
	repetida := recebida(9, "CH-A", distribuicao.Tomador, 350_00, "2026-12-01")
	if n, err := s.GuardarLote(ctx, c.ID, amb, append(lote, repetida), 9); err != nil || n != 0 {
		t.Fatalf("repetido: %d %v", n, err)
	}
	// Cancelamento de CH-B chega depois.
	ev := distribuicao.Recebido{Documento: distribuicao.Documento{NSU: 10, ChaveAcesso: "CH-B", Tipo: distribuicao.DocEvento,
		TipoEvento: "101101", XML: []byte("<evento/>")}, NotaDoEvento: "CH-B", Situacao: distribuicao.Cancelada}
	if n, err := s.GuardarLote(ctx, c.ID, amb, []distribuicao.Recebido{ev}, 10); err != nil || n != 1 {
		t.Fatalf("evento: %d %v", n, err)
	}
	est, err := s.EstadoCaptura(ctx, c.ID, amb)
	if err != nil || est.UltimoNSU != 10 {
		t.Fatalf("estado: %+v %v", est, err)
	}
	// NSU nunca anda para trás.
	if _, err := s.GuardarLote(ctx, c.ID, amb, nil, 4); err != nil {
		t.Fatal(err)
	}
	if est, _ := s.EstadoCaptura(ctx, c.ID, amb); est.UltimoNSU != 10 {
		t.Fatalf("NSU voltou: %d", est.UltimoNSU)
	}

	todas, err := s.ListarRecebidas(ctx, FiltroRecebidas{ClienteID: c.ID, Ambiente: amb})
	if err != nil || len(todas) != 3 {
		t.Fatalf("lista: %+v %v", todas, err)
	}
	porChave := map[string]NotaRecebida{}
	for _, n := range todas {
		porChave[n.ChaveAcesso] = n
	}
	if porChave["CH-B"].Situacao != distribuicao.Cancelada || porChave["CH-A"].Situacao != distribuicao.Valida {
		t.Fatalf("situações: %+v", porChave)
	}
	// O cliente como prestador, sem a nota no histórico do app: emitida fora do Notefy.
	if !porChave["CH-C"].ForaDoNotefy || porChave["CH-A"].ForaDoNotefy {
		t.Fatalf("fora do Notefy: %+v", porChave)
	}
	dez, _ := s.ListarRecebidas(ctx, FiltroRecebidas{ClienteID: c.ID, Ambiente: amb, Mes: "2026-12", Papel: "tomador"})
	if len(dez) != 1 || dez[0].ChaveAcesso != "CH-A" {
		t.Fatalf("filtro de mês e papel: %+v", dez)
	}
	if meses, _ := s.MesesRecebidas(ctx, c.ID, amb); len(meses) != 2 || meses[0] != "2026-12" {
		t.Fatalf("meses: %v", meses)
	}
	nota, xml, eventos, err := s.XMLRecebida(ctx, c.ID, porChave["CH-B"].ID)
	if err != nil || string(xml) != "<NFSe>CH-B</NFSe>" || len(eventos) != 1 || nota.Situacao != distribuicao.Cancelada {
		t.Fatalf("XML: %s %v %v", xml, eventos, err)
	}
	if _, _, _, err := s.XMLRecebida(ctx, c.ID+1, porChave["CH-B"].ID); !errors.Is(err, ErrRecebidaNaoEncontrada) {
		t.Fatalf("de outro cliente: %v", err)
	}
	// O XML do governo não pode ser trocado.
	if _, err := s.db.ExecContext(ctx, `UPDATE notas_recebidas SET xml = 'x' WHERE nsu = 3`); err == nil {
		t.Fatal("o XML recebido não pode mudar")
	}
	// Tentativas: o sucesso guarda a hora; o erro não apaga o último sucesso.
	agora := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	_ = s.RegistrarCaptura(ctx, c.ID, amb, agora, "")
	_ = s.RegistrarCaptura(ctx, c.ID, amb, agora.Add(time.Hour), "sem procuração")
	est, _ = s.EstadoCaptura(ctx, c.ID, amb)
	if !est.UltimoSucesso.Equal(agora) || est.Erro != "sem procuração" || est.UltimoNSU != 10 {
		t.Fatalf("tentativas: %+v", est)
	}
}

func TestAcessoGovernoECertificadoDoEscritorio(t *testing.T) {
	s := abrir(t, filepath.Join(t.TempDir(), "nfse.db"))
	ctx := context.Background()
	c := clienteMEI()
	if err := s.SalvarCliente(ctx, c); err != nil {
		t.Fatal(err)
	}
	if a, err := s.AcessoGoverno(ctx, c.ID); err != nil || a.Modo != clientes.AcessoProprio || a.ProcuracaoNaDistribuicao() {
		t.Fatalf("padrão: %+v %v", a, err)
	}
	if err := s.SalvarAcessoGoverno(ctx, c.ID, clientes.AcessoGoverno{Modo: clientes.AcessoProprio, EmitirPorProcuracao: true}); err != nil {
		t.Fatal(err)
	}
	if a, _ := s.AcessoGoverno(ctx, c.ID); a.EmitirPorProcuracao {
		t.Fatal("emitir por procuração só vale com a procuração escolhida")
	}
	if err := s.SalvarAcessoGoverno(ctx, c.ID, clientes.AcessoGoverno{Modo: "outro"}); err == nil {
		t.Fatal("modo inválido")
	}
	if err := s.SalvarAcessoGoverno(ctx, c.ID, clientes.AcessoGoverno{Modo: clientes.AcessoProcuracao, EmitirPorProcuracao: true}); err != nil {
		t.Fatal(err)
	}
	if a, _ := s.AcessoGoverno(ctx, c.ID); !a.ProcuracaoNaEmissao() {
		t.Fatalf("procuração na emissão: %+v", a)
	}
	if n, _ := s.ClientesPorProcuracao(ctx); n != 1 {
		t.Fatalf("clientes por procuração: %d", n)
	}

	if _, err := s.BuscarCertificadoEscritorio(ctx); !errors.Is(err, ErrSemCertificado) {
		t.Fatal(err)
	}
	ate := time.Date(2027, 6, 1, 0, 0, 0, 0, time.UTC)
	g := CertificadoEscritorio{Certificado: clientes.Certificado{Titular: "MARIA:52998224725", Emissor: "AC", CNPJ: "52998224725",
		ValidoDe: ate.AddDate(-1, 0, 0), ValidoAte: ate}, PFXCifrado: []byte{1}, SenhaCifrada: []byte{2}}
	if err := s.SalvarCertificadoEscritorio(ctx, g); err != nil {
		t.Fatal(err)
	}
	g.Titular = "MARIA RENOVADO"
	if err := s.SalvarCertificadoEscritorio(ctx, g); err != nil {
		t.Fatal(err)
	}
	lido, err := s.BuscarCertificadoEscritorio(ctx)
	if err != nil || lido.Titular != "MARIA RENOVADO" || !lido.ValidoAte.Equal(ate) || !lido.Procuracao || lido.CNPJ != "52998224725" {
		t.Fatalf("certificado do escritório: %+v %v", lido, err)
	}
	if err := s.RemoverCertificadoEscritorio(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := s.BuscarCertificadoEscritorio(ctx); !errors.Is(err, ErrSemCertificado) {
		t.Fatal("removido")
	}
}
