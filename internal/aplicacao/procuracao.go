package aplicacao

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/acesso"
	"github.com/leandrodaf/nfse-emissor/internal/cert"
	"github.com/leandrodaf/nfse-emissor/internal/clientes"
	"github.com/leandrodaf/nfse-emissor/internal/dps"
	"github.com/leandrodaf/nfse-emissor/internal/emissao"
	"github.com/leandrodaf/nfse-emissor/internal/formato"
	"github.com/leandrodaf/nfse-emissor/internal/notas"
	"github.com/leandrodaf/nfse-emissor/internal/sefin"
	"github.com/leandrodaf/nfse-emissor/internal/store"
)

// Procuração eletrônica: o escritório fala com o governo pelos clientes com o
// próprio certificado (e-CNPJ ou e-CPF), guardado no mesmo cofre dos
// certificados dos clientes. Cada cliente escolhe "Como acessar o governo":
// pelo certificado dele (como sempre) ou pela procuração. As notas recebidas
// (distribuição do ADN) usam a procuração assim que ela é escolhida; emitir e
// cancelar por procuração é outra opção, em teste, porque ainda não há
// detalhe público de como a Sefin confere a DPS assinada pelo procurador.

const (
	contextoPFXEscritorio   = "escritorio:pfx"
	contextoSenhaEscritorio = "escritorio:senha"
)

// AvisoEmissaoProcuracao acompanha a opção de emitir por procuração.
const AvisoEmissaoProcuracao = "Em teste: confirme numa nota na produção restrita antes de usar em produção. " +
	"A Receita aceita procuração nas APIs de emissão desde 01/11/2026, mas ainda não publicou como confere a DPS assinada pelo escritório."

// CertificadoEscritorioResumo é o que a seção de Configurações mostra.
type CertificadoEscritorioResumo struct {
	Titular   string `json:"titular"`
	Emissor   string `json:"emissor"`
	Tipo      string `json:"tipo"`      // "e-CNPJ" | "e-CPF"
	Documento string `json:"documento"` // formatado
	ValidoAte string `json:"validoAte"`
	Selo      Selo   `json:"selo"`
}

// TelaCertificadoEscritorio da seção "Certificado do escritório".
type TelaCertificadoEscritorio struct {
	Certificado *CertificadoEscritorioResumo `json:"certificado"`
	// Clientes que usam a procuração (texto pronto: "3 clientes usam a procuração").
	Clientes   string `json:"clientes"`
	Explicacao string `json:"explicacao"`
}

const explicacaoProcuracao = "Com o certificado do escritório, o Notefy busca as notas recebidas dos clientes que deram procuração " +
	"eletrônica ao escritório (no e-CAC da Receita Federal, serviço \"NFS-e\"), sem precisar do certificado de cada um. " +
	"Escolha em cada cliente, na aba Certificado, como ele acessa o governo."

// CertificadoDoEscritorio devolve o certificado do escritório (nil se não há).
func (a *App) CertificadoDoEscritorio() (*TelaCertificadoEscritorio, error) {
	if err := a.pronto(); err != nil {
		return nil, err
	}
	t := &TelaCertificadoEscritorio{Explicacao: explicacaoProcuracao}
	g, err := a.banco.BuscarCertificadoEscritorio(a.ctx)
	switch {
	case errors.Is(err, store.ErrSemCertificado):
	case err != nil:
		return nil, err
	default:
		t.Certificado = resumoEscritorio(&g.Certificado, a.cfg.Agora())
	}
	if n, err := a.banco.ClientesPorProcuracao(a.ctx); err == nil && n > 0 {
		t.Clientes = plural(n, "cliente usa", "clientes usam") + " a procuração"
	}
	return t, nil
}

// ImportarCertificadoEscritorio valida (e-CNPJ ou e-CPF da ICP-Brasil) e guarda
// cifrado no cofre. Se falhar, diz o que falhou e não guarda nada.
func (a *App) ImportarCertificadoEscritorio(pfxBase64, senha string) ResultadoCertificado {
	if err := a.exigir(acesso.Certificados); err != nil {
		return ResultadoCertificado{Falhas: []string{err.Error()}}
	}
	pfx, err := lerPFX(pfxBase64)
	if err != nil {
		return ResultadoCertificado{Falhas: []string{err.Error()}}
	}
	c, err := cert.Abrir(pfx, senha)
	if err != nil {
		return ResultadoCertificado{Falhas: []string{err.Error()}}
	}
	if err := c.Validar(cert.Opcoes{Agora: a.cfg.Agora(), ICP: a.cfg.ICP, AceitarECPF: true}); err != nil {
		if ev, ok := errors.AsType[*cert.ErroValidacao](err); ok {
			return ResultadoCertificado{Falhas: ev.Itens}
		}
		return ResultadoCertificado{Falhas: []string{err.Error()}}
	}
	pfxCifrado, err := a.cfg.Cofre.Cifrar(pfx, contextoPFXEscritorio)
	if err != nil {
		return ResultadoCertificado{Erro: err.Error()}
	}
	senhaCifrada, err := a.cfg.Cofre.Cifrar([]byte(senha), contextoSenhaEscritorio)
	if err != nil {
		return ResultadoCertificado{Erro: err.Error()}
	}
	info := clientes.Certificado{Titular: c.Titular(), Emissor: c.Emissor(), CNPJ: c.Documento(),
		ValidoDe: c.Folha.NotBefore, ValidoAte: c.Folha.NotAfter, Procuracao: true}
	if err := a.banco.SalvarCertificadoEscritorio(a.ctx, store.CertificadoEscritorio{
		Certificado: info, PFXCifrado: pfxCifrado, SenhaCifrada: senhaCifrada,
	}); err != nil {
		return ResultadoCertificado{Erro: err.Error()}
	}
	_ = a.auditar(a.ctx, a.nomeDeQuem(), "Certificado do escritório importado", 0, 0,
		fmt.Sprintf("%s, emitido por %s, válido até %s", info.Titular, info.Emissor, info.ValidoAte.Format("02/01/2006")))
	a.acordarCaptador()
	r := resumoEscritorio(&info, a.cfg.Agora())
	return ResultadoCertificado{OK: true, Certificado: &CertificadoResumo{Titular: r.Titular, Emissor: r.Emissor,
		CNPJ: r.Documento, ValidoAte: r.ValidoAte, Selo: r.Selo}}
}

// RemoverCertificadoEscritorio apaga o certificado do escritório. Os clientes
// que usam a procuração param de buscar notas (e de emitir, se emitiam por ela)
// até um novo ser importado.
func (a *App) RemoverCertificadoEscritorio() Resultado {
	if err := a.exigir(acesso.Certificados); err != nil {
		return falha(err)
	}
	if err := a.banco.RemoverCertificadoEscritorio(a.ctx); err != nil {
		return falha(err)
	}
	_ = a.auditar(a.ctx, a.nomeDeQuem(), "Certificado do escritório removido", 0, 0, "")
	return Resultado{OK: true}
}

// AcessoGovernoForm: a escolha da tela.
type AcessoGovernoForm struct {
	Modo                string `json:"modo"` // "proprio" | "procuracao"
	EmitirPorProcuracao bool   `json:"emitirPorProcuracao"`
}

// TelaAcessoGoverno: o bloco "Como acessar o governo" da aba Certificado.
type TelaAcessoGoverno struct {
	Form   AcessoGovernoForm `json:"form"`
	Modos  []Opcao           `json:"modos"`
	Ajuda  string            `json:"ajuda"`
	Aviso  string            `json:"aviso,omitempty"` // ex.: falta o certificado do escritório
	Emitir string            `json:"emitir"`          // texto do aviso "em teste"
	// Escritorio: o certificado do escritório (nil = não importado).
	Escritorio *CertificadoEscritorioResumo `json:"escritorio"`
	// PodeTestar: há certificado para o "Testar conexão" usar.
	PodeTestar bool `json:"podeTestar"`
}

// AcessoAoGoverno devolve como o cliente acessa o governo.
func (a *App) AcessoAoGoverno(clienteID int64) (*TelaAcessoGoverno, error) {
	if err := a.pronto(); err != nil {
		return nil, err
	}
	ac, err := a.banco.AcessoGoverno(a.ctx, clienteID)
	if err != nil {
		return nil, err
	}
	t := &TelaAcessoGoverno{
		Form: AcessoGovernoForm{Modo: string(ac.Modo), EmitirPorProcuracao: ac.EmitirPorProcuracao},
		Modos: []Opcao{
			{Valor: string(clientes.AcessoProprio), Rotulo: "Certificado do próprio cliente"},
			{Valor: string(clientes.AcessoProcuracao), Rotulo: "Procuração para o escritório"},
		},
		Ajuda: "Com procuração, o cliente outorga ao escritório o serviço \"NFS-e\" no e-CAC da Receita Federal e o Notefy usa " +
			"o certificado do escritório (Configurações) para buscar as notas recebidas.",
		Emitir: AvisoEmissaoProcuracao,
	}
	g, err := a.banco.BuscarCertificadoEscritorio(a.ctx)
	if err == nil {
		t.Escritorio = resumoEscritorio(&g.Certificado, a.cfg.Agora())
	}
	_, errProprio := a.banco.BuscarCertificado(a.ctx, clienteID)
	switch {
	case ac.ProcuracaoNaDistribuicao() && t.Escritorio == nil:
		t.Aviso = "Importe o certificado do escritório em Configurações: sem ele a procuração não funciona."
	case ac.ProcuracaoNaDistribuicao() && !ac.EmitirPorProcuracao && errProprio != nil:
		t.Aviso = "As notas recebidas vêm pela procuração; para emitir, este cliente ainda precisa do certificado dele."
	}
	t.PodeTestar = errProprio == nil || (ac.ProcuracaoNaDistribuicao() && t.Escritorio != nil)
	return t, nil
}

// SalvarAcessoAoGoverno grava como o cliente acessa o governo. Emitir por
// procuração não muda nada para quem não escolher a opção.
func (a *App) SalvarAcessoAoGoverno(clienteID int64, f AcessoGovernoForm) Resultado {
	if err := a.exigir(acesso.Certificados); err != nil {
		return falha(err)
	}
	ctx := a.ctx
	cli, err := a.banco.BuscarCliente(ctx, clienteID)
	if err != nil {
		return falha(err)
	}
	novo := clientes.AcessoGoverno{Modo: clientes.ModoAcesso(f.Modo), EmitirPorProcuracao: f.EmitirPorProcuracao}
	if e := novo.Normalizar(); e != nil {
		return errosCampo(e)
	}
	atual, err := a.banco.AcessoGoverno(ctx, clienteID)
	if err != nil {
		return falha(err)
	}
	if novo.ProcuracaoNaDistribuicao() {
		if _, err := a.banco.BuscarCertificadoEscritorio(ctx); errors.Is(err, store.ErrSemCertificado) {
			return errosCampo(map[string]string{"modo": "importe antes o certificado do escritório em Configurações"})
		}
	}
	// Trocar o certificado da emissão com notas saindo misturaria assinaturas no mesmo lote.
	if novo.ProcuracaoNaEmissao() != atual.ProcuracaoNaEmissao() {
		if n, err := a.banco.NotasEmAndamento(ctx, clienteID); err != nil {
			return falha(err)
		} else if n > 0 {
			return errosCampo(map[string]string{"emitirPorProcuracao": fmt.Sprintf(
				"há %s na fila ou esperando atenção: termine (ou corrija) antes de trocar o certificado da emissão",
				plural(n, "nota", "notas"))})
		}
	}
	if err := a.banco.SalvarAcessoGoverno(ctx, clienteID, novo); err != nil {
		return falha(err)
	}
	if novo != atual {
		_ = a.auditar(ctx, a.nomeDeQuem(), "Acesso ao governo alterado", cli.ID, 0, textoAcesso(novo))
	}
	a.acordarCaptador()
	return Resultado{OK: true}
}

func textoAcesso(ac clientes.AcessoGoverno) string {
	switch {
	case ac.ProcuracaoNaEmissao():
		return "procuração para o escritório, inclusive para emitir e cancelar (em teste)"
	case ac.ProcuracaoNaDistribuicao():
		return "procuração para o escritório (notas recebidas); emissão com o certificado do cliente"
	default:
		return "certificado do próprio cliente"
	}
}

// abrirCertificadoEscritorio decifra o .pfx do escritório só na memória.
func (a *App) abrirCertificadoEscritorio(ctx context.Context) (*cert.Certificado, error) {
	g, err := a.banco.BuscarCertificadoEscritorio(ctx)
	if errors.Is(err, store.ErrSemCertificado) {
		return nil, errors.New("o escritório ainda não tem certificado (Configurações → Certificado do escritório)")
	}
	if err != nil {
		return nil, err
	}
	pfx, err := a.cfg.Cofre.Decifrar(g.PFXCifrado, contextoPFXEscritorio)
	if err != nil {
		return nil, err
	}
	senha, err := a.cfg.Cofre.Decifrar(g.SenhaCifrada, contextoSenhaEscritorio)
	if err != nil {
		return nil, err
	}
	return cert.Abrir(pfx, string(senha))
}

// certificadoParaGoverno é o certificado que assina a DPS e os eventos e abre
// a conexão de emissão do cliente: o do próprio cliente ou, só com a opção
// "emitir por procuração" ligada, o do escritório.
func (a *App) certificadoParaGoverno(ctx context.Context, clienteID int64) (*cert.Certificado, error) {
	ac, err := a.banco.AcessoGoverno(ctx, clienteID)
	if err != nil {
		return nil, err
	}
	if ac.ProcuracaoNaEmissao() {
		return a.abrirCertificadoEscritorio(ctx)
	}
	return a.abrirCertificado(ctx, clienteID)
}

// qualCertificado descreve, para o registro de uso, o certificado da emissão.
func (a *App) qualCertificado(ctx context.Context, clienteID int64) string {
	info, err := a.certificadoInfo(ctx, clienteID)
	if err != nil || info == nil {
		return ""
	}
	quem := "certificado de " + info.Titular
	if info.Procuracao {
		quem = "procuração: certificado do escritório (" + info.Titular + ")"
	}
	return fmt.Sprintf("%s, emitido por %s, válido até %s", quem, info.Emissor, info.ValidoAte.Format("02/01/2006"))
}

// certificadoEmissaoInfo: o resumo do certificado que vale para emitir
// (pendências, selo, revisão). Com emissão por procuração, o do escritório.
func (a *App) certificadoEmissaoInfo(ctx context.Context, clienteID int64) (info *clientes.Certificado, porProcuracao bool, err error) {
	ac, err := a.banco.AcessoGoverno(ctx, clienteID)
	if err != nil {
		return nil, false, err
	}
	if !ac.ProcuracaoNaEmissao() {
		return nil, false, nil
	}
	g, err := a.banco.BuscarCertificadoEscritorio(ctx)
	if errors.Is(err, store.ErrSemCertificado) {
		return nil, true, nil
	}
	if err != nil {
		return nil, true, err
	}
	return &g.Certificado, true, nil
}

// testarProcuracao completa o "Testar conexão" de quem usa procuração:
// consulta a distribuição pelo cliente com o certificado do escritório e,
// com emissão por procuração, assina uma DPS de teste e pergunta à Sefin
// pela próxima DPS (nada é emitido).
func (a *App) testarProcuracao(ctx context.Context, cli *clientes.Cliente, ac clientes.AcessoGoverno) (ok bool, detalhes []string) {
	c, err := a.abrirCertificadoEscritorio(ctx)
	if err != nil {
		return false, []string{err.Error()}
	}
	op := a.cfg.OpcoesSefin(cli.Ambiente)
	op.UserAgent = "nfse-emissor/" + a.cfg.Versao
	sf, err := sefin.Novo(c.TLS(), op)
	if err != nil {
		return false, []string{err.Error()}
	}
	a.relogio.usar(sf)
	ok = true
	est, _ := a.banco.EstadoCaptura(ctx, cli.ID, cli.Ambiente)
	switch lote, err := sf.Distribuicao(cli.CNPJ).Buscar(ctx, est.UltimoNSU); {
	case err != nil:
		ok = false
		detalhes = append(detalhes, "Procuração na distribuição (notas recebidas): "+explicarFalhaRecebidas(err))
	case len(lote.Documentos) > 0:
		detalhes = append(detalhes, fmt.Sprintf("Procuração aceita na distribuição: %s esperando a próxima busca.",
			plural(len(lote.Documentos), "documento novo", "documentos novos")))
	default:
		detalhes = append(detalhes, "Procuração aceita na distribuição (nenhum documento novo agora).")
	}
	if !ac.ProcuracaoNaEmissao() {
		return ok, detalhes
	}
	// Emissão por procuração (em teste): assina localmente uma DPS de exemplo
	// com o certificado do escritório e pergunta pela próxima DPS (HEAD /dps).
	prox, err := a.banco.ProximoNumero(ctx, cli.CNPJ, cli.Municipio, cli.Serie)
	if err != nil {
		return false, append(detalhes, err.Error())
	}
	_, servicos, _, _ := a.dadosCliente(ctx, cli.ID)
	servico := clientes.Servico{CodigoTributacaoNacional: "060101", Descricao: "Teste de conexão (não enviada)"}
	for _, s := range servicos {
		if s.Padrao {
			servico = s
		}
	}
	agora := a.cfg.Agora()
	_, _, err = emissao.Preparar(emissao.DPS(emissao.Entrada{Cliente: *cli, Servico: servico, Numero: prox, Agora: agora,
		VersaoAplicativo: "nfse-emissor " + a.cfg.Versao,
		Nota:             notas.Nota{DataServico: agora.In(dps.FusoBrasilia), Valor: 1}}), c)
	if err != nil {
		ok = false
		detalhes = append(detalhes, "A DPS assinada com o certificado do escritório não passou na conferência local: "+err.Error())
	} else {
		detalhes = append(detalhes, "DPS de teste assinada com o certificado do escritório e conferida (assinatura e XSD); nada foi enviado.")
	}
	ctxSefin, cancelar := context.WithTimeout(ctx, 30*time.Second)
	defer cancelar()
	if _, err := sf.DPSExiste(ctxSefin, dps.ID(cli.Municipio, cli.CNPJ, cli.Serie, prox)); err != nil {
		ok = false
		detalhes = append(detalhes, "A Sefin não aceitou a consulta de DPS com o certificado do escritório: "+err.Error())
	} else {
		detalhes = append(detalhes, "A Sefin aceitou a conexão do escritório na API de emissão (consulta de DPS).")
	}
	return ok, append(detalhes, AvisoEmissaoProcuracao)
}

// avisoCertificadoEscritorio: o certificado do escritório perto de vencer ou
// vencido (como os dos clientes), só se algum cliente usa a procuração.
func (a *App) avisoCertificadoEscritorio(ctx context.Context, agora time.Time) []AvisoDoDia {
	g, err := a.banco.BuscarCertificadoEscritorio(ctx)
	if err != nil {
		return nil
	}
	n, err := a.banco.ClientesPorProcuracao(ctx)
	if err != nil || n == 0 {
		return nil
	}
	info := g.Certificado
	info.Procuracao = false
	switch clientes.Situacao(&info, info.CNPJ, agora) {
	case clientes.CertificadoVenceEmBreve:
		dias := int(info.ValidoAte.Sub(agora).Hours() / 24)
		return []AvisoDoDia{{Tela: "configuracoes", Texto: fmt.Sprintf("O certificado do escritório vence em %d dias (%s): "+
			"renove antes para a procuração continuar funcionando (%s).", dias, formato.Data(info.ValidoAte), plural(n, "cliente usa", "clientes usam"))}}
	case clientes.CertificadoVencido:
		return []AvisoDoDia{{Tela: "configuracoes", Grave: true, Texto: fmt.Sprintf("O certificado do escritório venceu em %s: "+
			"a procuração parou (%s). Importe o novo em Configurações.", formato.Data(info.ValidoAte), plural(n, "cliente usa", "clientes usam"))}}
	}
	return nil
}

func resumoEscritorio(info *clientes.Certificado, agora time.Time) *CertificadoEscritorioResumo {
	r := &CertificadoEscritorioResumo{Titular: info.Titular, Emissor: info.Emissor, ValidoAte: formato.Data(info.ValidoAte),
		Tipo: "e-CNPJ", Documento: formatarDocumento(info.CNPJ)}
	if len(info.CNPJ) == 11 {
		r.Tipo = "e-CPF"
	}
	p := *info
	p.Procuracao = false // aqui é o certificado em si, não o de um cliente
	r.Selo = selo(&p, p.CNPJ, agora)
	return r
}
