// Package revisao confere cada nota antes de ela ir para a fila.
//
// Cada verificação tem um de três níveis (spec, "Proteções contra erro"):
//   - Bloqueia: não deixa emitir;
//   - Pergunta: só emite depois de alguém responder "sim, está certo" — a
//     resposta vale para aqueles dados; se a nota mudar, a pergunta volta;
//   - Avisa: só informa.
//
// Não acessa banco nem rede: recebe o contexto pronto.
package revisao

import (
	"fmt"
	"strings"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/ambiente"
	"github.com/leandrodaf/nfse-emissor/internal/clientes"
	"github.com/leandrodaf/nfse-emissor/internal/dps"
	"github.com/leandrodaf/nfse-emissor/internal/formato"
	"github.com/leandrodaf/nfse-emissor/internal/notas"
	"github.com/leandrodaf/nfse-emissor/internal/rtc"
)

// Nivel da verificação.
type Nivel string

const (
	Bloqueia Nivel = "bloqueia"
	Pergunta Nivel = "pergunta"
	Avisa    Nivel = "avisa"
)

// Situacao da nota na revisão (cor da linha).
type Situacao string

const (
	Pronta    Situacao = "pronta"    // verde
	Pendente  Situacao = "pendente"  // amarelo: há pergunta sem resposta
	Bloqueada Situacao = "bloqueada" // vermelho
)

// Verificacao encontrada numa nota.
type Verificacao struct {
	Nivel    Nivel
	Codigo   string
	Mensagem string
	// Chave identifica a pergunta e os dados que ela viu (só para Pergunta).
	Chave string
}

// Regras numéricas das perguntas.
const (
	FatorValorFora     = 3 // valor 3x acima ou abaixo da média
	FatorLoteGrande    = 3 // lote com 3x as notas de um mês normal
	MinimoLoteGrande   = 10
	MinimoParaMedia    = 5 // só compara com a média se houver ao menos 5 notas
	MesesHistorico     = 3
	DiasAvisoNaRevisao = clientes.DiasAvisoVencimento
)

// Contexto do cliente e do lote para conferir as notas.
type Contexto struct {
	Cliente     clientes.Cliente
	Servicos    []clientes.Servico
	Certificado *clientes.Certificado
	Agora       time.Time

	// Do histórico do cliente:
	MediaValor       dps.Centavos
	QtdHistorico     int
	MediaPorMes      float64 // notas por mês nos meses do histórico
	NomePorDocumento map[string]string
	// NotasEmProducao: emitidas, na fila ou esperando atenção em PRODUÇÃO (0 =
	// a primeira emissão real do cliente ainda não aconteceu).
	NotasEmProducao int
	// FaturadoNoAno: emitidas no ano corrente (sem canceladas), no ambiente do cliente.
	FaturadoNoAno dps.Centavos
	// Profissionais do salão-parceiro cadastrados no cliente.
	Profissionais []clientes.Profissional
	// Existentes: notas emitidas ou na fila por chave "data|doc|valor".
	Existentes map[string]int

	// Lote: todas as notas em revisão (para achar duplicatas dentro do lote).
	Lote []notas.Nota

	// Substituidas: as notas emitidas (ainda ativas) que rascunhos do lote
	// substituem, pelo ID da nota original.
	Substituidas map[int64]Substituida
}

// Substituida é a nota emitida que um rascunho substitui.
type Substituida struct {
	Nota   notas.Nota
	Numero int64 // número da DPS
}

// ChaveDuplicata identifica notas iguais (mesma data, tomador e valor).
func ChaveDuplicata(n notas.Nota) string {
	return n.DataServico.Format("2006-01-02") + "|" + n.TomadorDoc + "|" + fmt.Sprint(int64(n.Valor))
}

// ServicoDaNota devolve o serviço citado pela nota (ou o padrão do cliente).
func ServicoDaNota(n notas.Nota, servicos []clientes.Servico) (clientes.Servico, bool) {
	for _, s := range servicos {
		if (n.ServicoID != 0 && s.ID == n.ServicoID) || (n.ServicoID == 0 && s.Padrao) {
			return s, true
		}
	}
	return clientes.Servico{}, false
}

// Verificar confere uma nota.
func Verificar(n notas.Nota, c Contexto) []Verificacao {
	var v []Verificacao
	bloqueia := func(codigo, msg string) { v = append(v, Verificacao{Nivel: Bloqueia, Codigo: codigo, Mensagem: msg}) }
	pergunta := func(codigo, dados, msg string) {
		v = append(v, Verificacao{Nivel: Pergunta, Codigo: codigo, Mensagem: msg, Chave: codigo + ":" + dados})
	}
	avisa := func(codigo, msg string) { v = append(v, Verificacao{Nivel: Avisa, Codigo: codigo, Mensagem: msg}) }

	// --- Bloqueia ---
	for _, p := range clientes.Pendencias(c.Cliente, c.Servicos, c.Certificado, c.Agora) {
		bloqueia("cadastro", "Cadastro do cliente incompleto: "+p)
	}
	copia := n
	if erros := copia.Normalizar(c.Agora); erros != nil {
		for _, campo := range []string{"dataServico", "valor", "tomadorDoc", "tomadorNome", "tomadorEmail", "descricao"} {
			if msg, ok := erros[campo]; ok {
				bloqueia("dados", msg)
			}
		}
	}
	servico, temServico := ServicoDaNota(n, c.Servicos)
	if !temServico && n.ServicoID != 0 {
		bloqueia("servico", "O serviço desta nota não existe mais no cadastro do cliente")
	}
	// IBS/CBS: as tabelas oficiais mudam de vigência; o que valia no cadastro
	// pode não valer na data do serviço. Grave bloqueia (a Sefin recusaria);
	// combinação fora do Anexo VIII só avisa.
	var avisosIBSCBS []string
	if temServico && servico.TemIBSCBS() && !n.DataServico.IsZero() {
		for _, p := range rtc.Oficiais().ConferirServico(servico.CodigoTributacaoNacional, servico.CodigoNBS,
			servico.CIndOp, servico.CST, servico.CClassTrib, n.DataServico) {
			msg := "IBS/CBS do serviço " + servico.Apelido + ": " + p.Mensagem
			if p.Grave {
				bloqueia("ibscbs", msg+". Atualize o serviço no cadastro do cliente")
			} else {
				avisosIBSCBS = append(avisosIBSCBS, msg)
			}
		}
	}
	// IBS/CBS obrigatório para o Simples Nacional (MEI e ME/EPP) pela
	// competência: Ato Conjunto RFB/CGIBS nº 7/2026. Sem o grupo, a Sefin
	// recusa a DPS (regra E0855 do leiaute).
	if temServico && !servico.TemIBSCBS() && !n.DataServico.IsZero() {
		desde := rtc.ObrigatorioSimplesDesde(servico.CodigoTributacaoNacional)
		switch {
		case !n.DataServico.Before(desde):
			bloqueia("ibscbs_obrigatorio", fmt.Sprintf("Desde a competência de %s, a nota do Simples Nacional precisa "+
				"do IBS/CBS (Ato Conjunto RFB/CGIBS nº 7/2026), e o serviço %s não tem indicador de operação, CST e "+
				"classificação tributária. Preencha no cadastro do serviço (Sugerir pela tabela oficial)",
				formato.Data(desde), servico.Apelido))
		case !n.DataServico.Before(rtc.SimplesObrigatorioGeral):
			avisosIBSCBS = append(avisosIBSCBS, fmt.Sprintf("O serviço %s ainda não tem IBS/CBS. Para este código de "+
				"serviço, o Simples Nacional precisa dele a partir da competência de %s (Ato Conjunto RFB/CGIBS nº 7/2026)",
				servico.Apelido, formato.Data(desde)))
		}
	}

	// Salão-parceiro: o profissional da nota tem de estar cadastrado.
	if n.ProfissionalCNPJ != "" {
		switch {
		case !c.Cliente.SalaoParceiro:
			bloqueia("salao", "A nota tem profissional-parceiro, mas o cliente não está marcado como salão-parceiro (aba Tributação)")
		case ProfissionalDaNota(n, c.Profissionais) == nil:
			bloqueia("salao", "O profissional "+n.ProfissionalCNPJ+" não está cadastrado neste salão (aba Tributação)")
		}
	}

	// Substituição: a nota anterior tem de continuar ativa até a nova sair.
	original, substitui := c.Substituidas[n.SubstituiNotaID]
	if n.SubstituiNotaID != 0 && !substitui {
		bloqueia("substituicao", "A nota que esta substituiria não está mais ativa (foi cancelada ou já substituída). "+
			"Apague este rascunho")
	}

	// --- Pergunta ---
	for i, a := range n.AlertasImportacao {
		pergunta("importacao", fmt.Sprint(i), a)
	}
	if c.QtdHistorico >= MinimoParaMedia && c.MediaValor > 0 && n.Valor > 0 {
		media := c.MediaValor
		switch {
		case n.Valor >= media*FatorValorFora:
			pergunta("valor_fora", fmt.Sprint(int64(n.Valor)), fmt.Sprintf("Esta nota é de %s, %s a média de %s (%s). Está certo?",
				formato.Reais(int64(n.Valor)), vezes(float64(n.Valor)/float64(media)), c.Cliente.RazaoSocial, formato.Reais(int64(media))))
		case n.Valor*FatorValorFora <= media:
			pergunta("valor_fora", fmt.Sprint(int64(n.Valor)), fmt.Sprintf("Esta nota é de %s, bem abaixo da média de %s (%s). Está certo?",
				formato.Reais(int64(n.Valor)), c.Cliente.RazaoSocial, formato.Reais(int64(media))))
		}
	}
	if n.TomadorDoc != "" {
		chave := ChaveDuplicata(n)
		iguaisNoLote := 0
		for _, outra := range c.Lote {
			if outra.ID != n.ID && ChaveDuplicata(outra) == chave {
				iguaisNoLote++
			}
		}
		existentes := c.Existentes[chave]
		// A substituta repete a nota que substitui: essa não conta como duplicata.
		if substitui && ChaveDuplicata(original.Nota) == chave && existentes > 0 {
			existentes--
		}
		if existentes > 0 || iguaisNoLote > 0 {
			onde := "já emitida ou na fila"
			if existentes == 0 {
				onde = "neste lote"
			}
			pergunta("duplicata", chave, fmt.Sprintf("Já existe nota igual (%s) de %s para %s, no valor de %s. Emitir outra?",
				onde, n.DataServico.Format("02/01"), nomeOuDoc(n), formato.Reais(int64(n.Valor))))
		}
		if anterior, ok := c.NomePorDocumento[n.TomadorDoc]; ok && n.TomadorNome != "" &&
			!strings.EqualFold(strings.TrimSpace(anterior), n.TomadorNome) {
			pergunta("nome_diferente", n.TomadorNome, fmt.Sprintf("Este %s era '%s', agora '%s'. Está certo?",
				tipoDoc(n.TomadorDoc), anterior, n.TomadorNome))
		}
		if len(n.TomadorDoc) == 14 {
			if c.Cliente.ISSRetido {
				pergunta("tomador_empresa_retem", n.TomadorDoc, fmt.Sprintf("O tomador %s é uma empresa (CNPJ): o ISS vai RETIDO por ele, "+
					"com alíquota de %s%%. Está certo?", nomeOuDoc(n), formato.Decimal(int64(c.Cliente.AliquotaISS))))
			} else {
				pergunta("tomador_empresa", n.TomadorDoc, fmt.Sprintf("O tomador %s é uma empresa (CNPJ). A nota vai sem retenção de ISS. Está certo?",
					nomeOuDoc(n)))
			}
		}
	}
	primeiraDoLote := len(c.Lote) > 0 && c.Lote[0].ID == n.ID
	// Primeira emissão real: o recomendado é mandar UMA nota e conferir no
	// portal antes do lote. A primeira do lote fica pronta; as outras
	// perguntam, e o Emitir só manda as prontas.
	if c.Cliente.Ambiente == ambiente.Producao && c.NotasEmProducao == 0 && len(c.Lote) > 1 && !primeiraDoLote {
		pergunta("primeira_producao", "", fmt.Sprintf("É a primeira emissão em PRODUÇÃO de %s. O recomendado é emitir só "+
			"a primeira nota e conferir no portal nacional antes do resto. Emitir esta também agora?", c.Cliente.RazaoSocial))
	}
	// Faturamento do ano passando do alerta do limite do regime (uma vez, na primeira nota).
	if primeiraDoLote {
		if pct, total, ok := PassaDoAlerta(c); ok {
			limite := c.Cliente.Limite()
			msg := fmt.Sprintf("Com este lote, %s chega a %d%% do limite anual (%s). Seguir?", c.Cliente.RazaoSocial, pct,
				formato.Reais(int64(limite)))
			if total > limite {
				msg = fmt.Sprintf("Com este lote, %s PASSA do limite anual (%s): chega a %s no ano (%d%%). Seguir?",
					c.Cliente.RazaoSocial, formato.Reais(int64(limite)), formato.Reais(int64(total)), pct)
			}
			pergunta("limite_anual", fmt.Sprint(pct), msg)
		}
	}
	// Lote muito maior que o normal do cliente (pergunta uma vez, na primeira nota).
	if primeiraDoLote && c.QtdHistorico >= MinimoParaMedia && c.MediaPorMes > 0 && len(c.Lote) >= MinimoLoteGrande &&
		float64(len(c.Lote)) >= FatorLoteGrande*c.MediaPorMes {
		pergunta("lote_grande", fmt.Sprint(len(c.Lote)), fmt.Sprintf("Este lote tem %d notas; %s costuma emitir cerca de %.0f por mês. Está certo?",
			len(c.Lote), c.Cliente.RazaoSocial, c.MediaPorMes))
	}
	if !n.DataServico.IsZero() {
		comp := notas.Competencia(n.DataServico)
		atual := notas.Competencia(c.Agora)
		if comp.Before(atual) {
			pergunta("retroativa", comp.Format("2006-01"), fmt.Sprintf("Você está lançando nota de %s em %s. Está certo?",
				nomeMes(comp), nomeMes(atual)))
		}
	}

	// --- Avisa ---
	if substitui {
		avisa("substituicao", fmt.Sprintf("Esta nota substitui a nº %d; quando for emitida, a anterior é cancelada pelo governo",
			original.Numero))
	}
	if c.Certificado != nil && clientes.Situacao(c.Certificado, c.Cliente.CNPJ, c.Agora) == clientes.CertificadoVenceEmBreve {
		avisa("certificado", "O certificado do cliente vence em "+formato.Data(c.Certificado.ValidoAte))
	}
	if n.TomadorDoc == "" {
		avisa("sem_tomador", "Nota sem CPF/CNPJ do tomador")
	}
	if c.Cliente.Email == "" {
		avisa("sem_email", "Cliente sem e-mail cadastrado")
	}
	if c.Cliente.SalaoParceiro && n.ProfissionalCNPJ == "" {
		avisa("salao_sem_profissional", "Salão-parceiro sem profissional informado: a nota sai sem cotas")
	}
	descricao := n.Descricao
	if descricao == "" && temServico {
		descricao = servico.Descricao
	}
	if descricaoGenerica(descricao) {
		avisa("descricao", "Descrição genérica ('"+descricao+"'); prefira dizer qual serviço foi feito")
	}
	for _, msg := range avisosIBSCBS {
		avisa("ibscbs", msg)
	}
	if (primeiraDoLote || len(c.Lote) == 0) && c.Cliente.Regime == dps.MEEPP && !c.Agora.Before(SimplesNT009NaProducao) {
		avisa("nt009_simples", "Desde 24/12/2026 (release 4 da NT 009), a Sefin pede da ME/EPP do Simples "+
			"o regime de apuração do IBS/CBS e o código da atividade no Simples. O governo ainda não publicou o "+
			"esquema XSD dessa release e o Notefy ainda não envia esses campos: se a nota voltar recusada por "+
			"falta deles, aguarde a atualização do app")
	}
	return v
}

// SimplesNT009NaProducao: entrada da release 4 da NT 009 (evoluções para o
// Simples Nacional, item 2.4: regApIBSCBSSN e cAtvSN obrigatórios para ME/EPP)
// na produção e na produção restrita, pelo cronograma da SE/CGNFS-e.
var SimplesNT009NaProducao = time.Date(2026, 12, 24, 0, 0, 0, 0, dps.FusoBrasilia)

// SituacaoDe calcula a cor da nota, considerando as perguntas já respondidas.
func SituacaoDe(v []Verificacao, respondidas map[string]bool) Situacao {
	s := Pronta
	for _, x := range v {
		switch {
		case x.Nivel == Bloqueia:
			return Bloqueada
		case x.Nivel == Pergunta && !respondidas[x.Chave]:
			s = Pendente
		}
	}
	return s
}

func vezes(f float64) string {
	if f >= 1.95 {
		return fmt.Sprintf("%.0f vezes", f)
	}
	return fmt.Sprintf("%.1f vezes", f)
}

func nomeOuDoc(n notas.Nota) string {
	if n.TomadorNome != "" {
		return n.TomadorNome
	}
	if len(n.TomadorDoc) == 14 {
		return formato.CNPJ(n.TomadorDoc)
	}
	return n.TomadorDoc
}

func tipoDoc(doc string) string {
	if len(doc) == 14 {
		return "CNPJ"
	}
	return "CPF"
}

var meses = [...]string{"janeiro", "fevereiro", "março", "abril", "maio", "junho", "julho", "agosto",
	"setembro", "outubro", "novembro", "dezembro"}

func nomeMes(t time.Time) string { return meses[t.Month()-1] }

var genericas = map[string]bool{"servico": true, "serviço": true, "servicos": true, "serviços": true,
	"servico prestado": true, "serviço prestado": true, "serviços prestados": true, "servicos prestados": true,
	"prestacao de servico": true, "prestação de serviço": true, "diversos": true, "outros": true}

func descricaoGenerica(d string) bool {
	d = strings.ToLower(strings.TrimSpace(d))
	return d != "" && (genericas[d] || len([]rune(d)) < 4)
}

// PassaDoAlerta: com o lote (as notas do ano corrente), o faturamento do ano
// chega ao percentual de alerta do limite? Devolve o percentual (inteiro,
// arredondado para baixo) e o total do ano.
func PassaDoAlerta(c Contexto) (pct int, total dps.Centavos, ok bool) {
	limite := c.Cliente.Limite()
	if limite <= 0 {
		return 0, 0, false
	}
	total = c.FaturadoNoAno
	ano := c.Agora.In(dps.FusoBrasilia).Year()
	for _, n := range c.Lote {
		if n.DataServico.Year() == ano {
			total += n.Valor
		}
		// A substituta toma o lugar da original, que sai do faturado ao ser cancelada.
		if o, ok := c.Substituidas[n.SubstituiNotaID]; ok && n.SubstituiNotaID != 0 && o.Nota.DataServico.Year() == ano {
			total -= o.Nota.Valor
		}
	}
	pct = int(int64(total) * 100 / int64(limite))
	return pct, total, int64(total)*100 >= int64(limite)*int64(c.Cliente.Alerta())
}

// ProfissionalDaNota: o profissional cadastrado da nota (nil se não há ou não está cadastrado).
func ProfissionalDaNota(n notas.Nota, l []clientes.Profissional) *clientes.Profissional {
	for i := range l {
		if n.ProfissionalCNPJ != "" && l[i].CNPJ == n.ProfissionalCNPJ {
			return &l[i]
		}
	}
	return nil
}
