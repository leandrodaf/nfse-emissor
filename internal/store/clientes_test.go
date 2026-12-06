package store

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/clientes"
	"github.com/leandrodaf/nfse-emissor/internal/das"
	"github.com/leandrodaf/nfse-emissor/internal/dps"
)

func clienteMEI() *clientes.Cliente {
	c := &clientes.Cliente{CNPJ: "11222333000181", RazaoSocial: "Salão da Ana", Regime: dps.MEI}
	if erros := c.Normalizar(); erros != nil {
		panic(erros)
	}
	return c
}

func TestClienteCrudECNPJUnico(t *testing.T) {
	s := abrir(t, filepath.Join(t.TempDir(), "nfse.db"))
	ctx := context.Background()
	c := clienteMEI()
	if err := s.SalvarCliente(ctx, c); err != nil || c.ID == 0 {
		t.Fatalf("criar: id=%d %v", c.ID, err)
	}
	c.Email = "ana@example.com"
	if err := s.SalvarCliente(ctx, c); err != nil {
		t.Fatal(err)
	}
	lido, err := s.BuscarCliente(ctx, c.ID)
	if err != nil || lido.Email != "ana@example.com" || lido.Regime != dps.MEI {
		t.Fatalf("buscar: %+v %v", lido, err)
	}
	if err := s.SalvarCliente(ctx, clienteMEI()); !errors.Is(err, ErrCNPJDuplicado) {
		t.Fatalf("CNPJ repetido: %v", err)
	}
	if _, err := s.BuscarCliente(ctx, 999); !errors.Is(err, ErrClienteNaoEncontrado) {
		t.Fatalf("inexistente: %v", err)
	}
}

func TestClienteMEEPPGuardaPercentual(t *testing.T) {
	s := abrir(t, filepath.Join(t.TempDir(), "nfse.db"))
	ctx := context.Background()
	p := dps.Percentual(600)
	c := &clientes.Cliente{CNPJ: "12ABC34501DE35", RazaoSocial: "Studio B LTDA", Regime: dps.MEEPP,
		Apuracao: dps.ApuracaoTudoPeloSN, PercentualTributosSN: &p}
	if erros := c.Normalizar(); erros != nil {
		t.Fatal(erros)
	}
	if err := s.SalvarCliente(ctx, c); err != nil {
		t.Fatal(err)
	}
	lido, _ := s.BuscarCliente(ctx, c.ID)
	if lido.PercentualTributosSN == nil || *lido.PercentualTributosSN != 600 || lido.Apuracao != dps.ApuracaoTudoPeloSN {
		t.Fatalf("ME/EPP: %+v", lido)
	}
	// O banco recusa MEI com % do Simples, mesmo se o código errar.
	if _, err := s.db.ExecContext(ctx, `UPDATE clientes SET regime = 2 WHERE id = ?`, c.ID); err == nil {
		t.Fatal("MEI com apuração/percentual deveria ser recusado pelo banco")
	}
}

func TestCNPJNaoMudaDepoisDeNotas(t *testing.T) {
	s := abrir(t, filepath.Join(t.TempDir(), "nfse.db"))
	ctx := context.Background()
	c := clienteMEI()
	_ = s.SalvarCliente(ctx, c)
	if _, err := s.Reservar(ctx, reserva, montadorOK); err != nil {
		t.Fatal(err)
	}
	c.CNPJ = "12ABC34501DE35"
	if err := s.SalvarCliente(ctx, c); !errors.Is(err, ErrCNPJComNotas) {
		t.Fatalf("esperava ErrCNPJComNotas, veio %v", err)
	}
}

func TestServicosEPadraoUnico(t *testing.T) {
	s := abrir(t, filepath.Join(t.TempDir(), "nfse.db"))
	ctx := context.Background()
	c := clienteMEI()
	_ = s.SalvarCliente(ctx, c)
	v := dps.Centavos(8500)
	corte := &clientes.Servico{ClienteID: c.ID, Apelido: "Corte", CodigoTributacaoNacional: "060101",
		Descricao: "Corte de cabelo", ValorPadrao: &v, Padrao: true}
	escova := &clientes.Servico{ClienteID: c.ID, Apelido: "Escova", CodigoTributacaoNacional: "060101",
		Descricao: "Escova", Padrao: true}
	if err := s.SalvarServico(ctx, corte); err != nil {
		t.Fatal(err)
	}
	if err := s.SalvarServico(ctx, escova); err != nil {
		t.Fatal(err)
	}
	lista, _ := s.ListarServicos(ctx, c.ID)
	if len(lista) != 2 || !lista[0].Padrao || lista[0].Apelido != "Escova" || lista[1].Padrao {
		t.Fatalf("só o último marcado fica padrão: %+v", lista)
	}
	if lista[1].ValorPadrao == nil || *lista[1].ValorPadrao != 8500 {
		t.Fatalf("valor padrão: %+v", lista[1])
	}
	dup := &clientes.Servico{ClienteID: c.ID, Apelido: "corte", CodigoTributacaoNacional: "060101", Descricao: "x"}
	if err := s.SalvarServico(ctx, dup); !errors.Is(err, ErrApelidoDuplicado) {
		t.Fatalf("apelido repetido (sem diferenciar maiúsculas): %v", err)
	}
	// IBS/CBS vai e volta do banco.
	escova.CIndOp, escova.CST, escova.CClassTrib, escova.CodigoNBS = "030101", "000", "000001", "126021000"
	if err := s.SalvarServico(ctx, escova); err != nil {
		t.Fatal(err)
	}
	if lista, _ := s.ListarServicos(ctx, c.ID); lista[0].CIndOp != "030101" || lista[0].CST != "000" ||
		lista[0].CClassTrib != "000001" || lista[1].TemIBSCBS() {
		t.Fatalf("IBS/CBS no banco: %+v", lista)
	}
	if err := s.RemoverServico(ctx, c.ID, corte.ID); err != nil {
		t.Fatal(err)
	}
	if lista, _ := s.ListarServicos(ctx, c.ID); len(lista) != 1 {
		t.Fatalf("remoção: %+v", lista)
	}
}

func TestCertificadoGuardadoETrocado(t *testing.T) {
	s := abrir(t, filepath.Join(t.TempDir(), "nfse.db"))
	ctx := context.Background()
	c := clienteMEI()
	_ = s.SalvarCliente(ctx, c)
	if _, err := s.BuscarCertificado(ctx, c.ID); !errors.Is(err, ErrSemCertificado) {
		t.Fatalf("sem certificado: %v", err)
	}
	ate := time.Date(2027, 5, 1, 12, 0, 0, 0, time.UTC)
	g := CertificadoGuardado{
		Certificado: clientes.Certificado{Titular: "SALAO DA ANA", Emissor: "AC X", CNPJ: c.CNPJ,
			ValidoDe: ate.AddDate(-1, 0, 0), ValidoAte: ate},
		PFXCifrado: []byte{1, 2, 3}, SenhaCifrada: []byte{4, 5},
	}
	if err := s.SalvarCertificado(ctx, c.ID, g); err != nil {
		t.Fatal(err)
	}
	g.Titular = "RENOVADO"
	g.ValidoAte = ate.AddDate(1, 0, 0)
	if err := s.SalvarCertificado(ctx, c.ID, g); err != nil {
		t.Fatal(err)
	}
	lido, err := s.BuscarCertificado(ctx, c.ID)
	if err != nil || lido.Titular != "RENOVADO" || !lido.ValidoAte.Equal(ate.AddDate(1, 0, 0)) || string(lido.PFXCifrado) != "\x01\x02\x03" {
		t.Fatalf("certificado: %+v %v", lido, err)
	}
}

func TestAjustarProximoNumeroSoAvanca(t *testing.T) {
	s := abrir(t, filepath.Join(t.TempDir(), "nfse.db"))
	ctx := context.Background()
	if n, _ := s.ProximoNumero(ctx, cnpj, municipio, 1); n != 1 {
		t.Fatalf("série nova começa em 1, veio %d", n)
	}
	// Cliente vindo de outro emissor: continua do 501.
	if err := s.AjustarProximoNumero(ctx, cnpj, municipio, 1, 501); err != nil {
		t.Fatal(err)
	}
	r, err := s.Reservar(ctx, reserva, func(n int64) (string, []byte, error) { return idPara(1, n), []byte("<x/>"), nil })
	if err != nil || r.Numero != 501 {
		t.Fatalf("reserva depois do ajuste: %+v %v", r, err)
	}
	if err := s.AjustarProximoNumero(ctx, cnpj, municipio, 1, 501); !errors.Is(err, ErrNumeroJaUsado) {
		t.Fatalf("voltar para número usado: %v", err)
	}
	if err := s.AjustarProximoNumero(ctx, cnpj, municipio, 1, 900); err != nil {
		t.Fatal(err)
	}
	if n, _ := s.ProximoNumero(ctx, cnpj, municipio, 1); n != 900 {
		t.Fatalf("próximo = %d", n)
	}
}

// O anexo do Simples é gravado e lido (padrão III; o banco recusa outro valor).
func TestClienteGuardaAnexoSimples(t *testing.T) {
	s := abrir(t, filepath.Join(t.TempDir(), "nfse.db"))
	ctx := context.Background()
	c := &clientes.Cliente{CNPJ: "12ABC34501DE35", RazaoSocial: "Studio B LTDA", Regime: dps.MEEPP, Apuracao: dps.ApuracaoTudoPeloSN}
	if erros := c.Normalizar(); erros != nil {
		t.Fatal(erros)
	}
	if err := s.SalvarCliente(ctx, c); err != nil {
		t.Fatal(err)
	}
	if lido, _ := s.BuscarCliente(ctx, c.ID); lido.AnexoSimples != das.AnexoIII {
		t.Fatalf("padrão: %q", lido.AnexoSimples)
	}
	c.AnexoSimples = das.AnexoV
	if err := s.SalvarCliente(ctx, c); err != nil {
		t.Fatal(err)
	}
	if l, _ := s.ListarClientes(ctx); len(l) != 1 || l[0].AnexoSimples != das.AnexoV {
		t.Fatalf("lista: %+v", l)
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE clientes SET anexo_simples = 'IV' WHERE id = ?`, c.ID); err == nil {
		t.Fatal("o banco aceitou um anexo inválido")
	}
}
