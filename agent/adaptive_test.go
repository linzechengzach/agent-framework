package agent

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/linzechengzach/agent-framework/adaptive"
	"github.com/linzechengzach/agent-framework/learning"
	"github.com/linzechengzach/agent-framework/mind"
	"github.com/linzechengzach/agent-framework/model"
	"github.com/linzechengzach/agent-framework/strategy"
	"github.com/linzechengzach/agent-framework/task"
)

func adaptiveDemo(fn model.Func) *Agent {
	a := demo(fn)
	a.Adaptive = &adaptive.Loop{Store: learning.New(), Policy: "v1", Estimate: mind.Func(func(context.Context, mind.Observation) (mind.State, error) {
		return mind.State{Belief: "untrusted", Confidence: 0.6}, nil
	}), Actions: []strategy.Action{{Name: "safe", Instruction: "help"}}}
	return a
}

func TestAdaptiveResumeExactlyOnce(t *testing.T) {
	a := adaptiveDemo(func(_ context.Context, m []model.Message, _ []model.Definition) (model.Message, error) {
		if m[0].Role != "system" || strings.Contains(m[0].Content, "untrusted") {
			return model.Message{}, errors.New("unsafe prompt")
		}
		last := m[len(m)-1]
		if last.Role == "user" {
			return model.Invoke("id", "receipt", `{"text":"ready?"}`), nil
		}
		return model.Text("assistant", last.Content), nil
	})
	e := task.New(1)
	defer e.Close()
	a.Tasks = e
	a.Policy.Tools = []string{"receipt"}
	estimates := 0
	a.Adaptive.Estimate = mind.Func(func(context.Context, mind.Observation) (mind.State, error) {
		estimates++
		return mind.State{Belief: "untrusted"}, nil
	})
	a.Adaptive.Evaluate = func(_ context.Context, r adaptive.Result) (float64, error) {
		if r.Output != "ok" || r.Turns != 2 || len(r.Tools) != 1 {
			return 0, errors.New("wrong trajectory")
		}
		return 1, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	id, err := a.Start(ctx, "c", "start", task.Options{})
	if err != nil {
		t.Fatal(err)
	}
	s, err := e.Wait(ctx, "o", id)
	if err != nil || s.Status != task.Awaiting {
		t.Fatal(s, err)
	}
	if err = e.Respond("o", id, s.Request.ID, "ok"); err != nil {
		t.Fatal(err)
	}
	s, err = e.Wait(ctx, "o", id)
	if err != nil || s.Status != task.Completed || estimates != 1 {
		t.Fatal(s, err, estimates)
	}
	key := learning.Key{OwnerID: "o", AgentID: "a", Policy: "v1", Bucket: "default"}
	if st := a.Adaptive.Store.Stats(key)["safe"]; st.Count != 1 || st.Mean != 1 {
		t.Fatal(st)
	}
}

func TestActionCannotEscalateTools(t *testing.T) {
	a := adaptiveDemo(func(_ context.Context, m []model.Message, d []model.Definition) (model.Message, error) {
		if len(d) != 1 || d[0].Name != "exec_skill" {
			t.Errorf("unexpected tools %v", d)
		}
		return model.Invoke("x", "exec_skill", `{"name":"clean","input":"x"}`), nil
	})
	a.Policy.Tools = []string{"exec_skill", "agent_chat"}
	a.Policy.SkillTools = []string{"trim"}
	a.Policy.Skills = []string{"clean"}
	a.Adaptive.Actions[0].Tools = []string{"exec_skill", "ungranted"}
	if _, err := a.Chat(context.Background(), "c", "begin"); err == nil || !strings.Contains(err.Error(), "skill tool denied") {
		t.Fatal(err)
	}
}

func TestFeedbackFailurePreservesReply(t *testing.T) {
	a := adaptiveDemo(func(context.Context, []model.Message, []model.Definition) (model.Message, error) {
		return model.Text("assistant", "ok"), nil
	})
	a.Adaptive.Evaluate = func(context.Context, adaptive.Result) (float64, error) { return 2, nil }
	r, err := a.Run(context.Background(), "c", "hello")
	if err != nil || r.Reply != "ok" || r.FeedbackError == nil || len(a.Adaptive.Store.Stats(r.Plan.Key)) != 0 {
		t.Fatal(r, err)
	}
}
