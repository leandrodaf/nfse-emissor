// Package cofre protege os certificados dos clientes.
//
// Como funciona:
//   - existe uma chave de dados aleatória (AES-256) que cifra cada certificado
//     e cada senha de certificado com AES-GCM;
//   - essa chave nunca fica em claro em disco: ela é guardada "embrulhada"
//     (cifrada com uma chave derivada da senha mestra por Argon2id) no cofre de
//     credenciais do sistema operacional (Windows: Gerenciador de Credenciais;
//     macOS: Chaves; Linux: Secret Service/GNOME Keyring/KWallet), pela
//     porta CofreDoSistema (go-keyring; no macOS da edição da loja, a API
//     nativa das Chaves, que funciona no App Sandbox);
//   - para abrir o app é preciso a senha mestra E o usuário do sistema que
//     criou o cofre. Copiar só o banco para outro computador não abre nada.
//
// Se a senha mestra for perdida, os certificados guardados não podem ser
// recuperados: é preciso importá-los de novo (os arquivos .pfx originais
// continuam com o cliente).
package cofre

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"
)

// Nome do serviço e da conta no cofre do sistema.
const (
	ServicoPadrao = "nfse-emissor"
	contaChave    = "chave-do-cofre"
)

// Tamanho mínimo da senha mestra.
const TamanhoMinimoSenha = 8

// Erros do cofre, em português para a tela.
var (
	ErrNaoCriado      = errors.New("o cofre ainda não foi criado neste computador")
	ErrJaCriado       = errors.New("o cofre já foi criado neste computador")
	ErrSenhaErrada    = errors.New("senha mestra incorreta")
	ErrSenhaCurta     = fmt.Errorf("a senha mestra precisa ter pelo menos %d caracteres", TamanhoMinimoSenha)
	ErrFechado        = errors.New("o cofre está fechado: abra o app com a senha mestra")
	ErrDadoAdulterado = errors.New("dado cifrado inválido ou adulterado")
	ErrSemCofreDoSO   = errors.New("o cofre de credenciais do sistema não está disponível (no Linux, instale e desbloqueie o GNOME Keyring ou o KWallet)")
)

// Parâmetros do Argon2id (OWASP: m=64 MiB, t=3, p=4).
type parametrosKDF struct {
	Memoria   uint32 `json:"m"`
	Iteracoes uint32 `json:"t"`
	Paralelo  uint8  `json:"p"`
}

var kdfPadrao = parametrosKDF{Memoria: 64 * 1024, Iteracoes: 3, Paralelo: 4}

// embrulho é o que vai para o cofre do sistema: a chave de dados cifrada.
type embrulho struct {
	Versao int           `json:"v"`
	KDF    parametrosKDF `json:"kdf"`
	Sal    []byte        `json:"sal"`
	Nonce  []byte        `json:"nonce"`
	Chave  []byte        `json:"chave"` // chave de dados cifrada com AES-GCM
}

// Cofre guarda a chave de dados enquanto o app está aberto.
// Seguro para várias goroutines.
type Cofre struct {
	servico string
	kdf     parametrosKDF
	so      CofreDoSistema // onde fica a chave embrulhada (porta; ver sistema.go)

	mu    sync.RWMutex
	chave []byte // nil = fechado
}

// Novo cria o cofre usando o serviço padrão do sistema. Um perfil não vazio
// (ex.: "dev") usa outra entrada no cofre do sistema, separada da de uso real.
func Novo(perfil string) *Cofre {
	servico := ServicoPadrao
	if perfil != "" {
		servico += "-" + perfil
	}
	return &Cofre{servico: servico, kdf: kdfPadrao, so: cofreDoSistemaPadrao()}
}

// NovoParaTeste usa outro nome de serviço e um Argon2 leve (só para testes).
// O cofre do sistema é sempre o go-keyring (keyring.MockInit() o deixa em
// memória), inclusive no build da edição da loja.
func NovoParaTeste(servico string) *Cofre {
	return NovoParaTesteCom(servico, KeyringDoSistema{})
}

// NovoParaTesteCom é o NovoParaTeste com outro cofre do sistema (ex.: um falso).
func NovoParaTesteCom(servico string, so CofreDoSistema) *Cofre {
	return &Cofre{servico: servico, kdf: parametrosKDF{Memoria: 8 * 1024, Iteracoes: 1, Paralelo: 1}, so: so}
}

// Criado diz se já existe um cofre neste computador (para este usuário).
func (c *Cofre) Criado() (bool, error) {
	_, err := c.so.Ler(c.servico, contaChave)
	switch {
	case err == nil:
		return true, nil
	case errors.Is(err, ErrNaoEncontrado):
		return false, nil
	default:
		return false, fmt.Errorf("%w: %v", ErrSemCofreDoSO, err)
	}
}

// Aberto diz se a chave de dados está na memória.
func (c *Cofre) Aberto() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.chave != nil
}

// Criar gera a chave de dados, protege com a senha mestra e já deixa aberto.
func (c *Cofre) Criar(senha string) error {
	if utf8.RuneCountInString(senha) < TamanhoMinimoSenha {
		return ErrSenhaCurta
	}
	criado, err := c.Criado()
	if err != nil {
		return err
	}
	if criado {
		return ErrJaCriado
	}
	chave := make([]byte, 32)
	if _, err := rand.Read(chave); err != nil {
		return err
	}
	if err := c.guardar(chave, senha); err != nil {
		return err
	}
	c.mu.Lock()
	c.chave = chave
	c.mu.Unlock()
	return nil
}

// Abrir confere a senha mestra e carrega a chave de dados na memória.
func (c *Cofre) Abrir(senha string) error {
	e, err := c.lerEmbrulho()
	if err != nil {
		return err
	}
	kek := derivar(senha, e.Sal, e.KDF)
	chave, err := abrirGCM(kek, e.Nonce, e.Chave, []byte(c.servico))
	if err != nil {
		return ErrSenhaErrada
	}
	c.mu.Lock()
	c.chave = chave
	c.mu.Unlock()
	return nil
}

// Fechar apaga a chave de dados da memória.
func (c *Cofre) Fechar() {
	c.mu.Lock()
	defer c.mu.Unlock()
	clear(c.chave)
	c.chave = nil
}

// TrocarSenha protege a mesma chave de dados com uma senha nova.
// Os certificados guardados não precisam ser cifrados de novo.
func (c *Cofre) TrocarSenha(atual, nova string) error {
	if utf8.RuneCountInString(nova) < TamanhoMinimoSenha {
		return ErrSenhaCurta
	}
	if err := c.Abrir(atual); err != nil {
		return err
	}
	c.mu.RLock()
	chave := append([]byte(nil), c.chave...)
	c.mu.RUnlock()
	return c.guardar(chave, nova)
}

// Cifrar protege um dado (certificado, senha). contexto amarra o dado ao
// seu dono (ex.: "cliente:12:pfx"): o mesmo texto cifrado não abre em outro lugar.
func (c *Cofre) Cifrar(dado []byte, contexto string) ([]byte, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if c.chave == nil {
		return nil, ErrFechado
	}
	bloco, err := aes.NewCipher(c.chave)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(bloco)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return gcm.Seal(nonce, nonce, dado, []byte(contexto)), nil
}

// Decifrar abre um dado cifrado com Cifrar, no mesmo contexto.
func (c *Cofre) Decifrar(cifrado []byte, contexto string) ([]byte, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if c.chave == nil {
		return nil, ErrFechado
	}
	bloco, err := aes.NewCipher(c.chave)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(bloco)
	if err != nil {
		return nil, err
	}
	if len(cifrado) < gcm.NonceSize() {
		return nil, ErrDadoAdulterado
	}
	dado, err := gcm.Open(nil, cifrado[:gcm.NonceSize()], cifrado[gcm.NonceSize():], []byte(contexto))
	if err != nil {
		return nil, ErrDadoAdulterado
	}
	return dado, nil
}

// Apagar remove o cofre do sistema (os certificados cifrados ficam ilegíveis).
// Usado só em testes e na reinstalação explícita.
func (c *Cofre) Apagar() error {
	c.Fechar()
	_ = c.so.Apagar(c.servico, contaSegredoEquipe)
	err := c.so.Apagar(c.servico, contaChave)
	if errors.Is(err, ErrNaoEncontrado) {
		return nil
	}
	return err
}

func (c *Cofre) guardar(chave []byte, senha string) error {
	sal := make([]byte, 16)
	if _, err := rand.Read(sal); err != nil {
		return err
	}
	kek := derivar(senha, sal, c.kdf)
	nonce, cifrada, err := selarGCM(kek, chave, []byte(c.servico))
	if err != nil {
		return err
	}
	b, err := json.Marshal(embrulho{Versao: 1, KDF: c.kdf, Sal: sal, Nonce: nonce, Chave: cifrada})
	if err != nil {
		return err
	}
	if err := c.so.Gravar(c.servico, contaChave, base64.StdEncoding.EncodeToString(b)); err != nil {
		return fmt.Errorf("%w: %v", ErrSemCofreDoSO, err)
	}
	return nil
}

func (c *Cofre) lerEmbrulho() (*embrulho, error) {
	s, err := c.so.Ler(c.servico, contaChave)
	if errors.Is(err, ErrNaoEncontrado) {
		return nil, ErrNaoCriado
	}
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrSemCofreDoSO, err)
	}
	b, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		return nil, ErrDadoAdulterado
	}
	var e embrulho
	if err := json.Unmarshal(b, &e); err != nil || e.Versao != 1 {
		return nil, ErrDadoAdulterado
	}
	return &e, nil
}

func derivar(senha string, sal []byte, p parametrosKDF) []byte {
	return argon2.IDKey([]byte(senha), sal, p.Iteracoes, p.Memoria, p.Paralelo, 32)
}

func selarGCM(chave, dado, aad []byte) (nonce, cifrado []byte, err error) {
	bloco, err := aes.NewCipher(chave)
	if err != nil {
		return nil, nil, err
	}
	gcm, err := cipher.NewGCM(bloco)
	if err != nil {
		return nil, nil, err
	}
	nonce = make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, nil, err
	}
	return nonce, gcm.Seal(nil, nonce, dado, aad), nil
}

func abrirGCM(chave, nonce, cifrado, aad []byte) ([]byte, error) {
	bloco, err := aes.NewCipher(chave)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(bloco)
	if err != nil {
		return nil, err
	}
	return gcm.Open(nil, nonce, cifrado, aad)
}

// ExportarEmbrulho devolve a chave de dados embrulhada (protegida pela senha
// mestra) para ir no backup. Sem a senha mestra ela não serve para nada.
func (c *Cofre) ExportarEmbrulho() ([]byte, error) {
	e, err := c.lerEmbrulho()
	if err != nil {
		return nil, err
	}
	return json.Marshal(e)
}

// ConferirEmbrulho diz se a senha mestra abre o embrulho vindo de um backup.
func (c *Cofre) ConferirEmbrulho(b []byte, senha string) error {
	var e embrulho
	if err := json.Unmarshal(b, &e); err != nil || e.Versao != 1 {
		return ErrDadoAdulterado
	}
	if _, err := abrirGCM(derivar(senha, e.Sal, e.KDF), e.Nonce, e.Chave, []byte(c.servico)); err != nil {
		return ErrSenhaErrada
	}
	return nil
}

// ImportarEmbrulho grava no cofre do sistema o embrulho de um backup
// (restauração num computador novo). Recusa se já existe cofre aqui.
func (c *Cofre) ImportarEmbrulho(b []byte) error {
	if criado, err := c.Criado(); err != nil {
		return err
	} else if criado {
		return ErrJaCriado
	}
	var e embrulho
	if err := json.Unmarshal(b, &e); err != nil || e.Versao != 1 {
		return ErrDadoAdulterado
	}
	if err := c.so.Gravar(c.servico, contaChave, base64.StdEncoding.EncodeToString(b)); err != nil {
		return fmt.Errorf("%w: %v", ErrSemCofreDoSO, err)
	}
	return nil
}

// ConferirSenha diz se a senha é a senha mestra atual (nil se for).
func (c *Cofre) ConferirSenha(senha string) error {
	e, err := c.lerEmbrulho()
	if err != nil {
		return err
	}
	if _, err := abrirGCM(derivar(senha, e.Sal, e.KDF), e.Nonce, e.Chave, []byte(c.servico)); err != nil {
		return ErrSenhaErrada
	}
	return nil
}

const contaSenhaBiometria = "senha-touchid"

// GuardarSenhaBiometria guarda a senha mestra no cofre do sistema para o
// destravar com digital (Touch ID). Só é usada depois que o sistema confirma a digital.
func (c *Cofre) GuardarSenhaBiometria(senha string) error {
	if err := c.ConferirSenha(senha); err != nil {
		return err
	}
	if err := c.so.Gravar(c.servico, contaSenhaBiometria, senha); err != nil {
		return fmt.Errorf("%w: %v", ErrSemCofreDoSO, err)
	}
	return nil
}

// SenhaBiometria lê a senha guardada para o Touch ID ("" se não há).
func (c *Cofre) SenhaBiometria() string {
	s, err := c.so.Ler(c.servico, contaSenhaBiometria)
	if err != nil {
		return ""
	}
	return s
}

// ApagarSenhaBiometria desliga o destravar com digital.
func (c *Cofre) ApagarSenhaBiometria() {
	_ = c.so.Apagar(c.servico, contaSenhaBiometria)
}
