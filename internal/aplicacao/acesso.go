package aplicacao

import (
	"errors"
	"runtime"

	"github.com/leandrodaf/nfse-emissor/internal/ambiente"
	"github.com/leandrodaf/nfse-emissor/internal/biometria"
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
	// OutroComputador: outro computador é o que emite; a tela oferece "Usar este computador".
	OutroComputador bool `json:"outroComputador"`
	// TouchID: destravar com digital está ligado neste Mac (a tela de bloqueio oferece).
	TouchID bool `json:"touchId"`
	// TouchIDDisponivel: o computador tem Touch ID (Configurações oferece ligar).
	TouchIDDisponivel bool `json:"touchIdDisponivel"`
	// PrimeirosPassos: mostrar o guia de configuração inicial (e-mail, backup).
	PrimeirosPassos bool `json:"primeirosPassos"`
	// Equipe: há outras pessoas além da senha mestra (a tela de bloqueio pede o login).
	Equipe bool `json:"equipe"`
	// Pessoa que entrou (nil com o app bloqueado).
	Pessoa *PessoaSessao `json:"pessoa,omitempty"`
	// Erro impede o uso do app (banco não abriu, cofre do sistema indisponível).
	Erro string `json:"erro,omitempty"`
	// Edicao: "Edição da loja" (Mac App Store / Microsoft Store) ou "" (a de fora da loja).
	Edicao string `json:"edicao,omitempty"`
}

// Estado atual do app.
func (a *App) Estado() Estado {
	e := Estado{Versao: a.cfg.Versao, Ambiente: a.infoAmbiente(ambiente.Padrao), Plataforma: runtime.GOOS, Edicao: a.nomeEdicao()}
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
	e.Equipe = a.equipeComOutros(a.ctx)
	if e.CofreAberto {
		e.Pessoa = a.pessoaSessao()
	}
	e.TouchIDDisponivel = a.cfg.Biometria.Disponivel()
	e.TouchID = criado && e.TouchIDDisponivel && a.cfg.Cofre.SenhaBiometria() != ""
	if e.CofreAberto {
		e.Aviso = a.reconciliacaoPendente(a.ctx)
		if b := a.bloqueioDeComputador(); b != "" {
			e.OutroComputador = true
			if e.Aviso == "" {
				e.Aviso = b
			}
		}
		if e.Aviso == "" {
			e.Aviso = a.relogio.aviso()
		}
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

// TamanhoMinimoSenhaMestra informa à tela o mínimo de caracteres da senha
// mestra (a regra fica no cofre; a tela só mostra o andamento).
func (a *App) TamanhoMinimoSenhaMestra() int { return cofre.TamanhoMinimoSenha }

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
	if err := a.entrarComoDono(a.ctx); err != nil {
		a.cfg.Cofre.Fechar()
		return falha(err)
	}
	a.aoDestravar()
	return Resultado{OK: true}
}

// AbrirCofre destrava o app com a senha mestra (entra a pessoa da senha mestra).
func (a *App) AbrirCofre(senha string) Resultado {
	if err := a.antesDoCofre(); err != nil {
		return falha(err)
	}
	if err := a.cfg.Cofre.Abrir(senha); err != nil {
		if errors.Is(err, cofre.ErrSenhaErrada) {
			return errosCampo(map[string]string{"senha": err.Error()})
		}
		return falha(err)
	}
	if err := a.entrarComoDono(a.ctx); err != nil {
		a.cfg.Cofre.Fechar()
		return falha(err)
	}
	a.aoDestravar()
	return Resultado{OK: true}
}

// Bloquear tranca o app de novo: a fila para (termina o envio em curso) e a
// chave sai da memória.
func (a *App) Bloquear() {
	a.pararCaptador()
	a.desligarGuardiao()
	a.pararCarteiro()
	a.pararFila()
	a.cfg.Cofre.Fechar()
	a.sessao.Sair(a.ctx)
	a.trocarSenha.Store(false)
}

// TrocarSenhaMestra troca a senha mestra sem recifrar os certificados.
func (a *App) TrocarSenhaMestra(atual, nova, confirmacao string) Resultado {
	if err := a.exigirDono(); err != nil {
		return falha(err)
	}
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
	// Touch ID ligado: a senha guardada passa a ser a nova.
	if a.cfg.Cofre.SenhaBiometria() != "" {
		_ = a.cfg.Cofre.GuardarSenhaBiometria(nova)
	}
	return Resultado{OK: true}
}

// AtivarTouchID liga o destravar com digital (pede a senha mestra uma vez e a digital).
func (a *App) AtivarTouchID(senha string) Resultado {
	if err := a.exigirDono(); err != nil {
		return falha(err)
	}
	if !a.cfg.Biometria.Disponivel() {
		return falha(biometria.ErrIndisponivel)
	}
	if err := a.cfg.Cofre.ConferirSenha(senha); err != nil {
		if errors.Is(err, cofre.ErrSenhaErrada) {
			return errosCampo(map[string]string{"senha": err.Error()})
		}
		return falha(err)
	}
	if err := a.cfg.Biometria.Autenticar("ligar o destravar com Touch ID no " + NomeApp); err != nil {
		return falha(err)
	}
	if err := a.cfg.Cofre.GuardarSenhaBiometria(senha); err != nil {
		return falha(err)
	}
	return Resultado{OK: true}
}

// DesativarTouchID desliga o destravar com digital.
func (a *App) DesativarTouchID() Resultado {
	if err := a.exigirDono(); err != nil {
		return falha(err)
	}
	a.cfg.Cofre.ApagarSenhaBiometria()
	return Resultado{OK: true}
}

// DestravarComTouchID abre o app com a digital.
func (a *App) DestravarComTouchID() Resultado {
	senha := a.cfg.Cofre.SenhaBiometria()
	if senha == "" || !a.cfg.Biometria.Disponivel() {
		return falha(errors.New("Touch ID não está ligado: use a senha mestra"))
	}
	if err := a.cfg.Biometria.Autenticar("destravar o " + NomeApp); err != nil {
		return falha(err)
	}
	r := a.AbrirCofre(senha)
	if !r.OK && len(r.Erros) > 0 {
		// A senha mudou em outro lugar: desliga e pede a senha mestra.
		a.cfg.Cofre.ApagarSenhaBiometria()
		return falha(errors.New("a senha mestra mudou: entre com ela e ligue o Touch ID de novo nas Configurações"))
	}
	return r
}
