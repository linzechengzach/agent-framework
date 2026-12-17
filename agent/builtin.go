package agent

import (
	"encoding/json"

	"github.com/linzechengzach/agent-framework/model"
)

func definition(name, description string, keys ...string) model.Definition {
	props := map[string]any{}
	for _, key := range keys {
		kind := "string"
		if key == "milliseconds" {
			kind = "integer"
		}
		props[key] = map[string]string{"type": kind}
	}
	schema, _ := json.Marshal(map[string]any{"type": "object", "properties": props, "required": keys, "additionalProperties": false})
	return model.Definition{Name: name, Description: description, Parameters: schema}
}

var builtins = map[string]model.Definition{
	"spawn":      definition("spawn", "Start a background goal and return its task ID.", "text"),
	"yield":      definition("yield", "Pause the current task for a delay. Call alone.", "milliseconds"),
	"receipt":    definition("receipt", "Ask the owner for input and pause. Call alone.", "text"),
	"report":     definition("report", "Publish a progress update.", "text"),
	"agent_chat": definition("agent_chat", "Ask a permitted peer and wait for its reply.", "to", "text"),
	"load_skill": definition("load_skill", "Load instructions and enable permitted tools for this turn.", "name"),
	"exec_skill": definition("exec_skill", "Run an isolated skill and return its result.", "name", "input"),
}
