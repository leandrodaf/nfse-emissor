package acesso

import (
	"context"
	"sync"
)

// SessaoLocal é o adaptador da porta Sessao para o app de desktop: uma pessoa
// por vez, guardada na memória do processo. Bloquear o app encerra a sessão.
type SessaoLocal struct {
	mu    sync.RWMutex
	ator  Ator
	ativa bool
}

// Atual devolve quem entrou (ctx é ignorado: no desktop a sessão é do processo).
func (s *SessaoLocal) Atual(context.Context) (Ator, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.ator, s.ativa
}

// Entrar troca a pessoa da sessão.
func (s *SessaoLocal) Entrar(_ context.Context, a Ator) {
	s.mu.Lock()
	s.ator, s.ativa = a, true
	s.mu.Unlock()
}

// Sair encerra a sessão.
func (s *SessaoLocal) Sair(context.Context) {
	s.mu.Lock()
	s.ator, s.ativa = Ator{}, false
	s.mu.Unlock()
}

var _ Sessao = (*SessaoLocal)(nil)
