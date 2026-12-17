// Compare a frozen baseline with the same policy after simulated feedback.
package main

import (
	"context"
	"fmt"
	"log"
	"strings"

	"github.com/linzechengzach/agent-framework/adaptive"
	"github.com/linzechengzach/agent-framework/agent"
	"github.com/linzechengzach/agent-framework/identity"
	"github.com/linzechengzach/agent-framework/learning"
	"github.com/linzechengzach/agent-framework/mind"
	"github.com/linzechengzach/agent-framework/model"
	"github.com/linzechengzach/agent-framework/simulation"
	"github.com/linzechengzach/agent-framework/strategy"
)

func participants() (*agent.Agent, *agent.Agent) {
	a := &agent.Agent{
		Identity: identity.Agent{OwnerID: "lab", AgentID: "explainer"},
		Adaptive: &adaptive.Loop{
			Store: learning.New(), Policy: "format-v1",
			Estimate: mind.Func(func(_ context.Context, o mind.Observation) (mind.State, error) {
				return mind.State{Intention: "understand", Desire: o.Input, Confidence: 0.8}, nil
			}),
			Actions: []strategy.Action{
				{Name: "paragraph", Instruction: "用段落回答"},
				{Name: "steps", Instruction: "用步骤回答"},
			},
		},
		Model: model.Func(func(_ context.Context, m []model.Message, _ []model.Definition) (model.Message, error) {
			subject := m[len(m)-1].Content
			if m[0].Content == "用步骤回答" {
				return model.Text("assistant", "1. 明确目标："+subject+"\n2. 列出可操作的下一步。"), nil
			}
			return model.Text("assistant", "先明确目标，再列出可操作的下一步。"), nil
		}),
	}
	b := &agent.Agent{
		Identity: identity.Agent{OwnerID: "lab", AgentID: "reader"},
		Model: model.Func(func(_ context.Context, m []model.Message, _ []model.Definition) (model.Message, error) {
			if strings.Contains(m[len(m)-1].Content, "\n2.") {
				return model.Text("assistant", "清楚了"), nil
			}
			return model.Text("assistant", "请分成两步说明"), nil
		}),
	}
	return a, b
}

func judge(x simulation.Exchange) (float64, bool, error) {
	if x.Response == "清楚了" && strings.HasPrefix(x.Reply, "1.") {
		return 1, true, nil
	}
	return 0, false, nil
}

func main() {
	a, b := participants()
	ctx := context.Background()
	for _, phase := range []string{"基线", "训练", "复测"} {
		play := simulation.Play
		input := "如何准备读书分享？"
		if phase == "训练" {
			play = simulation.Train
			input = "如何整理会议笔记？"
		}
		ep, err := play(ctx, a, b, phase, input, 2, judge)
		if err != nil {
			log.Fatal(err)
		}
		var actions []string
		for _, x := range ep.Turns {
			actions = append(actions, x.Action)
		}
		fmt.Printf("%s | %s | 成功 %t | 最终分 %.0f\n", phase, strings.Join(actions, " → "), ep.Success, ep.Score)
	}
}
