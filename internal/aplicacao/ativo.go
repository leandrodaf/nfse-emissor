package aplicacao

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/leandrodaf/nfse-emissor/internal/acesso"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/backup"
	"github.com/leandrodaf/nfse-emissor/internal/dps"
	"github.com/leandrodaf/nfse-emissor/internal/formato"
)

// Computador ativo (spec, "Dois computadores emitindo": "o Drive guarda qual
// computador é o ativo e o outro para de emitir"). A marca fica no destino do
// backup (Drive ou pasta). O identificador deste computador fica num arquivo
// local, FORA do banco: o banco viaja no backup, o identificador não.
const (
	arquivoAtivo      = "computador-ativo.json"
	arquivoInstalacao = "instalacao.id"
	intervaloConferir = 5 * time.Minute
	EventoComputador  = "computador"
)

type marcaAtivo struct {
	Instalacao string    `json:"instalacao"`
	Nome       string    `json:"nome"`
	Desde      time.Time `json:"desde"`
}

type computadorAtivo struct {
	mu        sync.Mutex
	bloqueio  string // texto do aviso quando outro computador é o ativo
	conferido time.Time
}

// instalacaoID: identificador deste computador (criado na primeira vez).
func (a *App) instalacaoID() (string, error) {
	if a.pasta == "" {
		return "", errors.New("sem pasta de dados")
	}
	caminho := filepath.Join(a.pasta, arquivoInstalacao)
	if b, err := os.ReadFile(caminho); err == nil && len(strings.TrimSpace(string(b))) == 32 {
		return strings.TrimSpace(string(b)), nil
	}
	var r [16]byte
	if _, err := rand.Read(r[:]); err != nil {
		return "", err
	}
	id := hex.EncodeToString(r[:])
	return id, os.WriteFile(caminho, []byte(id+"\n"), 0o600)
}

func nomeDoComputador() string {
	if h, err := os.Hostname(); err == nil && h != "" {
		return h
	}
	return "outro computador"
}

// bloqueioDeComputador: o aviso quando outro computador é o ativo ("" = livre).
func (a *App) bloqueioDeComputador() string {
	a.ativo.mu.Lock()
	defer a.ativo.mu.Unlock()
	return a.ativo.bloqueio
}

// conferirComputadorAtivo lê a marca no destino do backup (no máximo a cada 5
// minutos, salvo forcar). Sem marca, este computador se marca como o ativo.
// Destino fora do ar: mantém o que já sabia.
func (a *App) conferirComputadorAtivo(ctx context.Context, forcar bool) {
	a.ativo.mu.Lock()
	if !forcar && time.Since(a.ativo.conferido) < intervaloConferir {
		a.ativo.mu.Unlock()
		return
	}
	a.ativo.mu.Unlock()
	dest, err := a.destinoBackup(ctx)
	if err != nil || dest == nil {
		return
	}
	meu, err := a.instalacaoID()
	if err != nil {
		return
	}
	dados, err := dest.Baixar(ctx, arquivoAtivo)
	var m marcaAtivo
	switch {
	case err == nil && json.Unmarshal(dados, &m) == nil && m.Instalacao != "":
	case err == nil || errors.Is(err, fs.ErrNotExist) || errors.Is(err, backup.ErrNaoEncontrado):
		// Sem marca (ou ilegível): este computador passa a ser o ativo.
		if err := a.marcarAtivo(ctx, dest, meu); err != nil {
			return
		}
		m = marcaAtivo{Instalacao: meu}
	default:
		return // destino fora do ar: fica como estava
	}
	aviso := ""
	if m.Instalacao != meu {
		aviso = fmt.Sprintf("Outro computador (%s) é o que está emitindo desde %s. Este parou de emitir para os números não se "+
			"misturarem. Se agora é este que vai emitir, use “Usar este computador”.", m.Nome,
			formato.Data(m.Desde.In(dps.FusoBrasilia)))
	}
	a.ativo.mu.Lock()
	mudou := a.ativo.bloqueio != aviso
	a.ativo.bloqueio, a.ativo.conferido = aviso, time.Now()
	a.ativo.mu.Unlock()
	if mudou {
		a.avisarTela()
		if a.cfg.Eventos != nil {
			a.cfg.Eventos(EventoComputador, aviso != "")
		}
		if aviso == "" {
			a.acordarFila()
		}
	}
}

func (a *App) marcarAtivo(ctx context.Context, dest backup.Destino, meu string) error {
	dados, _ := json.Marshal(marcaAtivo{Instalacao: meu, Nome: nomeDoComputador(), Desde: a.cfg.Agora()})
	_ = dest.Apagar(ctx, arquivoAtivo) // no Drive, Enviar cria outro arquivo: tira o antigo antes
	return dest.Enviar(ctx, arquivoAtivo, dados)
}

// UsarEsteComputador faz deste o computador que emite (o outro para na próxima conferência).
func (a *App) UsarEsteComputador() Resultado {
	if err := a.exigir(acesso.Configurar); err != nil {
		return falha(err)
	}
	if err := a.pronto(); err != nil {
		return falha(err)
	}
	dest, err := a.destinoBackup(a.ctx)
	if err != nil {
		return falha(err)
	}
	if dest == nil {
		return falha(errors.New("configure o backup antes: a marca do computador ativo fica junto das cópias"))
	}
	meu, err := a.instalacaoID()
	if err != nil {
		return falha(err)
	}
	if err := a.marcarAtivo(a.ctx, dest, meu); err != nil {
		return falha(fmt.Errorf("não deu para gravar a marca: %w", err))
	}
	_ = a.auditar(a.ctx, a.nomeDeQuem(), "Este computador passou a ser o que emite", 0, 0, nomeDoComputador())
	a.conferirComputadorAtivo(a.ctx, true)
	return Resultado{OK: true}
}
