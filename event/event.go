// Package event exposes metadata without recording prompts or model output.
package event

import (
	"time"

	"github.com/linzechengzach/agent-framework/identity"
)

type Event struct {
	Sequence                 int
	At                       time.Time
	Scope                    identity.Scope
	TaskID, Status, Progress string
}
