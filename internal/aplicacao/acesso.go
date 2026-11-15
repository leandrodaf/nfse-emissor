package aplicacao

import (
	"errors"
	"runtime"

	"github.com/leandrodaf/nfse-emissor/internal/ambiente"
	"github.com/leandrodaf/nfse-emissor/internal/cofre"
)

// InfoAmbiente é o que a tela precisa para a faixa de ambiente.
type InfoAmbiente struct {
	Codigo   string `json:"codigo"`
	Rotulo   string `json:"rotulo"`
	Producao bool   `json:"producao"`
}

func (a *App) infoAmbiente(amb ambiente.Ambiente) InfoAmbiente {
	rotulo := amb.Rotulo()
	if a.cfg.RotuloAmbiente != "" {
		rotulo = a.cfg.RotuloAmbiente
	}
	return InfoAmbiente{Codigo: amb.Codigo(), Rotulo: rotulo, Producao: amb == ambiente.Producao && a.cfg.RotuloAmbiente == ""}
}

// Estado diz à tela o que mostrar ao abrir: criar cofre, pedir senha ou o app.
type Estado struct {
	Versao      string       `json:"versao"`
	Ambiente    InfoAmbiente `json:"ambiente"`
	CofreCriado bool         `json:"cofreCriado"`
	CofreAberto bool         `json:"cofreAberto"`
	// Plataforma: "darwin", "windows" ou "linux" (a tela liga o vidro onde existe).
	Plataforma string `json:"plataforma"`
	// Aviso geral (ex.: conferindo a numeração depois de restaurar um backup).
	Aviso string `json:"aviso,omitempty"`
	// PrimeirosPassos: mostrar o guia de configuração inicial (e-mail, backup).
	PrimeirosPassos bool `json:"primeirosPassos"`
	// Erro impede o uso do app (banco não abriu, cofre do sistema indisponível).
	Erro string `json:"erro,omitempty"`
}

// Estado atual do app.
func (a *App) Estado() Estado {
	e := Estado{Versao: a.cfg.Versao, Ambiente: a.infoAmbiente(ambiente.Padrao), Plataforma: runtime.GOOS}
	if a.erroBanco != nil {
		e.Erro = "O banco de dados não abriu: " + a.erroBanco.Error()
		return e
	}
	criado, err := a.cfg.Cofre.Criado()
	if err != nil {
		e.Erro = err.Error()
		return e
	}
	e.CofreCriado = criado
	e.CofreAberto = a.cfg.Cofre.Aberto()
	if e.CofreAberto {
		e.Aviso = a.reconciliacaoPendente(a.ctx)
		if t, err := a.PrimeirosPassos(); err == nil {
			e.PrimeirosPassos = !t.Dispensado && t.Pendentes > 0
		}
	}
	return e
}

// Resultado de uma ação de formulário: Erro geral e/ou erros por campo.
type Resultado struct {
	OK    bool              `json:"ok"`
	Erro  string            `json:"erro,omitempty"`
	Erros map[string]string `json:"erros,omitempty"`
}

func falha(err error) Resultado { return Resultado{Erro: err.Error()} }

func errosCampo(erros map[string]string) Resultado { return Resultado{Erros: erros} }

// CriarCofre cria o cofre com a senha mestra (primeiro uso do app).
func (a *App) CriarCofre(senha, confirmacao string) Resultado {
	if senha != confirmacao {
		return errosCampo(map[string]string{"confirmacao": "as senhas não são iguais"})
	}
	if err := a.cfg.Cofre.Criar(senha); err != nil {
		if errors.Is(err, cofre.ErrSenhaCurta) {
			return errosCampo(map[string]string{"senha": err.Error()})
		}
		return falha(err)
	}
	a.carregarGoogle(a.ctx)
	a.iniciarFila()
	a.iniciarCarteiro()
	a.iniciarGuardiao()
	return Resultado{OK: true}
}

// AbrirCofre destrava o app com a senha mestra.
func (a *App) AbrirCofre(senha string) Resultado {
	if err := a.cfg.Cofre.Abrir(senha); err != nil {
		if errors.Is(err, cofre.ErrSenhaErrada) {
			return errosCampo(map[string]string{"senha": err.Error()})
		}
		return falha(err)
	}
	// A fila precisa decifrar os certificados: só liga com o cofre aberto.
	a.carregarGoogle(a.ctx)
	a.iniciarFila()
	a.iniciarCarteiro()
	a.iniciarGuardiao()
	return Resultado{OK: true}
}

// Bloquear tranca o app de novo: a fila para (termina o envio em curso) e a
// chave sai da memória.
func (a *App) Bloquear() {
	a.desligarGuardiao()
	a.pararCarteiro()
	a.pararFila()
	a.cfg.Cofre.Fechar()
}

// TrocarSenhaMestra troca a senha mestra sem recifrar os certificados.
func (a *App) TrocarSenhaMestra(atual, nova, confirmacao string) Resultado {
	if nova != confirmacao {
		return errosCampo(map[string]string{"confirmacao": "as senhas não são iguais"})
	}
	if err := a.cfg.Cofre.TrocarSenha(atual, nova); err != nil {
		switch {
		case errors.Is(err, cofre.ErrSenhaErrada):
			return errosCampo(map[string]string{"atual": err.Error()})
		case errors.Is(err, cofre.ErrSenhaCurta):
			return errosCampo(map[string]string{"nova": err.Error()})
		}
		return falha(err)
	}
	return Resultado{OK: true}
}
