package aplicacao

import (
	"fmt"

	"github.com/leandrodaf/nfse-emissor/internal/ambiente"
)

// EventoAmbiente avisa a tela que o ambiente de algum cliente mudou (a faixa
// do topo se atualiza).
const EventoAmbiente = "ambiente"

// FaixaAmbiente diz o que a faixa do topo mostra. Dentro de um cliente
// (clienteID > 0), o ambiente DELE: vermelha "PRODUÇÃO" se as notas dele saem
// com valor fiscal. Fora (lista, envios, configurações), o resumo de todos: se
// algum cliente está em produção, a faixa fica vermelha e diz quantos —
// nunca "TESTES" quando há nota de verdade saindo.
func (a *App) FaixaAmbiente(clienteID int64) InfoAmbiente {
	padrao := a.infoAmbiente(ambiente.Padrao)
	if a.banco == nil || !a.cfg.Cofre.Aberto() {
		return padrao
	}
	if clienteID > 0 {
		if cli, err := a.banco.BuscarCliente(a.ctx, clienteID); err == nil {
			return a.infoAmbiente(cli.Ambiente)
		}
	}
	lista, err := a.banco.ListarClientes(a.ctx)
	if err != nil || len(lista) == 0 {
		return padrao
	}
	producao := 0
	for _, c := range lista {
		if c.Ambiente == ambiente.Producao {
			producao++
		}
	}
	switch {
	case producao == 0:
		return a.infoAmbiente(ambiente.ProducaoRestrita)
	case producao == len(lista):
		return a.infoAmbiente(ambiente.Producao)
	}
	info := a.infoAmbiente(ambiente.Producao)
	if a.cfg.RotuloAmbiente == "" {
		info.Rotulo = fmt.Sprintf("PRODUÇÃO em %d de %d clientes — os outros em testes", producao, len(lista))
	}
	return info
}

// avisarAmbiente manda a tela redesenhar a faixa.
func (a *App) avisarAmbiente(clienteID int64) {
	if a.cfg.Eventos != nil {
		a.cfg.Eventos(EventoAmbiente, clienteID)
	}
}
