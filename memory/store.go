// Package memory separates session history from durable agent-level notes.
package memory

import (
	"context"
	"sync"

	"github.com/linzechengzach/agent-framework/identity"
	"github.com/linzechengzach/agent-framework/model"
)

type Store interface {
	Read(context.Context, identity.Scope) ([]model.Message, string, error)
	Append(context.Context, identity.Scope, ...model.Message) error
	SetNote(context.Context, identity.Scope, string) error
}

type Local struct {
	mu      sync.RWMutex
	history map[identity.Scope][]model.Message
	notes   map[[2]string]string
}

func New() *Local {
	return &Local{history: make(map[identity.Scope][]model.Message), notes: make(map[[2]string]string)}
}

func clone(ms []model.Message) []model.Message {
	result := append([]model.Message(nil), ms...)
	for i := range result {
		result[i].Calls = append([]model.Call(nil), result[i].Calls...)
	}
	return result
}

func (s *Local) Read(ctx context.Context, k identity.Scope) ([]model.Message, string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return clone(s.history[k]), s.notes[[2]string{k.OwnerID, k.AgentID}], ctx.Err()
}

func (s *Local) Append(ctx context.Context, k identity.Scope, m ...model.Message) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	s.history[k] = append(s.history[k], clone(m)...)
	return nil
}

func (s *Local) SetNote(ctx context.Context, k identity.Scope, n string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	s.notes[[2]string{k.OwnerID, k.AgentID}] = n
	return nil
}
