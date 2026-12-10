//go:build unix

package codex

import (
	"errors"
	"testing"
)

func managedLocalPolicy(allow bool) map[string]any {
	return map[string]any{"requirements": map[string]bool{"allowLocal": allow}}
}

func TestNewSessionLocalPolicy(t *testing.T) {
	for _, tc := range []struct {
		name, agent string
		policy      map[string]any
		want        error
	}{
		{"allowed", "codex/0.176.0 (Linux)", managedLocalPolicy(true), nil},
		{"unmanaged", "codex/0.176.0 (Linux)", map[string]any{"requirements": nil}, nil},
		{"denied", "codex/0.176.0 (Linux)", managedLocalPolicy(false), ErrLocalSessionsDisabled},
		{"read failed", "codex/0.176.0 (Linux)", nil, ErrLocalSessionPolicyUnavailable},
		{"missing policy envelope", "codex/0.176.0 (Linux)", map[string]any{}, ErrLocalSessionPolicyUnavailable},
		{"legacy informational", "codex/0.175.0 (Linux)", managedLocalPolicy(false), nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, f, cwd, scope := startFixture(t, tc.agent)
			f.mu.Lock()
			if tc.policy != nil {
				f.catalogues["configRequirements/read"] = tc.policy
			}
			if tc.want != nil {
				f.catalogues["config/read"] = sessionTrustConfig(cwd, "", "initial")
			}
			f.mu.Unlock()
			id, err := c.StartSession(t.Context(), scope, cwd, "first")
			if !errors.Is(err, tc.want) || (id == "created") != (tc.want == nil) {
				t.Fatalf("start = %q, %v, want %v", id, err, tc.want)
			}
			f.mu.Lock()
			defer f.mu.Unlock()
			if tc.want != nil && len(f.trustWrites)+len(f.starts)+len(f.turnStarts) != 0 {
				t.Fatal("blocked start wrote to Codex")
			}
		})
	}
}

func TestLocalPolicyChangeInvalidatesFolderTrustOffer(t *testing.T) {
	c, f, cwd, scope := startFixture(t, "codex/0.176.0 (Linux)")
	f.mu.Lock()
	f.catalogues["configRequirements/read"] = managedLocalPolicy(true)
	f.catalogues["config/read"] = sessionTrustConfig(cwd, "", "initial")
	f.catalogues["config/batchWrite"] = map[string]any{"status": "ok"}
	f.trustAfterWrite = sessionTrustConfig(cwd, "trusted", "saved")
	f.mu.Unlock()
	_, err := c.StartSession(t.Context(), scope, cwd, "first")
	var review SessionTrustRequired
	if !errors.As(err, &review) {
		t.Fatal("could not prepare an otherwise valid trust review", err)
	}
	f.mu.Lock()
	f.catalogues["configRequirements/read"] = managedLocalPolicy(false)
	f.mu.Unlock()
	if _, err = c.TrustAndStartSession(t.Context(), scope, cwd, "first", review); !errors.Is(err, ErrLocalSessionsDisabled) {
		t.Fatal("stale trust offer not blocked by policy", err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.trustWrites)+len(f.starts)+len(f.turnStarts) != 0 {
		t.Fatal("stale trust offer wrote to Codex")
	}
}

func TestLocalPolicyPreservesSavedPreviewAndLoadedResume(t *testing.T) {
	c, f, _, scope := startFixture(t, "codex/0.176.0 (Linux)")
	f.mu.Lock()
	f.catalogues["configRequirements/read"] = managedLocalPolicy(false)
	f.savedPages = map[[2]string]map[string]any{{"updated_at", ""}: {"data": []any{
		map[string]string{"id": "cold", "name": "Saved"}, map[string]string{"id": "one", "name": "Loaded"},
	}}}
	f.catalogues["thread/turns/list"] = map[string]any{"data": []any{map[string]any{
		"id": "turn", "status": "completed", "items": []any{map[string]any{"type": "agentMessage", "phase": "final_answer", "text": "Saved reply"}},
	}}}
	f.mu.Unlock()
	ctx := t.Context()
	preview, err := c.BrowseSavedSessions(ctx, scope, "", "cold")
	if err != nil || len(preview.Turns) != 1 || preview.Turns[0].Reply != "Saved reply" {
		t.Fatal("policy blocked read-only history", preview, err)
	}
	if err := c.ResumeSavedSession(ctx, scope, "", "cold"); !errors.Is(err, ErrLocalSessionsDisabled) {
		t.Fatal("unloaded saved thread should not resume", err)
	}
	if err := c.ResumeSavedSession(ctx, scope, "", "one"); err != nil {
		t.Fatal("already-loaded thread should remain attachable", err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.resumeReads) != 1 || f.resumeReads[0]["threadId"] != "one" || len(f.turnStarts) != 0 {
		t.Fatal("unexpected saved-session writes", f.resumeReads, f.turnStarts)
	}
}

func TestLocalSessionPolicyRejected(t *testing.T) {
	for payload, want := range map[string]bool{
		`{"code":-32600,"message":"Local sessions are not allowed on this device."}`:                        true,
		`{"code":-32600,"message":"Unable to open thread: Local sessions are not allowed on this device."}`: true,
		`{"code":-32603,"message":"Local sessions are not allowed on this device."}`:                        false,
		`{"code":-32600,"message":"Wrong directory."}`:                                                      false,
		`malformed`: false,
	} {
		if got := localSessionPolicyRejected(payload); got != want {
			t.Errorf("classification %v for %s, want %v", got, payload, want)
		}
	}
}
