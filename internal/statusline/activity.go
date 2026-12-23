package statusline

import (
	"github.com/merefield/codexometer/internal/codex"
	"github.com/merefield/codexometer/internal/i18n"
)

// ActivityLine contains only display text. Keep optional parts separate so
// each renderer can fit the same projection to its available width.
type ActivityLine struct {
	Label   string `json:"label"`
	Steps   string `json:"steps,omitempty"`
	Subject string `json:"subject,omitempty"` // tool name or plan position
	Message string `json:"message,omitempty"`
	Extra   string `json:"extra,omitempty"`
}

func Activity(p codex.SessionProgress) *ActivityLine {
	if p.Kind == "" {
		return nil
	}
	line := &ActivityLine{Label: i18n.Text(p.Kind), Message: p.Message, Subject: p.Tool}
	switch p.Kind {
	case "PLAN":
		line.Steps = p.Steps
		line.Subject = i18n.Format("STEP %d/%d", p.Step, p.Total)
	case "AGENTS":
		if p.Waiting > 0 {
			line.Message = i18n.Format("Waiting for %d", p.Waiting)
		} else {
			line.Message = i18n.Text("Waiting")
		}
	case "RETRYING":
		if p.Overloaded {
			line.Message = i18n.Text("Server overloaded")
		}
	}
	if p.More > 0 {
		line.Extra = i18n.Format("+%d RUNNING", p.More)
	}
	return line
}
