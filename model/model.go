// Package model defines the model boundary and a Chat Completions adapter.
package model

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type Function struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

type Call struct {
	ID       string   `json:"id"`
	Type     string   `json:"type"`
	Function Function `json:"function"`
}

func Invoke(id, name, args string) Message {
	return Message{Role: "assistant", Calls: []Call{{id, "function", Function{name, args}}}}
}

type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
	Calls   []Call `json:"tool_calls,omitempty"`
	CallID  string `json:"tool_call_id,omitempty"`
}

func Text(role, content string) Message { return Message{Role: role, Content: content} }

type Definition struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Parameters  json.RawMessage `json:"parameters"`
}

type Model interface {
	Generate(context.Context, []Message, []Definition) (Message, error)
}

type Func func(context.Context, []Message, []Definition) (Message, error)

func (f Func) Generate(c context.Context, m []Message, d []Definition) (Message, error) {
	return f(c, m, d)
}

type OpenAI struct {
	BaseURL, Model, APIKey string
	Client                 *http.Client
}

func (o OpenAI) Generate(ctx context.Context, msg []Message, defs []Definition) (Message, error) {
	if o.BaseURL == "" || o.Model == "" {
		return Message{}, fmt.Errorf("base URL and model required")
	}
	payload := map[string]any{"model": o.Model, "messages": msg}
	if len(defs) > 0 {
		var tools []any
		for _, d := range defs {
			tools = append(tools, map[string]any{"type": "function", "function": d})
		}
		payload["tools"] = tools
	}
	b, err := json.Marshal(payload)
	if err != nil {
		return Message{}, err
	}
	req, err := http.NewRequestWithContext(ctx, "POST", strings.TrimRight(o.BaseURL, "/")+"/chat/completions", bytes.NewReader(b))
	if err != nil {
		return Message{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	if o.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+o.APIKey)
	}
	client := o.Client
	if client == nil {
		client = &http.Client{Timeout: 2 * time.Minute}
	}
	resp, err := client.Do(req)
	if err != nil {
		return Message{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return Message{}, fmt.Errorf("model HTTP status %d", resp.StatusCode)
	}
	var out struct {
		Choices []struct {
			Message Message
			Finish  string `json:"finish_reason"`
		}
	}
	if err = json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&out); err != nil {
		return Message{}, err
	}
	if len(out.Choices) == 0 || out.Choices[0].Message.Role != "assistant" {
		return Message{}, fmt.Errorf("missing assistant response")
	}
	choice := out.Choices[0]
	if choice.Finish == "length" || choice.Finish == "content_filter" {
		return Message{}, fmt.Errorf("incomplete response: %s", choice.Finish)
	}
	return choice.Message, nil
}
