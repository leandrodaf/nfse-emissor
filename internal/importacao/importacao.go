// Package importacao lê notas de um CSV ou de um trecho colado do Excel.
//
// Aceita o que o Excel e os sistemas costumam gerar: UTF-8 (com ou sem BOM)
// ou Windows-1252, separador ponto e vírgula, vírgula ou tabulação, valores com
// vírgula decimal e datas dd/mm/aaaa. O que for lido com dúvida (ex.: "1.200")
// não é recusado: vira um alerta que a revisão transforma em pergunta.
package importacao

import (
	"bytes"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/unicode/norm"

	"github.com/leandrodaf/nfse-emissor/internal/documento"
	"github.com/leandrodaf/nfse-emissor/internal/dps"
	"github.com/leandrodaf/nfse-emissor/internal/formato"
	"github.com/leandrodaf/nfse-emissor/internal/notas"
)

// Colunas reconhecidas (nome canônico → apelidos aceitos no cabeçalho).
var apelidosColuna = map[string][]string{
	"data_servico":      {"data_servico", "data", "data_do_servico", "dt_servico", "competencia"},
	"valor":             {"valor", "valor_total", "vlr", "preco"},
	"servico":           {"servico", "apelido"},
	"descricao":         {"descricao", "discriminacao", "observacao"},
	"tomador_doc":       {"tomador_doc", "cpf", "cnpj", "cpf_cnpj", "documento", "tomador_cpf", "tomador_cnpj"},
	"tomador_nome":      {"tomador_nome", "nome", "cliente", "tomador"},
	"tomador_email":     {"tomador_email", "email", "e_mail"},
	"profissional_cnpj": {"profissional_cnpj"},
	"cnpj_prestador":    {"cnpj_prestador", "prestador"},
}

// Ordem das colunas quando o trecho colado não tem cabeçalho.
var ordemSemCabecalho = []string{"data_servico", "valor", "tomador_doc", "tomador_nome", "descricao", "servico"}

// Linha lida do arquivo.
type Linha struct {
	Numero int
	Nota   notas.Nota
	// Servico é o apelido citado (vazio = padrão do cliente).
	Servico string
	// CNPJPrestador, quando o arquivo traz vários clientes.
	CNPJPrestador string
	// Erros impedem a linha de entrar.
	Erros []string
}

// Resultado da leitura.
type Resultado struct {
	Hash   string
	Linhas []Linha
	// VariosClientes: o arquivo tem a coluna cnpj_prestador preenchida.
	VariosClientes bool
}

// Erro do arquivo como um todo (sem cabeçalho, vazio...).
var ErrArquivo = errors.New("arquivo não pôde ser lido")

// LerCSV lê o arquivo. agora serve para recusar datas futuras.
func LerCSV(dados []byte, agora time.Time) (*Resultado, error) {
	soma := sha256.Sum256(dados)
	texto, err := decodificar(dados)
	if err != nil {
		return nil, err
	}
	registros, numeros, err := lerRegistros(texto)
	if err != nil {
		return nil, err
	}
	if len(registros) < 2 {
		return nil, fmt.Errorf("%w: precisa de um cabeçalho e ao menos uma linha", ErrArquivo)
	}
	indices, faltando := mapearCabecalho(registros[0])
	if len(faltando) > 0 {
		return nil, fmt.Errorf("%w: coluna obrigatória não encontrada: %s (baixe o modelo para ver os nomes)",
			ErrArquivo, strings.Join(faltando, ", "))
	}
	r := interpretar(registros[1:], numeros[1:], indices, time.Time{}, agora)
	r.Hash = hex.EncodeToString(soma[:])
	return r, nil
}

// LerColagem lê um trecho copiado do Excel (colunas separadas por tabulação).
// Com cabeçalho, usa os nomes; sem, a ordem é: data, valor, CPF/CNPJ, nome,
// descrição, serviço. Uma coluna só de valores usa a data padrão.
func LerColagem(texto string, dataPadrao, agora time.Time) (*Resultado, error) {
	texto = strings.TrimSpace(strings.ReplaceAll(texto, "\r\n", "\n"))
	if texto == "" {
		return nil, fmt.Errorf("%w: nada colado", ErrArquivo)
	}
	var (
		registros [][]string
		numeros   []int
	)
	for i, l := range strings.Split(texto, "\n") {
		if strings.TrimSpace(l) == "" {
			continue
		}
		registros = append(registros, strings.Split(l, "\t"))
		numeros = append(numeros, i+1)
	}
	indices, faltando := mapearCabecalho(registros[0])
	if len(faltando) > 0 {
		// Sem cabeçalho: ordem fixa.
		indices = map[string]int{}
		if len(registros[0]) == 1 {
			indices["valor"] = 0
		} else {
			for i, nome := range ordemSemCabecalho {
				indices[nome] = i
			}
		}
	} else {
		registros, numeros = registros[1:], numeros[1:]
	}
	return interpretar(registros, numeros, indices, dataPadrao, agora), nil
}

// Modelo é o CSV de exemplo para a contadora (ou o cliente) preencher.
func Modelo() []byte {
	var b bytes.Buffer
	b.WriteString("\ufeff") // BOM: o Excel abre com acentos certos
	b.WriteString("data_servico;valor;servico;descricao;tomador_doc;tomador_nome;tomador_email\n")
	b.WriteString("03/11/2026;85,00;Corte;Corte e escova;529.982.247-25;Maria Souza;maria@example.com\n")
	b.WriteString("03/11/2026;150,00;;;;;\n")
	return b.Bytes()
}

func decodificar(dados []byte) (string, error) {
	dados = bytes.TrimPrefix(dados, []byte("\ufeff"))
	if len(bytes.TrimSpace(dados)) == 0 {
		return "", fmt.Errorf("%w: arquivo vazio", ErrArquivo)
	}
	if utf8.Valid(dados) {
		return string(dados), nil
	}
	// Excel no Windows costuma salvar CSV em Windows-1252.
	t, err := charmap.Windows1252.NewDecoder().Bytes(dados)
	if err != nil {
		return "", fmt.Errorf("%w: codificação de texto não reconhecida", ErrArquivo)
	}
	return string(t), nil
}

// lerRegistros devolve os registros e o número real de cada um no arquivo
// (linhas em branco são puladas, mas a numeração mostrada é a do arquivo).
func lerRegistros(texto string) ([][]string, []int, error) {
	primeira, _, _ := strings.Cut(texto, "\n")
	sep := ';'
	switch {
	case strings.Count(primeira, "\t") > strings.Count(primeira, ";") && strings.Count(primeira, "\t") > strings.Count(primeira, ","):
		sep = '\t'
	case strings.Count(primeira, ",") > strings.Count(primeira, ";"):
		sep = ','
	}
	r := csv.NewReader(strings.NewReader(texto))
	r.Comma = sep
	r.FieldsPerRecord = -1
	r.LazyQuotes = true
	r.TrimLeadingSpace = true
	var (
		registros [][]string
		numeros   []int
	)
	for {
		rec, err := r.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, nil, fmt.Errorf("%w: %v", ErrArquivo, err)
		}
		if vazia(rec) {
			continue
		}
		linha, _ := r.FieldPos(0)
		registros = append(registros, rec)
		numeros = append(numeros, linha)
	}
	return registros, numeros, nil
}

func mapearCabecalho(cab []string) (map[string]int, []string) {
	indices := map[string]int{}
	for i, nome := range cab {
		n := normalizarNome(nome)
		for canonico, apelidos := range apelidosColuna {
			for _, a := range apelidos {
				if n == a {
					if _, ja := indices[canonico]; !ja {
						indices[canonico] = i
					}
				}
			}
		}
	}
	var faltando []string
	for _, obrig := range []string{"data_servico", "valor"} {
		if _, ok := indices[obrig]; !ok {
			faltando = append(faltando, obrig)
		}
	}
	return indices, faltando
}

func interpretar(registros [][]string, numeros []int, indices map[string]int, dataPadrao, agora time.Time) *Resultado {
	r := &Resultado{}
	campo := func(rec []string, nome string) string {
		i, ok := indices[nome]
		if !ok || i >= len(rec) {
			return ""
		}
		return strings.TrimSpace(rec[i])
	}
	datasAmericanas := pareceMesDia(registros, indices)

	for k, rec := range registros {
		l := Linha{Numero: numeros[k]}
		n := &l.Nota

		// Data
		textoData := campo(rec, "data_servico")
		switch {
		case textoData == "" && !dataPadrao.IsZero():
			n.DataServico = notas.Dia(dataPadrao)
		case datasAmericanas:
			l.Erros = append(l.Erros, "as datas do arquivo parecem estar em mês/dia (formato americano); use dia/mês/ano")
		default:
			d, alerta, err := lerData(textoData, agora)
			if err != nil {
				l.Erros = append(l.Erros, err.Error())
			}
			if alerta != "" {
				n.AlertasImportacao = append(n.AlertasImportacao, fmt.Sprintf("Na linha %d, %s", l.Numero, alerta))
			}
			n.DataServico = d
		}

		// Valor
		v, alerta, err := LerValor(campo(rec, "valor"))
		if err != nil {
			l.Erros = append(l.Erros, err.Error())
		}
		if alerta != "" {
			n.AlertasImportacao = append(n.AlertasImportacao, fmt.Sprintf("Na linha %d, %s", l.Numero, alerta))
		}
		n.Valor = v

		n.Descricao = campo(rec, "descricao")
		n.TomadorDoc = campo(rec, "tomador_doc")
		n.TomadorNome = campo(rec, "tomador_nome")
		n.TomadorEmail = campo(rec, "tomador_email")
		l.Servico = campo(rec, "servico")

		if p := campo(rec, "profissional_cnpj"); p != "" {
			l.Erros = append(l.Erros, "salão-parceiro (profissional_cnpj) ainda não é tratado pelo app; tire esta coluna ou lance a nota à mão")
		}
		if p := campo(rec, "cnpj_prestador"); p != "" {
			cnpj, err := documento.NormalizarCNPJ(p)
			if err != nil {
				l.Erros = append(l.Erros, "CNPJ do prestador: "+err.Error())
			}
			l.CNPJPrestador = cnpj
			r.VariosClientes = true
		}

		if len(l.Erros) == 0 {
			if erros := n.Normalizar(agora); erros != nil {
				for _, campo := range []string{"dataServico", "valor", "tomadorDoc", "tomadorNome", "tomadorEmail", "descricao"} {
					if msg, ok := erros[campo]; ok {
						l.Erros = append(l.Erros, msg)
					}
				}
			}
		}
		r.Linhas = append(r.Linhas, l)
	}
	return r
}

var (
	reMilhares  = regexp.MustCompile(`^\d{1,3}(\.\d{3})+$`)
	reMilharBR  = regexp.MustCompile(`^\d{1,3}(\.\d{3})+,\d{1,2}$`)
	reMilharUS  = regexp.MustCompile(`^\d{1,3}(,\d{3})+\.\d{1,2}$`)
	reDecimalBR = regexp.MustCompile(`^\d+(,\d{1,2})?$`)
	reDecimalUS = regexp.MustCompile(`^\d+\.\d{1,2}$`)
)

// LerValor interpreta valores em reais como aparecem em planilhas. Devolve um
// alerta quando a leitura é ambígua (ex.: "1.200" lido como mil e duzentos).
func LerValor(s string) (dps.Centavos, string, error) {
	original := s
	s = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(s), "R$"))
	s = strings.ReplaceAll(s, " ", "")
	if s == "" {
		return 0, "", errors.New("valor em branco")
	}
	if strings.HasPrefix(s, "-") {
		return 0, "", fmt.Errorf("valor negativo: %q", original)
	}
	var (
		normal string
		alerta string
	)
	switch {
	case reMilharBR.MatchString(s): // 1.234,56
		normal = strings.ReplaceAll(s, ".", "")
	case reDecimalBR.MatchString(s): // 85 ou 85,50
		normal = s
	case reMilharUS.MatchString(s): // 1,234.56
		normal = strings.ReplaceAll(strings.ReplaceAll(s, ",", ""), ".", ",")
	case reMilhares.MatchString(s): // 1.200 → mil e duzentos? ou 1,20?
		normal = strings.ReplaceAll(s, ".", "")
		v, _ := formato.LerCentesimos(normal)
		alerta = fmt.Sprintf("'%s' foi lido como %s (e não como R$ %s). Está certo?",
			strings.TrimSpace(original), formato.Reais(v), strings.Replace(s, ".", ",", 1))
	case reDecimalUS.MatchString(s): // 85.5 (exportação com ponto decimal)
		normal = strings.Replace(s, ".", ",", 1)
	default:
		return 0, "", fmt.Errorf("valor não reconhecido: %q (use 85,00)", strings.TrimSpace(original))
	}
	v, err := formato.LerCentesimos(normal)
	if err != nil {
		return 0, "", fmt.Errorf("valor não reconhecido: %q", strings.TrimSpace(original))
	}
	return dps.Centavos(v), alerta, nil
}

// lerData aceita dd/mm/aaaa, d/m/aa, aaaa-mm-dd e o número de série do Excel.
func lerData(s string, agora time.Time) (time.Time, string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, "", errors.New("data do serviço em branco")
	}
	// Número de série do Excel (dias desde 30/12/1899).
	if n, err := strconv.Atoi(s); err == nil && n > 30000 && n < 80000 {
		return notas.Dia(time.Date(1899, 12, 30, 0, 0, 0, 0, dps.FusoBrasilia).AddDate(0, 0, n)), "", nil
	}
	if t, err := time.ParseInLocation("2006-01-02", s, dps.FusoBrasilia); err == nil {
		return t, "", nil
	}
	partes := strings.FieldsFunc(s, func(r rune) bool { return r == '/' || r == '-' || r == '.' })
	if len(partes) == 2 {
		// "03/11" sem ano: usa o ano corrente e pergunta.
		partes = append(partes, strconv.Itoa(agora.In(dps.FusoBrasilia).Year()))
		d, err := montarData(partes)
		if err != nil {
			return time.Time{}, "", err
		}
		return d, fmt.Sprintf("'%s' foi lido como %s. Está certo?", s, d.Format("02/01/2006")), nil
	}
	if len(partes) != 3 {
		return time.Time{}, "", fmt.Errorf("data não reconhecida: %q (use dd/mm/aaaa)", s)
	}
	d, err := montarData(partes)
	return d, "", err
}

func montarData(p []string) (time.Time, error) {
	dia, e1 := strconv.Atoi(p[0])
	mes, e2 := strconv.Atoi(p[1])
	ano, e3 := strconv.Atoi(p[2])
	if e1 != nil || e2 != nil || e3 != nil {
		return time.Time{}, fmt.Errorf("data não reconhecida: %q", strings.Join(p, "/"))
	}
	if ano < 100 {
		ano += 2000
	}
	t := time.Date(ano, time.Month(mes), dia, 0, 0, 0, 0, dps.FusoBrasilia)
	if mes < 1 || mes > 12 || t.Day() != dia {
		return time.Time{}, fmt.Errorf("data inexistente: %02d/%02d/%d", dia, mes, ano)
	}
	return t, nil
}

// pareceMesDia diz se o arquivo está em mês/dia: alguma data tem o segundo
// número acima de 12 e nenhuma tem o primeiro acima de 12.
func pareceMesDia(registros [][]string, indices map[string]int) bool {
	i, ok := indices["data_servico"]
	if !ok {
		return false
	}
	segundoMaior, primeiroMaior := false, false
	for _, rec := range registros {
		if i >= len(rec) {
			continue
		}
		p := strings.Split(strings.TrimSpace(rec[i]), "/")
		if len(p) < 2 {
			continue
		}
		a, _ := strconv.Atoi(p[0])
		b, _ := strconv.Atoi(p[1])
		primeiroMaior = primeiroMaior || a > 12
		segundoMaior = segundoMaior || b > 12
	}
	return segundoMaior && !primeiroMaior
}

func normalizarNome(s string) string {
	s = norm.NFD.String(strings.ToLower(strings.TrimSpace(s)))
	var b strings.Builder
	for _, r := range s {
		switch {
		case unicode.Is(unicode.Mn, r):
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(r)
		default:
			b.WriteRune('_')
		}
	}
	return strings.Trim(b.String(), "_")
}

func vazia(rec []string) bool {
	for _, c := range rec {
		if strings.TrimSpace(c) != "" {
			return false
		}
	}
	return true
}
