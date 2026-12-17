// This offline demo uses deterministic model replies. Only the human decides.
package main

import (
	"bufio"
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"github.com/linzechengzach/agent-framework/agent"
	"github.com/linzechengzach/agent-framework/communication"
	"github.com/linzechengzach/agent-framework/config"
	"github.com/linzechengzach/agent-framework/identity"
	"github.com/linzechengzach/agent-framework/model"
	"github.com/linzechengzach/agent-framework/skill"
	"github.com/linzechengzach/agent-framework/task"
)

//go:embed revise/SKILL.md
var skills embed.FS

func call(id, name string, args map[string]string) model.Message {
	b, _ := json.Marshal(args)
	return model.Invoke(id, name, string(b))
}

func writer(_ context.Context, m []model.Message, _ []model.Definition) (model.Message, error) {
	last := m[len(m)-1]
	if m[0].Role == "system" {
		if last.Role == "user" {
			return call("edit", "agent_chat", map[string]string{"to": "editor", "text": last.Content}), nil
		}
		return model.Text("assistant", last.Content), nil
	}
	switch last.CallID {
	case "":
		return call("draft", "exec_skill", map[string]string{"name": "revise", "input": last.Content}), nil
	case "draft":
		return call("approval", "receipt", map[string]string{"text": "校对稿为「" + last.Content + "」。是否通过？[y/N]"}), nil
	default:
		if strings.EqualFold(strings.TrimSpace(last.Content), "y") {
			return model.Text("assistant", "已通过，定稿为「"+m[len(m)-3].Content+"」"), nil
		}
		return model.Text("assistant", "未通过，保留草稿。"), nil
	}
}

func main() {
	ctx := context.Background()
	tasks := task.New(1)
	defer tasks.Close()
	router := new(communication.Router)
	editor := agent.Agent{Identity: identity.Agent{OwnerID: "demo", AgentID: "editor"}, Policy: config.Policy{Peers: []string{"writer"}}, Model: model.Func(func(_ context.Context, m []model.Message, _ []model.Definition) (model.Message, error) {
		return model.Text("assistant", strings.ReplaceAll(m[len(m)-1].Content, "将会在", "将在")), nil
	})}
	if err := router.Register("demo", "editor", editor.Receive); err != nil {
		log.Fatal(err)
	}
	a := agent.Agent{Identity: identity.Agent{OwnerID: "demo", AgentID: "writer"}, Policy: config.Policy{Tools: []string{"exec_skill", "receipt"}, Skills: []string{"revise"}, SkillTools: []string{"agent_chat"}, Peers: []string{"editor"}}, Model: model.Func(writer), Skills: skill.Loader{FS: skills}, Messenger: router, Tasks: tasks}
	id, err := a.Start(ctx, "note", "读书会将会在周五举行。", task.Options{Timeout: 5 * time.Minute})
	if err != nil {
		log.Fatal(err)
	}
	s, err := tasks.Wait(ctx, "demo", id)
	if err != nil || s.Status != task.Awaiting {
		log.Fatalf("review: %v %s %s", err, s.Status, s.Error)
	}
	fmt.Println(s.Request.Question)
	input := bufio.NewScanner(os.Stdin)
	input.Scan()
	if err = tasks.Respond("demo", id, s.Request.ID, input.Text()); err != nil {
		log.Fatal(err)
	}
	s, err = tasks.Wait(ctx, "demo", id)
	if err != nil || s.Status != task.Completed {
		log.Fatalf("completion: %v %s %s", err, s.Status, s.Error)
	}
	fmt.Println(s.Result)
}
