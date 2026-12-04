package aplicacao

import "github.com/leandrodaf/nfse-emissor/internal/acesso"

const cfgPrimeirosPassos = "primeiros_passos.dispensado"

// PassoInicial é um item do guia de primeiros passos.
type PassoInicial struct {
	Chave     string `json:"chave"`
	Titulo    string `json:"titulo"`
	Descricao string `json:"descricao"`
	Feito     bool   `json:"feito"`
}

// TelaPrimeirosPassos é o guia que aparece logo depois de criar a senha mestra.
type TelaPrimeirosPassos struct {
	Passos     []PassoInicial `json:"passos"`
	Pendentes  int            `json:"pendentes"`
	Dispensado bool           `json:"dispensado"`
}

// PrimeirosPassos diz o que ainda falta configurar antes do uso do dia a dia.
func (a *App) PrimeirosPassos() (*TelaPrimeirosPassos, error) {
	if err := a.pronto(); err != nil {
		return nil, err
	}
	conta, _, err := a.contaEmail(a.ctx)
	if err != nil {
		return nil, err
	}
	disp, err := a.banco.Configuracao(a.ctx, cfgPrimeirosPassos)
	if err != nil {
		return nil, err
	}
	t := &TelaPrimeirosPassos{Dispensado: disp == "sim", Passos: []PassoInicial{
		{Chave: "email", Titulo: "Seu e-mail", Feito: conta.Configurada(),
			Descricao: "Os resumos das notas e do honorário saem pela sua conta, no seu nome."},
		{Chave: "backup", Titulo: "Backup", Feito: a.statusBackup(a.ctx).Configurado,
			Descricao: "Uma cópia criptografada de tudo, todo dia, numa pasta que você escolhe (pode ser a do Google Drive no computador)."},
	}}
	// Com o login do Google no build, ele vem primeiro: um clique deixa o
	// e-mail pronto e o backup apontando para o Drive.
	if a.google != nil {
		t.Passos = append([]PassoInicial{{Chave: "google", Titulo: "Conta Google", Feito: a.google.ContaAtual() != nil,
			Descricao: "Um clique: os e-mails saem pela sua conta Google e o backup vai para o seu Google Drive. Se preferir, pule e configure e-mail e backup nos próximos passos."}},
			t.Passos...)
	}
	for _, p := range t.Passos {
		if !p.Feito {
			t.Pendentes++
		}
	}
	return t, nil
}

// ConcluirPrimeirosPassos fecha o guia (o que faltou fica nas Configurações).
func (a *App) ConcluirPrimeirosPassos() Resultado {
	if err := a.exigir(acesso.Configurar); err != nil {
		return falha(err)
	}
	if err := a.pronto(); err != nil {
		return falha(err)
	}
	if err := a.banco.DefinirConfiguracao(a.ctx, cfgPrimeirosPassos, "sim"); err != nil {
		return falha(err)
	}
	return Resultado{OK: true}
}
