//go:build unix

package codex

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func startFixture(t *testing.T, agent ...string) (Client, *quotaDaemonFixture, string, string) {
	t.Helper()
	p, f := newQuotaDaemon(t)
	cwd, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	trusted := map[string]any{"projects": map[string]any{cwd: map[string]string{"trust_level": "trusted"}}}
	f.catalogues = map[string]map[string]any{
		"initialize":   {"userAgent": "codex/0.171.0 (Linux)"},
		"account/read": {"account": map[string]string{"type": "chatgpt", "email": "test@example.test"}},
		"config/read": {"config": trusted, "layers": []any{
			map[string]any{"name": map[string]string{"type": "user"}, "config": trusted},
		}},
		"thread/start": {"cwd": cwd, "thread": map[string]string{"id": "created"}},
		"turn/start":   {"turn": map[string]string{"id": "turn-one"}},
	}
	if len(agent) > 0 {
		f.catalogues["initialize"]["userAgent"] = agent[0]
	}
	if err := p.ensureConnected(t.Context()); err != nil {
		t.Fatal(err)
	}
	p.mu.Lock()
	scope := p.savedScope
	p.mu.Unlock()
	return Client{LiveUsage: &LiveUsageReader{statusProvider: p}}, f, cwd, scope
}

func TestNewSessionUsesNativeDefaultsAndTargetsFirstTurn(t *testing.T) {
	c, f, cwd, scope := startFixture(t)
	ctx := t.Context()
	for _, input := range []struct {
		scope, dir, prompt string
		want               error
	}{
		{"wrong", cwd, "first", ErrSessionStartUnavailable},
		{scope, "relative", "first", ErrSessionStartDirectory},
		{scope, cwd + "/folder\nname", "first", ErrSessionStartDirectory},
		{scope, cwd, "/resume", ErrSessionStartCommand},
		{scope, cwd, "   ", ErrSessionStartPrompt},
		{scope, cwd, "hidden\x1b[0m", ErrSessionStartPrompt},
	} {
		if id, err := c.StartSession(ctx, input.scope, input.dir, input.prompt); id != "" || !errors.Is(err, input.want) {
			t.Fatal(id, err)
		}
	}
	const prompt = "Explain this code:\n\treturn true"
	f.mu.Lock()
	f.startDelay = 2250 * time.Millisecond
	f.mu.Unlock()
	if id, err := c.StartSession(ctx, scope, cwd, prompt); id != "created" || err != nil {
		t.Fatal(id, err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if !reflect.DeepEqual(f.starts, []map[string]any{{"cwd": cwd}}) {
		t.Fatal("thread/start should only specify the directory", f.starts)
	}
	want := []map[string]any{{"threadId": "created", "input": []any{map[string]any{"type": "text", "text": prompt}}}}
	if !reflect.DeepEqual(f.turnStarts, want) {
		t.Fatal("must send the first prompt exactly once to the new thread", f.turnStarts)
	}
}

func TestNewSessionRequiresExplicitEffectiveTrust(t *testing.T) {
	for _, mode := range []string{"missing", "disabled", "overridden", "project-layer-only", "parent-only"} {
		t.Run(mode, func(t *testing.T) {
			c, f, cwd, scope := startFixture(t)
			if mode == "parent-only" {
				cwd = filepath.Join(cwd, "subdir")
				if err := os.Mkdir(cwd, 0700); err != nil {
					t.Fatal(err)
				}
			}
			f.mu.Lock()
			reply := f.catalogues["config/read"]
			switch mode {
			case "missing":
				delete(f.catalogues, "config/read")
			case "disabled":
				reply["layers"] = append(reply["layers"].([]any), map[string]any{
					"name": map[string]string{"type": "project"}, "disabledReason": "restricted",
				})
			case "overridden":
				reply["config"] = map[string]any{"projects": map[string]any{cwd: map[string]string{"trust_level": "untrusted"}}}
			case "project-layer-only":
				reply["layers"] = []any{map[string]any{"name": map[string]string{"type": "project"}, "config": reply["config"]}}
			}
			f.mu.Unlock()
			want := ErrSessionStartTrust
			if mode == "missing" {
				want = ErrSessionTrustCheck
			} else if mode == "overridden" {
				want = ErrSessionTrustRestricted
			}
			if id, err := c.StartSession(t.Context(), scope, cwd, "first"); id != "" || !errors.Is(err, want) {
				t.Fatal("unverified folder accepted", id, err)
			}
			f.mu.Lock()
			defer f.mu.Unlock()
			if len(f.starts) != 0 || len(f.turnStarts) != 0 {
				t.Fatal("unverified trust caused a write")
			}
		})
	}
}

const trustTestConfigFile = "/some/config.toml"

func sessionTrustConfig(cwd, level, revision string, disabled ...string) map[string]any {
	projects := map[string]any{}
	if level != "" {
		projects[cwd] = map[string]string{"trust_level": level}
	}
	config := map[string]any{"projects": projects}
	layers := []any{map[string]any{"name": map[string]string{"type": "user", "file": trustTestConfigFile}, "version": revision, "config": config}}
	for _, reason := range disabled {
		layers = append(layers, map[string]any{"name": map[string]string{"type": "project"}, "disabledReason": reason})
	}
	return map[string]any{"config": config, "layers": layers}
}

func TestNewSessionTrustAndSend(t *testing.T) {
	c, f, parent, scope := startFixture(t)
	cwd := filepath.Join(parent, `new.repo "quoted"\path`)
	alias := filepath.Join(parent, "alias")
	if err := os.Mkdir(cwd, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(cwd, alias); err != nil {
		t.Fatal(err)
	}
	const prefix = "To load project-local config, hooks, and exec policies, add "
	f.mu.Lock()
	f.catalogues["config/read"] = sessionTrustConfig(cwd, "", "rev-before", prefix+cwd+" as a trusted project in /some/config.toml.")
	f.catalogues["config/batchWrite"] = map[string]any{"status": "ok"}
	f.catalogues["thread/start"]["cwd"] = cwd
	f.trustAfterWrite = sessionTrustConfig(cwd, "trusted", "rev-after")
	f.mu.Unlock()
	const prompt = "first message"
	id, err := c.StartSession(t.Context(), scope, alias, prompt)
	var review SessionTrustRequired
	if id != "" || !errors.As(err, &review) || review.Directory != cwd {
		t.Fatalf("ordinary send must offer to review the canonical path: %q %+v %v", id, review, err)
	}
	f.mu.Lock()
	if len(f.trustWrites)+len(f.starts)+len(f.turnStarts) != 0 {
		t.Error("unconfirmed start made a write")
	}
	f.mu.Unlock()
	if id, err = c.TrustAndStartSession(t.Context(), scope, alias, prompt, review); id != "created" || err != nil {
		t.Fatal(id, err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	want := []map[string]any{{"edits": []any{map[string]any{"keyPath": `projects."` + parent + `/new.repo \"quoted\"\\path".trust_level`, "value": "trusted", "mergeStrategy": "replace"}}, "filePath": trustTestConfigFile, "expectedVersion": "rev-before", "reloadUserConfig": true}}
	if !reflect.DeepEqual(f.trustWrites, want) || !reflect.DeepEqual(f.starts, []map[string]any{{"cwd": cwd}}) || len(f.turnStarts) != 1 {
		t.Fatal(f.trustWrites, f.starts, f.turnStarts)
	}
}

func TestNewSessionTrustFailsClosed(t *testing.T) {
	for _, tc := range []struct {
		mode   string
		writes int
	}{
		{"changed directory", 0}, {"changed symlink target", 0}, {"changed revision", 0}, {"untrusted parent", 0},
		{"changed profile", 0}, {"untrusted alias", 0}, {"different root", 0}, {"write rejected", 1}, {"unverified write", 1},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			c, f, cwd, scope := startFixture(t)
			directory := cwd
			other := t.TempDir()
			if tc.mode == "changed symlink target" || tc.mode == "untrusted alias" {
				directory = filepath.Join(other, "alias")
				if err := os.Symlink(cwd, directory); err != nil {
					t.Fatal(err)
				}
			}
			f.mu.Lock()
			f.catalogues["config/read"] = sessionTrustConfig(cwd, "", "rev-before")
			f.mu.Unlock()
			var review SessionTrustRequired
			if _, err := c.StartSession(t.Context(), scope, directory, "hello"); !errors.As(err, &review) {
				t.Fatal(err)
			}
			if tc.mode == "changed symlink target" {
				if err := os.Remove(directory); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(other, directory); err != nil {
					t.Fatal(err)
				}
			}
			f.mu.Lock()
			switch tc.mode {
			case "changed directory":
				directory = other
			case "changed revision":
				f.catalogues["config/read"] = sessionTrustConfig(cwd, "", "rev-concurrent")
			case "changed profile":
				config := f.catalogues["config/read"]
				profile := map[string]any{"name": map[string]string{"type": "user", "file": "/some/work.config.toml"}, "version": "rev-before", "config": map[string]any{}}
				config["layers"] = append([]any{profile}, config["layers"].([]any)...)
			case "untrusted parent":
				f.catalogues["config/read"] = sessionTrustConfig(filepath.Dir(cwd), "untrusted", "rev-before")
			case "untrusted alias":
				f.catalogues["config/read"] = sessionTrustConfig(directory, "untrusted", "rev-before")
			case "different root":
				f.catalogues["config/read"] = sessionTrustConfig(cwd, "", "rev-before", "To load project-local config, hooks, and exec policies, add "+filepath.Dir(cwd)+" as a trusted project in /config.toml.")
			case "unverified write":
				f.catalogues["config/batchWrite"] = map[string]any{"status": "ok"}
			}
			f.mu.Unlock()
			if id, err := c.TrustAndStartSession(t.Context(), scope, directory, "hello", review); id != "" || !errors.Is(err, ErrSessionTrustNotSaved) {
				t.Fatal(id, err)
			}
			f.mu.Lock()
			defer f.mu.Unlock()
			if len(f.trustWrites) != tc.writes || len(f.starts)+len(f.turnStarts) != 0 {
				t.Fatal(f.trustWrites, f.starts, f.turnStarts)
			}
		})
	}
}

func TestNewSessionKnownNativeRejection(t *testing.T) {
	c, f, cwd, scope := startFixture(t)
	f.mu.Lock()
	delete(f.catalogues, "thread/start")
	f.mu.Unlock()
	if id, err := c.StartSession(t.Context(), scope, cwd, "first"); id != "" || !errors.Is(err, ErrSessionStartRejected) {
		t.Fatal("definite error reported as unknown outcome", id, err)
	}
}

func TestNewSessionFirstTurnRejectionKeepsCreatedThread(t *testing.T) {
	for _, tc := range []struct {
		code int
		want error
	}{
		{-32600, ErrSessionFirstPrompt},
		{-32603, ErrSessionStartUncertain},
	} {
		c, f, cwd, scope := startFixture(t)
		f.mu.Lock()
		f.turnStartError = map[string]any{"code": tc.code, "message": "test turn rejection"}
		f.mu.Unlock()
		if id, err := c.StartSession(t.Context(), scope, cwd, "first"); id != "created" || !errors.Is(err, tc.want) {
			t.Fatalf("code %d: id=%q err=%v", tc.code, id, err)
		}
	}
}
