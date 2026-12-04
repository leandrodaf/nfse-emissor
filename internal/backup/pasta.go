package backup

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Destino guarda e devolve cópias (pasta local, Google Drive…).
type Destino interface {
	Nome() string
	Enviar(ctx context.Context, nome string, dados []byte) error
	Listar(ctx context.Context) ([]Copia, error)
	Baixar(ctx context.Context, nome string) ([]byte, error)
	Apagar(ctx context.Context, nome string) error
}

// ErrNaoEncontrado: o arquivo pedido não está no destino.
var ErrNaoEncontrado = errors.New("arquivo não encontrado no destino")

// Pasta é um destino numa pasta do computador (pen drive, HD externo ou a
// pasta do Google Drive/OneDrive instalada no computador: o arquivo já sai
// cifrado e não é o banco aberto, então a sincronização não estraga nada).
type Pasta struct{ Caminho string }

// Nome para a tela.
func (p Pasta) Nome() string { return "pasta " + p.Caminho }

// Conferir diz se dá para gravar na pasta.
func (p Pasta) Conferir() error {
	if p.Caminho == "" {
		return errors.New("escolha uma pasta")
	}
	st, err := os.Stat(p.Caminho)
	if err != nil || !st.IsDir() {
		return fmt.Errorf("a pasta %s não existe", p.Caminho)
	}
	teste := filepath.Join(p.Caminho, ".nfse-teste-escrita")
	if err := os.WriteFile(teste, []byte("ok"), 0o600); err != nil {
		return fmt.Errorf("não dá para gravar em %s: %w", p.Caminho, err)
	}
	return os.Remove(teste)
}

// Enviar grava a cópia (arquivo temporário + rename: nunca fica cópia pela metade).
func (p Pasta) Enviar(_ context.Context, nome string, dados []byte) error {
	tmp := filepath.Join(p.Caminho, "."+nome+".tmp")
	if err := os.WriteFile(tmp, dados, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(p.Caminho, nome))
}

// Listar as cópias da pasta.
func (p Pasta) Listar(_ context.Context) ([]Copia, error) {
	ents, err := os.ReadDir(p.Caminho)
	if err != nil {
		return nil, err
	}
	var l []Copia
	for _, e := range ents {
		if e.IsDir() || !strings.HasSuffix(e.Name(), Extensao) {
			continue
		}
		t, ok := DataDoNome(e.Name())
		if !ok {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		l = append(l, Copia{Nome: e.Name(), Criado: t, Tamanho: info.Size()})
	}
	return l, nil
}

// Baixar lê uma cópia.
func (p Pasta) Baixar(_ context.Context, nome string) ([]byte, error) {
	return os.ReadFile(filepath.Join(p.Caminho, filepath.Base(nome)))
}

// Apagar remove uma cópia.
func (p Pasta) Apagar(_ context.Context, nome string) error {
	return os.Remove(filepath.Join(p.Caminho, filepath.Base(nome)))
}
