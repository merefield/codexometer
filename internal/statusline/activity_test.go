package statusline

import (
	"testing"

	"github.com/merefield/codexometer/internal/codex"
)

func TestActivityLine(t *testing.T) {
	if Activity(codex.SessionProgress{}) != nil {
		t.Fatal("allocated an activity line without evidence")
	}
	for _, tc := range []struct {
		progress codex.SessionProgress
		want     ActivityLine
	}{
		{codex.SessionProgress{Kind: "AGENTS", Waiting: 3}, ActivityLine{Label: "AGENTS", Message: "Waiting for 3"}},
		{codex.SessionProgress{Kind: "AGENTS"}, ActivityLine{Label: "AGENTS", Message: "Waiting"}},
		{codex.SessionProgress{Kind: "RETRYING", Overloaded: true}, ActivityLine{Label: "RETRYING", Message: "Server overloaded"}},
		{codex.SessionProgress{Kind: "RETRYING"}, ActivityLine{Label: "RETRYING"}},
		{codex.SessionProgress{Kind: "PLAN", Step: 1, Total: 2, Steps: "▣□", Message: "Test"}, ActivityLine{Label: "PLAN", Subject: "STEP 1/2", Steps: "▣□", Message: "Test"}},
		{codex.SessionProgress{Kind: "MCP", Tool: "db.scan", Message: "10%", More: 1}, ActivityLine{Label: "MCP", Subject: "db.scan", Message: "10%", Extra: "+1 RUNNING"}},
	} {
		if got := Activity(tc.progress); got == nil || *got != tc.want {
			t.Errorf("activity=%+v, want %+v", got, tc.want)
		}
	}
}
