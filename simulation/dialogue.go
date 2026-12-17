// Package simulation runs bounded, alternating dialogues between two agents.
package simulation

import (
	"context"
	"errors"

	"github.com/linzechengzach/agent-framework/agent"
	"github.com/linzechengzach/agent-framework/memory"
)

type Exchange struct {
	Round                          int
	Input, Reply, Response, Action string
}

type Judge func(Exchange) (score float64, success bool, err error)
type Episode struct {
	Turns   []Exchange
	Score   float64
	Success bool
}

// participant isolates conversational memory, while sharing the host's models,
// statistics and trusted callbacks. External tool dispatch is disabled.
func participant(a *agent.Agent, train bool) *agent.Agent {
	b := *a
	b.Memory = memory.New()
	// Simulation is text-only. Do not dispatch tools, peers or jobs into the host.
	b.Policy.Tools = nil
	b.Policy.SkillTools = nil
	b.Policy.Skills = nil
	b.Messenger = nil
	b.Worker = nil
	b.Tasks = nil
	if a.Adaptive != nil {
		loop := *a.Adaptive
		loop.Frozen = !train
		b.Adaptive = &loop
	}
	return &b
}

// Play evaluates frozen policies without appending feedback or changing memory.
func Play(ctx context.Context, assistant, partner *agent.Agent, session, opening string, maxRounds int, judge Judge) (Episode, error) {
	return run(ctx, assistant, partner, session, opening, maxRounds, judge, false)
}

// Train uses the trusted judge's per-round score as delayed feedback for
// the assistant only. Never pass held-out evaluation samples to Train.
func Train(ctx context.Context, assistant, partner *agent.Agent, session, opening string, maxRounds int, judge Judge) (Episode, error) {
	return run(ctx, assistant, partner, session, opening, maxRounds, judge, true)
}

func run(ctx context.Context, assistant, partner *agent.Agent, session, opening string, maxRounds int, judge Judge, train bool) (Episode, error) {
	var ep Episode
	if assistant == nil || partner == nil || assistant == partner || session == "" || maxRounds < 1 || judge == nil {
		return ep, errors.New("invalid dialogue setup")
	}
	if train && (assistant.Adaptive == nil || assistant.Adaptive.Frozen || assistant.Adaptive.Evaluate != nil) {
		return ep, errors.New("training requires an unfrozen assistant with delayed feedback")
	}
	assistant, partner = participant(assistant, train), participant(partner, false)
	for i := 1; i <= maxRounds; i++ {
		r, err := assistant.Run(ctx, session+"/assistant", opening)
		if err != nil {
			return ep, err
		}
		if r.FeedbackError != nil {
			return ep, r.FeedbackError
		}
		other, err := partner.Run(ctx, session+"/partner", r.Reply)
		if err != nil {
			return ep, err
		}
		if other.FeedbackError != nil {
			return ep, other.FeedbackError
		}
		x := Exchange{i, opening, r.Reply, other.Reply, r.Record.Action}
		score, success, err := judge(x)
		if err != nil {
			return ep, err
		}
		if !(score >= 0 && score <= 1) {
			return ep, errors.New("invalid judge score")
		}
		if train {
			if err = assistant.Adaptive.Store.Feedback(ctx, r.Record.Scope, r.Record.ID, score); err != nil {
				return ep, err
			}
		}
		ep.Turns = append(ep.Turns, x)
		ep.Score = score
		ep.Success = success
		if success {
			break
		}
		opening = other.Reply
	}
	return ep, nil
}

type Metrics struct {
	Episodes                                int
	SuccessRate, MeanRounds, MeanFinalScore float64
}

func Summarize(episodes []Episode) Metrics {
	m := Metrics{Episodes: len(episodes)}
	if len(episodes) == 0 {
		return m
	}
	for _, e := range episodes {
		if e.Success {
			m.SuccessRate++
		}
		m.MeanFinalScore += e.Score
		m.MeanRounds += float64(len(e.Turns))
	}
	n := float64(len(episodes))
	m.SuccessRate /= n
	m.MeanRounds /= n
	m.MeanFinalScore /= n
	return m
}
