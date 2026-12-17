// Package config holds per-agent capability grants. Empty lists grant nothing.
package config

type Policy struct {
	Tools      []string
	Skills     []string
	SkillTools []string
	Peers      []string
	MaxTurns   int
}
