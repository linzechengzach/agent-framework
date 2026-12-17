// Package prompt renders host-supplied instructions.
package prompt

import (
	"bytes"
	"text/template"

	"github.com/linzechengzach/agent-framework/identity"
)

type Data struct {
	Agent  identity.Agent
	Scope  identity.Scope
	Note   string
	Skills []string
}

type Provider interface{ Render(Data) (string, error) }
type Template string

func (t Template) Render(d Data) (string, error) {
	tpl, e := template.New("system").Option("missingkey=error").Parse(string(t))
	if e != nil {
		return "", e
	}
	var b bytes.Buffer
	e = tpl.Execute(&b, d)
	return b.String(), e
}
