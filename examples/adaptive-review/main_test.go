package main

import (
	"context"
	"testing"

	"github.com/linzechengzach/agent-framework/learning"
)

func TestReviewLoop(t *testing.T) {
	a, err := build(learning.New())
	if err != nil {
		t.Fatal(err)
	}
	for i, goal := range []string{"帮忙", "精简：会议将会在周五举行。", "精简：会议将会在周五举行。", "精简：讨论将会在周三开始。"} {
		r, err := a.Run(context.Background(), "c", goal)
		if err != nil || r.FeedbackError != nil || r.Record.Action != []string{"clarify", "direct", "peer", "peer"}[i] || *r.Record.Score != []float64{1, 0, 1, 1}[i] {
			t.Fatal(i, r, err)
		}
		if i == 3 && (r.Reply != "讨论将在周三开始。" || r.Plan.Decision.Evidence.Count != 1) {
			t.Fatal(r)
		}
	}
}
