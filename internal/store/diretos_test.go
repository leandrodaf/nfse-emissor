package store

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/ambiente"
	"github.com/leandrodaf/nfse-emissor/internal/clientes"
	"github.com/leandrodaf/nfse-emissor/internal/dps"
	"github.com/leandrodaf/nfse-emissor/internal/nfselida"
)

// Nota trazida do governo: grava DPS + nota numa transação; a mesma DPS de novo não duplica.
func TestImportarNotaDoGoverno(t *testing.T) {
	s, cli := comCliente(t)
	ctx := context.Background()
	c, _ := s.BuscarCliente(ctx, cli)
	l := &nfselida.Lida{DPSID: dps.ID(c.Municipio, c.CNPJ, 1, 7), TipoAmbiente: 2, CNPJ: c.CNPJ, Municipio: c.Municipio,
		Serie: 1, Numero: 7, DataServico: time.Date(2026, 11, 3, 0, 0, 0, 0, dps.FusoBrasilia), Valor: 8500,
		TomadorNome: "Maria", DPSXML: []byte("<DPS/>"), ProcessadaEm: time.Now()}
	chave := "35138012211222333000181000000000000726110000000017"
	ok, err := s.ImportarNotaDoGoverno(ctx, cli, l, chave, []byte("<NFSe/>"))
	if err != nil || !ok {
		t.Fatalf("importar: %v %v", ok, err)
	}
	if ok, err := s.ImportarNotaDoGoverno(ctx, cli, l, chave, []byte("<NFSe/>")); err != nil || ok {
		t.Fatalf("de novo não duplica: %v %v", ok, err)
	}
	reg, err := s.Buscar(ctx, l.DPSID)
	if err != nil || reg.Estado != Emitida || reg.ChaveAcesso != chave {
		t.Fatalf("DPS: %+v %v", reg, err)
	}
	teste, producao, _ := s.NotasPorAmbiente(ctx, cli)
	if teste != 1 || producao != 0 {
		t.Fatalf("por ambiente: %d %d", teste, producao)
	}
	nfse, _, err := s.NFSeDaNota(ctx, mustNotaDaDPS(t, s, l.DPSID))
	if err != nil || string(nfse) != "<NFSe/>" {
		t.Fatalf("NFS-e guardada: %q %v", nfse, err)
	}
}

func mustNotaDaDPS(t *testing.T, s *Store, dpsID string) int64 {
	t.Helper()
	var id int64
	if err := s.db.QueryRow(`SELECT id FROM notas WHERE dps_id = ?`, dpsID).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestProfissionaisCRUD(t *testing.T) {
	s, cli := comCliente(t)
	ctx := context.Background()
	p := &clientes.Profissional{ClienteID: cli, Nome: "Bia", CNPJ: "45997418000153", Cota: 6000}
	if err := s.SalvarProfissional(ctx, p); err != nil || p.ID == 0 {
		t.Fatalf("incluir: %v", err)
	}
	if err := s.SalvarProfissional(ctx, &clientes.Profissional{ClienteID: cli, Nome: "Outra", CNPJ: "45997418000153", Cota: 5000}); !errors.Is(err, ErrProfissionalDuplicado) {
		t.Fatalf("duplicado: %v", err)
	}
	p.Cota = 5500
	if err := s.SalvarProfissional(ctx, p); err != nil {
		t.Fatal(err)
	}
	l, _ := s.Profissionais(ctx, cli)
	if len(l) != 1 || l[0].Cota != 5500 {
		t.Fatalf("lista: %+v", l)
	}
	if err := s.RemoverProfissional(ctx, cli, p.ID); err != nil {
		t.Fatal(err)
	}
	if l, _ := s.Profissionais(ctx, cli); len(l) != 0 {
		t.Fatal("removido")
	}
}

func TestRejeicoesContadas(t *testing.T) {
	s, _ := comCliente(t)
	ctx := context.Background()
	_ = s.RegistrarRejeicao(ctx, "E0206", "CPF inválido", "DPS1")
	_ = s.RegistrarRejeicao(ctx, "E0206", "CPF do tomador inválido", "DPS2")
	_ = s.RegistrarRejeicao(ctx, "E9999", "nova", "DPS3")
	l, err := s.Rejeicoes(ctx)
	if err != nil || len(l) != 2 {
		t.Fatalf("rejeições: %+v %v", l, err)
	}
	for _, r := range l {
		if r.Codigo == "E0206" && (r.Vezes != 2 || r.Descricao != "CPF do tomador inválido" || r.UltimaDPS != "DPS2") {
			t.Fatalf("E0206: %+v", r)
		}
	}
}

func TestAmbienteEConfiguracao(t *testing.T) {
	s, cli := comCliente(t)
	ctx := context.Background()
	if err := s.DefinirAmbiente(ctx, cli, ambiente.Producao); err != nil {
		t.Fatal(err)
	}
	if c, _ := s.BuscarCliente(ctx, cli); c.Ambiente != ambiente.Producao {
		t.Fatalf("ambiente: %v", c.Ambiente)
	}
	if v, err := s.Configuracao(ctx, "chave.que.nao.existe"); err != nil || v != "" {
		t.Fatalf("configuração ausente: %q %v", v, err)
	}
	_ = s.DefinirConfiguracao(ctx, "x", "1")
	_ = s.DefinirConfiguracao(ctx, "x", "2")
	if v, _ := s.Configuracao(ctx, "x"); v != "2" {
		t.Fatalf("configuração: %q", v)
	}
	if n, err := s.NotasEmAndamento(ctx, cli); err != nil || n != 0 {
		t.Fatalf("em andamento: %d %v", n, err)
	}
}
