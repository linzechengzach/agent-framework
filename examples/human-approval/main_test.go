package main

import (
	"context"
	"testing"

	"github.com/linzechengzach/agent-framework/model"
)

func TestDecision(t *testing.T) {
	for _, tc := range []struct{ answer, want string }{{"y", "已通过，定稿为「稿件」"}, {"n", "未通过，保留草稿。"}} {
		result, err := writer(context.Background(), []model.Message{{Role: "tool", Content: "稿件", CallID: "draft"}, {Role: "assistant"}, {Role: "tool", Content: tc.answer, CallID: "approval"}}, nil)
		if err != nil || result.Content != tc.want {
			t.Fatal(result, err)
		}
	}
}
