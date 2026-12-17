// Package strategy selects among trusted host-defined actions.
package strategy

import (
	"errors"
	"math"
	"slices"
	"strings"

	"github.com/linzechengzach/agent-framework/mind"
)

// Action.Tools can only narrow the agent's grants. Nil inherits grants, an
// explicitly empty slice disables all tools, including dynamically loaded ones.
type Action struct {
	Name, Instruction string
	Tools             []string
	Eligible          func(mind.State) bool
}

type Stat struct {
	Count int
	Mean  float64
}

type Decision struct {
	Action    Action
	Evidence  Stat
	Exploring bool
}

// Choose uses upper confidence bounds on normalized rewards. Zero exploration
// is greedy; unseen actions then have a neutral prior of 0.5. Ties use list order.
func Choose(state mind.State, actions []Action, stats map[string]Stat, exploration float64) (Decision, error) {
	if err := state.Validate(); err != nil {
		return Decision{}, err
	}
	if exploration < 0 || math.IsNaN(exploration) || math.IsInf(exploration, 0) {
		return Decision{}, errors.New("invalid exploration coefficient")
	}
	seen := map[string]bool{}
	var candidates []Action
	total := 0
	for _, a := range actions {
		if strings.TrimSpace(a.Name) == "" || seen[a.Name] || strings.TrimSpace(a.Instruction) == "" {
			return Decision{}, errors.New("actions require unique names and instructions")
		}
		seen[a.Name] = true
		if a.Eligible != nil && !a.Eligible(state) {
			continue
		}
		candidates = append(candidates, a)
		total += stats[a.Name].Count
	}
	if len(candidates) == 0 {
		return Decision{}, errors.New("no eligible action")
	}
	best, greedy := math.Inf(-1), math.Inf(-1)
	var chosen Decision
	for _, a := range candidates {
		s := stats[a.Name]
		mean := s.Mean
		if s.Count == 0 {
			mean = 0.5
		}
		greedy = max(greedy, mean)
		score := mean
		if exploration > 0 {
			if s.Count == 0 {
				score = math.Inf(1)
			} else {
				score += exploration * math.Sqrt(2*math.Log(float64(total+1))/float64(s.Count))
			}
		}
		if score > best {
			a.Tools = slices.Clone(a.Tools)
			chosen = Decision{Action: a, Evidence: s}
			best = score
		}
	}
	chosen.Exploring = exploration > 0 && (chosen.Evidence.Count == 0 || chosen.Evidence.Mean < greedy)
	return chosen, nil
}
