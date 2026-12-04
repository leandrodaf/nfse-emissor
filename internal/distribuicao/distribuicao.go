// Package distribuicao traz do Ambiente de Dados Nacional (ADN) as NFS-e e os
// eventos em que o cliente aparece como emitente (prestador), tomador ou
// intermediário: as "notas recebidas".
//
// O ADN não avisa nada (não há push): cada ator pergunta por NSU (número
// sequencial único da distribuição dele). GET /DFe/{UltimoNSU} devolve até 50
// documentos depois do último NSU já recebido; repete-se até não vir mais
// nada e guarda-se o último NSU para a próxima vez (Manual dos Contribuintes,
// APIs do ADN, v1.1 de 03/11/2026).
//
// Arquitetura (portas e adaptadores), como o pacote acesso:
//
//	porta Fonte        → quem busca os documentos. Adaptadores: o cliente
//	                     HTTP do ADN (internal/sefin) e o governo falso
//	                     (internal/simulador).
//	porta Repositorio  → onde ficam os documentos e o último NSU. Adaptador:
//	                     SQLite (internal/store).
//
// O Captador junta as duas: roda em segundo plano, nunca segura a fila de
// emissão, espera a internet e o governo voltarem e guarda cada documento
// uma vez só (pelo NSU e pela chave de acesso).
package distribuicao

import (
	"context"
	"errors"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/ambiente"
)

// TipoDocumento distribuído pelo ADN.
type TipoDocumento string

const (
	// DocNFSe: NFS-e autorizada.
	DocNFSe TipoDocumento = "nfse"
	// DocEvento: evento de uma NFS-e (cancelamento, substituição, manifestação…).
	DocEvento TipoDocumento = "evento"
)

// Documento como veio do ADN (o XML já descompactado).
type Documento struct {
	NSU         int64
	ChaveAcesso string
	Tipo        TipoDocumento
	// TipoEvento: só para eventos (ex.: "101101", cancelamento).
	TipoEvento string
	XML        []byte
	GeradoEm   time.Time
}

// Lote é uma página da distribuição (até 50 documentos).
type Lote struct {
	Documentos []Documento
}

// MaiorNSU do lote (0 se vazio).
func (l Lote) MaiorNSU() int64 {
	var m int64
	for _, d := range l.Documentos {
		m = max(m, d.NSU)
	}
	return m
}

// Fonte é a porta da distribuição de DF-e de um ator (o cliente).
type Fonte interface {
	// Buscar devolve os próximos documentos depois de ultimoNSU. Sem
	// documentos novos: lote vazio e erro nil.
	Buscar(ctx context.Context, ultimoNSU int64) (Lote, error)
	// Consultar devolve o documento de um NSU (ErrNaoEncontrado se não há).
	Consultar(ctx context.Context, nsu int64) (*Documento, error)
}

// Erros da distribuição, em português para a tela.
var (
	// ErrSemProcuracao: o ADN recusou porque o cliente não deu procuração ao
	// titular do certificado usado (E2245).
	ErrSemProcuracao = errors.New("o cliente ainda não deu procuração eletrônica ao escritório (serviço \"NFS-e\" no e-CAC da Receita Federal)")
	// ErrNaoEncontrado: não há documento com o NSU pedido (E2230).
	ErrNaoEncontrado = errors.New("nenhum documento com este NSU")
)

// Estado da captura de um cliente num ambiente.
type Estado struct {
	UltimoNSU       int64
	UltimaTentativa time.Time
	UltimoSucesso   time.Time
	// Erro da última tentativa ("" = deu certo).
	Erro string
}

// Repositorio é a porta onde ficam os documentos recebidos.
type Repositorio interface {
	// Estado da captura (zero se nunca capturou).
	EstadoCaptura(ctx context.Context, clienteID int64, amb ambiente.Ambiente) (Estado, error)
	// GuardarLote grava os documentos (os que já existem são ignorados) e
	// avança o último NSU, tudo na mesma transação. Devolve quantos eram novos.
	GuardarLote(ctx context.Context, clienteID int64, amb ambiente.Ambiente, docs []Recebido, ultimoNSU int64) (int, error)
	// RegistrarCaptura anota quando tentou e o erro ("" = sucesso).
	RegistrarCaptura(ctx context.Context, clienteID int64, amb ambiente.Ambiente, quando time.Time, erro string) error
}
