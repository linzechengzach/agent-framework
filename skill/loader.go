// Package skill parses trusted Markdown skills from a host-provided filesystem.
package skill

import (
	"fmt"
	"io/fs"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

type Skill struct {
	Name        string
	Description string
	Tools       []string
	Body        string `yaml:"-"`
}

type Loader struct{ FS fs.FS }

var valid = regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)

func (l Loader) Load(name string) (Skill, error) {
	var s Skill
	if l.FS == nil || !valid.MatchString(name) {
		return s, fmt.Errorf("invalid skill %q", name)
	}
	b, err := fs.ReadFile(l.FS, name+"/SKILL.md")
	if err != nil {
		return s, err
	}
	text := strings.ReplaceAll(string(b), "\r\n", "\n")
	header, body, ok := strings.Cut(strings.TrimPrefix(text, "---\n"), "\n---\n")
	if !ok || !strings.HasPrefix(text, "---\n") || strings.TrimSpace(body) == "" {
		return s, fmt.Errorf("missing skill front matter or body")
	}
	dec := yaml.NewDecoder(strings.NewReader(header))
	dec.KnownFields(true)
	if err = dec.Decode(&s); err != nil {
		return s, err
	}
	if s.Name != name {
		return s, fmt.Errorf("skill name mismatch")
	}
	s.Body = strings.TrimSpace(body)
	return s, nil
}
