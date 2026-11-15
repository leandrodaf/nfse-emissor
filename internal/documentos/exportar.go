package documentos

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"fmt"
	"slices"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/dps"
	"github.com/leandrodaf/nfse-emissor/internal/formato"
)

// LinhaPlanilha é uma nota na planilha do mês.
type LinhaPlanilha struct {
	Cliente     string
	CNPJ        string
	DataServico time.Time
	EmitidaEm   time.Time
	NumeroDPS   int64
	ChaveAcesso string
	TomadorNome string
	TomadorDoc  string
	Descricao   string
	Valor       dps.Centavos
	Situacao    string // Emitida | Cancelada
}

// PlanilhaCSV gera o CSV (ponto e vírgula, com BOM para o Excel abrir com
// acentos) das notas do mês, com o total no fim.
func PlanilhaCSV(linhas []LinhaPlanilha) []byte {
	var b bytes.Buffer
	b.WriteString("\ufeff")
	w := csv.NewWriter(&b)
	w.Comma = ';'
	_ = w.Write([]string{"cliente", "cnpj", "data_servico", "emitida_em", "numero_dps", "chave_acesso",
		"tomador", "tomador_doc", "descricao", "valor", "situacao"})
	var total, cancelado int64
	for _, l := range linhas {
		emitida := ""
		if !l.EmitidaEm.IsZero() {
			emitida = l.EmitidaEm.In(dps.FusoBrasilia).Format("02/01/2006 15:04")
		}
		_ = w.Write([]string{l.Cliente, formato.CNPJ(l.CNPJ), l.DataServico.Format("02/01/2006"), emitida,
			fmt.Sprint(l.NumeroDPS), l.ChaveAcesso, l.TomadorNome, l.TomadorDoc, l.Descricao,
			formato.Decimal(int64(l.Valor)), l.Situacao})
		if l.Situacao == "Cancelada" {
			cancelado += int64(l.Valor)
		} else {
			total += int64(l.Valor)
		}
	}
	_ = w.Write([]string{})
	_ = w.Write([]string{"total emitido (sem canceladas)", "", "", "", "", "", "", "", "", formato.Decimal(total), ""})
	_ = w.Write([]string{"total cancelado", "", "", "", "", "", "", "", "", formato.Decimal(cancelado), ""})
	w.Flush()
	return b.Bytes()
}

// ZIP junta arquivos (nome → conteúdo) num .zip, em ordem de nome.
func ZIP(arquivos map[string][]byte) ([]byte, error) {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	nomes := make([]string, 0, len(arquivos))
	for nome := range arquivos {
		nomes = append(nomes, nome)
	}
	slices.Sort(nomes)
	for _, nome := range nomes {
		f, err := z.Create(nome)
		if err != nil {
			return nil, err
		}
		if _, err := f.Write(arquivos[nome]); err != nil {
			return nil, err
		}
	}
	if err := z.Close(); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}
