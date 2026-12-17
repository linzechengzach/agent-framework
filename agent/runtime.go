// Package agent composes models, explicit tool grants and resumable turns.
package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/linzechengzach/agent-framework/adaptive"
	"github.com/linzechengzach/agent-framework/communication"
	"github.com/linzechengzach/agent-framework/config"
	"github.com/linzechengzach/agent-framework/identity"
	"github.com/linzechengzach/agent-framework/learning"
	"github.com/linzechengzach/agent-framework/memory"
	"github.com/linzechengzach/agent-framework/model"
	"github.com/linzechengzach/agent-framework/prompt"
	"github.com/linzechengzach/agent-framework/skill"
	"github.com/linzechengzach/agent-framework/task"
	"github.com/linzechengzach/agent-framework/tool"
)

type Agent struct {
	Identity  identity.Agent
	Policy    config.Policy
	Model     model.Model
	Prompt    prompt.Provider
	Memory    memory.Store
	Tools     *tool.Registry
	Skills    skill.Loader
	Messenger communication.Messenger
	Tasks     *task.Engine
	// Worker optionally handles background turns with separate grants and model.
	Worker *Agent
	// Adaptive is optional. Configure once before starting concurrent turns.
	Adaptive *adaptive.Loop
}

type pathKey struct{}
type turn struct {
	plan                 adaptive.Plan
	record               learning.Record
	feedbackErr          error
	ceiling, used        []string
	a                    *Agent
	scope                identity.Scope
	goal                 string
	messages             []model.Message
	allowed              []string
	path                 []string
	turns                int
	pending              string
	background, isolated bool
	taskID               string
}

func (a *Agent) newTurn(ctx context.Context, conversation, goal string) (*turn, error) {
	s := identity.Scope{OwnerID: a.Identity.OwnerID, AgentID: a.Identity.AgentID, ConversationID: conversation}
	if err := s.Validate(); err != nil {
		return nil, err
	}
	if a.Model == nil || strings.TrimSpace(goal) == "" {
		return nil, errors.New("model and input required")
	}
	path, _ := ctx.Value(pathKey{}).([]string)
	if len(path) >= 8 || slices.Contains(path, s.AgentID) {
		return nil, errors.New("agent routing cycle or hop limit")
	}
	return &turn{a: a, scope: s, goal: goal, allowed: slices.Clone(a.Policy.Tools), path: append(slices.Clone(path), s.AgentID)}, nil
}

func (a *Agent) Chat(ctx context.Context, conversation, input string) (string, error) {
	r, err := a.Run(ctx, conversation, input)
	return r.Reply, err
}

func (a *Agent) front(ctx context.Context, conversation, input string) (*turn, error) {
	if strings.HasPrefix(conversation, "task:") || strings.HasPrefix(conversation, "peer:") {
		return nil, errors.New("reserved conversation prefix")
	}
	return a.newTurn(ctx, conversation, input)
}

// Receive is registered with a router under this agent's owner and ID.
func (a *Agent) Receive(ctx context.Context, m communication.Message) (string, error) {
	if m.From.OwnerID != a.Identity.OwnerID || m.ReceiverID != a.Identity.AgentID || !slices.Contains(a.Policy.Peers, m.From.AgentID) {
		return "", errors.New("peer denied")
	}
	key, _ := json.Marshal([]string{m.From.AgentID, m.From.ConversationID, m.TaskID})
	t, err := a.newTurn(ctx, "peer:"+string(key), m.Content)
	if err != nil {
		return "", err
	}
	t.taskID = m.TaskID
	return t.sync(ctx)
}

func (a *Agent) Start(ctx context.Context, conversation, goal string, o task.Options) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if a.Tasks == nil {
		return "", errors.New("task engine required")
	}
	if o.MaxRetries != 0 {
		return "", errors.New("agent turns cannot safely retry side effects")
	}
	worker := a
	if a.Worker != nil {
		worker = a.Worker
		if worker.Identity.OwnerID != a.Identity.OwnerID {
			return "", errors.New("worker owner mismatch")
		}
	}
	// A submitted task starts a new call tree, independent of the caller.
	t, err := worker.newTurn(context.WithValue(ctx, pathKey{}, []string(nil)), conversation, goal)
	if err != nil {
		return "", err
	}
	t.background = true
	return a.Tasks.Submit(t.scope, o, t.step)
}

func (t *turn) sync(ctx context.Context) (string, error) {
	out, err := t.step(ctx, task.Input{})
	return out.Result, err
}

func (t *turn) init(ctx context.Context) error {
	var history []model.Message
	var note, system string
	var err error
	if t.a.Memory != nil {
		history, note, err = t.a.Memory.Read(ctx, t.scope)
		if err != nil {
			return err
		}
	}
	if t.a.Prompt != nil {
		system, err = t.a.Prompt.Render(prompt.Data{Agent: t.a.Identity, Scope: t.scope, Note: note, Skills: slices.Clone(t.a.Policy.Skills)})
		if err != nil {
			return err
		}
	}
	instruction, err := t.prepare(ctx, history, note)
	if err != nil {
		return err
	}
	if instruction != "" {
		system = strings.TrimSpace(system + "\n" + instruction)
	}
	if system != "" {
		t.messages = append(t.messages, model.Text("system", system))
	}
	t.messages = append(t.messages, history...)
	t.hint()
	t.messages = append(t.messages, model.Text("user", t.goal))
	return nil
}

func (t *turn) result(id, text string) {
	t.messages = append(t.messages, model.Message{Role: "tool", Content: text, CallID: id})
}

func (t *turn) step(ctx context.Context, in task.Input) (task.Outcome, error) {
	var zero task.Outcome
	ctx = context.WithValue(ctx, pathKey{}, t.path)
	if t.background {
		t.taskID = task.ID(ctx)
		if len(t.messages) == 0 {
			t.scope.ConversationID = "task:" + t.taskID
		}
	}
	if len(t.messages) == 0 {
		if err := t.init(ctx); err != nil {
			return zero, err
		}
	}
	if t.pending != "" {
		answer := "resumed"
		if in.ID != "" {
			answer = in.Answer
		}
		t.result(t.pending, answer)
		t.pending = ""
	}
	limit := t.a.Policy.MaxTurns
	if limit <= 0 {
		limit = 24
	}
	for t.turns < limit {
		if err := ctx.Err(); err != nil {
			return zero, err
		}
		t.turns++
		defs, err := t.definitions()
		if err != nil {
			return zero, err
		}
		resp, err := t.a.Model.Generate(ctx, t.messages, defs)
		if err != nil {
			return zero, err
		}
		if err = ctx.Err(); err != nil {
			return zero, err
		}
		resp.Role = "assistant"
		if len(resp.Calls) == 0 {
			if !t.isolated && t.a.Memory != nil {
				if err = t.a.Memory.Append(ctx, t.scope, model.Text("user", t.goal), resp); err != nil {
					return zero, err
				}
			}
			t.assess(ctx, resp.Content)
			return task.Outcome{Result: resp.Content}, nil
		}
		seen := map[string]bool{}
		for _, c := range resp.Calls {
			name := c.Function.Name
			if c.ID == "" || seen[c.ID] || !slices.ContainsFunc(defs, func(d model.Definition) bool { return d.Name == name }) {
				return zero, fmt.Errorf("invalid call or denied tool %q", name)
			}
			seen[c.ID] = true
			if (name == "yield" || name == "receipt") && len(resp.Calls) != 1 {
				return zero, errors.New("suspension requires a single tool call")
			}
		}
		t.messages = append(t.messages, resp)
		for _, c := range resp.Calls {
			if err = ctx.Err(); err != nil {
				return zero, err
			}
			if t.a.Adaptive != nil {
				t.used = append(t.used, c.Function.Name)
			}
			value, pause, err := t.execute(ctx, c.Function)
			if err != nil {
				return zero, err
			}
			if pause != nil {
				t.pending = c.ID
				return *pause, nil
			}
			t.result(c.ID, value)
		}
	}
	return zero, errors.New("agent turn limit reached")
}

func (t *turn) definitions() ([]model.Definition, error) {
	var defs []model.Definition
	for _, name := range t.allowed {
		if (name == "yield" || name == "receipt" || name == "report") && !t.background {
			continue
		}
		if name == "spawn" && (t.background || t.taskID != "" || t.isolated || len(t.path) > 1) {
			continue
		}
		d, ok := builtins[name]
		if !ok && t.a.Tools != nil {
			d, ok = t.a.Tools.Definition(name)
		}
		if !ok {
			return nil, fmt.Errorf("unknown configured tool %q", name)
		}
		d.Parameters = slices.Clone(d.Parameters)
		defs = append(defs, d)
	}
	return defs, nil
}

func (t *turn) execute(ctx context.Context, f model.Function) (string, *task.Outcome, error) {
	if _, ok := builtins[f.Name]; !ok {
		v, err := t.a.Tools.Execute(ctx, t.scope, f)
		return v, nil, err
	}
	var p struct {
		Name, Input, To, Text string
		Milliseconds          int
	}
	if err := json.Unmarshal([]byte(f.Arguments), &p); err != nil {
		return "", nil, err
	}
	switch f.Name {
	case "yield":
		if p.Milliseconds < 1 || p.Milliseconds > 86400000 {
			return "", nil, errors.New("delay must be 1..86400000 ms")
		}
		return "", &task.Outcome{Delay: time.Duration(p.Milliseconds) * time.Millisecond}, nil
	case "receipt":
		if strings.TrimSpace(p.Text) == "" {
			return "", nil, errors.New("empty question")
		}
		return "", &task.Outcome{Question: p.Text}, nil
	case "report":
		return "reported", nil, task.Report(ctx, p.Text)
	case "spawn":
		id, err := t.a.Start(ctx, t.scope.ConversationID, p.Text, task.Options{Timeout: time.Hour})
		return id, nil, err
	case "agent_chat":
		if t.a.Messenger == nil || !slices.Contains(t.a.Policy.Peers, p.To) {
			return "", nil, errors.New("peer denied")
		}
		result, err := t.a.Messenger.Send(ctx, communication.Message{From: t.scope, ReceiverID: p.To, TaskID: t.taskID, Content: p.Text})
		return result, nil, err
	case "load_skill", "exec_skill":
		if !slices.Contains(t.a.Policy.Skills, p.Name) {
			return "", nil, errors.New("skill denied")
		}
		s, err := t.a.Skills.Load(p.Name)
		if err != nil {
			return "", nil, err
		}
		for _, n := range s.Tools {
			if !t.permits(n) || (!slices.Contains(t.a.Policy.Tools, n) && !slices.Contains(t.a.Policy.SkillTools, n)) {
				return "", nil, fmt.Errorf("skill tool denied: %q", n)
			}
		}
		if f.Name == "load_skill" {
			for _, n := range s.Tools {
				if !slices.Contains(t.allowed, n) {
					t.allowed = append(t.allowed, n)
				}
			}
			return s.Body, nil, nil
		}
		if t.isolated {
			return "", nil, errors.New("nested skill execution disabled")
		}
		child := &turn{a: t.a, scope: t.scope, isolated: true, ceiling: t.ceiling, path: t.path, taskID: t.taskID, allowed: s.Tools, messages: []model.Message{model.Text("system", s.Body), model.Text("user", p.Input)}}
		v, err := child.sync(ctx)
		t.used = append(t.used, child.used...)
		return v, nil, err
	}
	return "", nil, errors.New("unknown operation")
}
