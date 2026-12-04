package documentos

import (
	"bytes"
	"encoding/csv"
	"strconv"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/dps"
	"github.com/leandrodaf/nfse-emissor/internal/formato"
)

// LinhaRecebida é uma nota recebida (distribuição do ADN) na planilha do mês.
type LinhaRecebida struct {
	Competencia      time.Time
	EmitidaEm        time.Time
	Numero           string
	ChaveAcesso      string
	Papel            string // Prestador | Tomador | Intermediário
	PrestadorNome    string
	PrestadorDoc     string
	TomadorNome      string
	TomadorDoc       string
	Descricao        string
	Valor            dps.Centavos
	Situacao         string // Válida | Cancelada | Substituída
	IntermediarioDoc string
	ForaDoNotefy     bool
	SomaNoTotal      bool // canceladas e substituídas ficam fora do total
	NSU              int64
}

// PlanilhaRecebidasCSV gera o CSV (ponto e vírgula, com BOM para o Excel
// abrir com acentos) das notas recebidas, com o total das válidas no fim.
func PlanilhaRecebidasCSV(linhas []LinhaRecebida) []byte {
	var b bytes.Buffer
	b.WriteString("\ufeff")
	w := csv.NewWriter(&b)
	w.Comma = ';'
	_ = w.Write([]string{"competencia", "emitida_em", "numero", "chave_acesso", "papel_do_cliente", "prestador",
		"prestador_doc", "tomador", "tomador_doc", "intermediario_doc", "descricao", "valor", "situacao",
		"emitida_fora_do_notefy", "nsu"})
	var total int64
	for _, l := range linhas {
		comp, emitida := "", ""
		if !l.Competencia.IsZero() {
			comp = l.Competencia.Format("02/01/2006")
		}
		if !l.EmitidaEm.IsZero() {
			emitida = l.EmitidaEm.In(dps.FusoBrasilia).Format("02/01/2006 15:04")
		}
		fora := ""
		if l.ForaDoNotefy {
			fora = "sim"
		}
		_ = w.Write([]string{comp, emitida, l.Numero, l.ChaveAcesso, l.Papel, l.PrestadorNome, l.PrestadorDoc,
			l.TomadorNome, l.TomadorDoc, l.IntermediarioDoc, l.Descricao, formato.Decimal(int64(l.Valor)), l.Situacao,
			fora, formatoNSU(l.NSU)})
		if l.SomaNoTotal {
			total += int64(l.Valor)
		}
	}
	_ = w.Write([]string{})
	_ = w.Write([]string{"total das válidas", "", "", "", "", "", "", "", "", "", "", formato.Decimal(total), "", "", ""})
	w.Flush()
	return b.Bytes()
}

func formatoNSU(n int64) string {
	if n == 0 {
		return ""
	}
	return strconv.FormatInt(n, 10)
}
