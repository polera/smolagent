package agent

import (
	"fmt"
	"strings"
)

type Kind string

const (
	KindMicroVM   Kind = "smolbsd-microvm"
	KindContainer Kind = "linux-container"
)

type Spec struct {
	Name        string
	Kind        Kind
	Service     string
	Description string
}

var registry = []Spec{
	{
		Name:        "crush",
		Kind:        KindMicroVM,
		Description: "Crush coding agent in a smolBSD NetBSD microVM",
	},
	{
		Name:        "opencode",
		Kind:        KindContainer,
		Service:     "opencode",
		Description: "OpenCode CLI in a locked-down Alpine Linux container",
	},
	{
		Name:        "pi",
		Kind:        KindContainer,
		Service:     "pi",
		Description: "Pi coding agent in a locked-down Alpine Linux container",
	},
	{
		Name:        "crush-linux",
		Kind:        KindContainer,
		Service:     "crush",
		Description: "Crush coding agent in a locked-down Alpine Linux container",
	},
}

func All() []Spec {
	out := make([]Spec, len(registry))
	copy(out, registry)
	return out
}

func ValidNames() []string {
	names := make([]string, len(registry))
	for i, spec := range registry {
		names[i] = spec.Name
	}
	return names
}

func Parse(raw string) (Spec, error) {
	normalized := strings.ToLower(strings.TrimSpace(raw))
	for _, spec := range registry {
		if spec.Name == normalized {
			return spec, nil
		}
	}
	return Spec{}, fmt.Errorf("unknown agent %q (supported: %s)", raw, strings.Join(ValidNames(), ", "))
}
