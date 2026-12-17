package main

import (
	"context"
	"fmt"
	"log"
	"os"

	"github.com/linzechengzach/agent-framework/agent"
	"github.com/linzechengzach/agent-framework/identity"
	"github.com/linzechengzach/agent-framework/model"
	"github.com/linzechengzach/agent-framework/prompt"
)

func main() {
	var backend model.Model = model.Func(func(_ context.Context, m []model.Message, _ []model.Definition) (model.Message, error) {
		return model.Text("assistant", "收到「"+m[len(m)-1].Content+"」"), nil
	})
	if url := os.Getenv("LLM_BASE_URL"); url != "" {
		backend = model.OpenAI{BaseURL: url, Model: os.Getenv("LLM_MODEL"), APIKey: os.Getenv("LLM_API_KEY")}
	}
	a := agent.Agent{Identity: identity.Agent{OwnerID: "demo", AgentID: "helper", Role: "assistant"}, Prompt: prompt.Template("You are a helpful {{.Agent.Role}}."), Model: backend}
	reply, err := a.Chat(context.Background(), "welcome", "你好")
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(reply)
}
