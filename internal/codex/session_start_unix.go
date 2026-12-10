//go:build unix

package codex

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gorilla/websocket"
)

type projectTrustConfig struct {
	Projects map[string]struct {
		TrustLevel string `json:"trust_level"`
	}
}

// A nil result means the exact directory is already trusted. A review offer
// is issued only for an undecided directory and carries the user config revision.
func (p *daemonStatusProvider) newSessionTrust(ctx context.Context, conn *websocket.Conn, generation uint64, scope, cwd string) error {
	var result struct {
		Config *projectTrustConfig
		Layers []struct {
			Name           struct{ Type, File string }
			Config         projectTrustConfig
			Version        string
			DisabledReason *string
		}
	}
	// An explicit cwd can make thread/start persist a previously undecided
	// folder as trusted. Require an exact, effective decision from Codex's
	// user configuration. Never infer trust from a parent or a project layer.
	params := map[string]any{"cwd": cwd, "includeLayers": true}
	if p.requestOnChecked(ctx, conn, "config/read", params, &result, &generation) != nil || result.Config == nil {
		return ErrSessionTrustCheck
	}
	// An explicit untrusted decision on an enclosing path is never silently
	// overridden by writing a narrower entry. Fail closed on ambiguous layers.
	for path, project := range result.Config.Projects {
		if project.TrustLevel == "untrusted" && sessionTrustPathContains(path, cwd) {
			return ErrSessionTrustRestricted
		}
	}
	effective := result.Config.Projects[cwd].TrustLevel
	userTrust, file, revision := "", "", ""
	userSeen, disabledProject := false, false
	for _, layer := range result.Layers {
		if layer.Name.Type == "project" && layer.DisabledReason != nil {
			disabledProject = true
			// Recognise Codex's undecided-layer reason only when it names this
			// exact directory. Never turn a repo-wide decision into a write.
			const prefix = "To load project-local config, hooks, and exec policies, add "
			if !strings.HasPrefix(*layer.DisabledReason, prefix+cwd+" as a trusted project in ") {
				return ErrSessionStartTrust
			}
		}
		if layer.Name.Type == "user" {
			if layer.DisabledReason != nil {
				return ErrSessionStartTrust
			}
			// config/read orders layers high to low, so the first user layer
			// is the writable profile when one is selected, otherwise the base.
			if !userSeen {
				userSeen, file, revision = true, layer.Name.File, layer.Version
			}
			if userTrust == "" {
				userTrust = layer.Config.Projects[cwd].TrustLevel
			}
		}
	}
	if userTrust == "untrusted" {
		return ErrSessionTrustRestricted
	}
	if effective == "trusted" && userTrust == "trusted" && !disabledProject {
		return nil
	}
	if effective == "" && userTrust == "" && revision != "" && filepath.IsAbs(file) {
		return SessionTrustRequired{Directory: cwd, sessionScope: scope, configFile: file, configRevision: revision}
	}
	return ErrSessionStartTrust
}

// Check saved restrictions under alternate names for the same local directory
// (e.g. a symlink or a case-insensitive filesystem), not just exact map keys.
func sessionTrustPathContains(path, cwd string) bool {
	if !filepath.IsAbs(path) {
		return false
	}
	if rel, err := filepath.Rel(path, cwd); err == nil && filepath.IsLocal(rel) {
		return true
	}
	target, err := os.Stat(path)
	if err != nil || !target.IsDir() {
		return false
	}
	for parent := cwd; ; parent = filepath.Dir(parent) {
		if info, err := os.Stat(parent); err == nil && os.SameFile(info, target) {
			return true
		}
		if parent == filepath.Dir(parent) {
			return false
		}
	}
}

func (p *daemonStatusProvider) StartSession(ctx context.Context, scope, cwd, prompt string) (string, error) {
	return p.startSession(ctx, scope, cwd, prompt, nil)
}

func (p *daemonStatusProvider) TrustAndStartSession(ctx context.Context, scope, cwd, prompt string, review SessionTrustRequired) (string, error) {
	return p.startSession(ctx, scope, cwd, prompt, &review)
}

func (p *daemonStatusProvider) startSession(ctx context.Context, scope, cwd, prompt string, review *SessionTrustRequired) (string, error) {
	conn, generation, account, err := p.savedSessionAction(ctx, scope)
	if err != nil {
		return "", ErrSessionStartUnavailable
	}
	if err = p.checkLocalSessionPolicy(ctx, conn, generation, ""); err != nil {
		return "", err
	}
	err = p.newSessionTrust(ctx, conn, generation, scope, cwd)
	if review == nil {
		if err != nil {
			return "", err
		}
	} else if err != nil {
		if !p.writeSessionTrust(ctx, conn, generation, account, *review, err) || p.newSessionTrust(ctx, conn, generation, scope, cwd) != nil {
			return "", ErrSessionTrustNotSaved
		}
	}
	var result struct {
		Cwd, ApprovalsReviewer string
		Thread                 struct{ ID string }
	}
	// The outer action deadline still bounds all preflights and both writes.
	err = p.requestOnWithin(ctx, conn, "thread/start", map[string]string{"cwd": cwd}, &result, &generation, 9*time.Second,
		func() bool { return p.savedScope == scope })
	var rejected *daemonResponseError
	switch {
	case errors.Is(err, errDaemonWriteGuardRejected):
		return "", ErrSessionStartUnavailable
	case errors.As(err, &rejected):
		if localSessionPolicyRejected(rejected.payload) {
			return "", ErrLocalSessionsDisabled
		}
		return "", ErrSessionStartRejected
	}
	id := result.Thread.ID
	if err != nil || id == "" || len(id) > 512 || singleLine(id) != id || filepath.Clean(result.Cwd) != cwd {
		return "", ErrSessionStartUncertain
	}
	if current, err := p.savedAccount(ctx, scope); err != nil || current != account {
		return "", ErrSessionStartUncertain
	}
	p.mu.Lock()
	valid := p.connection == conn && p.savedScope == scope && p.commandGeneration == generation
	if valid {
		p.rememberResumedThreadLocked(id, SessionContext{})
		p.recordThreadSubscriptionLocked(id, result.Cwd, result.ApprovalsReviewer)
		p.lastStatusAt = time.Time{}
	}
	p.mu.Unlock()
	if !valid {
		return "", ErrSessionStartUncertain
	}
	var started struct{ Turn struct{ ID string } }
	err = p.requestOnWithin(ctx, conn, "turn/start", map[string]any{
		"threadId": id,
		"input":    []any{map[string]string{"type": "text", "text": literalSessionText(prompt)}},
	}, &started, &generation, 5*time.Second)
	var wire struct{ Code int }
	// InvalidRequest is a definite rejection. Treat internal errors
	// conservatively instead of making possibly submitted work retryable.
	if errors.As(err, &rejected) && json.Unmarshal([]byte(rejected.payload), &wire) == nil && wire.Code == -32600 {
		return id, ErrSessionFirstPrompt
	}
	if err != nil || started.Turn.ID == "" {
		return id, ErrSessionStartUncertain
	}
	return id, nil
}

func (p *daemonStatusProvider) writeSessionTrust(ctx context.Context, conn *websocket.Conn, generation uint64, account string, review SessionTrustRequired, fresh error) bool {
	offer, ok := fresh.(SessionTrustRequired)
	if !ok || offer != review {
		return false
	}
	if current, err := p.savedAccount(ctx, offer.sessionScope); err != nil || current != account {
		return false
	}
	// Follow the native TUI's quoted config key syntax: dots in a path stay
	// literal and backslashes and quotes are escaped for the key parser.
	key := strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(offer.Directory)
	params := map[string]any{
		"edits":    []map[string]string{{"keyPath": `projects."` + key + `".trust_level`, "value": "trusted", "mergeStrategy": "replace"}},
		"filePath": offer.configFile, "expectedVersion": offer.configRevision, "reloadUserConfig": true,
	}
	return p.requestOnChecked(ctx, conn, "config/batchWrite", params, nil, &generation,
		func() bool { return p.savedScope == offer.sessionScope }) == nil
}
