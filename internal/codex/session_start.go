package codex

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"
)

type SessionStartClient interface {
	StartSession(ctx context.Context, scope, directory, prompt string) (string, error)
}

// SessionTrustClient is deliberately separate: ordinary starts (including the
// browser) cannot grant folder trust.
type SessionTrustClient interface {
	TrustAndStartSession(ctx context.Context, scope, directory, prompt string, review SessionTrustRequired) (string, error)
}

type SessionTrustRequired struct {
	Directory      string
	sessionScope   string
	configFile     string
	configRevision string
}

// Folder-trust errors are separate from validation and submission errors: no
// thread or turn has been started when one of these is returned.
var (
	ErrSessionStartTrust      = errors.New("Codex has not verified this folder as trusted; choose an already-trusted folder or open it in Codex to review folder trust")
	ErrSessionTrustCheck      = errors.New("Could not read Codex folder trust. Check the shared connection and retry.")
	ErrSessionTrustRestricted = errors.New("Codex marks this folder as untrusted. Choose another folder.")
	ErrSessionTrustNotSaved   = errors.New("Could not verify saved folder trust. No session was started.")
)

func (SessionTrustRequired) Error() string { return ErrSessionStartTrust.Error() }
func (SessionTrustRequired) Unwrap() error { return ErrSessionStartTrust }

// A new thread may load project configuration and warm up model connections.
// This is the total action budget, not the timeout for routine discovery RPCs.
const SessionStartTimeout = 12 * time.Second

var (
	ErrSessionStartUnavailable = errors.New("new session unavailable; check the shared Codex connection")
	ErrSessionStartDirectory   = errors.New("choose an existing absolute working directory")
	ErrSessionStartPrompt      = errors.New("enter a first message with at most 4096 characters and no unsupported control characters")
	ErrSessionStartCommand     = errors.New("this slash command is not available before starting a session")
)

// Distinguish failures before the first prompt, a definite refusal on a
// known thread, and a response whose side effects could not be verified.
var (
	ErrSessionStartRejected  = errors.New("Codex rejected the new session; check the directory and Codex configuration")
	ErrSessionFirstPrompt    = errors.New("session created, but Codex rejected the first message; open the session to try again")
	ErrSessionStartUncertain = errors.New("could not verify the new session or its first message; check Codex before trying again")
)

func (c Client) StartSession(ctx context.Context, scope, directory, prompt string) (string, error) {
	return c.startSession(ctx, scope, directory, prompt, nil)
}

func (c Client) TrustAndStartSession(ctx context.Context, scope, directory, prompt string, review SessionTrustRequired) (string, error) {
	return c.startSession(ctx, scope, directory, prompt, &review)
}

func (c Client) startSession(ctx context.Context, scope, directory, prompt string, review *SessionTrustRequired) (string, error) {
	if c.LiveUsage == nil || scope == "" || len(scope) > 128 {
		return "", ErrSessionStartUnavailable
	}
	p, ok := c.LiveUsage.statusProvider.(SessionStartClient)
	if !ok {
		return "", ErrSessionStartUnavailable
	}
	if IsSessionCommand(prompt) {
		return "", ErrSessionStartCommand
	}
	// Validate the submitted text, not its display projection. In particular,
	// the renderer expands tabs, but indentation is part of the prompt.
	if strings.TrimSpace(prompt) == "" || utf8.RuneCountInString(prompt) > sessionContextLimit || !safePatchText(prompt) {
		return "", ErrSessionStartPrompt
	}
	if !validSessionStartDirectory(directory) {
		return "", ErrSessionStartDirectory
	}
	directory, err := filepath.EvalSymlinks(directory)
	if err != nil || !validSessionStartDirectory(directory) {
		return "", ErrSessionStartDirectory
	}
	info, err := os.Stat(directory)
	if err != nil || !info.IsDir() {
		return "", ErrSessionStartDirectory
	}
	if review != nil {
		trust, ok := p.(SessionTrustClient)
		if !ok || review.sessionScope != scope || review.Directory != directory || review.configRevision == "" || review.configFile == "" {
			return "", ErrSessionTrustNotSaved
		}
		return trust.TrustAndStartSession(ctx, scope, directory, prompt, *review)
	}
	return p.StartSession(ctx, scope, directory, prompt)
}

func validSessionStartDirectory(directory string) bool {
	return filepath.IsAbs(directory) && len(directory) <= 4096 && !strings.ContainsAny(directory, "\n\u2028\u2029") && SanitizeSessionContext(directory) == directory
}
