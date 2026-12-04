package google

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"sync"

	"github.com/leandrodaf/nfse-emissor/internal/backup"
)

// PastaDrive é o nome da pasta que o app cria no Drive para os backups.
const PastaDrive = "Notefy — backups"

// Drive é o destino de backup no Google Drive (só arquivos criados pelo app).
type Drive struct {
	G *Google

	mu    sync.Mutex
	pasta string // id da pasta
}

// Nome para a tela.
func (d *Drive) Nome() string {
	if c := d.G.ContaAtual(); c != nil {
		return "Google Drive (" + c.Email + ")"
	}
	return "Google Drive"
}

type arquivoDrive struct {
	ID       string `json:"id"`
	Nome     string `json:"name"`
	Tamanho  string `json:"size"`
	CriadoEm string `json:"createdTime"`
}

func (d *Drive) idPasta(ctx context.Context) (string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.pasta != "" {
		return d.pasta, nil
	}
	q := url.Values{
		"q":      {fmt.Sprintf("name = '%s' and mimeType = 'application/vnd.google-apps.folder' and trashed = false", PastaDrive)},
		"fields": {"files(id,name)"},
		"spaces": {"drive"},
	}
	b, err := d.G.chamar(ctx, http.MethodGet, d.G.end.Drive+"/files?"+q.Encode(), "", nil)
	if err != nil {
		return "", err
	}
	var l struct {
		Files []arquivoDrive `json:"files"`
	}
	if err := json.Unmarshal(b, &l); err != nil {
		return "", err
	}
	if len(l.Files) > 0 {
		d.pasta = l.Files[0].ID
		return d.pasta, nil
	}
	corpo, _ := json.Marshal(map[string]string{"name": PastaDrive, "mimeType": "application/vnd.google-apps.folder"})
	b, err = d.G.chamar(ctx, http.MethodPost, d.G.end.Drive+"/files?fields=id", "application/json", bytes.NewReader(corpo))
	if err != nil {
		return "", err
	}
	var f arquivoDrive
	if err := json.Unmarshal(b, &f); err != nil || f.ID == "" {
		return "", errors.New("o Drive não criou a pasta de backups")
	}
	d.pasta = f.ID
	return d.pasta, nil
}

// Enviar sobe a cópia (upload multipart: metadados + conteúdo).
func (d *Drive) Enviar(ctx context.Context, nome string, dados []byte) error {
	pasta, err := d.idPasta(ctx)
	if err != nil {
		return err
	}
	var corpo bytes.Buffer
	mw := multipart.NewWriter(&corpo)
	meta, _ := json.Marshal(map[string]any{"name": nome, "parents": []string{pasta}})
	p1, _ := mw.CreatePart(textproto.MIMEHeader{"Content-Type": {"application/json; charset=UTF-8"}})
	_, _ = p1.Write(meta)
	p2, _ := mw.CreatePart(textproto.MIMEHeader{"Content-Type": {"application/octet-stream"}})
	_, _ = p2.Write(dados)
	_ = mw.Close()
	_, err = d.G.chamar(ctx, http.MethodPost, d.G.end.Upload+"/files?uploadType=multipart&fields=id",
		"multipart/related; boundary="+mw.Boundary(), &corpo)
	return err
}

func (d *Drive) listar(ctx context.Context) ([]arquivoDrive, error) {
	pasta, err := d.idPasta(ctx)
	if err != nil {
		return nil, err
	}
	q := url.Values{
		"q":        {fmt.Sprintf("'%s' in parents and trashed = false", pasta)},
		"fields":   {"files(id,name,size,createdTime)"},
		"pageSize": {"1000"},
	}
	b, err := d.G.chamar(ctx, http.MethodGet, d.G.end.Drive+"/files?"+q.Encode(), "", nil)
	if err != nil {
		return nil, err
	}
	var l struct {
		Files []arquivoDrive `json:"files"`
	}
	return l.Files, json.Unmarshal(b, &l)
}

// Listar as cópias da pasta do app.
func (d *Drive) Listar(ctx context.Context) ([]backup.Copia, error) {
	fs, err := d.listar(ctx)
	if err != nil {
		return nil, err
	}
	var l []backup.Copia
	for _, f := range fs {
		t, ok := backup.DataDoNome(f.Nome)
		if !ok {
			continue
		}
		var n int64
		fmt.Sscan(f.Tamanho, &n)
		l = append(l, backup.Copia{Nome: f.Nome, Criado: t, Tamanho: n})
	}
	return l, nil
}

func (d *Drive) idDe(ctx context.Context, nome string) (string, error) {
	fs, err := d.listar(ctx)
	if err != nil {
		return "", err
	}
	for _, f := range fs {
		if f.Nome == nome {
			return f.ID, nil
		}
	}
	return "", fmt.Errorf("%w: %s não está no Drive", backup.ErrNaoEncontrado, nome)
}

// Baixar uma cópia.
func (d *Drive) Baixar(ctx context.Context, nome string) ([]byte, error) {
	id, err := d.idDe(ctx, nome)
	if err != nil {
		return nil, err
	}
	return d.G.chamar(ctx, http.MethodGet, d.G.end.Drive+"/files/"+url.PathEscape(id)+"?alt=media", "", nil)
}

// Apagar uma cópia (retenção).
func (d *Drive) Apagar(ctx context.Context, nome string) error {
	id, err := d.idDe(ctx, nome)
	if err != nil {
		return err
	}
	_, err = d.G.chamar(ctx, http.MethodDelete, d.G.end.Drive+"/files/"+url.PathEscape(id), "", nil)
	return err
}

var _ backup.Destino = (*Drive)(nil)
