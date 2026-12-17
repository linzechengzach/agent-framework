// Run with go run ./examples/adaptive-review. No network or API key required.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"

	"github.com/linzechengzach/agent-framework/adaptive"
	"github.com/linzechengzach/agent-framework/agent"
	"github.com/linzechengzach/agent-framework/communication"
	"github.com/linzechengzach/agent-framework/config"
	"github.com/linzechengzach/agent-framework/identity"
	"github.com/linzechengzach/agent-framework/learning"
	"github.com/linzechengzach/agent-framework/mind"
	"github.com/linzechengzach/agent-framework/model"
	"github.com/linzechengzach/agent-framework/strategy"
)

// These deterministic fixtures stand in for a model and an independent reviewer.
func estimate(_ context.Context, o mind.Observation) (mind.State, error) {
	state := mind.State{Desire: "准备通知", Intention: "clarify", Receptivity: 0.5, Confidence: 0.25}
	if strings.HasPrefix(o.Input, "精简：") {
		state.Belief = "已有草稿"
		state.Intention = "shorten"
		state.Confidence = 0.95
	}
	return state, nil
}

func writer(_ context.Context, m []model.Message, defs []model.Definition) (model.Message, error) {
	last := m[len(m)-1]
	if last.Role == "tool" {
		return model.Text("assistant", last.Content), nil
	}
	if m[0].Content == "先确认需求" {
		return model.Text("assistant", "你希望精简哪一段？"), nil
	}
	draft := strings.TrimPrefix(last.Content, "精简：")
	if len(defs) == 0 {
		return model.Text("assistant", draft), nil
	}
	args, _ := json.Marshal(map[string]string{"to": "editor", "text": draft})
	return model.Invoke("edit", "agent_chat", string(args)), nil
}

func review(_ context.Context, r adaptive.Result) (float64, error) {
	if r.Action == "clarify" {
		if strings.HasSuffix(r.Output, "？") {
			return 1, nil
		}
		return 0, nil
	}
	draft := strings.TrimPrefix(r.Input, "精简：")
	target := strings.ReplaceAll(draft, "将会在", "将在")
	if r.Output == target {
		return 1, nil
	}
	return 0, nil
}

func build(store *learning.Store) (*agent.Agent, error) {
	router := new(communication.Router)
	editor := agent.Agent{Identity: identity.Agent{OwnerID: "demo", AgentID: "editor"},
		Policy: config.Policy{Peers: []string{"writer"}},
		Model: model.Func(func(_ context.Context, m []model.Message, _ []model.Definition) (model.Message, error) {
			return model.Text("assistant", strings.ReplaceAll(m[len(m)-1].Content, "将会在", "将在")), nil
		})}
	if err := router.Register("demo", "editor", editor.Receive); err != nil {
		return nil, err
	}
	certain := func(s mind.State) bool { return s.Confidence >= 0.7 }
	loop := &adaptive.Loop{
		Policy: "review-v1", Store: store, Estimate: mind.Func(estimate), Evaluate: review,
		Bucket: func(s mind.State) string { return s.Intention },
		Actions: []strategy.Action{
			{Name: "clarify", Instruction: "先确认需求", Tools: []string{}, Eligible: func(s mind.State) bool { return !certain(s) }},
			{Name: "direct", Instruction: "直接给出草稿", Tools: []string{}, Eligible: certain},
			{Name: "peer", Instruction: "请校对分身精简文字", Tools: []string{"agent_chat"}, Eligible: certain},
		},
	}
	return &agent.Agent{Identity: identity.Agent{OwnerID: "demo", AgentID: "writer"},
		Model: model.Func(writer), Messenger: router, Adaptive: loop,
		Policy: config.Policy{Tools: []string{"agent_chat"}, Peers: []string{"editor"}}}, nil
}

func main() {
	a, err := build(learning.New())
	if err != nil {
		log.Fatal(err)
	}
	for i, goal := range []string{"帮忙看看", "精简：读书会将会在周五举行。", "精简：读书会将会在周五举行。", "精简：讲座将会在周六举行。"} {
		r, err := a.Run(context.Background(), "demo", goal)
		if err != nil {
			log.Fatal(err)
		}
		if r.FeedbackError != nil {
			log.Fatal(r.FeedbackError)
		}
		fmt.Printf("%d | %s | %s | 历史样本 %d | 得分 %.0f | %s\n", i+1, r.Plan.State.Intention, r.Record.Action, r.Plan.Decision.Evidence.Count, *r.Record.Score, r.Reply)
	}
}
