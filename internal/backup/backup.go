// Package backup faz a cópia de segurança criptografada (spec, "Backup no
// Google Drive"): o banco (copiado com o recurso de backup do próprio SQLite,
// nunca o arquivo aberto) e a chave do cofre (já protegida pela senha mestra)
// vão num arquivo cifrado com AES-GCM, chave derivada da senha de backup
// (Argon2id). Sem a senha de backup ninguém abre a cópia.
package backup

import (
	"archive/zip"
	"bufio"
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"time"

	"golang.org/x/crypto/argon2"
)

// Magica abre todo arquivo de backup.
const Magica = "NFSE-EMISSOR-BACKUP\n"

// Extensao dos arquivos de backup.
const Extensao = ".nfsebak"

// TamanhoMinimoSenha da senha de backup.
const TamanhoMinimoSenha = 10

// Erros.
var (
	ErrNaoEBackup  = errors.New("este arquivo não é um backup do emissor")
	ErrSenhaErrada = errors.New("senha de backup incorreta (ou arquivo danificado)")
	ErrSenhaCurta  = fmt.Errorf("a senha de backup precisa ter pelo menos %d caracteres", TamanhoMinimoSenha)
)

// KDF são os parâmetros do Argon2id.
type KDF struct {
	Memoria   uint32 `json:"m"`
	Iteracoes uint32 `json:"t"`
	Paralelo  uint8  `json:"p"`
}

// KDFPadrao (OWASP: 64 MiB, 3 passadas, 4 linhas).
var KDFPadrao = KDF{Memoria: 64 * 1024, Iteracoes: 3, Paralelo: 4}

// Chave derivada da senha de backup, com o sal e os parâmetros que a geraram.
type Chave struct {
	Valor []byte `json:"valor"`
	Sal   []byte `json:"sal"`
	KDF   KDF    `json:"kdf"`
}

// NovaChave deriva uma chave nova (sal aleatório) da senha de backup.
func NovaChave(senha string, kdf KDF) (*Chave, error) {
	if len([]rune(senha)) < TamanhoMinimoSenha {
		return nil, ErrSenhaCurta
	}
	sal := make([]byte, 16)
	if _, err := rand.Read(sal); err != nil {
		return nil, err
	}
	return &Chave{Valor: derivar(senha, sal, kdf), Sal: sal, KDF: kdf}, nil
}

func derivar(senha string, sal []byte, k KDF) []byte {
	return argon2.IDKey([]byte(senha), sal, k.Iteracoes, k.Memoria, k.Paralelo, 32)
}

// Cabecalho do arquivo (em claro, autenticado junto com o conteúdo).
type Cabecalho struct {
	Versao   int       `json:"versao"`
	Criado   time.Time `json:"criado"`
	App      string    `json:"app"`
	Perfil   string    `json:"perfil,omitempty"`
	Sal      []byte    `json:"sal"`
	KDF      KDF       `json:"kdf"`
	Nonce    []byte    `json:"nonce"`
	Clientes int       `json:"clientes"`
	Notas    int       `json:"notas"`
}

// Conteudo de um backup.
type Conteudo struct {
	Banco []byte // arquivo SQLite (cópia consistente)
	Cofre []byte // chave do cofre embrulhada pela senha mestra
	// Equipe: segredo da equipe (senhas de cada pessoa). Vazio em backups
	// antigos ou sem equipe: depois de restaurar, o administrador redefine as senhas.
	Equipe []byte
}

// Selar monta o arquivo de backup cifrado.
func Selar(ch *Chave, cab Cabecalho, c Conteudo) ([]byte, error) {
	var z bytes.Buffer
	w := zip.NewWriter(&z)
	for _, f := range []struct {
		nome  string
		dados []byte
	}{{"nfse.db", c.Banco}, {"cofre.json", c.Cofre}, {"equipe.bin", c.Equipe}} {
		if f.nome == "equipe.bin" && len(f.dados) == 0 {
			continue
		}
		fw, err := w.Create(f.nome)
		if err != nil {
			return nil, err
		}
		if _, err := fw.Write(f.dados); err != nil {
			return nil, err
		}
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	gcm, err := novoGCM(ch.Valor)
	if err != nil {
		return nil, err
	}
	cab.Versao, cab.Sal, cab.KDF = 1, ch.Sal, ch.KDF
	cab.Nonce = make([]byte, gcm.NonceSize())
	if _, err := rand.Read(cab.Nonce); err != nil {
		return nil, err
	}
	linha, err := json.Marshal(cab)
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	out.WriteString(Magica)
	out.Write(linha)
	out.WriteByte('\n')
	// O cabeçalho entra como dado autenticado: mexer nele invalida o arquivo.
	out.Write(gcm.Seal(nil, cab.Nonce, z.Bytes(), linha))
	return out.Bytes(), nil
}

// LerCabecalho lê o cabeçalho sem precisar da senha.
func LerCabecalho(b []byte) (*Cabecalho, error) {
	cab, _, _, err := separar(b)
	return cab, err
}

// Abrir decifra o backup com a senha.
func Abrir(senha string, b []byte) (*Conteudo, *Cabecalho, error) {
	cab, _, _, err := separar(b)
	if err != nil {
		return nil, nil, err
	}
	return AbrirComChave(derivar(senha, cab.Sal, cab.KDF), b)
}

// AbrirComChave decifra o backup com a chave já derivada (teste de restauração).
func AbrirComChave(chave []byte, b []byte) (*Conteudo, *Cabecalho, error) {
	cab, linha, cifrado, err := separar(b)
	if err != nil {
		return nil, nil, err
	}
	gcm, err := novoGCM(chave)
	if err != nil {
		return nil, nil, err
	}
	claro, err := gcm.Open(nil, cab.Nonce, cifrado, linha)
	if err != nil {
		return nil, nil, ErrSenhaErrada
	}
	zr, err := zip.NewReader(bytes.NewReader(claro), int64(len(claro)))
	if err != nil {
		return nil, nil, ErrNaoEBackup
	}
	c := &Conteudo{}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			return nil, nil, err
		}
		dados, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			return nil, nil, err
		}
		switch f.Name {
		case "nfse.db":
			c.Banco = dados
		case "cofre.json":
			c.Cofre = dados
		case "equipe.bin":
			c.Equipe = dados
		}
	}
	if len(c.Banco) == 0 || len(c.Cofre) == 0 {
		return nil, nil, ErrNaoEBackup
	}
	return c, cab, nil
}

func separar(b []byte) (*Cabecalho, []byte, []byte, error) {
	if !bytes.HasPrefix(b, []byte(Magica)) {
		return nil, nil, nil, ErrNaoEBackup
	}
	r := bufio.NewReader(bytes.NewReader(b[len(Magica):]))
	linha, err := r.ReadBytes('\n')
	if err != nil {
		return nil, nil, nil, ErrNaoEBackup
	}
	linha = linha[:len(linha)-1]
	var cab Cabecalho
	if err := json.Unmarshal(linha, &cab); err != nil || cab.Versao != 1 || len(cab.Nonce) == 0 {
		return nil, nil, nil, ErrNaoEBackup
	}
	cifrado := b[len(Magica)+len(linha)+1:]
	return &cab, linha, cifrado, nil
}

func novoGCM(chave []byte) (cipher.AEAD, error) {
	bloco, err := aes.NewCipher(chave)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(bloco)
}

// NomeArquivo do backup feito em t (ordena por data).
func NomeArquivo(t time.Time) string {
	return "nfse-backup-" + t.UTC().Format("20060102-150405") + Extensao
}

// DataDoNome lê a data de um nome gerado por NomeArquivo.
func DataDoNome(nome string) (time.Time, bool) {
	const prefixo = "nfse-backup-"
	if len(nome) != len(prefixo)+15+len(Extensao) {
		return time.Time{}, false
	}
	t, err := time.Parse("20060102-150405", nome[len(prefixo):len(prefixo)+15])
	return t, err == nil
}
