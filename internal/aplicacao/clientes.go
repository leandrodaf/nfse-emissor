package aplicacao

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"github.com/leandrodaf/nfse-emissor/internal/acesso"
	"strconv"
	"strings"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/ambiente"
	"github.com/leandrodaf/nfse-emissor/internal/cert"
	"github.com/leandrodaf/nfse-emissor/internal/clientes"
	"github.com/leandrodaf/nfse-emissor/internal/das"
	"github.com/leandrodaf/nfse-emissor/internal/documento"
	"github.com/leandrodaf/nfse-emissor/internal/dps"
	"github.com/leandrodaf/nfse-emissor/internal/formato"
	"github.com/leandrodaf/nfse-emissor/internal/sefin"
	"github.com/leandrodaf/nfse-emissor/internal/store"
)

// Selo do certificado na lista: cor e texto já decididos aqui.
type Selo struct {
	Cor   string `json:"cor"` // verde | amarelo | vermelho
	Texto string `json:"texto"`
}

// ClienteResumo é uma linha da lista de clientes.
type ClienteResumo struct {
	ID            int64    `json:"id"`
	RazaoSocial   string   `json:"razaoSocial"`
	CNPJ          string   `json:"cnpj"`
	Regime        string   `json:"regime"`
	Certificado   Selo     `json:"certificado"`
	NotasNoMes    int      `json:"notasNoMes"`
	UltimaEmissao string   `json:"ultimaEmissao"`
	Pronto        bool     `json:"pronto"`
	Pendencias    []string `json:"pendencias"`
}

// ListarClientes devolve a lista, filtrada por nome ou CNPJ quando busca não é vazia.
func (a *App) ListarClientes(busca string) ([]ClienteResumo, error) {
	if err := a.pronto(); err != nil {
		return nil, err
	}
	ctx := a.ctx
	lista, err := a.banco.ListarClientes(ctx)
	if err != nil {
		return nil, err
	}
	agora := a.cfg.Agora()
	inicioMes := inicioDoMes(agora)
	termo := strings.ToLower(strings.TrimSpace(busca))
	termoDoc := documento.Limpar(busca)

	saida := make([]ClienteResumo, 0, len(lista))
	for _, c := range lista {
		if termo != "" && !strings.Contains(strings.ToLower(c.RazaoSocial), termo) &&
			(termoDoc == "" || !strings.Contains(c.CNPJ, termoDoc)) {
			continue
		}
		servicos, err := a.banco.ListarServicos(ctx, c.ID)
		if err != nil {
			return nil, err
		}
		certInfo, err := a.certificadoInfo(ctx, c.ID)
		if err != nil {
			return nil, err
		}
		notas, err := a.banco.ResumirNotas(ctx, c.CNPJ, inicioMes)
		if err != nil {
			return nil, err
		}
		pend := clientes.Pendencias(c, servicos, certInfo, agora)
		saida = append(saida, ClienteResumo{
			ID: c.ID, RazaoSocial: c.RazaoSocial, CNPJ: formato.CNPJ(c.CNPJ),
			Regime: nomeRegime(c.Regime), Certificado: selo(certInfo, c.CNPJ, agora),
			NotasNoMes: notas.NoMes, UltimaEmissao: formato.Data(notas.UltimaEmissao),
			Pronto: len(pend) == 0, Pendencias: orVazio(pend),
		})
	}
	return saida, nil
}

// CertificadoResumo é o que a aba Certificado mostra.
type CertificadoResumo struct {
	Titular   string `json:"titular"`
	Emissor   string `json:"emissor"`
	CNPJ      string `json:"cnpj"`
	ValidoAte string `json:"validoAte"`
	Selo      Selo   `json:"selo"`
}

// ServicoForm é um serviço como a tela edita (valores em texto).
type ServicoForm struct {
	ID                       int64  `json:"id"`
	Apelido                  string `json:"apelido"`
	CodigoTributacaoNacional string `json:"codigoTributacaoNacional"`
	CodigoNBS                string `json:"codigoNBS"`
	Descricao                string `json:"descricao"`
	ValorPadrao              string `json:"valorPadrao"`
	// ValorExibicao é só para mostrar ("R$ 85,00" ou "—"); ignorado ao salvar.
	ValorExibicao string `json:"valorExibicao"`
	Padrao        bool   `json:"padrao"`
	// IBS/CBS (Reforma Tributária): os três juntos ou nenhum.
	CIndOp     string `json:"cIndOp"`
	CST        string `json:"cst"`
	CClassTrib string `json:"cClassTrib"`
}

// ClienteForm é o cadastro como a tela edita (valores em texto).
type ClienteForm struct {
	ID                   int64  `json:"id"`
	CNPJ                 string `json:"cnpj"`
	RazaoSocial          string `json:"razaoSocial"`
	InscricaoMunicipal   string `json:"inscricaoMunicipal"`
	Email                string `json:"email"`
	Telefone             string `json:"telefone"`
	Municipio            string `json:"municipio"`
	Regime               string `json:"regime"`   // "mei" | "meepp"
	Apuracao             string `json:"apuracao"` // "1" | "2" | "3" (só ME/EPP)
	PercentualTributosSN string `json:"percentualTributosSN"`
	Serie                string `json:"serie"`
	ProximoNumero        string `json:"proximoNumero"`
	// LimiteAnual (vazio = o do regime) e AlertaLimite (% em que a revisão pergunta; vazio = 80).
	LimiteAnual  string `json:"limiteAnual"`
	AlertaLimite string `json:"alertaLimite"`
	// IssRetido: tomador empresa retém o ISS (só ME/EPP); AliquotaISS em "2,50".
	IssRetido   bool   `json:"issRetido"`
	AliquotaISS string `json:"aliquotaISS"`
	// SalaoParceiro: o cliente é salão-parceiro (profissionais na aba Tributação).
	SalaoParceiro bool `json:"salaoParceiro"`
	// AnexoSimples: "III" ou "V" (só ME/EPP), para a estimativa do DAS.
	AnexoSimples string `json:"anexoSimples"`
}

// ClienteDetalhe é tudo o que o cadastro em abas precisa.
type ClienteDetalhe struct {
	Form        ClienteForm        `json:"form"`
	Ambiente    InfoAmbiente       `json:"ambiente"`
	Certificado *CertificadoResumo `json:"certificado"`
	Servicos    []ServicoForm      `json:"servicos"`
	Pendencias  []string           `json:"pendencias"`
}

// NovoCliente devolve o formulário em branco com os padrões (Diadema, série 1, MEI).
func (a *App) NovoCliente() ClienteForm {
	return ClienteForm{Municipio: clientes.MunicipioPadrao, Regime: "mei", Apuracao: "1", Serie: "1", ProximoNumero: "1",
		AnexoSimples: string(das.AnexoIII)}
}

// ObterCliente devolve o cadastro completo para as abas.
func (a *App) ObterCliente(id int64) (*ClienteDetalhe, error) {
	if err := a.pronto(); err != nil {
		return nil, err
	}
	ctx := a.ctx
	c, err := a.banco.BuscarCliente(ctx, id)
	if err != nil {
		return nil, err
	}
	servicos, err := a.banco.ListarServicos(ctx, id)
	if err != nil {
		return nil, err
	}
	certInfo, err := a.certificadoInfo(ctx, id)
	if err != nil {
		return nil, err
	}
	proximo, err := a.banco.ProximoNumero(ctx, c.CNPJ, c.Municipio, c.Serie)
	if err != nil {
		return nil, err
	}
	d := &ClienteDetalhe{
		Form:       paraForm(c, proximo),
		Ambiente:   a.infoAmbiente(c.Ambiente),
		Servicos:   make([]ServicoForm, 0, len(servicos)),
		Pendencias: orVazio(clientes.Pendencias(*c, servicos, certInfo, a.cfg.Agora())),
	}
	// A aba Certificado mostra o do próprio cliente (o do escritório fica em Configurações).
	if proprio, err := a.certificadoProprioInfo(ctx, id); err != nil {
		return nil, err
	} else if proprio != nil {
		d.Certificado = resumoCertificado(proprio, c.CNPJ, a.cfg.Agora())
	}
	for _, s := range servicos {
		d.Servicos = append(d.Servicos, paraServicoForm(s))
	}
	return d, nil
}

// ResultadoSalvar traz o ID gravado e os erros por campo, se houver.
type ResultadoSalvar struct {
	Resultado
	ID int64 `json:"id"`
}

// SalvarCliente valida e grava o cadastro (aba Dados e aba Tributação).
func (a *App) SalvarCliente(f ClienteForm) ResultadoSalvar {
	if err := a.exigir(acesso.Clientes); err != nil {
		return ResultadoSalvar{Resultado: falha(err)}
	}
	if err := a.pronto(); err != nil {
		return ResultadoSalvar{Resultado: falha(err)}
	}
	ctx := a.ctx
	c, erros := doForm(f)
	if e := c.Normalizar(); e != nil {
		for k, v := range e {
			if _, ja := erros[k]; !ja {
				erros[k] = v
			}
		}
	}
	proximo, errProx := strconv.ParseInt(strings.TrimSpace(f.ProximoNumero), 10, 64)
	if f.ProximoNumero != "" && (errProx != nil || proximo < 1) {
		erros["proximoNumero"] = "informe um número inteiro a partir de 1"
	}
	if len(erros) > 0 {
		return ResultadoSalvar{Resultado: errosCampo(erros)}
	}

	if err := a.banco.SalvarCliente(ctx, c); err != nil {
		switch {
		case errors.Is(err, store.ErrCNPJDuplicado), errors.Is(err, store.ErrCNPJComNotas):
			return ResultadoSalvar{Resultado: errosCampo(map[string]string{"cnpj": err.Error()})}
		}
		return ResultadoSalvar{Resultado: falha(err)}
	}

	if f.ProximoNumero != "" {
		atual, err := a.banco.ProximoNumero(ctx, c.CNPJ, c.Municipio, c.Serie)
		if err != nil {
			return ResultadoSalvar{Resultado: falha(err), ID: c.ID}
		}
		if proximo != atual {
			if err := a.banco.AjustarProximoNumero(ctx, c.CNPJ, c.Municipio, c.Serie, proximo); err != nil {
				return ResultadoSalvar{ID: c.ID, Resultado: errosCampo(map[string]string{"proximoNumero": err.Error()})}
			}
		}
	}
	return ResultadoSalvar{Resultado: Resultado{OK: true}, ID: c.ID}
}

// SalvarServico valida e grava um serviço do cliente.
func (a *App) SalvarServico(clienteID int64, f ServicoForm) ResultadoSalvar {
	if err := a.exigir(acesso.Clientes); err != nil {
		return ResultadoSalvar{Resultado: falha(err)}
	}
	if err := a.pronto(); err != nil {
		return ResultadoSalvar{Resultado: falha(err)}
	}
	s := clientes.Servico{
		ID: f.ID, ClienteID: clienteID, Apelido: f.Apelido, CodigoTributacaoNacional: f.CodigoTributacaoNacional,
		CodigoNBS: f.CodigoNBS, Descricao: f.Descricao, Padrao: f.Padrao,
		CIndOp: f.CIndOp, CST: f.CST, CClassTrib: f.CClassTrib,
	}
	erros := map[string]string{}
	if v := strings.TrimSpace(f.ValorPadrao); v != "" {
		n, err := formato.LerCentesimos(v)
		if err != nil {
			erros["valorPadrao"] = err.Error()
		} else {
			c := dps.Centavos(n)
			s.ValorPadrao = &c
		}
	}
	if e := s.Normalizar(); e != nil {
		for k, v := range e {
			if _, ja := erros[k]; !ja {
				erros[k] = v
			}
		}
	}
	if len(erros) > 0 {
		return ResultadoSalvar{Resultado: errosCampo(erros)}
	}
	// O primeiro serviço do cliente já entra como padrão.
	if lista, err := a.banco.ListarServicos(a.ctx, clienteID); err == nil && len(lista) == 0 {
		s.Padrao = true
	}
	if err := a.banco.SalvarServico(a.ctx, &s); err != nil {
		if errors.Is(err, store.ErrApelidoDuplicado) {
			return ResultadoSalvar{Resultado: errosCampo(map[string]string{"apelido": err.Error()})}
		}
		return ResultadoSalvar{Resultado: falha(err)}
	}
	return ResultadoSalvar{Resultado: Resultado{OK: true}, ID: s.ID}
}

// RemoverServico apaga um serviço do cadastro.
func (a *App) RemoverServico(clienteID, servicoID int64) Resultado {
	if err := a.exigir(acesso.Clientes); err != nil {
		return falha(err)
	}
	if err := a.pronto(); err != nil {
		return falha(err)
	}
	if err := a.banco.RemoverServico(a.ctx, clienteID, servicoID); err != nil {
		return falha(err)
	}
	return Resultado{OK: true}
}

// tamanhoMaximoPFX: um .pfx de A1 tem poucos KB; acima disso não é certificado.
const tamanhoMaximoPFX = 256 << 10

// ResultadoCertificado: o resumo, se passou, ou a lista do que falhou.
type ResultadoCertificado struct {
	OK          bool               `json:"ok"`
	Certificado *CertificadoResumo `json:"certificado,omitempty"`
	// Falhas são os itens da validação que não passaram (nada é guardado).
	Falhas []string `json:"falhas,omitempty"`
	Erro   string   `json:"erro,omitempty"`
}

// ImportarCertificado valida o .pfx contra o cliente e, se passar, guarda
// cifrado no cofre. Se falhar, diz o que falhou e não guarda nada.
func (a *App) ImportarCertificado(clienteID int64, pfxBase64, senha string) ResultadoCertificado {
	if err := a.exigir(acesso.Certificados); err != nil {
		return ResultadoCertificado{Falhas: []string{err.Error()}}
	}
	if err := a.pronto(); err != nil {
		return ResultadoCertificado{Erro: err.Error()}
	}
	ctx := a.ctx
	cli, err := a.banco.BuscarCliente(ctx, clienteID)
	if err != nil {
		return ResultadoCertificado{Erro: err.Error()}
	}
	pfx, err := lerPFX(pfxBase64)
	if err != nil {
		return ResultadoCertificado{Falhas: []string{err.Error()}}
	}
	c, err := cert.Abrir(pfx, senha)
	if err != nil {
		return ResultadoCertificado{Falhas: []string{err.Error()}}
	}
	if err := c.Validar(cert.Opcoes{CNPJEsperado: cli.CNPJ, Agora: a.cfg.Agora(), ICP: a.cfg.ICP}); err != nil {
		if ev, ok := errors.AsType[*cert.ErroValidacao](err); ok {
			return ResultadoCertificado{Falhas: ev.Itens}
		}
		return ResultadoCertificado{Falhas: []string{err.Error()}}
	}

	pfxCifrado, err := a.cfg.Cofre.Cifrar(pfx, contextoPFX(clienteID))
	if err != nil {
		return ResultadoCertificado{Erro: err.Error()}
	}
	senhaCifrada, err := a.cfg.Cofre.Cifrar([]byte(senha), contextoSenha(clienteID))
	if err != nil {
		return ResultadoCertificado{Erro: err.Error()}
	}
	info := clientes.Certificado{Titular: c.Titular(), Emissor: c.Emissor(), CNPJ: c.CNPJ,
		ValidoDe: c.Folha.NotBefore, ValidoAte: c.Folha.NotAfter}
	if err := a.banco.SalvarCertificado(ctx, clienteID, store.CertificadoGuardado{
		Certificado: info, PFXCifrado: pfxCifrado, SenhaCifrada: senhaCifrada,
	}); err != nil {
		return ResultadoCertificado{Erro: err.Error()}
	}
	_ = a.auditar(ctx, a.nomeDeQuem(), "Certificado importado", clienteID, 0,
		fmt.Sprintf("%s, emitido por %s, válido até %s", info.Titular, info.Emissor, info.ValidoAte.Format("02/01/2006")))
	return ResultadoCertificado{OK: true, Certificado: resumoCertificado(&info, cli.CNPJ, a.cfg.Agora())}
}

// Sugestao vinda do certificado para preencher um cliente novo.
type Sugestao struct {
	Resultado
	CNPJ        string `json:"cnpj"`
	RazaoSocial string `json:"razaoSocial"`
}

// SugerirDoCertificado lê o .pfx (sem guardar nada) e devolve CNPJ e razão
// social do titular, para começar um cadastro a partir do certificado.
func (a *App) SugerirDoCertificado(pfxBase64, senha string) Sugestao {
	if err := a.exigir(acesso.Certificados); err != nil {
		return Sugestao{Resultado: falha(err)}
	}
	if err := a.pronto(); err != nil {
		return Sugestao{Resultado: falha(err)}
	}
	pfx, err := lerPFX(pfxBase64)
	if err != nil {
		return Sugestao{Resultado: falha(err)}
	}
	c, err := cert.Abrir(pfx, senha)
	if err != nil {
		return Sugestao{Resultado: falha(err)}
	}
	if c.CNPJ == "" {
		return Sugestao{Resultado: falha(errors.New("o certificado não traz CNPJ (não é e-CNPJ)"))}
	}
	// No e-CNPJ o CN é "RAZAO SOCIAL:CNPJ".
	razao, _, _ := strings.Cut(c.Titular(), ":")
	return Sugestao{Resultado: Resultado{OK: true}, CNPJ: formato.CNPJ(c.CNPJ), RazaoSocial: strings.TrimSpace(razao)}
}

// ResultadoConexao do botão "Testar conexão".
type ResultadoConexao struct {
	OK       bool     `json:"ok"`
	Titulo   string   `json:"titulo"`
	Detalhes []string `json:"detalhes"`
}

// TestarConexao conecta no ambiente do cliente com o certificado dele e
// consulta o convênio do município. Não emite nada.
func (a *App) TestarConexao(clienteID int64) ResultadoConexao {
	return a.testarConexaoEm(clienteID, 0)
}

// testarConexaoEm faz o teste num ambiente escolhido (0 = o ambiente atual
// do cliente), sem trocar o ambiente gravado no cadastro. Serve para conferir
// a produção quando a produção restrita do município está fora do ar. Não
// emite nada.
func (a *App) testarConexaoEm(clienteID int64, amb ambiente.Ambiente) ResultadoConexao {
	if err := a.pronto(); err != nil {
		return ResultadoConexao{Titulo: err.Error()}
	}
	ctx, cancelar := context.WithTimeout(a.ctx, 45*time.Second)
	defer cancelar()

	cli, err := a.banco.BuscarCliente(ctx, clienteID)
	if err != nil {
		return ResultadoConexao{Titulo: err.Error()}
	}
	if amb != 0 && !amb.Valido() {
		return ResultadoConexao{Titulo: "ambiente desconhecido"}
	}
	if amb != 0 && amb != cli.Ambiente {
		// Cópia: o cadastro do cliente continua no ambiente dele.
		copia := *cli
		copia.Ambiente = amb
		cli = &copia
	}
	ac, err := a.banco.AcessoGoverno(ctx, clienteID)
	if err != nil {
		return ResultadoConexao{Titulo: err.Error()}
	}
	// Procuração só para as notas recebidas e o cliente sem certificado: testa só a procuração.
	if _, errProprio := a.banco.BuscarCertificado(ctx, clienteID); ac.ProcuracaoNaDistribuicao() && !ac.ProcuracaoNaEmissao() &&
		errors.Is(errProprio, store.ErrSemCertificado) {
		ok, detalhes := a.testarProcuracao(ctx, cli, ac)
		defer a.conferirRelogio()
		titulo := "Procuração OK com o Sistema Nacional (" + a.infoAmbiente(cli.Ambiente).Rotulo + ")"
		if !ok {
			titulo = "A procuração não funcionou (" + a.infoAmbiente(cli.Ambiente).Rotulo + ")"
		}
		return ResultadoConexao{OK: ok, Titulo: titulo, Detalhes: detalhes}
	}
	c, err := a.certificadoParaGoverno(ctx, clienteID)
	if err != nil {
		return ResultadoConexao{Titulo: "Não deu para usar o certificado", Detalhes: []string{err.Error()}}
	}
	op := a.cfg.OpcoesSefin(cli.Ambiente)
	op.UserAgent = "nfse-emissor/" + a.cfg.Versao
	sf, err := sefin.Novo(c.TLS(), op)
	if err != nil {
		return ResultadoConexao{Titulo: "Não deu para preparar a conexão", Detalhes: []string{err.Error()}}
	}
	a.relogio.usar(sf)
	defer a.conferirRelogio()
	conv, err := sf.ConsultarConvenio(ctx, cli.Municipio)
	if err != nil {
		return ResultadoConexao{Titulo: "A conexão com o governo falhou (" + a.infoAmbiente(cli.Ambiente).Rotulo + ")",
			Detalhes: explicarFalhaConexao(err)}
	}
	r := ResultadoConexao{
		OK:     true,
		Titulo: "Conexão OK com o Sistema Nacional (" + a.infoAmbiente(cli.Ambiente).Rotulo + ")",
		Detalhes: append([]string{
			fmt.Sprintf("Município %s: convênio %s", cli.Municipio, conv.TipoConvenioTexto()),
			"Aderente ao ambiente nacional: " + conv.AderenteAmbienteNacional.String(),
			"Aderente ao emissor nacional: " + conv.AderenteEmissorNacional.String(),
		}, append(avisoEmissorNacional(cli, conv), avisoRelogio(sf)...)...),
	}
	if ac.ProcuracaoNaDistribuicao() {
		ok, detalhes := a.testarProcuracao(ctx, cli, ac)
		r.Detalhes = append(r.Detalhes, detalhes...)
		if !ok {
			r.OK, r.Titulo = false, "A conexão abriu, mas a procuração não funcionou ("+a.infoAmbiente(cli.Ambiente).Rotulo+")"
		}
	}
	if r.OK && cli.Ambiente == ambiente.Producao {
		a.marcarProducaoTestada(cli.ID)
	}
	return r
}

// validadeTesteProducao: por quanto tempo um teste de conexão OK em produção
// vale no lugar da nota de teste para passar o cliente para produção.
const validadeTesteProducao = 24 * time.Hour

func (a *App) marcarProducaoTestada(clienteID int64) {
	a.producaoTestadaMu.Lock()
	defer a.producaoTestadaMu.Unlock()
	if a.producaoTestada == nil {
		a.producaoTestada = map[int64]time.Time{}
	}
	a.producaoTestada[clienteID] = a.cfg.Agora()
}

// producaoTestadaRecente diz se houve teste de conexão OK em produção para o
// cliente dentro da validade.
func (a *App) producaoTestadaRecente(clienteID int64) bool {
	a.producaoTestadaMu.Lock()
	defer a.producaoTestadaMu.Unlock()
	quando, ok := a.producaoTestada[clienteID]
	return ok && a.cfg.Agora().Sub(quando) < validadeTesteProducao
}

// avisoEmissorNacional explica a regra E0039 quando o município não aderiu ao
// emissor nacional: MEI e ME/EPP com apuração pelo Simples (desde 01/11/2026)
// podem emitir mesmo assim.
func avisoEmissorNacional(c *clientes.Cliente, conv *sefin.Convenio) []string {
	if conv.AderenteEmissorNacional == 1 {
		return nil
	}
	switch {
	case c.Regime == dps.MEI:
		return []string{"O município não aderiu ao emissor nacional, mas MEI pode emitir por ele (regra E0039)."}
	case c.Regime == dps.MEEPP && c.Apuracao == dps.ApuracaoTudoPeloSN:
		return []string{"O município não aderiu ao emissor nacional, mas ME/EPP com apuração pelo Simples pode emitir por ele desde 01/11/2026 (regra E0039)."}
	default:
		return []string{"Atenção: o município não aderiu ao emissor nacional e este regime de apuração não está na exceção da regra E0039; as notas podem ser recusadas."}
	}
}

func explicarFalhaConexao(err error) []string {
	switch {
	case errors.Is(err, sefin.ErrAcessoNegado):
		return []string{"O governo recusou o certificado.", "Confira se é o e-CNPJ A1 da empresa, dentro da validade, e se a empresa tem acesso ao Emissor Nacional.", err.Error()}
	case errors.Is(err, sefin.ErrSemResposta):
		return []string{"O governo não respondeu. Confira a internet e tente de novo em alguns minutos.", err.Error()}
	case errors.Is(err, sefin.ErrSemConvenio):
		return []string{"O município não tem convênio com o Sistema Nacional NFS-e.", err.Error()}
	default:
		return []string{err.Error()}
	}
}

// abrirCertificado decifra o .pfx e a senha só na memória.
func (a *App) abrirCertificado(ctx context.Context, clienteID int64) (*cert.Certificado, error) {
	g, err := a.banco.BuscarCertificado(ctx, clienteID)
	if err != nil {
		return nil, err
	}
	pfx, err := a.cfg.Cofre.Decifrar(g.PFXCifrado, contextoPFX(clienteID))
	if err != nil {
		return nil, err
	}
	senha, err := a.cfg.Cofre.Decifrar(g.SenhaCifrada, contextoSenha(clienteID))
	if err != nil {
		return nil, err
	}
	return cert.Abrir(pfx, string(senha))
}

// certificadoInfo é o resumo do certificado que vale para emitir: o do
// cliente ou, com emissão por procuração (em teste), o do escritório.
func (a *App) certificadoInfo(ctx context.Context, clienteID int64) (*clientes.Certificado, error) {
	if info, procuracao, err := a.certificadoEmissaoInfo(ctx, clienteID); err != nil || procuracao {
		return info, err
	}
	return a.certificadoProprioInfo(ctx, clienteID)
}

// certificadoProprioInfo é o resumo do certificado do próprio cliente (nil se não há).
func (a *App) certificadoProprioInfo(ctx context.Context, clienteID int64) (*clientes.Certificado, error) {
	g, err := a.banco.BuscarCertificado(ctx, clienteID)
	if errors.Is(err, store.ErrSemCertificado) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &g.Certificado, nil
}

func contextoPFX(clienteID int64) string   { return fmt.Sprintf("cliente:%d:pfx", clienteID) }
func contextoSenha(clienteID int64) string { return fmt.Sprintf("cliente:%d:senha", clienteID) }

func lerPFX(b64 string) ([]byte, error) {
	// Aceita "data:...;base64,XXXX" (vindo de um FileReader) ou só o base64.
	if _, depois, ok := strings.Cut(b64, ";base64,"); ok {
		b64 = depois
	}
	if len(b64) > tamanhoMaximoPFX*4/3+4 {
		return nil, errors.New("o arquivo é grande demais para ser um certificado A1 (.pfx)")
	}
	pfx, err := base64.StdEncoding.DecodeString(strings.TrimSpace(b64))
	if err != nil || len(pfx) == 0 {
		return nil, errors.New("não foi possível ler o arquivo do certificado")
	}
	return pfx, nil
}

func selo(info *clientes.Certificado, cnpj string, agora time.Time) Selo {
	switch clientes.Situacao(info, cnpj, agora) {
	case clientes.CertificadoOK:
		if info.Procuracao {
			return Selo{Cor: "verde", Texto: "procuração · válido até " + formato.Data(info.ValidoAte)}
		}
		return Selo{Cor: "verde", Texto: "válido até " + formato.Data(info.ValidoAte)}
	case clientes.CertificadoVenceEmBreve:
		dias := int(info.ValidoAte.Sub(agora).Hours() / 24)
		return Selo{Cor: "amarelo", Texto: fmt.Sprintf("vence em %d dias (%s)", dias, formato.Data(info.ValidoAte))}
	case clientes.CertificadoVencido:
		return Selo{Cor: "vermelho", Texto: "vencido em " + formato.Data(info.ValidoAte)}
	case clientes.CertificadoOutroCNPJ:
		return Selo{Cor: "vermelho", Texto: "de outro CNPJ (" + formato.CNPJ(info.CNPJ) + ")"}
	default:
		return Selo{Cor: "vermelho", Texto: "sem certificado"}
	}
}

func resumoCertificado(info *clientes.Certificado, cnpj string, agora time.Time) *CertificadoResumo {
	return &CertificadoResumo{Titular: info.Titular, Emissor: info.Emissor, CNPJ: formato.CNPJ(info.CNPJ),
		ValidoAte: formato.Data(info.ValidoAte), Selo: selo(info, cnpj, agora)}
}

func nomeRegime(r dps.Regime) string {
	if r == dps.MEEPP {
		return "ME/EPP"
	}
	return "MEI"
}

func paraForm(c *clientes.Cliente, proximo int64) ClienteForm {
	f := ClienteForm{
		ID: c.ID, CNPJ: formato.CNPJ(c.CNPJ), RazaoSocial: c.RazaoSocial, InscricaoMunicipal: c.InscricaoMunicipal,
		Email: c.Email, Telefone: c.Telefone, Municipio: c.Municipio, Regime: "mei", Apuracao: "1",
		Serie: strconv.Itoa(c.Serie), ProximoNumero: strconv.FormatInt(proximo, 10), AnexoSimples: string(das.AnexoIII),
	}
	if c.LimiteAnual > 0 {
		f.LimiteAnual = formato.Reais(int64(c.LimiteAnual))[len("R$ "):]
	}
	if c.AlertaLimite > 0 {
		f.AlertaLimite = strconv.Itoa(c.AlertaLimite)
	}
	if c.ISSRetido {
		f.IssRetido, f.AliquotaISS = true, formato.Decimal(int64(c.AliquotaISS))
	}
	f.SalaoParceiro = c.SalaoParceiro
	if c.Regime == dps.MEEPP {
		f.Regime = "meepp"
		f.Apuracao = strconv.Itoa(int(c.Apuracao))
		if c.AnexoSimples != "" {
			f.AnexoSimples = string(c.AnexoSimples)
		}
		if c.PercentualTributosSN != nil {
			f.PercentualTributosSN = formato.Decimal(int64(*c.PercentualTributosSN))
		}
	}
	return f
}

// doForm converte o texto da tela no cliente; erros de formato vão por campo.
func doForm(f ClienteForm) (*clientes.Cliente, map[string]string) {
	erros := map[string]string{}
	c := &clientes.Cliente{
		ID: f.ID, CNPJ: f.CNPJ, RazaoSocial: f.RazaoSocial, InscricaoMunicipal: f.InscricaoMunicipal,
		Email: f.Email, Telefone: f.Telefone, Municipio: strings.TrimSpace(f.Municipio),
	}
	switch f.Regime {
	case "mei":
		c.Regime = dps.MEI
	case "meepp":
		c.Regime = dps.MEEPP
		if n, err := strconv.Atoi(f.Apuracao); err == nil {
			c.Apuracao = dps.RegimeApuracao(n)
		}
		c.AnexoSimples = das.Anexo(strings.TrimSpace(f.AnexoSimples))
		if v := strings.TrimSpace(f.PercentualTributosSN); v != "" {
			n, err := formato.LerCentesimos(v)
			if err != nil {
				erros["percentualTributosSN"] = "use o formato 6,00"
			} else {
				p := dps.Percentual(n)
				c.PercentualTributosSN = &p
			}
		}
	}
	if v := strings.TrimSpace(f.LimiteAnual); v != "" {
		n, err := formato.LerCentesimos(v)
		if err != nil || n <= 0 {
			erros["limiteAnual"] = "informe o limite em reais (ex.: 81.000,00) ou deixe vazio para usar o do regime"
		} else {
			c.LimiteAnual = dps.Centavos(n)
		}
	}
	if v := strings.TrimSpace(f.AlertaLimite); v != "" {
		n, err := strconv.Atoi(strings.TrimSuffix(v, "%"))
		if err != nil || n < 1 || n > 100 {
			erros["alertaLimite"] = "um percentual de 1 a 100"
		} else {
			c.AlertaLimite = n
		}
	}
	c.SalaoParceiro = f.SalaoParceiro
	c.ISSRetido = f.IssRetido && c.Regime == dps.MEEPP
	if c.ISSRetido {
		if n, err := formato.LerCentesimos(strings.TrimSpace(f.AliquotaISS)); err == nil {
			c.AliquotaISS = dps.Percentual(n)
		}
	}
	if s := strings.TrimSpace(f.Serie); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil {
			erros["serie"] = "a série é um número de 1 a 49999"
		}
		c.Serie = n
	}
	return c, erros
}

func paraServicoForm(s clientes.Servico) ServicoForm {
	f := ServicoForm{ID: s.ID, Apelido: s.Apelido, CodigoTributacaoNacional: s.CodigoTributacaoNacional,
		CodigoNBS: s.CodigoNBS, Descricao: s.Descricao, Padrao: s.Padrao,
		CIndOp: s.CIndOp, CST: s.CST, CClassTrib: s.CClassTrib}
	f.ValorExibicao = "—"
	if s.ValorPadrao != nil {
		f.ValorPadrao = formato.Decimal(int64(*s.ValorPadrao))
		f.ValorExibicao = formato.Reais(int64(*s.ValorPadrao))
	}
	return f
}

func inicioDoMes(t time.Time) time.Time {
	l := t.In(dps.FusoBrasilia)
	return time.Date(l.Year(), l.Month(), 1, 0, 0, 0, 0, dps.FusoBrasilia)
}

func orVazio(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func avisoRelogio(sf *sefin.Cliente) []string {
	if t := textoRelogio(sf); t != "" {
		return []string{"Atenção: " + t}
	}
	return nil
}
