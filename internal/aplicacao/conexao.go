package aplicacao

import (
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/fila"
)

// EventoConexao é o evento que a tela escuta quando a internet cai ou volta.
const EventoConexao = "conexao"

// InfoConexao para a tela.
type InfoConexao struct {
	Online bool   `json:"online"`
	Texto  string `json:"texto"`
}

// Conexao diz se há internet agora.
func (a *App) Conexao() InfoConexao {
	if a.conexao == nil || a.conexao.Online() {
		return InfoConexao{Online: true}
	}
	return InfoConexao{Texto: "Sem internet desde " + a.conexao.Desde().In(time.Local).Format("15:04") +
		". Pode continuar lançando e revisando: notas, e-mails e backup saem sozinhos quando a conexão voltar."}
}

// aoMudarConexao: avisa a tela e, quando a internet volta, acorda as filas.
func (a *App) aoMudarConexao(online bool) {
	if a.cfg.Eventos != nil {
		a.cfg.Eventos(EventoConexao, a.Conexao())
	}
	if online {
		a.acordarFila()
		a.acordarCarteiro()
		a.acordarCaptador()
	}
}

// conexaoOuNil evita guardar um *Monitor nil dentro da interface.
func (a *App) conexaoOuNil() fila.Conexao {
	if a.conexao == nil {
		return nil
	}
	return a.conexao
}
