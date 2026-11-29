//go:build unix

package codex

import "testing"

func TestPlanCommandUsesOnlyNativePlanAndSendsAtomically(t *testing.T) {
	p, f := newQuotaDaemon(t)
	f.catalogues = map[string]map[string]any{
		"collaborationMode/list": {"data": []any{
			map[string]any{"name": "Default", "mode": "default"},
			map[string]any{"name": "Plan", "mode": "plan", "reasoning_effort": "high"},
		}},
		"turn/start": {"turn": map[string]string{"id": "new-turn"}},
	}
	ctx := t.Context()
	menu, err := p.SessionCommands(ctx, "one", "plan/activate")
	if err != nil || len(menu.Choices) != 1 || !menu.Choices[0].Reversible || menu.Choices[0].Label != "Enter Plan mode" {
		t.Fatal(menu, err)
	}
	if err = p.ExecuteSessionCommand(ctx, "one", menu.Path, menu.Revision, menu.Choices[0].ID); err != nil {
		t.Fatal(err)
	}
	const prompt = "Plan a change in /tmp\n\tKeep the test coverage."
	menu, err = p.SessionCommands(ctx, "one", "plan "+prompt)
	if err != nil || len(menu.Choices) != 1 || !menu.Choices[0].Action || menu.Choices[0].Reversible || !menu.Choices[0].DirectInBalanced {
		t.Fatal(menu, err)
	}
	if err = p.ExecuteSessionCommand(ctx, "one", menu.Path, menu.Revision, menu.Choices[0].ID); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.writes) != 1 || len(f.turnStarts) != 1 {
		t.Fatal("expected one bare mode update and one self-contained turn", f.writes, f.turnStarts)
	}
	mode := f.turnStarts[0]["collaborationMode"].(map[string]any)
	input := f.turnStarts[0]["input"].([]any)[0].(map[string]any)
	if mode["mode"] != "plan" || mode["settings"].(map[string]any)["reasoning_effort"] != "high" || input["text"] != prompt {
		t.Fatal(f.turnStarts)
	}
}
