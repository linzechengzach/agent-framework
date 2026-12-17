package model

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestAdapter(t *testing.T) {
	m := OpenAI{BaseURL: "https://example.invalid/v1/", Model: "test", APIKey: "dummy", Client: &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		var body struct {
			Model string
			Tools []json.RawMessage
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || len(body.Tools) != 1 || body.Model != "test" || r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer dummy" {
			t.Fatal("unexpected request")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"choices":[{"message":{"role":"assistant","tool_calls":[{"id":"x","type":"function","function":{"name":"echo","arguments":"{}"}}]}}]}`))}, nil
	})}}
	v, err := m.Generate(context.Background(), []Message{Text("user", "hello")}, []Definition{{Name: "echo", Parameters: json.RawMessage("{}")}})
	if err != nil || len(v.Calls) != 1 || v.Calls[0].Function.Name != "echo" {
		t.Fatal(v, err)
	}
}
