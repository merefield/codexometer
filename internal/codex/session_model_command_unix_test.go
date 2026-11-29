//go:build unix

package codex

import (
	"errors"
	"testing"
)

func TestInlineModelCommandUsesAdvertisedSettings(t *testing.T) {
	p, f := newQuotaDaemon(t)
	f.commandStatus = "active"
	ctx := t.Context()
	menu, err := p.SessionCommands(ctx, "one", `model "small" --reasoning=medium --speed Fast`)
	if err != nil || len(menu.Choices) != 1 || !menu.Choices[0].Reversible {
		t.Fatal(menu, err)
	}
	if err := p.ExecuteSessionCommand(ctx, "one", menu.Path, menu.Revision, menu.Choices[0].ID); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	if len(f.writes) != 1 || f.writes[0]["model"] != "small" || f.writes[0]["effort"] != "medium" || f.writes[0]["serviceTier"] != "flex" {
		t.Error(f.writes)
	}
	f.mu.Unlock()
	for _, input := range []string{"small --reasoning xhigh", "small --speed bogus", "small --speed fast --speed flex", "unknown --reasoning medium", "small --reasoning", "small --effort=medium"} {
		if m, err := p.SessionCommands(ctx, "one", "model "+input); err == nil {
			t.Errorf("invalid model arguments accepted: %q (%+v)", input, m)
		}
	}
	menu, err = p.SessionCommands(ctx, "one", "model --speed=flex")
	if err != nil || len(menu.Choices) != 1 || menu.Choices[0].params["serviceTier"] != "flex" {
		t.Fatal(menu, err)
	}
	menu, err = p.SessionCommands(ctx, "one", "model --speed=standard")
	if err != nil || len(menu.Choices) != 1 || menu.Choices[0].params["serviceTier"] != "default" || menu.Choices[0].params["effort"] != "medium" {
		t.Fatal(menu, err)
	}
}

func TestInlineModelCommandRejectsUnadvertisedFlex(t *testing.T) {
	p, f := newQuotaDaemon(t)
	f.mu.Lock()
	f.providerModels = map[string]map[string]any{"": providerCatalogue("small", "medium", "priority")}
	f.mu.Unlock()
	ctx := t.Context()
	menu, err := p.SessionCommands(ctx, "one", "model small --reasoning=medium --speed=flex")
	if !errors.Is(err, ErrSessionCommand) || len(menu.Choices) != 0 {
		t.Fatalf("unadvertised flex offered a model change: %+v (%v)", menu, err)
	}
	menu, err = p.SessionCommands(ctx, "one", "model small --reasoning=medium --speed=standard")
	if err != nil || len(menu.Choices) != 1 || menu.Choices[0].params["serviceTier"] != "default" {
		t.Fatalf("standard must remain available when only priority is advertised: %+v (%v)", menu, err)
	}
}
