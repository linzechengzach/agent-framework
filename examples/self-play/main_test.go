package main

import (
	"context"
	"testing"

	"github.com/linzechengzach/agent-framework/identity"
	"github.com/linzechengzach/agent-framework/learning"
	"github.com/linzechengzach/agent-framework/memory"
	"github.com/linzechengzach/agent-framework/simulation"
)

func TestHeldOut(t *testing.T) {
	a, b := participants()
	a.Memory = memory.New()
	ctx := context.Background()
	test := func() simulation.Episode {
		ep, err := simulation.Play(ctx, a, b, "test", "held out", 2, judge)
		if err != nil {
			t.Fatal(err)
		}
		return ep
	}
	baseline := test()
	if baseline.Success || len(baseline.Turns) != 2 {
		t.Fatal(baseline)
	}
	train, err := simulation.Train(ctx, a, b, "train", "train only", 2, judge)
	if err != nil || !train.Success || len(train.Turns) != 2 {
		t.Fatal(train, err)
	}
	after := test()
	if !after.Success || len(after.Turns) != 1 {
		t.Fatal(after)
	}
	k := learning.Key{OwnerID: "lab", AgentID: "explainer", Policy: "format-v1", Bucket: "default"}
	stats := a.Adaptive.Store.Stats(k)
	if stats["paragraph"].Count != 1 || stats["steps"].Count != 1 {
		t.Fatal(stats)
	}
	scope := identity.Scope{OwnerID: "lab", AgentID: "explainer", ConversationID: "test/assistant"}
	if len(a.Adaptive.Store.Records(scope)) != 0 {
		t.Fatal("held-out feedback persisted")
	}
	history, _, err := a.Memory.Read(ctx, scope)
	if err != nil || len(history) != 0 {
		t.Fatal(history, err)
	}
	m := simulation.Summarize([]simulation.Episode{baseline, after})
	if m.SuccessRate != 0.5 || m.MeanRounds != 1.5 || m.MeanFinalScore != 0.5 {
		t.Fatal(m)
	}
}
