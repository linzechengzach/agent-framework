package strategy

import (
	"testing"

	"github.com/linzechengzach/agent-framework/mind"
)

func TestExploreAndFilter(t *testing.T) {
	actions := []Action{{Name: "a", Instruction: "a"}, {Name: "b", Instruction: "b", Tools: []string{}}}
	stats := map[string]Stat{"a": {Count: 5, Mean: 1}}
	x, err := Choose(mind.State{}, actions, stats, 0)
	if err != nil || x.Action.Name != "a" {
		t.Fatal(x, err)
	}
	x, err = Choose(mind.State{}, actions, stats, 0.2)
	if err != nil || x.Action.Name != "b" || x.Action.Tools == nil || !x.Exploring {
		t.Fatal(x, err)
	}
	actions[1].Eligible = func(mind.State) bool { return false }
	x, err = Choose(mind.State{}, actions, stats, 1)
	if err != nil || x.Action.Name != "a" {
		t.Fatal(x, err)
	}
	if _, err = Choose(mind.State{}, actions[1:], stats, 0); err == nil {
		t.Fatal("no eligible actions")
	}
}
