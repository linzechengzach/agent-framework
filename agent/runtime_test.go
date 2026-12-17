package agent

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/linzechengzach/agent-framework/communication"
	"github.com/linzechengzach/agent-framework/config"
	"github.com/linzechengzach/agent-framework/identity"
	"github.com/linzechengzach/agent-framework/memory"
	"github.com/linzechengzach/agent-framework/model"
	"github.com/linzechengzach/agent-framework/skill"
	"github.com/linzechengzach/agent-framework/task"
	"github.com/linzechengzach/agent-framework/tool"
)

func demo(fn model.Func) *Agent {
	return &Agent{Identity: identity.Agent{OwnerID: "o", AgentID: "a"}, Model: fn, Memory: memory.New(), Skills: skill.Loader{FS: fstest.MapFS{"clean/SKILL.md": &fstest.MapFile{Data: []byte("---\nname: clean\ntools: [trim]\n---\nClean input.")}}}}
}

func TestSkillIsolation(t *testing.T) {
	a := demo(func(_ context.Context, m []model.Message, d []model.Definition) (model.Message, error) {
		last := m[len(m)-1]
		if m[0].Role == "system" {
			if len(d) != 1 || d[0].Name != "trim" || m[1].Content != "sample" {
				t.Errorf("skill scope: %v %v", m, d)
			}
			if last.Role == "tool" {
				return model.Text("assistant", last.Content), nil
			}
			return model.Invoke("private", "trim", "{}"), nil
		}
		if last.Role == "tool" {
			if len(m) != 3 || last.Content != "ok" {
				t.Errorf("parent scope: %v", m)
			}
			return model.Text("assistant", "done"), nil
		}
		return model.Invoke("child", "exec_skill", `{"name":"clean","input":"sample"}`), nil
	})
	a.Tools = new(tool.Registry)
	err := a.Tools.Register(model.Definition{Name: "trim", Parameters: json.RawMessage(`{"type":"object"}`)}, func(context.Context, identity.Scope, json.RawMessage) (string, error) { return "ok", nil })
	if err != nil {
		t.Fatal(err)
	}
	a.Policy = config.Policy{Tools: []string{"exec_skill"}, Skills: []string{"clean"}}
	ctx := context.Background()
	if _, err = a.Chat(ctx, "c", "hello"); err == nil {
		t.Fatal("ungranted tool")
	}
	a.Policy.SkillTools = []string{"trim"}
	if v, err := a.Chat(ctx, "c", "hello"); err != nil || v != "done" {
		t.Fatal(v, err)
	}
	h, _, _ := a.Memory.Read(ctx, identity.Scope{OwnerID: "o", AgentID: "a", ConversationID: "c"})
	if len(h) != 2 {
		t.Fatal(h)
	}
}

func TestBackgroundTools(t *testing.T) {
	e := task.New(1)
	defer e.Close()
	a := demo(func(ctx context.Context, m []model.Message, d []model.Definition) (model.Message, error) {
		last := m[len(m)-1]
		if task.ID(ctx) == "" {
			if last.Role == "tool" {
				return model.Text("assistant", last.Content), nil
			}
			return model.Invoke("start", "spawn", `{"text":"review"}`), nil
		}
		switch last.CallID {
		case "":
			return model.Invoke("p", "report", `{"text":"started"}`), nil
		case "p":
			return model.Invoke("y", "yield", `{"milliseconds":1}`), nil
		case "y":
			return model.Invoke("ask", "receipt", `{"text":"approve?"}`), nil
		default:
			return model.Text("assistant", last.Content), nil
		}
	})
	a.Policy.Tools = []string{"spawn", "yield", "receipt", "report"}
	a.Tasks = e
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	id, err := a.Chat(ctx, "c", "begin")
	if err != nil {
		t.Fatal(err)
	}
	s, err := e.Wait(ctx, "o", id)
	if err != nil || s.Status != task.Awaiting || s.Progress != "started" {
		t.Fatal(s, err)
	}
	if err = e.Respond("o", id, s.Request.ID, "no"); err != nil {
		t.Fatal(err)
	}
	s, err = e.Wait(ctx, "o", id)
	if err != nil || s.Status != task.Completed || s.Result != "no" {
		t.Fatal(s, err)
	}
}

func TestDeniedCall(t *testing.T) {
	a := demo(func(context.Context, []model.Message, []model.Definition) (model.Message, error) {
		return model.Invoke("x", "unavailable", "{}"), nil
	})
	if _, err := a.Chat(context.Background(), "c", "go"); err == nil {
		t.Fatal("unexpected grant")
	}
}

func TestPeerRouting(t *testing.T) {
	ctx := context.Background()
	router := new(communication.Router)
	a := demo(func(_ context.Context, m []model.Message, d []model.Definition) (model.Message, error) {
		last := m[len(m)-1]
		if last.Role == "tool" {
			return model.Text("assistant", last.Content), nil
		}
		return model.Invoke("1", "agent_chat", `{"to":"b","text":"hello"}`), nil
	})
	b := demo(func(_ context.Context, m []model.Message, d []model.Definition) (model.Message, error) {
		return model.Text("assistant", "ok"), nil
	})
	b.Identity.AgentID = "b"
	a.Policy = config.Policy{Peers: []string{"b"}, Tools: []string{"agent_chat"}}
	b.Policy = config.Policy{Peers: []string{"a"}, Tools: []string{"agent_chat"}}
	a.Messenger = router
	b.Messenger = router
	for _, x := range []*Agent{a, b} {
		if err := router.Register("o", x.Identity.AgentID, x.Receive); err != nil {
			t.Fatal(err)
		}
	}
	if v, err := a.Chat(ctx, "thread", "start"); err != nil || v != "ok" {
		t.Fatal(v, err)
	}
	b.Model = model.Func(func(context.Context, []model.Message, []model.Definition) (model.Message, error) {
		return model.Invoke("back", "agent_chat", `{"to":"a","text":"repeat"}`), nil
	})
	if _, err := a.Chat(ctx, "cycle", "start"); err == nil || !strings.Contains(err.Error(), "cycle") {
		t.Fatal(err)
	}
	b.Policy.Peers = nil
	if _, err := a.Chat(ctx, "denied", "start"); err == nil {
		t.Fatal("peer grant ignored")
	}
}

func TestDynamicToolsAreTurnLocal(t *testing.T) {
	a := demo(func(_ context.Context, m []model.Message, d []model.Definition) (model.Message, error) {
		last := m[len(m)-1]
		if last.Role == "user" {
			if len(d) != 1 || d[0].Name != "load_skill" {
				t.Errorf("tool leaked into next turn: %v", d)
			}
			return model.Invoke("load", "load_skill", `{"name":"clean"}`), nil
		}
		if len(d) != 2 || d[1].Name != "trim" {
			t.Errorf("missing skill tool: %v", d)
		}
		return model.Text("assistant", "ok"), nil
	})
	a.Tools = new(tool.Registry)
	if err := a.Tools.Register(model.Definition{Name: "trim", Parameters: json.RawMessage("{}")}, func(context.Context, identity.Scope, json.RawMessage) (string, error) { return "", nil }); err != nil {
		t.Fatal(err)
	}
	a.Policy = config.Policy{Tools: []string{"load_skill"}, Skills: []string{"clean"}, SkillTools: []string{"trim"}}
	for i := 0; i < 2; i++ {
		if _, err := a.Chat(context.Background(), "test", "load"); err != nil {
			t.Fatal(err)
		}
	}
}

func TestSeparateWorker(t *testing.T) {
	e := task.New(1)
	defer e.Close()
	parent := demo(nil)
	parent.Tasks = e
	worker := demo(func(_ context.Context, _ []model.Message, d []model.Definition) (model.Message, error) {
		if len(d) != 1 || d[0].Name != "report" {
			return model.Message{}, context.Canceled
		}
		return model.Text("assistant", "worker result"), nil
	})
	parent.Worker = worker
	worker.Policy.Tools = []string{"report"}
	worker.Identity.AgentID = "worker"
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	id, err := parent.Start(ctx, "session", "make note", task.Options{})
	if err != nil {
		t.Fatal(err)
	}
	s, err := e.Wait(ctx, "o", id)
	if err != nil || s.Result != "worker result" || s.Scope.AgentID != "worker" {
		t.Fatal(s, err)
	}
	worker.Identity.OwnerID = "other"
	if _, err = parent.Start(ctx, "session", "make note", task.Options{}); err == nil {
		t.Fatal("cross-owner worker")
	}
}
