package aplicacao

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode"

	"github.com/leandrodaf/nfse-emissor/internal/ambiente"
	"github.com/leandrodaf/nfse-emissor/internal/clientes"
	"github.com/leandrodaf/nfse-emissor/internal/das"
	"github.com/leandrodaf/nfse-emissor/internal/dps"
	"github.com/leandrodaf/nfse-emissor/internal/email"
	"github.com/leandrodaf/nfse-emissor/internal/formato"
	"github.com/leandrodaf/nfse-emissor/internal/paginacliente"
	"github.com/leandrodaf/nfse-emissor/internal/store"
)

// ---------- Página do cliente (HTML para o dono da empresa) ----------

// ExplicacaoPaginaCliente é a frase da tela que diz o que é a página.
const ExplicacaoPaginaCliente = "Um arquivo (página da internet) com as notas do ano, os totais por mês e o uso do limite, " +
	"para você mandar ao dono da empresa por e-mail ou WhatsApp. Ele abre no celular, sem senha, e ensina a ver as notas no portal oficial."

// TelaPaginaCliente traz as opções do diálogo "Página para o cliente".
type TelaPaginaCliente struct {
	Anos       []Opcao `json:"anos"`
	Ano        int     `json:"ano"` // o ano atual
	Explicacao string  `json:"explicacao"`
	// Teste: o cliente está no ambiente de testes (a página sai com a faixa
	// "sem valor fiscal"); Aviso é a frase que a tela mostra nesse caso.
	Teste bool   `json:"teste"`
	Aviso string `json:"aviso"`
}

// OpcoesPaginaDoCliente devolve os anos que podem ir na página (o atual e os
// que têm notas no ambiente do cliente), do mais recente ao mais antigo.
func (a *App) OpcoesPaginaDoCliente(clienteID int64) (*TelaPaginaCliente, error) {
	if err := a.pronto(); err != nil {
		return nil, err
	}
	cli, err := a.banco.BuscarCliente(a.ctx, clienteID)
	if err != nil {
		return nil, err
	}
	itens, err := a.banco.ListarHistorico(a.ctx, store.FiltroHistorico{ClienteID: cli.ID, Ambiente: cli.Ambiente})
	if err != nil {
		return nil, err
	}
	atual := a.cfg.Agora().In(dps.FusoBrasilia).Year()
	anos := map[int]bool{atual: true}
	for _, it := range itens {
		anos[it.DataServico.In(dps.FusoBrasilia).Year()] = true
	}
	t := &TelaPaginaCliente{Ano: atual, Explicacao: ExplicacaoPaginaCliente, Teste: a.paginaDeTeste(cli)}
	if t.Teste {
		t.Aviso = "Este cliente está no ambiente de testes: a página sai com as notas de teste e a faixa “sem valor fiscal”."
	}
	for ano := atual + 1; ano >= atual-20; ano-- {
		if anos[ano] {
			t.Anos = append(t.Anos, Opcao{Valor: strconv.Itoa(ano), Rotulo: strconv.Itoa(ano)})
		}
	}
	return t, nil
}

// ResultadoPaginaCliente diz o que foi salvo.
type ResultadoPaginaCliente struct {
	Resultado
	Mensagem string `json:"mensagem"`
}

// PaginaDoCliente gera a página do cliente com as notas do ano (pela data do
// serviço) e abre o "salvar como". Em produção vão só as notas de produção;
// com o cliente no ambiente de testes vão as de teste, com a faixa "sem valor
// fiscal" no topo.
func (a *App) PaginaDoCliente(clienteID int64, ano int) ResultadoPaginaCliente {
	if err := a.pronto(); err != nil {
		return ResultadoPaginaCliente{Resultado: falha(err)}
	}
	if ano < 2000 || ano > 9999 {
		return ResultadoPaginaCliente{Resultado: errosCampo(map[string]string{"ano": "Escolha o ano."})}
	}
	ctx := a.ctx
	cli, err := a.banco.BuscarCliente(ctx, clienteID)
	if err != nil {
		return ResultadoPaginaCliente{Resultado: falha(errors.New("cliente não encontrado"))}
	}
	pagina, qtd, err := a.paginaDoCliente(ctx, cli, ano)
	if err != nil {
		return ResultadoPaginaCliente{Resultado: falha(err)}
	}
	if qtd == 0 {
		return ResultadoPaginaCliente{Resultado: falha(fmt.Errorf("nenhuma nota emitida em %d para %s", ano, cli.RazaoSocial))}
	}
	r := a.salvar(nomePaginaCliente(cli.RazaoSocial, ano), pagina)
	if !r.OK {
		return ResultadoPaginaCliente{Resultado: r}
	}
	detalhe := fmt.Sprintf("%d · %s", ano, plural(qtd, "nota", "notas"))
	_ = a.auditar(ctx, a.nomeDeQuem(), "Gerou a página do cliente", cli.ID, 0, detalhe)
	return ResultadoPaginaCliente{Resultado: r,
		Mensagem: "Página salva (" + detalhe + "). Mande o arquivo ao cliente: ele abre no celular ou no computador."}
}

// paginaDeTeste: a página sai com a faixa "sem valor fiscal".
func (a *App) paginaDeTeste(cli *clientes.Cliente) bool {
	return cli.Ambiente != ambiente.Producao || a.cfg.RotuloAmbiente != ""
}

// paginaDoCliente monta o HTML; devolve também quantas notas foram.
func (a *App) paginaDoCliente(ctx context.Context, cli *clientes.Cliente, ano int) ([]byte, int, error) {
	itens, err := a.banco.ListarHistorico(ctx, store.FiltroHistorico{ClienteID: cli.ID, Ano: ano, Ambiente: cli.Ambiente})
	if err != nil {
		return nil, 0, err
	}
	d := paginacliente.Dados{
		PrestadorRazao: cli.RazaoSocial, PrestadorCNPJ: cli.CNPJ, Ano: ano, LimiteAnual: cli.Limite(),
		GeradaEm: a.cfg.Agora(), Teste: a.paginaDeTeste(cli),
	}
	// O nome do escritório é o da conta de e-mail (vazio se não configurada).
	conta, _, _ := a.contaEmail(ctx)
	d.Escritorio = conta.Nome
	ultimoMes := ""
	for _, it := range itens {
		n := paginacliente.Nota{
			Numero: it.DPSNumero, DataServico: it.DataServico, EmitidaEm: it.EmitidaEm,
			TomadorNome: it.TomadorNome, TomadorDoc: it.TomadorDoc, Valor: it.Valor,
			ChaveAcesso: it.ChaveAcesso, Observacao: observacaoSubstituicao(it),
		}
		switch it.EstadoCancelamento {
		case store.EventoRegistrado:
			n.Situacao = paginacliente.Cancelada
			if it.Substituida() {
				n.Situacao = paginacliente.Substituida
			}
		case store.EventoEnviando, store.EventoIncerto:
			if n.Observacao == "" {
				n.Observacao = "Cancelamento pedido, esperando a resposta do governo"
			}
		}
		if mes := it.DataServico.In(dps.FusoBrasilia).Format("2006-01"); n.Situacao == paginacliente.Valida && mes > ultimoMes {
			ultimoMes = mes
		}
		d.Notas = append(d.Notas, n)
	}
	// DAS do último mês com notas válidas: só com notas de produção (as de
	// teste não contam na receita).
	if !d.Teste && ultimoMes != "" {
		if r, err := a.estimarDAS(ctx, cli, ultimoMes); err == nil {
			d.DAS = textoDASPagina(r, ultimoMes)
		}
	}
	pagina, err := paginacliente.Gerar(d)
	return pagina, len(itens), err
}

// textoDASPagina: a estimativa do DAS em linguagem do dono da empresa.
func textoDASPagina(r das.Resultado, mes string) string {
	nome := rotuloMes(mes)
	switch {
	case r.MEI:
		return "DAS do MEI de " + nome + ": " + formato.Reais(int64(r.Valor)) + ". Confira o valor na guia oficial antes de pagar."
	case r.AcimaDoTeto:
		return ""
	}
	return "DAS estimado de " + nome + ": " + formato.Reais(int64(r.Valor)) +
		". É uma estimativa do escritório a partir destas notas; o valor que vale é o da guia oficial."
}

// nomePaginaCliente: "Notas-Salao-da-Ana-2026.html" (sem caracteres que algum
// sistema não aceita em nome de arquivo).
func nomePaginaCliente(razao string, ano int) string {
	var b strings.Builder
	traco := false
	for _, r := range semAcento(strings.TrimSpace(razao)) {
		switch {
		case r < 128 && (unicode.IsLetter(r) || unicode.IsDigit(r)):
			b.WriteRune(r)
			traco = false
		case !traco && b.Len() > 0:
			b.WriteByte('-')
			traco = true
		}
	}
	nome := strings.TrimSuffix(b.String(), "-")
	if len(nome) > 60 {
		nome = strings.TrimSuffix(nome[:60], "-")
	}
	if nome == "" {
		nome = "cliente"
	}
	return "Notas-" + nome + "-" + strconv.Itoa(ano) + ".html"
}

var trocaAcentos = strings.NewReplacer(
	"á", "a", "à", "a", "â", "a", "ã", "a", "ä", "a", "Á", "A", "À", "A", "Â", "A", "Ã", "A", "Ä", "A",
	"é", "e", "ê", "e", "è", "e", "ë", "e", "É", "E", "Ê", "E", "È", "E", "Ë", "E",
	"í", "i", "î", "i", "ì", "i", "ï", "i", "Í", "I", "Î", "I", "Ì", "I", "Ï", "I",
	"ó", "o", "ô", "o", "õ", "o", "ò", "o", "ö", "o", "Ó", "O", "Ô", "O", "Õ", "O", "Ò", "O", "Ö", "O",
	"ú", "u", "û", "u", "ù", "u", "ü", "u", "Ú", "U", "Û", "U", "Ù", "U", "Ü", "U",
	"ç", "c", "Ç", "C", "ñ", "n", "Ñ", "N", "&", "e")

func semAcento(s string) string { return trocaAcentos.Replace(s) }

// anexoPaginaCliente: a página do ano do mês de fechamento ("AAAA-MM"),
// gerada na hora do envio (nil se o cliente não tem notas no ano).
func (a *App) anexoPaginaCliente(ctx context.Context, clienteID int64, mes string) (*email.Anexo, error) {
	cli, err := a.banco.BuscarCliente(ctx, clienteID)
	if err != nil {
		return nil, err
	}
	ano, err := strconv.Atoi(strings.SplitN(mes, "-", 2)[0])
	if err != nil {
		return nil, fmt.Errorf("mês do fechamento inválido: %q", mes)
	}
	pagina, qtd, err := a.paginaDoCliente(ctx, cli, ano)
	if err != nil || qtd == 0 {
		return nil, err
	}
	return &email.Anexo{Nome: nomePaginaCliente(cli.RazaoSocial, ano), Tipo: "text/html", Dados: pagina}, nil
}
