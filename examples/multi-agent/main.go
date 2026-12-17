package main

import (
	"context"
	"fmt"
	"log"

	"github.com/linzechengzach/agent-framework/agent"
	"github.com/linzechengzach/agent-framework/communication"
	"github.com/linzechengzach/agent-framework/config"
	"github.com/linzechengzach/agent-framework/identity"
	"github.com/linzechengzach/agent-framework/model"
)

func main() {
	router := new(communication.Router)
	peer := agent.Agent{Identity: identity.Agent{OwnerID: "demo", AgentID: "reader"}, Policy: config.Policy{Peers: []string{"author"}}, Model: model.Func(func(_ context.Context, m []model.Message, _ []model.Definition) (model.Message, error) {
		return model.Text("assistant", "建议补充活动开始时间。"), nil
	})}
	if err := router.Register("demo", "reader", peer.Receive); err != nil {
		log.Fatal(err)
	}
	author := agent.Agent{Identity: identity.Agent{OwnerID: "demo", AgentID: "author"}, Policy: config.Policy{Tools: []string{"agent_chat"}, Peers: []string{"reader"}}, Messenger: router, Model: model.Func(func(_ context.Context, m []model.Message, _ []model.Definition) (model.Message, error) {
		last := m[len(m)-1]
		if last.Role == "tool" {
			return model.Text("assistant", last.Content), nil
		}
		return model.Invoke("review", "agent_chat", `{"to":"reader","text":"请检查通知：周五举行读书会。"}`), nil
	})}
	reply, err := author.Chat(context.Background(), "meeting", "征求读者意见")
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(reply)
}
