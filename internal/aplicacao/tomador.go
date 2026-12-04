package aplicacao

import (
	"context"
	"errors"
	"fmt"
	"github.com/leandrodaf/nfse-emissor/internal/acesso"
	"strings"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/dps"
	"github.com/leandrodaf/nfse-emissor/internal/email"
	"github.com/leandrodaf/nfse-emissor/internal/formato"
	"github.com/leandrodaf/nfse-emissor/internal/notas"
)

// EnviarPDFAoTomador manda o PDF (e o XML) da nota emitida ao tomador, pela
// conta de e-mail das Configurações. Tela 4 e Histórico ("reenviar PDF").
// para vazio = o e-mail do tomador cadastrado na nota.
func (a *App) EnviarPDFAoTomador(notaID int64, para string) Resultado {
	if err := a.exigir(acesso.Comunicacao); err != nil {
		return falha(err)
	}
	if err := a.pronto(); err != nil {
		return falha(err)
	}
	ctx, cancelar := context.WithTimeout(a.ctx, 90*time.Second)
	defer cancelar()
	n, err := a.banco.BuscarNota(ctx, notaID)
	if err != nil {
		return falha(err)
	}
	if n.Estado != notas.Emitida {
		return falha(errors.New("só dá para enviar o PDF de nota emitida"))
	}
	if strings.TrimSpace(para) == "" {
		para = n.TomadorEmail
	}
	if strings.TrimSpace(para) == "" {
		return Resultado{Erros: map[string]string{"para": "informe o e-mail do tomador"}}
	}
	destinos, err := email.EnderecosValidos(para)
	if err != nil {
		return Resultado{Erros: map[string]string{"para": err.Error()}}
	}
	conta, ok, err := a.contaEmail(ctx)
	if err != nil {
		return falha(err)
	}
	if !ok {
		return falha(errors.New("configure o e-mail do escritório em Configurações antes de enviar"))
	}
	d, nfseXML, err := a.dadosPDF(notaID)
	if err != nil {
		return falha(err)
	}
	pdf, nomePDF, err := a.pdfDaNota(notaID)
	if err != nil {
		return falha(err)
	}

	assunto := fmt.Sprintf("NFS-e nº %d — %s", d.NumeroDPS, d.PrestadorRazao)
	if d.SemValorFiscal {
		assunto = "[TESTE — sem valor fiscal] " + assunto
	}
	saudacao := "Olá,"
	if d.TomadorNome != "" {
		saudacao = "Olá, " + d.TomadorNome + ","
	}
	texto := fmt.Sprintf("%s\n\nSegue a nota fiscal de serviço nº %d, emitida por %s em %s, no valor de %s.\n"+
		"Chave de acesso: %s\n\nAtenciosamente,\n%s\n", saudacao, d.NumeroDPS, d.PrestadorRazao,
		formato.Data(d.EmitidaEm.In(dps.FusoBrasilia)), formato.Reais(int64(d.Valor)), d.ChaveAcesso, conta.Nome)
	anexos := []email.Anexo{{Nome: nomePDF, Tipo: "application/pdf", Dados: pdf}}
	if len(nfseXML) > 0 {
		anexos = append(anexos, email.Anexo{Nome: "NFSe-" + d.ChaveAcesso + ".xml", Tipo: "application/xml", Dados: nfseXML})
	}
	m := email.Mensagem{Para: destinos, Assunto: assunto, Texto: texto, Anexos: anexos,
		Chave: fmt.Sprintf("tomador:%d:%d", notaID, time.Now().UnixNano())}
	if err := a.despachar(ctx, conta, m, false); err != nil {
		return falha(fmt.Errorf("o e-mail não saiu: %w", err))
	}
	_ = a.auditar(ctx, a.nomeDeQuem(), "PDF enviado ao tomador", n.ClienteID, n.ID, strings.Join(destinos, ", "))
	return Resultado{OK: true}
}
