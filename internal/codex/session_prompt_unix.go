//go:build unix

package codex

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
)

// Runtime events invalidate editors immediately, between telemetry polls.
func (p *daemonStatusProvider) promptLifecycleLocked(method string, raw json.RawMessage) {
	if method == "item/mcpToolCall/progress" || method == "turn/plan/updated" {
		return // Passive display updates must never establish an editor's turn.
	}
	var event struct {
		ThreadID string `json:"threadId"`
		TurnID   string `json:"turnId"`
		Turn     struct {
			ID string `json:"id"`
		} `json:"turn"`
		Status struct {
			Type        string   `json:"type"`
			ActiveFlags []string `json:"activeFlags"`
		} `json:"status"`
	}
	if json.Unmarshal(raw, &event) != nil || event.ThreadID == "" {
		return
	}
	if s := p.contexts[event.ThreadID]; s != nil && (method == "turn/completed" || method == "turn/interrupted") && !s.acceptTurn(event.Turn.ID) {
		return
	}
	if method == "turn/started" {
		if p.contexts == nil {
			p.contexts = map[string]*daemonContextState{}
		}
		p.contexts[event.ThreadID] = &daemonContextState{activeTurn: event.Turn.ID, turnObserved: true, requests: map[string]SessionContext{}, commands: map[string]contextCommandItem{}}
	}
	if s := p.contexts[event.ThreadID]; s != nil {
		if event.TurnID != "" && s.activeTurn == "" && p.statuses[event.ThreadID] == sessionRuntimeWorking {
			s.activeTurn = event.TurnID
		}
		if method == "turn/completed" || method == "turn/interrupted" {
			s.activeTurn, s.turnToken = "", ""
		}
	}
	status := sessionRuntimeUnknown
	switch method {
	case "turn/started":
		status = sessionRuntimeWorking
	case "turn/completed", "turn/interrupted":
		status = sessionRuntimeIdle
	case "thread/status/changed":
		status = parseSessionRuntimeStatus(event.Status.Type, event.Status.ActiveFlags)
	case "thread/closed":
		delete(p.resumedThreads, event.ThreadID)
		delete(p.statuses, event.ThreadID)
		delete(p.subscribed, event.ThreadID)
		delete(p.goals, event.ThreadID)
		delete(p.goalVersions, event.ThreadID)
		p.goalGeneration++
		return
	default:
		return
	}
	if p.statuses == nil {
		p.statuses = map[string]sessionRuntimeStatus{}
	}
	p.statuses[event.ThreadID] = status
	if s := p.contexts[event.ThreadID]; s != nil && runtimeAcceptsFollowup(status) {
		s.progress = sessionProgressState{}
	}
	if !runtimeAcceptsFollowup(status) {
		if s := p.contexts[event.ThreadID]; s != nil {
			s.promptToken = ""
			// A runtime change cancels a reservation that has sent no mutation,
			// but cannot make an uncertain dispatched write reusable.
			if !s.promptDispatched {
				s.promptSpent, s.promptAttempt = false, ""
			}
		}
	}
}

func (p *daemonStatusProvider) SessionPrompt(thread string) SessionPromptOffer {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.connection == nil {
		return SessionPromptOffer{}
	}
	if _, ok := p.subscribed[thread]; !ok {
		return SessionPromptOffer{}
	}
	s := p.contexts[thread]
	if s != nil && len(s.requests) > 0 {
		// Do not combine a question with an outstanding approval, or guess
		// which of multiple simultaneous input requests the user is answering.
		if len(s.requests) != 1 {
			return SessionPromptOffer{}
		}
		for _, c := range s.requests {
			return inputOffer(c)
		}
	}
	if !runtimeAcceptsFollowup(p.statuses[thread]) {
		return SessionPromptOffer{}
	}
	if s == nil {
		if len(p.contexts) >= 256 {
			return SessionPromptOffer{}
		}
		if p.contexts == nil {
			p.contexts = map[string]*daemonContextState{}
		}
		s = &daemonContextState{requests: map[string]SessionContext{}, commands: map[string]contextCommandItem{}}
		p.contexts[thread] = s
	}
	if s.promptToken == "" {
		if s.promptSpent {
			return SessionPromptOffer{}
		}
		s.promptToken = rand.Text()
	}
	return SessionPromptOffer{Token: s.promptToken, ThreadID: thread}
}

func (p *daemonStatusProvider) SendSessionPrompt(ctx context.Context, token string, answers []string) error {
	return p.sendSessionPrompt(ctx, token, answers, "")
}

func (p *daemonStatusProvider) SendScheduledPrompt(ctx context.Context, token, text, account string) error {
	if account == "" {
		return ErrScheduledQuotaUnverified
	}
	return p.sendSessionPrompt(ctx, token, []string{text}, account)
}

func (p *daemonStatusProvider) sendSessionPrompt(ctx context.Context, token string, answers []string, account string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	p.mu.Lock()
	connection, generation := p.connection, p.commandGeneration
	if account != "" {
		p.mu.Unlock()
		if p.verifyQuotaAccount(ctx, connection, account) != nil {
			return ErrScheduledQuotaUnverified
		}
		p.mu.Lock()
		if p.connection != connection || p.commandGeneration != generation {
			p.mu.Unlock()
			return ErrScheduledQuotaUnverified
		}
	}
	var offer SessionPromptOffer
	var requestID string
	var state *daemonContextState
	if token != "" && connection != nil {
		for thread, s := range p.contexts {
			if _, ok := p.subscribed[thread]; !ok {
				continue
			}
			if s.promptToken == token && len(s.requests) == 0 && runtimeAcceptsFollowup(p.statuses[thread]) {
				offer = SessionPromptOffer{Token: token, ThreadID: thread}
				state = s
				break
			}
			if account == "" && len(s.requests) == 1 {
				for id, c := range s.requests {
					if c.InputToken == token {
						offer = inputOffer(c)
						requestID = id
						state = s
					}
				}
			}
		}
	}
	if state == nil || !validPromptAnswers(offer, answers) {
		p.mu.Unlock()
		return errors.New("prompt expired or answer invalid; check Codex")
	}
	if len(offer.Questions) == 0 && IsSessionCommand(answers[0]) {
		p.mu.Unlock()
		return errors.New("use the command menu; prefix with // to send literal slash text")
	}
	// Consume the capability before any IO. Never automatically retry an
	// ambiguous write, or send it over a replacement connection.
	if requestID != "" {
		delete(state.requests, requestID)
	} else {
		state.promptToken = ""
		state.promptSpent = true
		state.promptAttempt = token
		state.promptDispatched = false
		p.statuses[offer.ThreadID] = sessionRuntimeWorking
	}
	p.mu.Unlock()
	if requestID != "" {
		mapped := map[string]any{}
		for i, q := range offer.Questions {
			mapped[q.ID] = map[string]any{"answers": []string{answers[i]}}
		}
		return p.write(connection, map[string]any{"id": json.RawMessage(requestID), "result": map[string]any{"answers": mapped}})
	}
	dispatched := false
	defer func() {
		if !dispatched {
			// No mutation was sent: a failed read-only preflight must not spend
			// the editor forever. Fresh runtime observations still gate its return.
			p.mu.Lock()
			if p.connection == connection && p.contexts[offer.ThreadID] == state && state.promptAttempt == token {
				state.promptSpent, state.promptDispatched, state.promptAttempt = false, false, ""
			}
			p.mu.Unlock()
		}
	}()
	// Recheck live runtime immediately before dispatch: idle telemetry may
	// have aged while the user composed their prompt.
	var read struct {
		Thread struct {
			Status struct {
				Type string `json:"type"`
			} `json:"status"`
		} `json:"thread"`
	}
	if err := p.requestOn(ctx, connection, "thread/read", map[string]any{"threadId": offer.ThreadID, "includeTurns": false}, &read); err != nil {
		return err
	}
	if !threadAcceptsFollowup(read.Thread.Status.Type) {
		return errors.New("session is no longer ready for a follow-up; reply in Codex")
	}
	p.mu.Lock()
	unchanged := p.connection == connection && p.contexts[offer.ThreadID] == state &&
		state.promptSpent && state.promptAttempt == token && len(state.requests) == 0
	accountChanged := account != "" && p.commandGeneration != generation
	unchanged = unchanged && !accountChanged
	if unchanged {
		// Commit the phase while holding the same lock as runtime invalidation.
		// Once this boundary is crossed, status notifications cannot release it.
		state.promptDispatched, dispatched = true, true
	}
	p.mu.Unlock()
	if accountChanged {
		return ErrScheduledQuotaUnverified
	}
	if !unchanged {
		return errors.New("session changed; reply in Codex")
	}
	var guard *uint64
	if account != "" {
		guard = &generation
	}
	err := p.requestOnChecked(ctx, connection, "turn/start", map[string]any{
		"threadId": offer.ThreadID,
		"input":    []any{map[string]any{"type": "text", "text": literalSessionText(answers[0])}},
	}, nil, guard)
	if errors.Is(err, errDaemonWriteGuardRejected) {
		dispatched = false
		return ErrScheduledQuotaUnverified
	}
	return err
}
