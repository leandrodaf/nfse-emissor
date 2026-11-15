package aplicacao

import (
	"slices"
	"strings"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/clientes"
	"github.com/leandrodaf/nfse-emissor/internal/formato"
	"github.com/leandrodaf/nfse-emissor/internal/notas"
	"github.com/leandrodaf/nfse-emissor/internal/store"
)

// CabecalhoCliente alimenta a barra do cliente (caminho e abas com contadores).
type CabecalhoCliente struct {
	ID          int64  `json:"id"`
	RazaoSocial string `json:"razaoSocial"`
	CNPJ        string `json:"cnpj"`
	Pronto      bool   `json:"pronto"`
	Rascunhos   int    `json:"rascunhos"`
	NaFila      int    `json:"naFila"`
	Atencao     int    `json:"atencao"`
}

// Cabecalho do cliente para a navegação.
func (a *App) Cabecalho(clienteID int64) (*CabecalhoCliente, error) {
	if err := a.pronto(); err != nil {
		return nil, err
	}
	cli, servicos, certInfo, err := a.dadosCliente(a.ctx, clienteID)
	if err != nil {
		return nil, err
	}
	lista, err := a.banco.ListarNotas(a.ctx, store.FiltroNotas{ClienteID: clienteID,
		Estados: []notas.Estado{notas.Rascunho, notas.NaFila, notas.Atencao}})
	if err != nil {
		return nil, err
	}
	c := &CabecalhoCliente{ID: cli.ID, RazaoSocial: cli.RazaoSocial, CNPJ: formato.CNPJ(cli.CNPJ),
		Pronto: len(clientes.Pendencias(*cli, servicos, certInfo, a.cfg.Agora())) == 0}
	for _, n := range lista {
		switch n.Estado {
		case notas.Rascunho:
			c.Rascunhos++
		case notas.NaFila:
			c.NaFila++
		case notas.Atencao:
			c.Atencao++
		}
	}
	return c, nil
}

// EnvioCliente é uma linha da página Envios (todos os clientes).
type EnvioCliente struct {
	ClienteID   int64  `json:"clienteId"`
	RazaoSocial string `json:"razaoSocial"`
	CNPJ        string `json:"cnpj"`
	NaFila      int    `json:"naFila"`
	Atencao     int    `json:"atencao"`
	Emitidas    int    `json:"emitidas"`
	Rejeitadas  int    `json:"rejeitadas"`
	// Cor da linha: vermelho (atenção/rejeitada), amarelo (na fila), verde.
	Cor    string `json:"cor"`
	Resumo string `json:"resumo"`
}

// Envios resume, por cliente, o que está na fila, precisa de atenção ou foi
// enviado nas últimas 24 horas. Os que pedem ação vêm primeiro.
func (a *App) Envios() ([]EnvioCliente, error) {
	if err := a.pronto(); err != nil {
		return nil, err
	}
	desde := a.cfg.Agora().Add(-24 * time.Hour)
	recentes, err := a.banco.ListarNotas(a.ctx, store.FiltroNotas{EnfileiradasDesde: desde})
	if err != nil {
		return nil, err
	}
	pendentes, err := a.banco.ListarNotas(a.ctx, store.FiltroNotas{Estados: []notas.Estado{notas.NaFila, notas.Atencao}})
	if err != nil {
		return nil, err
	}
	porCliente := map[int64]*EnvioCliente{}
	vistas := map[int64]bool{}
	for _, n := range slices.Concat(pendentes, recentes) {
		if vistas[n.ID] {
			continue
		}
		vistas[n.ID] = true
		e := porCliente[n.ClienteID]
		if e == nil {
			cli, err := a.banco.BuscarCliente(a.ctx, n.ClienteID)
			if err != nil {
				return nil, err
			}
			e = &EnvioCliente{ClienteID: cli.ID, RazaoSocial: cli.RazaoSocial, CNPJ: formato.CNPJ(cli.CNPJ)}
			porCliente[n.ClienteID] = e
		}
		switch {
		case n.Estado == notas.NaFila:
			e.NaFila++
		case n.Estado == notas.Atencao:
			e.Atencao++
		case n.Estado == notas.Emitida:
			e.Emitidas++
		case n.Estado == notas.Rascunho && n.DPSEstado == store.Rejeitada:
			e.Rejeitadas++
		}
	}
	lista := make([]EnvioCliente, 0, len(porCliente))
	for _, e := range porCliente {
		switch {
		case e.Atencao > 0 || e.Rejeitadas > 0:
			e.Cor = "vermelho"
		case e.NaFila > 0:
			e.Cor = "amarelo"
		default:
			e.Cor = "verde"
		}
		var partes []string
		if e.Atencao > 0 {
			partes = append(partes, plural(e.Atencao, "precisa de atenção", "precisam de atenção"))
		}
		if e.Rejeitadas > 0 {
			partes = append(partes, plural(e.Rejeitadas, "rejeitada", "rejeitadas"))
		}
		if e.NaFila > 0 {
			partes = append(partes, plural(e.NaFila, "na fila", "na fila"))
		}
		if e.Emitidas > 0 {
			partes = append(partes, plural(e.Emitidas, "emitida", "emitidas"))
		}
		e.Resumo = strings.Join(partes, " · ")
		lista = append(lista, *e)
	}
	ordem := map[string]int{"vermelho": 0, "amarelo": 1, "verde": 2}
	slices.SortFunc(lista, func(x, y EnvioCliente) int {
		if d := ordem[x.Cor] - ordem[y.Cor]; d != 0 {
			return d
		}
		return strings.Compare(strings.ToLower(x.RazaoSocial), strings.ToLower(y.RazaoSocial))
	})
	return lista, nil
}

func plural(n int, um, varios string) string {
	if n == 1 {
		return "1 " + um
	}
	return formatoInt(n) + " " + varios
}

func formatoInt(n int) string {
	return strings.TrimSuffix(strings.TrimSuffix(formato.Decimal(int64(n)*100), "00"), ",")
}
