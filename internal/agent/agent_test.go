package agent_test

import (
	"testing"

	"github.com/polera/smolagent/internal/agent"
)

func TestParse(t *testing.T) {
	tests := []struct {
		input   string
		want    string
		kind    agent.Kind
		wantErr bool
	}{
		{input: "crush", want: "crush", kind: agent.KindMicroVM},
		{input: "CRUSH", want: "crush", kind: agent.KindMicroVM},
		{input: " opencode ", want: "opencode", kind: agent.KindContainer},
		{input: "pi", want: "pi", kind: agent.KindContainer},
		{input: "crush-linux", want: "crush-linux", kind: agent.KindContainer},
		{input: "CRUSH-LINUX", want: "crush-linux", kind: agent.KindContainer},
		{input: "", wantErr: true},
		{input: "unknown", wantErr: true},
	}

	for _, tc := range tests {
		got, err := agent.Parse(tc.input)
		if tc.wantErr {
			if err == nil {
				t.Fatalf("Parse(%q) expected error, got %+v", tc.input, got)
			}
			continue
		}
		if err != nil {
			t.Fatalf("Parse(%q) unexpected error: %v", tc.input, err)
		}
		if got.Name != tc.want || got.Kind != tc.kind {
			t.Fatalf("Parse(%q) = (%s, %s), want (%s, %s)", tc.input, got.Name, got.Kind, tc.want, tc.kind)
		}
	}
}
