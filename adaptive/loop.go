// Package adaptive coordinates observation, decision, evaluation and learning.
package adaptive

import (
	"context"
	"errors"
	"slices"

	"github.com/linzechengzach/agent-framework/identity"
	"github.com/linzechengzach/agent-framework/learning"
	"github.com/linzechengzach/agent-framework/mind"
	"github.com/linzechengzach/agent-framework/strategy"
)

// Result is available to the evaluator in memory. Only Record metadata is stored.
type Result struct {
	Scope                 identity.Scope
	State                 mind.State
	Input, Output, Action string
	Turns                 int
	Tools                 []string
}

type Evaluator func(context.Context, Result) (float64, error)
type Loop struct {
	Policy      string
	Estimate    mind.Estimator
	Bucket      func(mind.State) string
	Actions     []strategy.Action
	Store       *learning.Store
	OnError     func(identity.Scope, error)
	Evaluate    Evaluator
	Exploration float64
	// Frozen disables all writes and exploration, for evaluation on held-out samples.
	Frozen bool
}

type Plan struct {
	State    mind.State
	Decision strategy.Decision
	Key      learning.Key
}

func (l *Loop) Begin(ctx context.Context, o mind.Observation) (Plan, error) {
	if err := ctx.Err(); err != nil {
		return Plan{}, err
	}
	if l.Estimate == nil || l.Store == nil || l.Policy == "" {
		return Plan{}, errors.New("adaptive loop requires estimator, store and policy version")
	}
	state, err := l.Estimate.Estimate(ctx, o)
	if err != nil {
		return Plan{}, err
	}
	if err = state.Validate(); err != nil {
		return Plan{}, err
	}
	bucket := "default"
	if l.Bucket != nil {
		bucket = l.Bucket(state)
	}
	if bucket == "" {
		return Plan{}, errors.New("empty state bucket")
	}
	key := learning.Key{OwnerID: o.Scope.OwnerID, AgentID: o.Scope.AgentID, Policy: l.Policy, Bucket: bucket}
	rate := l.Exploration
	if l.Frozen {
		rate = 0
	}
	d, err := strategy.Choose(state, l.Actions, l.Store.Stats(key), rate)
	return Plan{State: state, Decision: d, Key: key}, err
}

func (l *Loop) Finish(ctx context.Context, p Plan, r Result) (learning.Record, error) {
	if err := ctx.Err(); err != nil {
		return learning.Record{}, err
	}
	r.State = p.State
	r.Action = p.Decision.Action.Name
	record := learning.Record{Scope: r.Scope, Policy: p.Key.Policy, Bucket: p.Key.Bucket, Action: r.Action, Turns: r.Turns, Tools: slices.Clone(r.Tools)}
	if record.Key() != p.Key {
		return learning.Record{}, errors.New("decision scope mismatch")
	}
	if l.Evaluate != nil {
		score, err := l.Evaluate(ctx, r)
		if err != nil {
			return record, err
		}
		if !(score >= 0 && score <= 1) {
			return record, errors.New("evaluator score outside [0,1]")
		}
		record.Score = &score
	}
	if l.Frozen {
		return record, nil
	}
	return l.Store.Append(ctx, record)
}
