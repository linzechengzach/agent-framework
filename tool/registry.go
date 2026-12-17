// Package tool provides explicit, per-agent tool registration.
package tool

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"

	"github.com/linzechengzach/agent-framework/identity"
	"github.com/linzechengzach/agent-framework/model"
)

type Handler func(context.Context, identity.Scope, json.RawMessage) (string, error)
type entry struct {
	def model.Definition
	fn  Handler
}

type Registry struct {
	mu      sync.RWMutex
	entries map[string]entry
}

func (r *Registry) Register(d model.Definition, h Handler) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.entries == nil {
		r.entries = map[string]entry{}
	}
	if d.Name == "" || h == nil || !json.Valid(d.Parameters) || r.entries[d.Name].fn != nil {
		return fmt.Errorf("invalid or duplicate tool %q", d.Name)
	}
	d.Parameters = append(json.RawMessage(nil), d.Parameters...)
	r.entries[d.Name] = entry{d, h}
	return nil
}

func (r *Registry) Definition(name string) (model.Definition, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	v, ok := r.entries[name]
	d := v.def
	d.Parameters = append(json.RawMessage(nil), d.Parameters...)
	return d, ok
}

func (r *Registry) Execute(ctx context.Context, s identity.Scope, f model.Function) (string, error) {
	r.mu.RLock()
	v, ok := r.entries[f.Name]
	r.mu.RUnlock()
	if !ok || !json.Valid([]byte(f.Arguments)) {
		return "", fmt.Errorf("unknown tool or invalid arguments: %s", f.Name)
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	return v.fn(ctx, s, json.RawMessage(f.Arguments))
}
