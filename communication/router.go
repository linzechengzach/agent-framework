// Package communication routes messages between explicitly connected agents.
package communication

import (
	"context"
	"fmt"
	"sync"

	"github.com/linzechengzach/agent-framework/identity"
)

type Message struct {
	From                        identity.Scope
	ReceiverID, TaskID, Content string
}

type Handler func(context.Context, Message) (string, error)
type Messenger interface {
	Send(context.Context, Message) (string, error)
}

type Router struct {
	mu     sync.RWMutex
	routes map[[2]string]Handler
}

func (r *Router) Register(owner, id string, h Handler) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.routes == nil {
		r.routes = make(map[[2]string]Handler)
	}
	k := [2]string{owner, id}
	if h == nil || r.routes[k] != nil {
		return fmt.Errorf("invalid or duplicate handler %q", id)
	}
	r.routes[k] = h
	return nil
}

func (r *Router) Send(ctx context.Context, m Message) (string, error) {
	if err := m.From.Validate(); err != nil {
		return "", err
	}
	r.mu.RLock()
	h := r.routes[[2]string{m.From.OwnerID, m.ReceiverID}]
	r.mu.RUnlock()
	if h == nil {
		return "", fmt.Errorf("unknown recipient %q", m.ReceiverID)
	}
	return h(ctx, m)
}
