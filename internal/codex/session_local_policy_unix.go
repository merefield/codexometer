//go:build unix

package codex

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/gorilla/websocket"
)

func (p *daemonStatusProvider) checkLocalSessionPolicy(ctx context.Context, conn *websocket.Conn, generation uint64, resumeID string) error {
	p.mu.Lock()
	current := p.connection == conn && p.commandGeneration == generation
	enforced := p.savedLocalPolicy
	p.mu.Unlock()
	if !current {
		return ErrLocalSessionPolicyUnavailable
	}
	if !enforced {
		return nil // 0.175 reports allowLocal but does not enforce it.
	}
	var result struct {
		Requirements json.RawMessage `json:"requirements"`
	}
	if err := p.requestOnChecked(ctx, conn, "configRequirements/read", map[string]any{}, &result, &generation); err != nil {
		return ErrLocalSessionPolicyUnavailable
	}
	var requirements struct {
		AllowLocal *bool `json:"allowLocal"`
	}
	if json.Unmarshal(result.Requirements, &requirements) != nil {
		return ErrLocalSessionPolicyUnavailable // Explicit null is valid; absent or malformed is not.
	}
	if requirements.AllowLocal == nil || *requirements.AllowLocal {
		return nil
	}
	if resumeID != "" {
		// The policy only blocks Core from initializing a new session. A
		// resident thread can still accept a client, even if this client did
		// not previously subscribe to it.
		loaded, err := p.loadedThreadsOn(ctx, conn, generation)
		if err != nil {
			return ErrLocalSessionPolicyUnavailable
		}
		if _, ok := loaded[resumeID]; ok {
			return nil
		}
	}
	return ErrLocalSessionsDisabled
}

// Retain a definite refusal when policy (or loaded state) changes between the
// preflight and the RPC. Never display the server's raw error as a label.
func localSessionPolicyRejected(payload string) bool {
	var wire struct {
		Code    int
		Message string
	}
	return json.Unmarshal([]byte(payload), &wire) == nil && wire.Code == -32600 &&
		strings.HasSuffix(wire.Message, ErrLocalSessionsDisabled.Error())
}
