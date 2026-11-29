//go:build unix

package codex

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/gorilla/websocket"
)

func (p *daemonStatusProvider) planCommandMenu(ctx context.Context, t commandThread, path string) (SessionCommandMenu, error) {
	m := SessionCommandMenu{Title: "/plan", Help: "Switch to native Plan mode. Use /plan followed by a prompt to start that turn in Plan mode."}
	current, err := p.readQuotaSession(ctx, t.ID)
	if err != nil {
		return m, err
	}
	rows, err := p.commandRows(ctx, "collaborationMode/list", map[string]any{})
	if err != nil {
		return m, err
	}
	for _, raw := range rows {
		var v struct {
			Mode   string
			Model  *string
			Effort *string `json:"reasoning_effort"`
		}
		if json.Unmarshal(raw, &v) != nil || v.Mode != "plan" {
			continue
		}
		model, effort := current.Model, current.Effort
		if v.Model != nil {
			model = *v.Model
		}
		if v.Effort != nil {
			effort = *v.Effort
		}
		mode := map[string]any{"mode": "plan", "settings": map[string]any{"model": model, "reasoning_effort": effort, "developer_instructions": nil}}
		choice := SessionCommandChoice{Label: "Enter Plan mode", Help: model + " // " + effort, method: "thread/settings/update", params: map[string]any{"threadId": t.ID, "collaborationMode": mode}}
		if path != "plan" && path != "plan/activate" {
			_, prompt, ok := SessionCommandInputValue(path)
			if !ok || strings.TrimSpace(prompt) == "" || !approvalTextDisplayable(prompt) {
				return m, ErrSessionCommand
			}
			choice.Label, choice.Help, choice.method = "Send in Plan mode", SanitizeApprovalText(prompt), "turn/start"
			choice.params["input"] = []map[string]string{{"type": "text", "text": prompt}}
		}
		if !threadAcceptsFollowup(t.Status.Type) || parseSessionRuntimeStatus(t.Status.Type, t.Status.ActiveFlags) == sessionRuntimeApproval {
			choice.method, choice.params, choice.Unavailable = "", nil, "Waiting for idle. Refresh options when this turn finishes."
		}
		m.Revision = commandDigest([]any{current, mode})
		m.Choices = []SessionCommandChoice{choice}
		break
	}
	return m, nil
}

func (p *daemonStatusProvider) applyPlanCommand(ctx context.Context, conn *websocket.Conn, id string, choice SessionCommandChoice) error {
	t, err := p.commandThread(ctx, id)
	if err != nil || !threadAcceptsFollowup(t.Status.Type) || len(t.Status.ActiveFlags) != 0 {
		return ErrSessionCommand
	}
	var result struct{ Turn struct{ ID string } }
	if err := p.requestOnChecked(ctx, conn, choice.method, choice.params, &result, nil, func() bool {
		return !p.commandHumanWaitLocked(id) && p.statuses[id] != sessionRuntimeWorking
	}); err != nil {
		return err
	}
	if choice.method == "turn/start" && result.Turn.ID == "" {
		return ErrSessionCommand
	}
	return nil
}
