// Package identity separates ownership, agent instances and conversations.
package identity

import (
	"errors"
	"strings"
)

type Agent struct{ OwnerID, AgentID, Role string }
type Scope struct{ OwnerID, AgentID, ConversationID string }

func (s Scope) Validate() error {
	for _, v := range []string{s.OwnerID, s.AgentID, s.ConversationID} {
		if strings.TrimSpace(v) == "" {
			return errors.New("owner, agent and conversation are required")
		}
	}
	return nil
}
