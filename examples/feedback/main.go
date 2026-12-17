// A user-rated assistant. Without LLM_BASE_URL it uses deterministic fixtures.
package main

import (
	"bufio"
	"context"
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/linzechengzach/agent-framework/adaptive"
	"github.com/linzechengzach/agent-framework/agent"
	"github.com/linzechengzach/agent-framework/identity"
	"github.com/linzechengzach/agent-framework/learning"
	"github.com/linzechengzach/agent-framework/memory"
	"github.com/linzechengzach/agent-framework/mind"
	"github.com/linzechengzach/agent-framework/model"
	"github.com/linzechengzach/agent-framework/strategy"
)

func build(path string) (*agent.Agent, error) {
	store, err := learning.Open(path)
	if err != nil {
		return nil, err
	}
	loop := &adaptive.Loop{
		Store: store, Policy: "offline-format-v1",
		Estimate: mind.Func(func(_ context.Context, o mind.Observation) (mind.State, error) {
			return mind.State{Intention: "organize", Desire: o.Input, Confidence: 0.8}, nil
		}),
		Bucket: func(s mind.State) string {
			if s.Confidence < 0.5 {
				return "uncertain"
			}
			return "clear"
		},
		Actions: []strategy.Action{
			{Name: "clarify", Instruction: "需求不明确，先问一个澄清问题。", Eligible: func(s mind.State) bool { return s.Confidence < 0.5 }},
			{Name: "brief", Instruction: "用一句话回答。", Eligible: func(s mind.State) bool { return s.Confidence >= 0.5 }},
			{Name: "steps", Instruction: "用编号列出两个步骤。", Eligible: func(s mind.State) bool { return s.Confidence >= 0.5 }},
		},
	}
	a := &agent.Agent{Identity: identity.Agent{OwnerID: "local", AgentID: "organizer"}, Adaptive: loop, Memory: memory.New()}
	a.Model = model.Func(func(_ context.Context, m []model.Message, _ []model.Definition) (model.Message, error) {
		goal := m[len(m)-1].Content
		if m[0].Content == loop.Actions[1].Instruction {
			return model.Text("assistant", "先为「"+goal+"」列出目标，再确定下一步。"), nil
		}
		return model.Text("assistant", "1. 写下「"+goal+"」的目标。\n2. 选出今天能做的一步。"), nil
	})
	if url := os.Getenv("LLM_BASE_URL"); url != "" {
		backend := model.OpenAI{BaseURL: url, Model: os.Getenv("LLM_MODEL"), APIKey: os.Getenv("LLM_API_KEY")}
		if backend.Model == "" {
			return nil, fmt.Errorf("set LLM_MODEL when using LLM_BASE_URL")
		}
		loop.Policy = "model-format-v1/" + backend.Model
		loop.Estimate = mind.ModelEstimator{Model: backend}
		a.Model = backend
	}
	return a, nil
}
func main() {
	path := os.Getenv("AGENT_FEEDBACK_PATH")
	if path == "" {
		path = "data/feedback.json"
	}
	a, err := build(path)
	if err != nil {
		log.Fatal(err)
	}
	if os.Getenv("LLM_BASE_URL") == "" {
		fmt.Println("本地模拟模式，使用固定模板。")
	} else {
		fmt.Println("模型模式，本次会话将发送至已配置的模型服务。")
	}
	in := bufio.NewScanner(os.Stdin)
	for {
		fmt.Println("输入任务，留空退出")
		if !in.Scan() || strings.TrimSpace(in.Text()) == "" {
			break
		}
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		r, err := a.Run(ctx, "interactive", in.Text())
		cancel()
		if err != nil {
			log.Fatal(err)
		}
		if r.FeedbackError != nil {
			log.Fatal(r.FeedbackError)
		}
		fmt.Printf("策略 %s，已评分样本 %d\n%s\n", r.Record.Action, r.Plan.Decision.Evidence.Count, r.Reply)
		for {
			fmt.Println("请输入 0 到 1 的评分，留空跳过")
			if !in.Scan() || strings.TrimSpace(in.Text()) == "" {
				break
			}
			score, err := strconv.ParseFloat(strings.TrimSpace(in.Text()), 64)
			if err != nil || !(score >= 0 && score <= 1) {
				continue
			}
			if err = a.Adaptive.Store.Feedback(context.Background(), r.Record.Scope, r.Record.ID, score); err != nil {
				log.Fatal(err)
			}
			break
		}
	}
	if err = in.Err(); err != nil {
		log.Fatal(err)
	}
}
