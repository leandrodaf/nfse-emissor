// Package googleteste é um Google falso para os testes: tela de consentimento,
// troca de código com PKCE conferido, renovação, Gmail e Drive em memória.
package googleteste

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/leandrodaf/nfse-emissor/internal/google"
)

// Arquivo guardado no Drive falso.
type Arquivo struct {
	ID, Nome, Tipo string
	Pais           []string
	Dados          []byte
	Criado         time.Time
}

// Servidor Google falso.
type Servidor struct {
	URL   string
	Email string

	mu       sync.Mutex
	desafios map[string]string // code -> challenge
	acessos  map[string]bool
	renovar  map[string]bool
	Enviados [][]byte
	Arquivos map[string]*Arquivo
	seq      int
	// Recusar faz o consentimento voltar com error=access_denied.
	Recusar bool
}

// Novo sobe o servidor.
func Novo(t testing.TB) *Servidor {
	s := &Servidor{Email: "ana@gmail.com", desafios: map[string]string{}, acessos: map[string]bool{}, renovar: map[string]bool{},
		Arquivos: map[string]*Arquivo{}}
	srv := httptest.NewServer(http.HandlerFunc(s.servir))
	t.Cleanup(srv.Close)
	s.URL = srv.URL
	return s
}

// Endpoints para google.Novo.
func (s *Servidor) Endpoints() google.Endpoints {
	return google.Endpoints{Autorizar: s.URL + "/auth", Token: s.URL + "/token", Gmail: s.URL + "/gmail/v1",
		Drive: s.URL + "/drive/v3", Upload: s.URL + "/upload/drive/v3"}
}

// Consentir faz o papel da pessoa no navegador: aceita (ou recusa) e manda o
// navegador de volta para o app.
func (s *Servidor) Consentir(endereco string) error {
	u, err := url.Parse(endereco)
	if err != nil {
		return err
	}
	q := u.Query()
	if q.Get("code_challenge_method") != "S256" || q.Get("code_challenge") == "" || q.Get("access_type") != "offline" {
		return fmt.Errorf("pedido sem PKCE ou sem acesso offline: %s", endereco)
	}
	volta := url.Values{"state": {q.Get("state")}}
	s.mu.Lock()
	if s.Recusar {
		volta.Set("error", "access_denied")
	} else {
		s.seq++
		codigo := fmt.Sprintf("codigo-%d", s.seq)
		s.desafios[codigo] = q.Get("code_challenge")
		volta.Set("code", codigo)
	}
	s.mu.Unlock()
	go func() {
		resp, err := http.Get(q.Get("redirect_uri") + "?" + volta.Encode())
		if err == nil {
			resp.Body.Close()
		}
	}()
	return nil
}

// Revogar retira a permissão (o próximo uso do refresh token falha).
func (s *Servidor) Revogar() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.renovar = map[string]bool{}
	s.acessos = map[string]bool{}
}

func (s *Servidor) servir(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.URL.Path == "/token":
		s.token(w, r)
		return
	}
	s.mu.Lock()
	autorizado := s.acessos[strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")]
	s.mu.Unlock()
	if !autorizado {
		http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
		return
	}
	switch {
	case r.URL.Path == "/gmail/v1/users/me/messages/send" && r.Method == http.MethodPost:
		var c struct {
			Raw string `json:"raw"`
		}
		_ = json.NewDecoder(r.Body).Decode(&c)
		b, err := base64.RawURLEncoding.DecodeString(c.Raw)
		if err != nil {
			http.Error(w, "raw inválido", http.StatusBadRequest)
			return
		}
		s.mu.Lock()
		s.Enviados = append(s.Enviados, b)
		s.mu.Unlock()
		fmt.Fprint(w, `{"id":"m1"}`)
	case strings.HasPrefix(r.URL.Path, "/drive/v3/files") || strings.HasPrefix(r.URL.Path, "/upload/drive/v3/files"):
		s.drive(w, r)
	default:
		http.NotFound(w, r)
	}
}

func (s *Servidor) token(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	s.mu.Lock()
	defer s.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	s.seq++
	acesso := fmt.Sprintf("acesso-%d", s.seq)
	switch r.Form.Get("grant_type") {
	case "authorization_code":
		desafio, ok := s.desafios[r.Form.Get("code")]
		h := sha256.Sum256([]byte(r.Form.Get("code_verifier")))
		if !ok || base64.RawURLEncoding.EncodeToString(h[:]) != desafio {
			w.WriteHeader(http.StatusBadRequest)
			fmt.Fprint(w, `{"error":"invalid_grant","error_description":"PKCE não confere"}`)
			return
		}
		delete(s.desafios, r.Form.Get("code"))
		renov := fmt.Sprintf("renovacao-%d", s.seq)
		s.acessos[acesso], s.renovar[renov] = true, true
		payload := base64.RawURLEncoding.EncodeToString([]byte(`{"email":"` + s.Email + `"}`))
		_ = json.NewEncoder(w).Encode(map[string]any{"access_token": acesso, "refresh_token": renov, "expires_in": 3600,
			"scope": "openid email " + google.EscopoGmail + " " + google.EscopoDrive, "id_token": "x." + payload + ".y"})
	case "refresh_token":
		if !s.renovar[r.Form.Get("refresh_token")] {
			w.WriteHeader(http.StatusBadRequest)
			fmt.Fprint(w, `{"error":"invalid_grant"}`)
			return
		}
		s.acessos[acesso] = true
		_ = json.NewEncoder(w).Encode(map[string]any{"access_token": acesso, "expires_in": 3600})
	default:
		w.WriteHeader(http.StatusBadRequest)
		fmt.Fprint(w, `{"error":"unsupported_grant_type"}`)
	}
}

var (
	reNome   = regexp.MustCompile(`name = '([^']*)'`)
	reParent = regexp.MustCompile(`'([^']*)' in parents`)
)

func (s *Servidor) drive(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	caminho := strings.TrimPrefix(strings.TrimPrefix(r.URL.Path, "/upload"), "/drive/v3/files")
	id := strings.TrimPrefix(caminho, "/")
	switch {
	case r.Method == http.MethodGet && id == "":
		q := r.URL.Query().Get("q")
		var l []map[string]string
		for _, a := range s.Arquivos {
			if m := reNome.FindStringSubmatch(q); m != nil && a.Nome != m[1] {
				continue
			}
			if m := reParent.FindStringSubmatch(q); m != nil && (len(a.Pais) == 0 || a.Pais[0] != m[1]) {
				continue
			}
			if strings.Contains(q, "mimeType = 'application/vnd.google-apps.folder'") && a.Tipo != "application/vnd.google-apps.folder" {
				continue
			}
			l = append(l, map[string]string{"id": a.ID, "name": a.Nome, "size": fmt.Sprint(len(a.Dados)), "createdTime": a.Criado.Format(time.RFC3339)})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"files": l})
	case r.Method == http.MethodGet:
		a, ok := s.Arquivos[id]
		if !ok {
			http.Error(w, "{}", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		_, _ = w.Write(a.Dados)
	case r.Method == http.MethodDelete:
		delete(s.Arquivos, id)
		w.WriteHeader(http.StatusNoContent)
	case r.Method == http.MethodPost && r.URL.Query().Get("uploadType") == "multipart":
		_, params, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
		mr := multipart.NewReader(r.Body, params["boundary"])
		p1, err := mr.NextPart()
		if err != nil {
			http.Error(w, "multipart", http.StatusBadRequest)
			return
		}
		var meta struct {
			Name    string   `json:"name"`
			Parents []string `json:"parents"`
		}
		_ = json.NewDecoder(p1).Decode(&meta)
		p2, _ := mr.NextPart()
		dados, _ := io.ReadAll(p2)
		s.seq++
		a := &Arquivo{ID: fmt.Sprintf("arq-%d", s.seq), Nome: meta.Name, Pais: meta.Parents, Dados: dados, Criado: time.Now()}
		s.Arquivos[a.ID] = a
		_ = json.NewEncoder(w).Encode(map[string]string{"id": a.ID})
	case r.Method == http.MethodPost:
		var meta struct {
			Name     string `json:"name"`
			MimeType string `json:"mimeType"`
		}
		_ = json.NewDecoder(r.Body).Decode(&meta)
		s.seq++
		a := &Arquivo{ID: fmt.Sprintf("pasta-%d", s.seq), Nome: meta.Name, Tipo: meta.MimeType, Criado: time.Now()}
		s.Arquivos[a.ID] = a
		_ = json.NewEncoder(w).Encode(map[string]string{"id": a.ID})
	default:
		http.Error(w, "{}", http.StatusMethodNotAllowed)
	}
}
