package cofre

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"unicode/utf8"

	"github.com/zalando/go-keyring"
)

// Senhas da equipe (multiusuário).
//
// Cada pessoa tem a sua senha, que abre a MESMA chave de dados. A chave vai
// embrulhada numa "credencial" (guardada no banco, junto do usuário) cifrada
// com uma chave que mistura:
//   - a senha da pessoa (Argon2id), e
//   - o segredo da equipe, aleatório, que fica no cofre de credenciais do
//     sistema operacional (como a chave embrulhada da senha mestra).
//
// Assim vale a mesma regra da senha mestra: copiar só o banco para outro
// computador não abre nada, nem dá para testar senhas fora do computador.

const contaSegredoEquipe = "segredo-equipe"

// ErrCredencialInvalida: a credencial não abre com este segredo (ex.: backup
// antigo restaurado sem o segredo da equipe). Um administrador redefine a senha.
var ErrCredencialInvalida = errors.New("a senha desta pessoa precisa ser redefinida por um administrador")

type credencial struct {
	Versao int           `json:"v"`
	KDF    parametrosKDF `json:"kdf"`
	Sal    []byte        `json:"sal"`
	Nonce  []byte        `json:"nonce"`
	Chave  []byte        `json:"chave"`
}

func (c *Cofre) aadEquipe() []byte { return []byte(c.servico + "|equipe") }

// segredoEquipe lê (ou cria, se criar=true) o segredo da equipe no cofre do sistema.
func (c *Cofre) segredoEquipe(criar bool) ([]byte, error) {
	s, err := keyring.Get(c.servico, contaSegredoEquipe)
	if err == nil {
		b, err := base64.StdEncoding.DecodeString(s)
		if err != nil || len(b) != 32 {
			return nil, ErrDadoAdulterado
		}
		return b, nil
	}
	if !errors.Is(err, keyring.ErrNotFound) {
		return nil, fmt.Errorf("%w: %v", ErrSemCofreDoSO, err)
	}
	if !criar {
		return nil, ErrCredencialInvalida
	}
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return nil, err
	}
	if err := keyring.Set(c.servico, contaSegredoEquipe, base64.StdEncoding.EncodeToString(b)); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrSemCofreDoSO, err)
	}
	return b, nil
}

func kekEquipe(senha string, sal, segredo []byte, p parametrosKDF) []byte {
	m := hmac.New(sha256.New, segredo)
	m.Write(derivar(senha, sal, p))
	return m.Sum(nil)
}

// CriarCredencial embrulha a chave de dados com a senha de uma pessoa da
// equipe. Precisa do cofre aberto (quem cria é um administrador já dentro).
func (c *Cofre) CriarCredencial(senha string) ([]byte, error) {
	if utf8.RuneCountInString(senha) < TamanhoMinimoSenha {
		return nil, ErrSenhaCurta
	}
	c.mu.RLock()
	chave := append([]byte(nil), c.chave...)
	c.mu.RUnlock()
	if len(chave) == 0 {
		return nil, ErrFechado
	}
	defer clear(chave)
	segredo, err := c.segredoEquipe(true)
	if err != nil {
		return nil, err
	}
	sal := make([]byte, 16)
	if _, err := rand.Read(sal); err != nil {
		return nil, err
	}
	nonce, cifrada, err := selarGCM(kekEquipe(senha, sal, segredo, c.kdf), chave, c.aadEquipe())
	if err != nil {
		return nil, err
	}
	return json.Marshal(credencial{Versao: 1, KDF: c.kdf, Sal: sal, Nonce: nonce, Chave: cifrada})
}

func (c *Cofre) abrirCredencial(cred []byte, senha string) ([]byte, error) {
	var e credencial
	if err := json.Unmarshal(cred, &e); err != nil || e.Versao != 1 {
		return nil, ErrDadoAdulterado
	}
	segredo, err := c.segredoEquipe(false)
	if err != nil {
		return nil, err
	}
	chave, err := abrirGCM(kekEquipe(senha, e.Sal, segredo, e.KDF), e.Nonce, e.Chave, c.aadEquipe())
	if err != nil {
		return nil, ErrSenhaErrada
	}
	return chave, nil
}

// AbrirComCredencial destrava o cofre com a senha de uma pessoa da equipe.
func (c *Cofre) AbrirComCredencial(cred []byte, senha string) error {
	chave, err := c.abrirCredencial(cred, senha)
	if err != nil {
		return err
	}
	c.mu.Lock()
	c.chave = chave
	c.mu.Unlock()
	return nil
}

// ConferirCredencial diz se a senha abre a credencial (nil se abre).
func (c *Cofre) ConferirCredencial(cred []byte, senha string) error {
	chave, err := c.abrirCredencial(cred, senha)
	clear(chave)
	return err
}

// ExportarSegredoEquipe devolve o segredo da equipe para ir no backup (nil se
// ainda não há equipe). Sozinho ele não abre nada: falta a senha de alguém.
func (c *Cofre) ExportarSegredoEquipe() ([]byte, error) {
	b, err := c.segredoEquipe(false)
	if errors.Is(err, ErrCredencialInvalida) {
		return nil, nil
	}
	return b, err
}

// ImportarSegredoEquipe grava o segredo da equipe vindo de um backup.
func (c *Cofre) ImportarSegredoEquipe(b []byte) error {
	if len(b) != 32 {
		return ErrDadoAdulterado
	}
	if err := keyring.Set(c.servico, contaSegredoEquipe, base64.StdEncoding.EncodeToString(b)); err != nil {
		return fmt.Errorf("%w: %v", ErrSemCofreDoSO, err)
	}
	return nil
}
