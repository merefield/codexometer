package codex

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestLiveProgressMatchesOnlyActiveMCPItems(t *testing.T) {
	now := time.Now()
	states := map[string]*daemonContextState{}
	emit := func(method, payload string) { daemonContextEvent(states, method, nil, json.RawMessage(payload), now) }
	snapshot := func() SessionProgress { return states["s"].progress.snapshot(now) }
	const method = "item/mcpToolCall/progress"
	const first = `{"threadId":"s","turnId":"t","itemId":"a","message":"Reading…"}`
	emit(method, first)
	if len(states) != 0 {
		t.Fatal("unmatched progress created a thread")
	}
	// A subscriber can observe item/started without seeing turn/started.
	emit("item/started", `{"threadId":"s","turnId":"t","item":{"type":"mcpToolCall","id":"a","server":"db","tool":"scan","status":"inProgress","arguments":{"secret":"private"}}}`)
	if snapshot().Kind != "" {
		t.Fatal("older server without progress should show ordinary dots")
	}
	emit(method, first)
	if got := snapshot(); got != (SessionProgress{Kind: "MCP", Tool: "db.scan", Message: "Reading…"}) {
		t.Fatal(got)
	}
	emit("item/started", `{"threadId":"s","turnId":"t","item":{"type":"mcpToolCall","id":"b","server":"api","tool":"fetch"}}`)
	emit(method, `{"threadId":"s","turnId":"t","itemId":"b","message":"Waiting for input"}`)
	for _, event := range []string{first,
		`{"threadId":"s","turnId":"old","itemId":"b","message":"stale"}`,
		`{"threadId":"other","turnId":"t","itemId":"b","message":"wrong thread"}`,
		`{"threadId":"s","turnId":"t","itemId":"c","message":"unknown"}`,
		`{"threadId":"s","turnId":"t","itemId":"b","message":"  \n\t"}`,
	} {
		emit(method, event)
	}
	if got := snapshot(); got.Tool != "api.fetch" || got.More != 1 || got.Message != "Waiting for input" || len(states) != 1 {
		t.Fatal(got)
	}
	if states["s"].latest != (SessionContext{}) || len(states["s"].requests) != 0 {
		t.Fatal("tool text created a conversational or actionable item")
	}
	emit(method, `{"threadId":"s","turnId":"t","itemId":"a","message":"\u001b[31mData\u202e\n ready"}`)
	if got := snapshot(); got.Tool != "db.scan" || got.Message != "Data ready" {
		t.Fatal(got)
	}
	emit("item/completed", `{"threadId":"s","turnId":"t","item":{"type":"mcpToolCall","id":"a"}}`)
	emit(method, first)
	if got := snapshot(); got.Tool != "api.fetch" || got.More != 0 {
		t.Fatal("late message revived a completed tool", got)
	}
	emit("turn/interrupted", `{"threadId":"s","turn":{"id":"t"}}`)
	emit(method, `{"threadId":"s","turnId":"t","itemId":"b","message":"late"}`)
	if snapshot().Kind != "" {
		t.Fatal("interrupted tool retained")
	}
}

func TestProgressBounds(t *testing.T) {
	raw := rawJSON(map[string]any{"item": map[string]any{"tool": strings.Repeat("中", 1000)}})
	var s sessionProgressState
	for i := range 80 {
		s.start("t", string(rune('A'+i)), "mcpToolCall", raw)
	}
	s.updateMCP("t", "A", rawJSON(map[string]string{"message": strings.Repeat("中", 1000)}))
	got := s.snapshot(time.Now())
	if len(s.items) != 64 || len([]rune(got.Message)) != 240 || len([]rune(got.Tool)) != 48 || !strings.HasSuffix(got.Message, "…") {
		t.Fatal(len(s.items), got)
	}
}

func TestLiveProgressPriorityAndLifecycle(t *testing.T) {
	now := time.Now()
	states := map[string]*daemonContextState{}
	emit := func(method, payload string) {
		daemonContextEvent(states, method, nil, json.RawMessage(`{"threadId":"s","turnId":"t",`+payload+`}`), now)
	}
	want := func(expected SessionProgress) {
		t.Helper()
		if got := states["s"].progress.snapshot(now); got != expected {
			t.Fatalf("got %+v, want %+v", got, expected)
		}
	}
	emit("turn/started", `"turn":{"id":"t"}`)
	emit("turn/plan/updated", `"plan":[{"status":"completed","step":"read"},{"status":"inProgress","step":"check tests"},{"status":"pending","step":"ship"}]`)
	plan := SessionProgress{Kind: "PLAN", Steps: "■▣□", Step: 2, Total: 3, Message: "check tests"}
	want(plan)
	emit("item/started", `"item":{"type":"collabAgentToolCall","tool":"spawnAgent","id":"other","status":"inProgress"}`)
	want(plan)
	emit("item/started", `"item":{"type":"collabAgentToolCall","tool":"wait","id":"a","status":"inProgress","receiverThreadIds":["one","two"]}`)
	waiting := SessionProgress{Kind: "AGENTS", Waiting: 2}
	want(waiting)
	emit("item/started", `"item":{"type":"webSearch","id":"b","query":"release notes"}`)
	search := SessionProgress{Kind: "SEARCH", Message: "release notes", More: 1}
	want(search)
	emit("item/started", `"item":{"type":"contextCompaction","id":"c"}`)
	emit("item/started", `"item":{"type":"imageGeneration","id":"d"}`)
	want(SessionProgress{Kind: "COMPACTING CONTEXT"})
	const retry = `"willRetry":true,"error":{"message":"sensitive details","codexErrorInfo":"serverOverloaded"}`
	emit("error", retry)
	want(SessionProgress{Kind: "RETRYING", Overloaded: true})
	now = now.Add(11 * time.Second)
	want(SessionProgress{Kind: "COMPACTING CONTEXT"})
	emit("error", retry)
	emit("item/completed", `"item":{"type":"contextCompaction","id":"c"}`)
	want(SessionProgress{Kind: "GENERATING IMAGE", More: 2})
	emit("item/completed", `"item":{"type":"imageGeneration","id":"d"}`)
	want(search)
	emit("item/completed", `"item":{"type":"webSearch","id":"b"}`)
	want(waiting)
	emit("item/completed", `"item":{"type":"collabAgentToolCall","id":"a"}`)
	want(plan)
	emit("turn/plan/updated", `"plan":[{"status":"completed","step":"finished"}]`)
	want(SessionProgress{})
	emit("turn/plan/updated", `"plan":[{"status":"inProgress","step":"last"}]`)
	emit("turn/completed", `"turn":{"id":"t","status":"completed"}`)
	want(SessionProgress{})
	emit("turn/started", `"turn":{"id":"new"}`)
	emit("turn/plan/updated", `"plan":[{"status":"inProgress","step":"late"}]`)
	emit("item/started", `"item":{"type":"imageGeneration","id":"late"}`)
	emit("error", retry)
	want(SessionProgress{})
}
