// Package xsd valida DPS contra os esquemas XSD oficiais do Sistema Nacional
// NFS-e, embutidos no binário.
//
// Cada leiaute aceito pela Sefin (ambiente.Leiaute, que depende do ambiente
// e da data) tem o seu pacote de esquemas, porque o governo publica a
// produção restrita antes da produção:
//
//   - schemas/nt004: NFSe-ESQUEMAS_XSD-v1.01-20260209 (produção até a NT 009)
//   - schemas/nt009: esquemas-xsd-producao-restrita-20261124 (releases 1 e 2
//     da NT 009; produção restrita e, a partir de 07/12/2026, produção)
//
// Fonte: gov.br/nfse → Biblioteca → Documentação técnica. Veja schemas/LEIAME.md.
//
// A validação usa a libxml2 (cgo). O esquema é compilado uma única vez por
// ambiente e depois pode ser usado por várias goroutines ao mesmo tempo.
package xsd

import (
	"embed"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/ambiente"
)

//go:embed schemas
var esquemas embed.FS

// ErroValidacao lista as mensagens da libxml2.
type ErroValidacao struct {
	Ambiente  ambiente.Ambiente
	Leiaute   ambiente.Leiaute
	Mensagens []string
}

func (e *ErroValidacao) Error() string {
	return fmt.Sprintf("XML não confere com o esquema XSD (%s, leiaute %s): %s",
		e.Ambiente.Rotulo(), e.Leiaute, strings.Join(e.Mensagens, "; "))
}

type compilado struct {
	uma     sync.Once
	esquema *esquemaC
	err     error
}

var porLeiaute sync.Map // chaveEsquema → *compilado

// ValidarDPS confere o XML (assinado ou não) contra o esquema DPS_v1.01 do
// leiaute que o ambiente aceita na hora da emissão. A hora vem do dhEmi do
// próprio XML, o mesmo critério do montador (internal/dps).
func ValidarDPS(amb ambiente.Ambiente, xml []byte) error {
	return validar(amb, instante(xml, "dhEmi"), "DPS_v1.01.xsd", xml)
}

// ValidarPedidoEvento confere um pedido de registro de evento (ex.:
// cancelamento), no leiaute do ambiente na hora do evento (dhEvento).
func ValidarPedidoEvento(amb ambiente.Ambiente, xml []byte) error {
	return validar(amb, instante(xml, "dhEvento"), "pedRegEvento_v1.01.xsd", xml)
}

func validar(amb ambiente.Ambiente, quando time.Time, arquivo string, xml []byte) error {
	if !amb.Valido() {
		return fmt.Errorf("sem esquemas XSD para o ambiente %v", amb)
	}
	l := amb.Leiaute(quando)
	esq, err := esquema(l, arquivo)
	if err != nil {
		return err
	}
	if msgs := esq.validar(xml); len(msgs) > 0 {
		return &ErroValidacao{Ambiente: amb, Leiaute: l, Mensagens: msgs}
	}
	return nil
}

var reInstante = map[string]*regexp.Regexp{
	"dhEmi":    regexp.MustCompile(`<dhEmi>([^<]{1,40})</dhEmi>`),
	"dhEvento": regexp.MustCompile(`<dhEvento>([^<]{1,40})</dhEvento>`),
}

// instante lê a data e hora do elemento (AAAA-MM-DDThh:mm:ss±hh:mm). Sem
// ela, ou ilegível, vale agora: o esquema recusará o XML de qualquer jeito.
func instante(xml []byte, elemento string) time.Time {
	if m := reInstante[elemento].FindSubmatch(xml); m != nil {
		if t, err := time.Parse(time.RFC3339, strings.TrimSpace(string(m[1]))); err == nil {
			return t
		}
	}
	return time.Now()
}

type chaveEsquema struct {
	leiaute ambiente.Leiaute
	arquivo string
}

func esquema(l ambiente.Leiaute, arquivo string) (*esquemaC, error) {
	pasta, err := pastaDoLeiaute(l)
	if err != nil {
		return nil, err
	}
	v, _ := porLeiaute.LoadOrStore(chaveEsquema{l, arquivo}, &compilado{})
	c := v.(*compilado)
	c.uma.Do(func() { c.esquema, c.err = compilarDoEmbed(pasta, arquivo) })
	return c.esquema, c.err
}

func pastaDoLeiaute(l ambiente.Leiaute) (string, error) {
	switch l {
	case ambiente.LeiauteNT004:
		return "schemas/nt004", nil
	case ambiente.LeiauteNT009:
		return "schemas/nt009", nil
	default:
		return "", fmt.Errorf("sem esquemas XSD para o %v", l)
	}
}

// compilarDoEmbed copia a pasta de esquemas para um diretório temporário,
// porque a libxml2 resolve os xs:include/xs:import pelo caminho do arquivo.
// Depois de compilado, o esquema fica na memória e a cópia é apagada.
func compilarDoEmbed(pasta, principal string) (*esquemaC, error) {
	tmp, err := os.MkdirTemp("", "nfse-xsd-*")
	if err != nil {
		return nil, fmt.Errorf("preparar esquemas XSD: %w", err)
	}
	defer os.RemoveAll(tmp)

	sub, err := fs.Sub(esquemas, pasta)
	if err != nil {
		return nil, err
	}
	if err := os.CopyFS(tmp, sub); err != nil {
		return nil, fmt.Errorf("copiar esquemas XSD: %w", err)
	}
	if err := aplicarCorrecoes(tmp, correcoes[pasta]); err != nil {
		return nil, err
	}
	return compilar(filepath.Join(tmp, principal))
}

// correcao troca um trecho do esquema oficial na cópia temporária (o arquivo
// embutido fica intacto). Só para defeitos que mudam o resultado na libxml2
// mas não no validador do governo.
type correcao struct {
	arquivo, de, para, motivo string
}

var correcoes = map[string][]correcao{
	"schemas/nt004": {{
		arquivo: "tiposSimples_v1.01.xsd",
		de:      `<xs:pattern value="^0{0,4}\d{1,5}$"/>`,
		para:    `<xs:pattern value="0{0,4}\d{1,5}"/>`,
		motivo: "TSSerieDPS: em XSD, ^ e $ não são âncoras; a libxml2 os exige como caracteres " +
			"e recusaria toda série. Os pacotes da produção restrita (desde 20261020) já corrigiram.",
	}},
}

func aplicarCorrecoes(dir string, lista []correcao) error {
	for _, c := range lista {
		caminho := filepath.Join(dir, c.arquivo)
		conteudo, err := os.ReadFile(caminho)
		if err != nil {
			return err
		}
		if !strings.Contains(string(conteudo), c.de) {
			return fmt.Errorf("correção do esquema %s não se aplica mais (o pacote oficial mudou?): %s",
				c.arquivo, c.motivo)
		}
		novo := strings.Replace(string(conteudo), c.de, c.para, 1)
		if err := os.WriteFile(caminho, []byte(novo), 0o600); err != nil {
			return err
		}
	}
	return nil
}
