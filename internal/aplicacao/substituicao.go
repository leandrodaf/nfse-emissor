package aplicacao

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"unicode/utf8"

	"github.com/leandrodaf/nfse-emissor/internal/acesso"
	"github.com/leandrodaf/nfse-emissor/internal/dps"
	"github.com/leandrodaf/nfse-emissor/internal/notas"
	"github.com/leandrodaf/nfse-emissor/internal/revisao"
	"github.com/leandrodaf/nfse-emissor/internal/store"
)

// ---------- Substituir nota ----------
//
// No Sistema Nacional, uma NFS-e emitida pode ser substituída: emite-se uma
// nova DPS com o grupo subst (chave da anterior, motivo e justificativa) e,
// quando a nova é autorizada, o governo cancela a anterior sozinho (evento
// 105102). Aqui a substituição começa como um RASCUNHO cópia da nota
// original, que passa pela Revisão e pela fila como qualquer outra nota.

// ResultadoSubstituicao do botão "Substituir".
type ResultadoSubstituicao struct {
	OK       bool              `json:"ok"`
	Mensagem string            `json:"mensagem"`
	Erro     string            `json:"erro,omitempty"`
	Erros    map[string]string `json:"erros,omitempty"`
	// NotaID é o rascunho da substituta (para a tela abrir na edição).
	NotaID    int64 `json:"notaId"`
	ClienteID int64 `json:"clienteId"`
}

// SubstituirNota cria o rascunho que substitui a nota emitida notaID: mesmo
// cliente, serviço, tomador, valor, descrição e profissional, ligado à
// original. A original precisa estar emitida, sem cancelamento (registrado
// ou em andamento), nunca substituída e sem outra substituta pendente.
// motivo é o código do leiaute (01, 02, 03, 04, 05 ou 99); origem é
// "cliente" ou "escritorio" (como no cancelamento).
func (a *App) SubstituirNota(notaID int64, motivo, justificativa, origem string) ResultadoSubstituicao {
	if err := a.exigir(acesso.Cancelar); err != nil {
		return ResultadoSubstituicao{Erro: err.Error()}
	}
	if err := a.pronto(); err != nil {
		return ResultadoSubstituicao{Erro: err.Error()}
	}
	erros := map[string]string{}
	m := dps.MotivoSubstituicao(motivo)
	if !m.Valido() {
		erros["motivo"] = "escolha o motivo"
	}
	// No leiaute a descrição do motivo é opcional, mas o app pede sempre (como
	// no cancelamento): é o que explica, no governo, por que a nota mudou.
	j := dps.NormalizarJustificativa(justificativa)
	if n := utf8.RuneCountInString(j); n < dps.JustificativaSubstMinima || n > dps.JustificativaSubstMaxima {
		erros["justificativa"] = fmt.Sprintf("escreva de %d a %d caracteres", dps.JustificativaSubstMinima, dps.JustificativaSubstMaxima)
	}
	if origem != "cliente" && origem != "escritorio" {
		erros["origem"] = "diga quem originou a substituição"
	}
	if len(erros) > 0 {
		return ResultadoSubstituicao{Erros: erros}
	}
	ctx := a.ctx
	original, err := a.banco.BuscarNota(ctx, notaID)
	if err != nil {
		return ResultadoSubstituicao{Erro: err.Error()}
	}
	r := notas.Nota{
		ClienteID: original.ClienteID, DataServico: original.DataServico, Valor: original.Valor,
		ServicoID: original.ServicoID, Descricao: original.Descricao, TomadorDoc: original.TomadorDoc,
		TomadorNome: original.TomadorNome, TomadorEmail: original.TomadorEmail,
		ProfissionalCNPJ: original.ProfissionalCNPJ, Origem: notas.OrigemManual,
		SubstituiNotaID: original.ID, SubstMotivo: string(m), SubstJustificativa: j, SubstOrigem: origem,
	}
	usuario := a.nomeDeQuem()
	if err := a.banco.CriarSubstituta(ctx, &r, usuario); err != nil {
		return ResultadoSubstituicao{Erro: primeiraMaiuscula(err.Error())}
	}
	numero := strconv.FormatInt(original.DPSNumero, 10)
	_ = a.auditar(ctx, usuario, "Substituição solicitada", original.ClienteID, original.ID,
		fmt.Sprintf("Rascunho da substituta criado; %s; %s; %s", m.Texto(), textoOrigem(origem), j))
	_ = a.auditar(ctx, usuario, "Lançada como substituta", original.ClienteID, r.ID,
		fmt.Sprintf("Substitui a nota nº %s; %s", numero, m.Texto()))
	return ResultadoSubstituicao{OK: true, NotaID: r.ID, ClienteID: r.ClienteID,
		Mensagem: fmt.Sprintf("Rascunho da nota substituta criado. Confira, corrija o que precisa e emita pela Revisão: "+
			"quando a nova for emitida, o governo cancela a nota nº %s.", numero)}
}

// opcoesMotivoSubstituicao: os motivos do leiaute, em português claro.
func opcoesMotivoSubstituicao() []Opcao {
	l := make([]Opcao, 0, len(dps.MotivosSubstituicao))
	for _, m := range dps.MotivosSubstituicao {
		l = append(l, Opcao{Valor: string(m), Rotulo: m.Texto()})
	}
	return l
}

// InfoSubstituicao: o vínculo da nota com a substituta ou a substituída.
type InfoSubstituicao struct {
	Texto string `json:"texto"`
	// Para onde o botão leva: "nota" (detalhe da nota NotaID) ou "lancar"
	// (rascunho do cliente). Vazio = sem botão.
	Tela      string `json:"tela"`
	NotaID    int64  `json:"notaId"`
	ClienteID int64  `json:"clienteId"`
	Rotulo    string `json:"rotulo"`
}

// infoSubstituicao descreve, para o detalhe da nota, a substituta dela (se
// houver) ou a nota que ela substitui.
func (a *App) infoSubstituicao(ctx context.Context, n *store.NotaComDPS, substituta *store.NotaComDPS) *InfoSubstituicao {
	if s := substituta; s != nil {
		switch s.Estado {
		case notas.Emitida:
			return &InfoSubstituicao{Texto: fmt.Sprintf("Substituída pela nota nº %d. O governo cancelou esta nota quando a nova foi emitida.", s.DPSNumero),
				Tela: "nota", NotaID: s.ID, ClienteID: s.ClienteID, Rotulo: fmt.Sprintf("Abrir a nota nº %d", s.DPSNumero)}
		case notas.Rascunho:
			return &InfoSubstituicao{Texto: "A nota que vai substituir esta está em rascunho. Quando ela for emitida, o governo cancela esta.",
				Tela: "lancar", NotaID: s.ID, ClienteID: s.ClienteID, Rotulo: "Abrir o rascunho"}
		default:
			return &InfoSubstituicao{Texto: "A nota que vai substituir esta está a caminho do governo (" + textoNaFila(*s) + "). " +
				"Quando ela for emitida, o governo cancela esta."}
		}
	}
	if n.SubstituiNotaID != 0 {
		o, err := a.banco.BuscarNota(ctx, n.SubstituiNotaID)
		if err != nil {
			return nil
		}
		texto := fmt.Sprintf("Esta nota substitui a nº %d (%s).", o.DPSNumero, dps.MotivoSubstituicao(n.SubstMotivo).Texto())
		return &InfoSubstituicao{Texto: texto, Tela: "nota", NotaID: o.ID, ClienteID: o.ClienteID,
			Rotulo: fmt.Sprintf("Abrir a nota nº %d", o.DPSNumero)}
	}
	return nil
}

// substituidas: para os rascunhos que substituem outra nota, a original ainda
// ativa (emitida e não cancelada), com o número dela. A revisão usa para o
// aviso, para não chamar a substituta de duplicata e para não somar a
// original e a nova no limite do ano.
func (a *App) substituidas(ctx context.Context, rascunhos []store.NotaComDPS) (map[int64]revisao.Substituida, error) {
	m := map[int64]revisao.Substituida{}
	for _, r := range rascunhos {
		if r.SubstituiNotaID == 0 {
			continue
		}
		o, err := a.banco.BuscarNota(ctx, r.SubstituiNotaID)
		if errors.Is(err, store.ErrNotaNaoEncontrada) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if o.Estado != notas.Emitida {
			continue
		}
		ev, err := a.banco.CancelamentoDaNota(ctx, o.ID)
		if err != nil {
			return nil, err
		}
		if ev != nil && ev.Estado == store.EventoRegistrado {
			continue
		}
		m[o.ID] = revisao.Substituida{Nota: o.Nota, Numero: o.DPSNumero}
	}
	return m, nil
}

// textoSubstitui: "Substitui a nota nº 41: ..." para o rascunho substituto
// (vazio para nota comum).
func (a *App) textoSubstitui(ctx context.Context, n notas.Nota) string {
	if n.SubstituiNotaID == 0 {
		return ""
	}
	o, err := a.banco.BuscarNota(ctx, n.SubstituiNotaID)
	if err != nil {
		return "Substitui outra nota"
	}
	return fmt.Sprintf("Substitui a nota nº %d (%s): quando for emitida, a anterior é cancelada pelo governo",
		o.DPSNumero, dps.MotivoSubstituicao(n.SubstMotivo).Texto())
}
