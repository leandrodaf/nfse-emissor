package aplicacao

import (
	"fmt"
	"sync/atomic"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/sefin"
)

// EventoRelogio avisa a tela que o relógio passou a destoar do governo (ou voltou ao normal).
const EventoRelogio = "relogio"

// relogio guarda a última conexão com o governo, que mede a diferença do
// relógio deste computador para o dele a cada resposta (spec: avisar acima de 1 minuto).
type relogio struct {
	ultima atomic.Pointer[sefin.Cliente]
	fora   atomic.Bool
}

// usar registra a conexão mais recente (a medida dela é a mais nova).
func (r *relogio) usar(c *sefin.Cliente) *sefin.Cliente {
	if c != nil {
		r.ultima.Store(c)
	}
	return c
}

// aviso: texto para a faixa de avisos, ou "" se o relógio está certo (ou não medido).
func (r *relogio) aviso() string {
	c := r.ultima.Load()
	if c == nil {
		return ""
	}
	return textoRelogio(c)
}

func textoRelogio(c *sefin.Cliente) string {
	d, ok := c.DiferencaRelogio()
	if !ok || d.Abs() <= sefin.LimiteRelogio {
		return ""
	}
	sentido := "adiantado"
	if d < 0 {
		sentido = "atrasado"
	}
	return fmt.Sprintf("O relógio deste computador está %s %s em relação ao do governo. Acerte a data e a hora do sistema "+
		"(ligue o ajuste automático): o governo recusa notas com horário de emissão fora do dele.", duracaoRelogio(d.Abs()), sentido)
}

func duracaoRelogio(d time.Duration) string {
	if d < time.Hour {
		return fmt.Sprintf("%d min", int(d.Round(time.Minute)/time.Minute))
	}
	return fmt.Sprintf("%dh%02d", int(d/time.Hour), int(d%time.Hour/time.Minute))
}

// conferirRelogio avisa a tela quando o relógio passa do limite ou volta.
func (a *App) conferirRelogio() {
	fora := a.relogio.aviso() != ""
	if a.relogio.fora.Swap(fora) != fora && a.cfg.Eventos != nil {
		a.cfg.Eventos(EventoRelogio, fora)
	}
}
