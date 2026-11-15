// Package xsd valida DPS contra os esquemas XSD oficiais do Sistema Nacional
// NFS-e, embutidos no binário.
//
// Cada ambiente tem o seu pacote de esquemas, porque o governo publica a
// produção restrita antes da produção:
//
//   - schemas/producao: NFSe-ESQUEMAS_XSD-v1.01-20260209
//   - schemas/producao-restrita: NFSe-ESQUEMAS_XSD-PRODREST-v1.01-20261020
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
	"strings"
	"sync"

	"github.com/leandrodaf/nfse-emissor/internal/ambiente"
)

//go:embed schemas
var esquemas embed.FS

// ErroValidacao lista as mensagens da libxml2.
type ErroValidacao struct {
	Ambiente  ambiente.Ambiente
	Mensagens []string
}

func (e *ErroValidacao) Error() string {
	return fmt.Sprintf("XML não confere com o esquema XSD (%s): %s",
		e.Ambiente.Rotulo(), strings.Join(e.Mensagens, "; "))
}

type compilado struct {
	uma     sync.Once
	esquema *esquemaC
	err     error
}

var porAmbiente sync.Map // chaveEsquema → *compilado

// ValidarDPS confere o XML (assinado ou não) contra o esquema DPS_v1.01 do ambiente.
func ValidarDPS(amb ambiente.Ambiente, xml []byte) error {
	return validar(amb, "DPS_v1.01.xsd", xml)
}

// ValidarPedidoEvento confere um pedido de registro de evento (ex.: cancelamento).
func ValidarPedidoEvento(amb ambiente.Ambiente, xml []byte) error {
	return validar(amb, "pedRegEvento_v1.01.xsd", xml)
}

func validar(amb ambiente.Ambiente, arquivo string, xml []byte) error {
	esq, err := esquema(amb, arquivo)
	if err != nil {
		return err
	}
	if msgs := esq.validar(xml); len(msgs) > 0 {
		return &ErroValidacao{Ambiente: amb, Mensagens: msgs}
	}
	return nil
}

type chaveEsquema struct {
	amb     ambiente.Ambiente
	arquivo string
}

func esquema(amb ambiente.Ambiente, arquivo string) (*esquemaC, error) {
	pasta, err := pastaDoAmbiente(amb)
	if err != nil {
		return nil, err
	}
	v, _ := porAmbiente.LoadOrStore(chaveEsquema{amb, arquivo}, &compilado{})
	c := v.(*compilado)
	c.uma.Do(func() { c.esquema, c.err = compilarDoEmbed(pasta, arquivo) })
	return c.esquema, c.err
}

func pastaDoAmbiente(amb ambiente.Ambiente) (string, error) {
	switch amb {
	case ambiente.Producao:
		return "schemas/producao", nil
	case ambiente.ProducaoRestrita:
		return "schemas/producao-restrita", nil
	default:
		return "", fmt.Errorf("sem esquemas XSD para o ambiente %v", amb)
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
	"schemas/producao": {{
		arquivo: "tiposSimples_v1.01.xsd",
		de:      `<xs:pattern value="^0{0,4}\d{1,5}$"/>`,
		para:    `<xs:pattern value="0{0,4}\d{1,5}"/>`,
		motivo: "TSSerieDPS: em XSD, ^ e $ não são âncoras; a libxml2 os exige como caracteres " +
			"e recusaria toda série. O pacote da produção restrita (20261020) já corrigiu.",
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
