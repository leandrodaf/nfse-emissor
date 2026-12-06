package aplicacao

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/ambiente"
	"github.com/leandrodaf/nfse-emissor/internal/clientes"
	"github.com/leandrodaf/nfse-emissor/internal/das"
	"github.com/leandrodaf/nfse-emissor/internal/dps"
	"github.com/leandrodaf/nfse-emissor/internal/formato"
)

// ---------- Estimativa do DAS a partir do faturamento ----------

// DASEstimado é a estimativa do DAS do mês, com os textos já prontos para a tela.
type DASEstimado struct {
	// Titulo: "DAS estimado de novembro/2026" ou "DAS do MEI de novembro/2026".
	Titulo string `json:"titulo"`
	Mes    string `json:"mes"` // "novembro/2026"
	Regime string `json:"regime"`
	// Estimado: false quando a receita passou do limite do Simples (sem valor).
	Estimado bool   `json:"estimado"`
	Valor    string `json:"valor"` // "R$ 86,05"
	// Só ME/EPP (vazios no MEI).
	AliquotaEfetiva string   `json:"aliquotaEfetiva"` // "8,08%"
	Anexo           string   `json:"anexo"`           // "Anexo III"
	Faixa           string   `json:"faixa"`
	RBT12           string   `json:"rbt12"`
	ReceitaMes      string   `json:"receitaMes"`
	Observacoes     []string `json:"observacoes"`
	// Aviso: é estimativa; o valor oficial sai do PGDAS-D/PGMEI.
	Aviso string `json:"aviso"`
}

// EstimativaDAS estima o DAS do cliente no mês ("AAAA-MM") a partir das notas
// emitidas pelo app em produção (pela data do serviço), sem canceladas nem
// substituídas.
func (a *App) EstimativaDAS(clienteID int64, mes string) (*DASEstimado, error) {
	if err := a.pronto(); err != nil {
		return nil, err
	}
	cli, err := a.banco.BuscarCliente(a.ctx, clienteID)
	if err != nil {
		return nil, err
	}
	r, err := a.estimarDAS(a.ctx, cli, mes)
	if err != nil {
		return nil, err
	}
	return telaDAS(cli, mes, r), nil
}

// estimarDAS calcula a estimativa do mês ("AAAA-MM") para o cliente.
func (a *App) estimarDAS(ctx context.Context, cli *clientes.Cliente, mes string) (das.Resultado, error) {
	t, err := time.Parse("2006-01", strings.TrimSpace(mes))
	if err != nil {
		return das.Resultado{}, errors.New("mês inválido: use AAAA-MM")
	}
	mes = t.Format("2006-01")
	if cli.Regime != dps.MEEPP {
		return das.MEI(t.Year()), nil
	}
	// Até 12 meses anteriores + o próprio mês.
	de := t.AddDate(0, -12, 0).Format("2006-01")
	receitas, err := a.banco.ReceitaPorMes(ctx, cli.ID, de, mes)
	if err != nil {
		return das.Resultado{}, err
	}
	primeiro, err := a.banco.PrimeiroMesComReceita(ctx, cli.ID)
	if err != nil {
		return das.Resultado{}, err
	}
	// Início de atividade = mês da primeira nota de produção emitida pelo app.
	inicio := de
	if primeiro > de {
		inicio = primeiro
	}
	var anteriores []dps.Centavos
	if primeiro != "" {
		for m, _ := time.Parse("2006-01", inicio); m.Before(t); m = m.AddDate(0, 1, 0) {
			anteriores = append(anteriores, receitas[m.Format("2006-01")])
		}
	}
	r := das.Simples(das.Entrada{Anexo: cli.AnexoSimples, ReceitaMes: receitas[mes], Anteriores: anteriores})
	if primeiro == "" || primeiro > mes {
		r.Observacoes = append(r.Observacoes, "Nenhuma nota de produção emitida pelo Notefy até este mês.")
	} else if r.RBT12Proporcional {
		r.Observacoes = append(r.Observacoes, fmt.Sprintf(
			"O início de atividade considerado é %s (primeira nota de produção emitida pelo Notefy). Se a empresa já faturava antes, o RBT12 real é outro.",
			rotuloMes(primeiro)))
	}
	switch cli.Apuracao {
	case dps.ApuracaoISSForaDoSN:
		r.Observacoes = append(r.Observacoes,
			"O cliente recolhe o ISS por fora do Simples: o DAS real fica menor (a estimativa inclui a parte do ISS).")
	case dps.ApuracaoTudoForaDoSN:
		r.Observacoes = append(r.Observacoes,
			"O cliente apura os tributos federais e o ISS por fora do Simples: esta estimativa, pelas tabelas do Simples, pode não se aplicar.")
	}
	if cli.ISSRetido {
		r.Observacoes = append(r.Observacoes,
			"Notas com ISS retido pelo tomador baixam o DAS (a parte do ISS sai da guia); a estimativa não desconta.")
	}
	return r, nil
}

// telaDAS monta os textos da estimativa.
func telaDAS(cli *clientes.Cliente, mes string, r das.Resultado) *DASEstimado {
	nome := rotuloMes(strings.TrimSpace(mes))
	d := &DASEstimado{Mes: nome, Regime: nomeRegime(cli.Regime), Estimado: !r.AcimaDoTeto,
		Observacoes: append([]string{}, r.Observacoes...)}
	if r.MEI {
		d.Titulo = "DAS do MEI de " + nome
		d.Valor = formato.Reais(int64(r.Valor))
		d.Aviso = das.AvisoMEI
		return d
	}
	d.Titulo = "DAS estimado de " + nome
	d.Anexo = "Anexo " + string(r.Anexo)
	d.RBT12 = formato.Reais(int64(r.RBT12))
	d.ReceitaMes = formato.Reais(int64(r.ReceitaMes))
	if r.RBT12Proporcional {
		d.RBT12 += " (proporcional, início de atividade)"
	}
	if !r.AcimaDoTeto {
		d.Valor = formato.Reais(int64(r.Valor))
		d.AliquotaEfetiva = formato.Decimal(int64(r.AliquotaEfetiva)) + "%"
		d.Faixa = das.NomeFaixa(r.Anexo, r.Faixa)
	}
	d.Observacoes = append(d.Observacoes, "Só entram as notas emitidas pelo Notefy em produção (sem canceladas nem substituídas); notas emitidas fora do app não entram.")
	if cli.Ambiente != ambiente.Producao {
		d.Observacoes = append(d.Observacoes, "O cliente está no ambiente de testes: notas de teste não contam.")
	}
	d.Aviso = das.Aviso
	return d
}

// linhaDAS é o campo {das} do e-mail de fechamento.
func linhaDAS(r das.Resultado) string {
	switch {
	case r.MEI:
		return "DAS do MEI: " + formato.Reais(int64(r.Valor))
	case r.AcimaDoTeto:
		return "DAS: a receita dos últimos 12 meses passou do limite do Simples Nacional — não estimado, confira no PGDAS-D"
	}
	return fmt.Sprintf("DAS estimado: %s (alíquota efetiva %s%%) — estimativa, confira no PGDAS-D",
		formato.Reais(int64(r.Valor)), formato.Decimal(int64(r.AliquotaEfetiva)))
}
