package main

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/linzechengzach/agent-framework/agent"
	"github.com/linzechengzach/agent-framework/config"
	"github.com/linzechengzach/agent-framework/identity"
	"github.com/linzechengzach/agent-framework/model"
	"github.com/linzechengzach/agent-framework/task"
)

func main() {
	e := task.New(1)
	defer e.Close()
	ctx := context.Background()
	a := agent.Agent{Identity: identity.Agent{OwnerID: "demo", AgentID: "worker"}, Tasks: e, Policy: config.Policy{Tools: []string{"report", "yield"}}, Model: model.Func(func(_ context.Context, m []model.Message, _ []model.Definition) (model.Message, error) {
		switch m[len(m)-1].CallID {
		case "":
			return model.Invoke("progress", "report", `{"text":"已整理提纲"}`), nil
		case "progress":
			return model.Invoke("pause", "yield", `{"milliseconds":50}`), nil
		default:
			return model.Text("assistant", "摘要已完成"), nil
		}
	})}
	id, err := a.Start(ctx, "note", "整理笔记", task.Options{Timeout: time.Minute})
	if err != nil {
		log.Fatal(err)
	}
	s, err := e.Wait(ctx, "demo", id)
	if err != nil || s.Status != task.Completed {
		log.Fatalf("%v %s", err, s.Error)
	}
	events, _ := e.Events("demo", id)
	for _, ev := range events {
		fmt.Println(ev.Sequence, ev.Status, ev.Progress)
	}
	fmt.Println(s.Result)
}
