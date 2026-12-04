// Package atualizacao descobre se saiu versão nova do app (última release
// publicada no GitHub). Só lê uma página pública: nada do usuário é enviado.
//
// Na edição da loja (-tags loja) não consulta nada: quem atualiza é a Mac App
// Store ou a Microsoft Store (e a Apple não aceita app que se atualiza sozinho
// nem link para baixar versão nova, regra 2.4.5(vii)).
package atualizacao

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/edicao"
)

// URLPadrao: a última release do repositório do app.
const URLPadrao = "https://api.github.com/repos/leandrodaf/nfse-emissor/releases/latest"

// ErrEdicaoDaLoja: a edição da loja não procura versão nova (a loja atualiza).
var ErrEdicaoDaLoja = errors.New("na edição da loja, quem atualiza o app é a loja")

// Release publicada.
type Release struct {
	Versao string // sem o "v": 1.2.0
	URL    string // página da release (para baixar)
}

// Ultima busca a última release publicada.
func Ultima(ctx context.Context, cliente *http.Client, url string) (Release, error) {
	if edicao.Loja {
		return Release{}, ErrEdicaoDaLoja
	}
	if cliente == nil {
		cliente = &http.Client{Timeout: 15 * time.Second}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return Release{}, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "notefy")
	resp, err := cliente.Do(req)
	if err != nil {
		return Release{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Release{}, fmt.Errorf("GitHub respondeu HTTP %d", resp.StatusCode)
	}
	var corpo struct {
		Tag      string `json:"tag_name"`
		URL      string `json:"html_url"`
		Rascunho bool   `json:"draft"`
		Previa   bool   `json:"prerelease"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&corpo); err != nil {
		return Release{}, err
	}
	if corpo.Rascunho || corpo.Previa {
		return Release{}, errors.New("a última release não é estável")
	}
	v := strings.TrimPrefix(corpo.Tag, "v")
	if _, err := partes(v); err != nil {
		return Release{}, err
	}
	return Release{Versao: v, URL: corpo.URL}, nil
}

// MaisNova diz se a versão a é mais nova que b (semver X.Y.Z).
func MaisNova(a, b string) bool {
	pa, errA := partes(a)
	pb, errB := partes(b)
	if errA != nil || errB != nil {
		return false
	}
	for i := range pa {
		if pa[i] != pb[i] {
			return pa[i] > pb[i]
		}
	}
	return false
}

func partes(v string) ([3]int, error) {
	var p [3]int
	campos := strings.Split(strings.TrimPrefix(v, "v"), ".")
	if len(campos) != 3 {
		return p, fmt.Errorf("versão inválida %q", v)
	}
	for i, c := range campos {
		n, err := strconv.Atoi(c)
		if err != nil || n < 0 {
			return p, fmt.Errorf("versão inválida %q", v)
		}
		p[i] = n
	}
	return p, nil
}
