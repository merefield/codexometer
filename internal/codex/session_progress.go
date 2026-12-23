package codex

import (
	"encoding/json"
	"strings"
	"time"
)

// SessionProgress is transient telemetry, not conversation text or evidence
// that a turn is running. Only a confirmed live session can expose it.
type SessionProgress struct {
	Kind, Tool, Message string
	Steps               string
	Step, Total         int
	Waiting, More       int
	Overloaded          bool
}

type progressItem struct {
	SessionProgress
	sequence uint64
}

// Owned by one daemon thread and discarded with its turn. Keep individual
// items so completing the foreground tool reveals any still-running one.
type sessionProgressState struct {
	turn       string
	items      map[string]progressItem
	sequence   uint64
	plan       SessionProgress
	retryUntil time.Time
	overloaded bool
}

func progressText(text string, limit int) string {
	clean := sanitizeContextText(boundedStreamText(text), limit, true)
	return strings.Join(strings.Fields(clean), " ")
}

func (s *sessionProgressState) start(turn, id, kind string, raw json.RawMessage) {
	if turn == "" || id == "" || len(id) > 256 || len(s.items) >= 64 || s.turn != "" && s.turn != turn {
		return
	}
	if _, seen := s.items[id]; seen {
		return
	}
	var p SessionProgress
	switch kind {
	case "contextCompaction":
		p.Kind = "COMPACTING CONTEXT"
	case "imageGeneration":
		p.Kind = "GENERATING IMAGE"
	case "mcpToolCall", "webSearch", "collabAgentToolCall":
		var evt struct {
			Item struct {
				Server, Tool, Query, Status string
				ReceiverThreadIDs           []string
			}
		}
		if json.Unmarshal(raw, &evt) != nil {
			return
		}
		item := evt.Item
		switch kind {
		case "mcpToolCall":
			if item.Status != "" && item.Status != "inProgress" {
				return
			}
			// Register the identity but wait for an actual progress event.
			p.Kind = "MCP"
			p.Tool = strings.Trim(progressText(item.Server, 48)+"."+progressText(item.Tool, 48), ".")
		case "webSearch":
			p.Kind, p.Message = "SEARCH", progressText(item.Query, 240)
		case "collabAgentToolCall":
			if item.Tool != "wait" || item.Status != "inProgress" {
				return
			}
			p.Kind, p.Waiting = "AGENTS", len(item.ReceiverThreadIDs)
		}
	default:
		return
	}
	if s.items == nil {
		s.items = make(map[string]progressItem)
	}
	s.turn = turn
	s.sequence++
	s.items[id] = progressItem{p, s.sequence}
}

func (s *sessionProgressState) updateMCP(turn, id string, raw json.RawMessage) {
	item, ok := s.items[id]
	if !ok || turn != s.turn || item.Kind != "MCP" {
		return
	}
	var event struct{ Message string }
	if json.Unmarshal(raw, &event) != nil {
		return
	}
	message := progressText(event.Message, 240)
	if message == "" || item.Message == message {
		return
	}
	s.sequence++
	item.Message, item.sequence = message, s.sequence
	s.items[id] = item
	s.retryUntil = time.Time{}
}

// A plan notification replaces the whole plan. Its position is not an
// estimate of work completed: steps can be reordered, added or skipped.
func (s *sessionProgressState) updatePlan(raw json.RawMessage) {
	var event struct {
		Plan []struct{ Step, Status string }
	}
	s.plan = SessionProgress{}
	if json.Unmarshal(raw, &event) != nil {
		return
	}
	var marks strings.Builder
	for i, step := range event.Plan {
		switch step.Status {
		case "completed":
			marks.WriteString("■")
		case "pending":
			marks.WriteString("□")
		case "inProgress":
			if s.plan.Step == 0 {
				s.plan = SessionProgress{Kind: "PLAN", Step: i + 1, Total: len(event.Plan), Message: progressText(step.Step, 240)}
			}
			marks.WriteString("▣")
		default:
			s.plan = SessionProgress{}
			return
		}
	}
	if s.plan.Step > 0 && len(event.Plan) <= 16 {
		s.plan.Steps = marks.String()
	}
}

func (s *sessionProgressState) snapshot(now time.Time) SessionProgress {
	if now.Before(s.retryUntil) {
		return SessionProgress{Kind: "RETRYING", Overloaded: s.overloaded}
	}
	var latest progressItem
	running := 0
	for _, item := range s.items {
		if item.Kind == "MCP" && item.Message == "" {
			continue
		}
		if item.Kind == "COMPACTING CONTEXT" {
			return item.SessionProgress
		}
		running++
		if item.sequence > latest.sequence {
			latest = item
		}
	}
	if running == 0 {
		return s.plan
	}
	latest.More = running - 1
	return latest.SessionProgress
}
