package codex

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"os"
	"strings"
	"testing"
	"testing/synctest"
	"time"
	"unicode/utf8"
)

const correctStarlarkSubmission = `
def merge_ranges(ranges):
    items = []
    for pair in ranges:
        items.append([pair[0], pair[1]])
    items = sorted(items)
    result = []
    for pair in items:
        if not result or pair[0] > result[-1][1] + 1:
            result.append([pair[0], pair[1]])
        elif pair[1] > result[-1][1]:
            result[-1][1] = pair[1]
    return result
`

const correctLRUSubmission = `
def lru_cache(capacity, operations):
    entries = []
    gets = []
    for operation in operations:
        found = -1
        for i in range(len(entries)):
            if entries[i][0] == operation[1]:
                found = i
        if operation[0] == "get":
            if found < 0:
                gets.append(-1)
            else:
                entry = entries[found]
                gets.append(entry[1])
                entries = [entry] + entries[:found] + entries[found + 1:]
        else:
            if found >= 0:
                entries = entries[:found] + entries[found + 1:]
            entries = [[operation[1], operation[2]]] + entries
            if len(entries) > capacity:
                entries = entries[:capacity]
    return [gets, entries]
`

const correctExpressionSubmission = `
def _apply_operator(values, operators):
    right = values.pop()
    left = values.pop()
    operator = operators.pop()
    if operator == "+":
        values.append(left + right)
    elif operator == "-":
        values.append(left - right)
    else:
        values.append(left * right)

def evaluate_expression(tokens):
    values = []
    operators = []
    precedence = {"+": 1, "-": 1, "*": 2}
    for token in tokens:
        if token == "(":
            operators.append(token)
        elif token == ")":
            for _ in range(len(operators)):
                if operators[-1] == "(":
                    break
                _apply_operator(values, operators)
            operators.pop()
        elif token == "+" or token == "-" or token == "*":
            for _ in range(len(operators)):
                if operators[-1] == "(" or precedence[operators[-1]] < precedence[token]:
                    break
                _apply_operator(values, operators)
            operators.append(token)
        else:
            values.append(int(token))
    for _ in range(len(operators)):
        _apply_operator(values, operators)
    return values[0]
`

const correctShortestPathSubmission = `
def shortest_path(grid, start, end):
    distances = []
    for row in grid:
        distances.append([-1 for _ in row])
    queue = [[start[0], start[1]]]
    distances[start[0]][start[1]] = 0
    head = 0
    for _ in range(len(grid) * len(grid[0])):
        if head >= len(queue):
            break
        current = queue[head]
        head += 1
        if current == end:
            return distances[current[0]][current[1]]
        for delta in [[-1, 0], [1, 0], [0, -1], [0, 1]]:
            row = current[0] + delta[0]
            column = current[1] + delta[1]
            if row >= 0 and row < len(grid) and column >= 0 and column < len(grid[0]):
                if grid[row][column] == 0 and distances[row][column] < 0:
                    distances[row][column] = distances[current[0]][current[1]] + 1
                    queue.append([row, column])
    return -1
`

func TestVerifyMergeRangesAcceptsCorrectHermeticSubmission(t *testing.T) {
	if err := verifyMergeRanges(correctStarlarkSubmission); err != nil {
		t.Fatalf("correct submission failed: %v", err)
	}
}

func TestAdditionalBenchmarkVerifiersAcceptCorrectSubmissions(t *testing.T) {
	tests := []struct {
		name   string
		verify func(string) error
		code   string
	}{
		{name: "LRU cache", verify: verifyLRUCache, code: correctLRUSubmission},
		{name: "expression parser", verify: verifyExpressionParser, code: correctExpressionSubmission},
		{name: "shortest path", verify: verifyShortestPath, code: correctShortestPathSubmission},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if err := test.verify(test.code); err != nil {
				t.Fatalf("correct submission failed: %v", err)
			}
		})
	}
}

func TestAdditionalBenchmarkVerifiersRejectIncorrectSubmissions(t *testing.T) {
	tests := []struct {
		name   string
		verify func(string) error
		code   string
	}{
		{name: "LRU cache", verify: verifyLRUCache, code: "def lru_cache(capacity, operations):\n    return [[], []]\n"},
		{name: "expression parser", verify: verifyExpressionParser, code: "def evaluate_expression(tokens):\n    return 0\n"},
		{name: "shortest path", verify: verifyShortestPath, code: "def shortest_path(grid, start, end):\n    return -1\n"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if err := test.verify(test.code); err == nil {
				t.Fatal("incorrect submission unexpectedly passed")
			}
		})
	}
}

func TestBenchmarkTaskCatalogAndSelection(t *testing.T) {
	tasks := BenchmarkTasks()
	if len(tasks) != 7 || tasks[0].ID != BenchmarkMergeRanges || tasks[3].ID != BenchmarkShortestPath || tasks[6].ID != BenchmarkEventProcessor {
		t.Fatalf("task catalog = %#v", tasks)
	}
	for index, task := range tasks {
		wantSuite := BenchmarkSuiteCore
		if index >= 4 {
			wantSuite = BenchmarkSuiteExtended
		}
		if task.Suite != wantSuite {
			t.Fatalf("task %s suite = %s, want %s", task.ID, task.Suite, wantSuite)
		}
	}
	definitions, err := resolveBenchmarkTasks([]BenchmarkTaskID{BenchmarkShortestPath, BenchmarkLRUCache, BenchmarkLRUCache})
	if err != nil || len(definitions) != 2 || definitions[0].task.ID != BenchmarkLRUCache || definitions[1].task.ID != BenchmarkShortestPath {
		t.Fatalf("resolved tasks = %#v, %v", definitions, err)
	}
	if _, err := resolveBenchmarkTasks(nil); err == nil {
		t.Fatal("empty benchmark selection was accepted")
	}
	if _, err := resolveBenchmarkTasks([]BenchmarkTaskID{"unknown"}); err == nil {
		t.Fatal("unknown benchmark selection was accepted")
	}
	for _, definition := range benchmarkTaskDefinitions {
		prompt := benchmarkPrompt(definition)
		for _, required := range []string{definition.function, "Starlark language contract", "while loops", `field named "code"`} {
			if !strings.Contains(prompt, required) {
				t.Fatalf("%s prompt is missing %q", definition.task.ID, required)
			}
		}
	}
}

type nopWriteCloser struct {
	io.Writer
}

func (nopWriteCloser) Close() error { return nil }

func newFakeBenchmarkServer(envelopes ...benchmarkEnvelope) (*appServerSession, *bytes.Buffer) {
	requests := &bytes.Buffer{}
	server := &appServerSession{
		stdin: nopWriteCloser{requests}, encoder: json.NewEncoder(requests),
		envelopes:  make(chan benchmarkEnvelope, len(envelopes)+16),
		readErrors: make(chan error, 1), done: make(chan struct{}), stderr: &lockedBuffer{},
	}
	for _, envelope := range envelopes {
		server.envelopes <- envelope
	}
	return server, requests
}

func rawJSON(value any) json.RawMessage {
	data, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}
	return data
}

func TestRunBenchmarkConsumesStreamedResultAndUsage(t *testing.T) {
	message := string(rawJSON(map[string]string{"code": correctStarlarkSubmission}))
	server, requests := newFakeBenchmarkServer(
		benchmarkEnvelope{ID: rawJSON(1), Result: rawJSON(map[string]any{
			"thread": map[string]string{"id": "thread-1"}, "model": "gpt-5.3-codex",
		})},
		// A fast notification arriving before the turn/start response must be retained.
		benchmarkEnvelope{Method: "item/completed", Params: rawJSON(map[string]any{
			"threadId": "thread-1", "turnId": "turn-1",
			"item": map[string]string{"type": "agentMessage", "text": message},
		})},
		benchmarkEnvelope{ID: rawJSON(2), Result: rawJSON(map[string]any{
			"turn": map[string]string{"id": "turn-1"},
		})},
		benchmarkEnvelope{Method: "thread/tokenUsage/updated", Params: rawJSON(map[string]any{
			"threadId": "thread-1", "turnId": "turn-1",
			"tokenUsage": map[string]any{"total": BenchmarkUsage{TotalTokens: 1200, InputTokens: 1000, CachedInputTokens: 200, OutputTokens: 200}},
		})},
		benchmarkEnvelope{Method: "turn/completed", Params: rawJSON(map[string]any{
			"threadId": "thread-1",
			"turn":     map[string]any{"id": "turn-1", "status": "completed", "items": []any{}},
		})},
	)
	result, fatalErr := server.runBenchmark(context.Background(), benchmarkCombination{
		model: benchmarkModel{Model: "gpt-5.3-codex", DisplayName: "GPT-5.3 Codex"}, effort: "high",
	}, benchmarkTaskDefinitions[0])
	if fatalErr != nil || !result.Correct {
		t.Fatalf("benchmark result = %#v, fatal error = %v", result, fatalErr)
	}
	if result.Usage.TotalTokens != 1200 || !result.UsageObserved || !result.UsageKnown || result.UsageSource != BenchmarkUsageCumulative || !result.CostKnown || result.CostUSD <= 0 {
		t.Fatalf("usage/cost not captured: %#v", result)
	}
	if !strings.Contains(requests.String(), `"method":"thread/start"`) || !strings.Contains(requests.String(), `"effort":"high"`) {
		t.Fatalf("requests missing thread or effort: %s", requests.String())
	}
	if !strings.Contains(requests.String(), `"sandbox":"read-only"`) {
		t.Fatalf("thread request did not use the app-server sandbox spelling: %s", requests.String())
	}
	if len(result.Interactions) != 3 || result.Interactions[0].Kind != BenchmarkInteractionPrompt || result.Interactions[1].Kind != BenchmarkInteractionResponse || result.Interactions[2].Kind != BenchmarkInteractionVerifier {
		t.Fatalf("benchmark interaction transcript = %#v", result.Interactions)
	}
	if !strings.Contains(result.Interactions[0].Content, "Starlark language contract") || result.Interactions[1].Content != message || !strings.Contains(result.Interactions[2].Content, "passed") {
		t.Fatalf("benchmark interaction content = %#v", result.Interactions)
	}
	for _, interaction := range result.Interactions {
		if strings.Contains(interaction.Content, "thread-1") || strings.Contains(interaction.Content, "turn-1") {
			t.Fatalf("internal app-server ID leaked into benchmark transcript: %#v", result.Interactions)
		}
	}
}

func TestRunBenchmarkRenewsTimeoutAfterThreadSetup(t *testing.T) {
	message := string(rawJSON(map[string]string{"code": correctStarlarkSubmission}))
	server, _ := newFakeBenchmarkServer()
	server.turnTimeout = 200 * time.Millisecond
	go func() {
		time.Sleep(120 * time.Millisecond)
		server.envelopes <- benchmarkEnvelope{ID: rawJSON(1), Result: rawJSON(map[string]any{
			"thread": map[string]string{"id": "thread-1"}, "model": "gpt-5.3-codex",
		})}
		time.Sleep(120 * time.Millisecond)
		server.envelopes <- benchmarkEnvelope{ID: rawJSON(2), Result: rawJSON(map[string]any{
			"turn": map[string]string{"id": "turn-1"},
		})}
		server.envelopes <- benchmarkEnvelope{Method: "item/completed", Params: rawJSON(map[string]any{
			"threadId": "thread-1", "turnId": "turn-1", "item": map[string]string{"type": "agentMessage", "text": message},
		})}
		server.envelopes <- benchmarkEnvelope{Method: "turn/completed", Params: rawJSON(map[string]any{
			"threadId": "thread-1", "turn": map[string]any{"id": "turn-1", "status": "completed"},
		})}
	}()

	result, fatalErr := server.runBenchmark(context.Background(), benchmarkCombination{
		model: benchmarkModel{Model: "gpt-5.3-codex", DisplayName: "GPT-5.3 Codex"}, effort: "high",
	}, benchmarkTaskDefinitions[0])
	if fatalErr != nil || !result.Correct {
		t.Fatalf("separate setup and turn deadlines failed: result=%#v fatal=%v", result, fatalErr)
	}
}

func TestBenchmarkInteractionCaptureIsBoundedAndValidUTF8(t *testing.T) {
	countBounded := BenchmarkResult{}
	for index := 0; index < benchmarkInteractionCount+4; index++ {
		appendBenchmarkInteraction(&countBounded, time.Time{}, BenchmarkInteractionPolicy, "event")
	}
	if len(countBounded.Interactions) != benchmarkInteractionCount {
		t.Fatalf("captured %d interactions, want %d", len(countBounded.Interactions), benchmarkInteractionCount)
	}

	result := BenchmarkResult{}
	content := strings.Repeat("x", benchmarkInteractionLimit-1) + "£" + strings.Repeat("y", 10)
	for index := 0; index < benchmarkInteractionCount+4; index++ {
		appendBenchmarkInteraction(&result, time.Time{}, BenchmarkInteractionResponse, content)
	}
	total := 0
	for _, interaction := range result.Interactions {
		total += len(interaction.Content)
		if !strings.Contains(interaction.Content, "[truncated by Codexometer]") || !utf8.ValidString(interaction.Content) {
			t.Fatalf("bounded interaction was not valid, visibly truncated UTF-8: %q", interaction.Content[len(interaction.Content)-64:])
		}
	}
	if total > benchmarkTranscriptLimit {
		t.Fatalf("transcript captured %d bytes, limit is %d", total, benchmarkTranscriptLimit)
	}
}

func TestRunBenchmarkFailsClosedWhenUsageIsMissing(t *testing.T) {
	message := string(rawJSON(map[string]string{"code": correctStarlarkSubmission}))
	server, _ := newFakeBenchmarkServer(
		benchmarkEnvelope{ID: rawJSON(1), Result: rawJSON(map[string]any{
			"thread": map[string]string{"id": "thread-1"}, "model": "gpt-5.3-codex",
		})},
		benchmarkEnvelope{ID: rawJSON(2), Result: rawJSON(map[string]any{"turn": map[string]string{"id": "turn-1"}})},
		benchmarkEnvelope{Method: "item/completed", Params: rawJSON(map[string]any{
			"threadId": "thread-1", "turnId": "turn-1", "item": map[string]string{"type": "agentMessage", "text": message},
		})},
		benchmarkEnvelope{Method: "turn/completed", Params: rawJSON(map[string]any{
			"threadId": "thread-1", "turn": map[string]any{"id": "turn-1", "status": "completed"},
		})},
	)
	result, fatalErr := server.runBenchmark(context.Background(), benchmarkCombination{
		model: benchmarkModel{Model: "gpt-5.3-codex", DisplayName: "GPT-5.3 Codex"}, effort: "low",
	}, benchmarkTaskDefinitions[0])
	if fatalErr != nil || !result.Correct {
		t.Fatalf("correct result was affected by missing telemetry: %#v, %v", result, fatalErr)
	}
	if result.UsageObserved || result.UsageKnown || result.CostKnown || result.UsageIssue != "matching usage event was not observed" || result.CostIssue != result.UsageIssue {
		t.Fatalf("missing usage did not fail closed: %#v", result)
	}
}

func TestRunBenchmarkSuiteInterruptsTimedOutTurnAndContinues(t *testing.T) {
	// Virtual time advances only when goroutines are durably blocked. Thread
	// setup cannot accidentally exhaust a 20 ms deadline on a busy CI runner.
	synctest.Test(t, testRunBenchmarkSuiteInterruptsTimedOutTurnAndContinues)
}

func testRunBenchmarkSuiteInterruptsTimedOutTurnAndContinues(t *testing.T) {
	message := string(rawJSON(map[string]string{"code": correctStarlarkSubmission}))
	server, requests := newFakeBenchmarkServer(
		benchmarkEnvelope{ID: rawJSON(1), Result: rawJSON(map[string]any{
			"data": []any{map[string]any{
				"model": "gpt-5.3-codex", "displayName": "GPT-5.3 Codex",
				"supportedReasoningEfforts": []any{
					map[string]string{"reasoningEffort": "low"},
					map[string]string{"reasoningEffort": "high"},
				},
			}},
		})},
		benchmarkEnvelope{ID: rawJSON(2), Result: rawJSON(map[string]any{
			"thread": map[string]string{"id": "thread-low"}, "model": "gpt-5.3-codex",
		})},
		benchmarkEnvelope{ID: rawJSON(3), Result: rawJSON(map[string]any{"turn": map[string]string{"id": "turn-low"}})},
	)
	server.turnTimeout = 20 * time.Millisecond
	server.interruptTimeout = 2 * time.Second
	go func() {
		time.Sleep(60 * time.Millisecond)
		server.envelopes <- benchmarkEnvelope{ID: rawJSON(4), Result: rawJSON(map[string]any{})}
		server.envelopes <- benchmarkEnvelope{Method: "thread/tokenUsage/updated", Params: rawJSON(map[string]any{
			"threadId": "thread-low", "turnId": "turn-low",
			"tokenUsage": map[string]any{"total": BenchmarkUsage{TotalTokens: 55, InputTokens: 50, OutputTokens: 5}},
		})}
		server.envelopes <- benchmarkEnvelope{Method: "turn/completed", Params: rawJSON(map[string]any{
			"threadId": "thread-low", "turn": map[string]any{"id": "turn-low", "status": "interrupted"},
		})}
		server.envelopes <- benchmarkEnvelope{ID: rawJSON(5), Result: rawJSON(map[string]any{
			"thread": map[string]string{"id": "thread-high"}, "model": "gpt-5.3-codex",
		})}
		server.envelopes <- benchmarkEnvelope{ID: rawJSON(6), Result: rawJSON(map[string]any{"turn": map[string]string{"id": "turn-high"}})}
		server.envelopes <- benchmarkEnvelope{Method: "item/completed", Params: rawJSON(map[string]any{
			"threadId": "thread-high", "turnId": "turn-high",
			"item": map[string]string{"type": "agentMessage", "text": message},
		})}
		server.envelopes <- benchmarkEnvelope{Method: "turn/completed", Params: rawJSON(map[string]any{
			"threadId": "thread-high", "turn": map[string]any{"id": "turn-high", "status": "completed"},
		})}
	}()

	original := openBenchmarkAppServer
	openBenchmarkAppServer = func(context.Context, string, string) (*appServerSession, error) { return server, nil }
	t.Cleanup(func() { openBenchmarkAppServer = original })

	var results []BenchmarkResult
	var final BenchmarkEvent
	Client{}.RunBenchmarkSuite(context.Background(), []BenchmarkTaskID{BenchmarkMergeRanges}, func(event BenchmarkEvent) {
		if event.Result != nil {
			results = append(results, *event.Result)
		}
		final = event
	})
	if len(results) != 2 {
		t.Fatalf("suite produced %d results, want 2: %#v", len(results), results)
	}
	if results[0].Correct || results[0].Failure != "turn timed out after 20ms" || !results[0].UsageKnown || results[0].Usage.TotalTokens != 55 {
		t.Fatalf("timed-out result was not retained as a measured failure: %#v", results[0])
	}
	if !results[1].Correct || results[1].Effort != "high" {
		t.Fatalf("suite did not continue to the next combination: %#v", results[1])
	}
	if !final.Done || final.Err != nil || final.Completed != 2 || final.Total != 2 {
		t.Fatalf("suite ended as a global fault: %#v", final)
	}
	requestLog := requests.String()
	if !strings.Contains(requestLog, `"method":"turn/interrupt"`) ||
		!strings.Contains(requestLog, `"threadId":"thread-low"`) ||
		!strings.Contains(requestLog, `"turnId":"turn-low"`) {
		t.Fatalf("timed-out turn was not interrupted: %s", requestLog)
	}
}

func TestRunBenchmarkSuiteMarksCancelledCurrentTrialStopped(t *testing.T) {
	server, requests := newFakeBenchmarkServer(
		benchmarkEnvelope{ID: rawJSON(1), Result: rawJSON(map[string]any{
			"data": []any{map[string]any{
				"model": "gpt-5.6-luna", "displayName": "GPT-5.6 Luna",
				"supportedReasoningEfforts": []any{map[string]string{"reasoningEffort": "low"}},
			}},
		})},
		benchmarkEnvelope{ID: rawJSON(2), Result: rawJSON(map[string]any{
			"thread": map[string]string{"id": "thread-low"}, "model": "gpt-5.6-luna",
		})},
		benchmarkEnvelope{ID: rawJSON(3), Result: rawJSON(map[string]any{"turn": map[string]string{"id": "turn-low"}})},
		benchmarkEnvelope{Method: "thread/tokenUsage/updated", Params: rawJSON(map[string]any{
			"threadId": "thread-low", "turnId": "turn-low",
			"tokenUsage": map[string]any{"total": BenchmarkUsage{TotalTokens: 55, InputTokens: 50, OutputTokens: 5}},
		})},
		benchmarkEnvelope{ID: rawJSON(4), Result: rawJSON(map[string]any{})},
		benchmarkEnvelope{Method: "turn/completed", Params: rawJSON(map[string]any{
			"threadId": "thread-low", "turn": map[string]any{"id": "turn-low", "status": "interrupted"},
		})},
	)
	original := openBenchmarkAppServer
	openBenchmarkAppServer = func(context.Context, string, string) (*appServerSession, error) { return server, nil }
	t.Cleanup(func() { openBenchmarkAppServer = original })

	ctx, cancel := context.WithCancel(context.Background())
	var events []BenchmarkEvent
	Client{}.RunBenchmarkSuite(ctx, []BenchmarkTaskID{BenchmarkMergeRanges}, func(event BenchmarkEvent) {
		events = append(events, event)
		if event.Active != nil && event.Active.UsageKnown {
			cancel()
		}
	})

	var stopped *BenchmarkResult
	for _, event := range events {
		if event.Result != nil && event.Result.Stopped {
			result := *event.Result
			stopped = &result
		}
	}
	if stopped == nil || stopped.Correct || stopped.Failure != "" {
		t.Fatalf("cancelled current trial was not retained as stopped: %#v", stopped)
	}
	if len(stopped.Interactions) < 2 || stopped.Interactions[len(stopped.Interactions)-1].Content != "Benchmark stopped before completion." {
		t.Fatalf("stopped transcript is incomplete: %#v", stopped.Interactions)
	}
	final := events[len(events)-1]
	if !final.Done || !final.Stopped || final.Err != nil || final.Completed != 0 || final.Total != 1 {
		t.Fatalf("stopped suite final event = %#v", final)
	}
	if requestLog := requests.String(); !strings.Contains(requestLog, `"method":"turn/interrupt"`) || !strings.Contains(requestLog, `"turnId":"turn-low"`) {
		t.Fatalf("Stop did not interrupt the remote turn: %s", requestLog)
	}
}

func TestRunBenchmarkStopsWhenTimedOutTurnCannotBeCleanedUp(t *testing.T) {
	server, _ := newFakeBenchmarkServer(
		benchmarkEnvelope{ID: rawJSON(1), Result: rawJSON(map[string]any{
			"thread": map[string]string{"id": "thread-1"}, "model": "gpt-5.3-codex",
		})},
		benchmarkEnvelope{ID: rawJSON(2), Result: rawJSON(map[string]any{"turn": map[string]string{"id": "turn-1"}})},
	)
	server.turnTimeout = 10 * time.Millisecond
	server.interruptTimeout = 20 * time.Millisecond
	result, fatalErr := server.runBenchmark(context.Background(), benchmarkCombination{
		model: benchmarkModel{Model: "gpt-5.3-codex", DisplayName: "GPT-5.3 Codex"}, effort: "low",
	}, benchmarkTaskDefinitions[0])
	if fatalErr == nil || !errors.Is(fatalErr, context.DeadlineExceeded) {
		t.Fatalf("failed cleanup error = %v, want deadline exceeded", fatalErr)
	}
	if result.Correct || !strings.Contains(result.Failure, "turn timed out after 10ms; cleanup failed") {
		t.Fatalf("failed cleanup result = %#v", result)
	}
}

func TestRunBenchmarkRejectsToolUseAndInvalidatesCost(t *testing.T) {
	message := string(rawJSON(map[string]string{"code": correctStarlarkSubmission}))
	usage := BenchmarkUsage{TotalTokens: 120, InputTokens: 100, OutputTokens: 20}
	server, _ := newFakeBenchmarkServer(
		benchmarkEnvelope{ID: rawJSON(1), Result: rawJSON(map[string]any{
			"thread": map[string]string{"id": "thread-1"}, "model": "gpt-5.3-codex",
		})},
		benchmarkEnvelope{ID: rawJSON(2), Result: rawJSON(map[string]any{"turn": map[string]string{"id": "turn-1"}})},
		benchmarkEnvelope{Method: "item/started", Params: rawJSON(map[string]any{
			"threadId": "thread-1", "turnId": "turn-1", "item": map[string]string{"type": "commandExecution"},
		})},
		benchmarkEnvelope{Method: "item/completed", Params: rawJSON(map[string]any{
			"threadId": "thread-1", "turnId": "turn-1", "item": map[string]string{"type": "agentMessage", "text": message},
		})},
		benchmarkEnvelope{Method: "thread/tokenUsage/updated", Params: rawJSON(map[string]any{
			"threadId": "thread-1", "turnId": "turn-1", "tokenUsage": map[string]any{"total": usage},
		})},
		benchmarkEnvelope{Method: "turn/completed", Params: rawJSON(map[string]any{
			"threadId": "thread-1", "turn": map[string]any{"id": "turn-1", "status": "completed"},
		})},
	)
	result, fatalErr := server.runBenchmark(context.Background(), benchmarkCombination{
		model: benchmarkModel{Model: "gpt-5.3-codex", DisplayName: "GPT-5.3 Codex"}, effort: "low",
	}, benchmarkTaskDefinitions[0])
	if fatalErr != nil || result.Correct || !result.ToolUsed || result.ToolType != "commandExecution" {
		t.Fatalf("tool protocol violation was not rejected: %#v, %v", result, fatalErr)
	}
	if result.Failure != "tool use prohibited: commandExecution" || result.CostKnown || result.CostIssue != result.Failure || !result.UsageKnown {
		t.Fatalf("tool result accounting is invalid: %#v", result)
	}
}

func TestRunBenchmarkPrefersCompleteRawResponseUsage(t *testing.T) {
	message := string(rawJSON(map[string]string{"code": correctStarlarkSubmission}))
	first := BenchmarkUsage{TotalTokens: 110, InputTokens: 100, CachedInputTokens: 20, OutputTokens: 10}
	second := BenchmarkUsage{TotalTokens: 55, InputTokens: 50, OutputTokens: 5}
	total := BenchmarkUsage{TotalTokens: 165, InputTokens: 150, CachedInputTokens: 20, OutputTokens: 15}
	server, requests := newFakeBenchmarkServer(
		benchmarkEnvelope{ID: rawJSON(1), Result: rawJSON(map[string]any{
			"thread": map[string]string{"id": "thread-1"}, "model": "gpt-5.3-codex",
		})},
		benchmarkEnvelope{ID: rawJSON(2), Result: rawJSON(map[string]any{"turn": map[string]string{"id": "turn-1"}})},
		benchmarkEnvelope{Method: "rawResponse/completed", Params: rawJSON(map[string]any{
			"threadId": "thread-1", "turnId": "turn-1", "responseId": "response-1", "usage": first,
		})},
		benchmarkEnvelope{Method: "rawResponse/completed", Params: rawJSON(map[string]any{
			"threadId": "thread-1", "turnId": "turn-1", "responseId": "response-2", "usage": second,
		})},
		benchmarkEnvelope{Method: "thread/tokenUsage/updated", Params: rawJSON(map[string]any{
			"threadId": "thread-1", "turnId": "turn-1", "tokenUsage": map[string]any{"total": total},
		})},
		benchmarkEnvelope{Method: "item/completed", Params: rawJSON(map[string]any{
			"threadId": "thread-1", "turnId": "turn-1", "item": map[string]string{"type": "agentMessage", "text": message},
		})},
		benchmarkEnvelope{Method: "turn/completed", Params: rawJSON(map[string]any{
			"threadId": "thread-1", "turn": map[string]any{"id": "turn-1", "status": "completed"},
		})},
	)
	server.experimentalRawEvents = true
	result, fatalErr := server.runBenchmark(context.Background(), benchmarkCombination{
		model: benchmarkModel{Model: "gpt-5.3-codex", DisplayName: "GPT-5.3 Codex"}, effort: "low",
	}, benchmarkTaskDefinitions[0])
	if fatalErr != nil || !result.Correct || !result.UsageKnown || result.UsageSource != BenchmarkUsageRawResponses || result.Usage != total || len(result.ResponseUsage) != 2 {
		t.Fatalf("raw response usage was not selected: %#v, %v", result, fatalErr)
	}
	if !strings.Contains(requests.String(), `"experimentalRawEvents":true`) {
		t.Fatalf("thread did not request raw events: %s", requests.String())
	}
}

func TestRunBenchmarkFallsBackWhenRawEventsAreUnsupported(t *testing.T) {
	message := string(rawJSON(map[string]string{"code": correctStarlarkSubmission}))
	usage := BenchmarkUsage{TotalTokens: 120, InputTokens: 100, OutputTokens: 20}
	server, requests := newFakeBenchmarkServer(
		benchmarkEnvelope{ID: rawJSON(1), Error: &benchmarkRPCError{Code: -32602, Message: "unknown field experimentalRawEvents"}},
		benchmarkEnvelope{ID: rawJSON(2), Result: rawJSON(map[string]any{
			"thread": map[string]string{"id": "thread-1"}, "model": "gpt-5.3-codex",
		})},
		benchmarkEnvelope{ID: rawJSON(3), Result: rawJSON(map[string]any{"turn": map[string]string{"id": "turn-1"}})},
		benchmarkEnvelope{Method: "thread/tokenUsage/updated", Params: rawJSON(map[string]any{
			"threadId": "thread-1", "turnId": "turn-1", "tokenUsage": map[string]any{"total": usage},
		})},
		benchmarkEnvelope{Method: "item/completed", Params: rawJSON(map[string]any{
			"threadId": "thread-1", "turnId": "turn-1", "item": map[string]string{"type": "agentMessage", "text": message},
		})},
		benchmarkEnvelope{Method: "turn/completed", Params: rawJSON(map[string]any{
			"threadId": "thread-1", "turn": map[string]any{"id": "turn-1", "status": "completed"},
		})},
	)
	server.experimentalRawEvents = true
	result, fatalErr := server.runBenchmark(context.Background(), benchmarkCombination{
		model: benchmarkModel{Model: "gpt-5.3-codex", DisplayName: "GPT-5.3 Codex"}, effort: "low",
	}, benchmarkTaskDefinitions[0])
	if fatalErr != nil || !result.Correct || !result.UsageKnown || result.UsageSource != BenchmarkUsageCumulative {
		t.Fatalf("stable cumulative fallback failed: %#v, %v", result, fatalErr)
	}
	if server.experimentalRawEvents || strings.Count(requests.String(), `"experimentalRawEvents":true`) != 1 {
		t.Fatalf("raw-event compatibility fallback did not disable the field: %s", requests.String())
	}
}

func TestBenchmarkTelemetryRejectsInconsistentStreams(t *testing.T) {
	valid := BenchmarkUsage{TotalTokens: 110, InputTokens: 100, OutputTokens: 10}
	for _, test := range []struct {
		name   string
		record func(*benchmarkTelemetry)
		want   string
	}{
		{name: "negative", record: func(state *benchmarkTelemetry) {
			state.recordCumulative(BenchmarkUsage{TotalTokens: -1})
		}, want: "negative"},
		{name: "invalid breakdown", record: func(state *benchmarkTelemetry) {
			state.recordCumulative(BenchmarkUsage{TotalTokens: 10, InputTokens: 5, CachedInputTokens: 6, OutputTokens: 5})
		}, want: "exceed"},
		{name: "regression", record: func(state *benchmarkTelemetry) {
			state.recordCumulative(valid)
			state.recordCumulative(BenchmarkUsage{TotalTokens: 55, InputTokens: 50, OutputTokens: 5})
		}, want: "regressed"},
		{name: "duplicate response", record: func(state *benchmarkTelemetry) {
			state.recordRawResponse("response-1", &valid)
			state.recordRawResponse("response-1", nil)
		}, want: "duplicate"},
		{name: "raw aggregate overflow", record: func(state *benchmarkTelemetry) {
			maximum := BenchmarkUsage{TotalTokens: math.MaxInt64, InputTokens: math.MaxInt64}
			state.recordRawResponse("response-1", &maximum)
			state.recordRawResponse("response-2", &maximum)
		}, want: "overflowed"},
	} {
		t.Run(test.name, func(t *testing.T) {
			state := newBenchmarkTelemetry()
			test.record(state)
			var result BenchmarkResult
			state.apply(&result)
			if result.UsageKnown || !strings.Contains(result.UsageIssue, test.want) {
				t.Fatalf("inconsistent telemetry did not fail closed: %#v", result)
			}
		})
	}
}

func TestBenchmarkTelemetryRejectsIncompleteRawUsageEvenWithCumulativeSnapshot(t *testing.T) {
	valid := BenchmarkUsage{TotalTokens: 110, InputTokens: 100, OutputTokens: 10}
	state := newBenchmarkTelemetry()
	state.recordRawResponse("response-1", nil)
	state.recordCumulative(valid)
	var result BenchmarkResult
	state.apply(&result)
	if !result.UsageObserved || result.UsageKnown || result.UsageIssue != "raw response omitted usage" {
		t.Fatalf("missing exact response usage was hidden by a context snapshot: %#v", result)
	}
}

func TestValidateBenchmarkUsageInvariants(t *testing.T) {
	valid := BenchmarkUsage{
		TotalTokens: 130, InputTokens: 100, CachedInputTokens: 20,
		CacheWriteInputTokens: 10, OutputTokens: 30, ReasoningOutputTokens: 15,
	}
	if issue := validateBenchmarkUsage(valid); issue != "" {
		t.Fatalf("valid usage rejected: %s", issue)
	}
	for _, mutation := range []func(*BenchmarkUsage){
		func(usage *BenchmarkUsage) { usage.OutputTokens = -1 },
		func(usage *BenchmarkUsage) { usage.CachedInputTokens = 95 },
		func(usage *BenchmarkUsage) { usage.ReasoningOutputTokens = 31 },
		func(usage *BenchmarkUsage) { usage.TotalTokens++ },
		func(usage *BenchmarkUsage) {
			*usage = BenchmarkUsage{
				TotalTokens: math.MaxInt64, InputTokens: math.MaxInt64,
				CachedInputTokens: math.MaxInt64, CacheWriteInputTokens: math.MaxInt64,
			}
		},
		func(usage *BenchmarkUsage) {
			*usage = BenchmarkUsage{TotalTokens: math.MaxInt64, InputTokens: math.MaxInt64, OutputTokens: 1}
		},
	} {
		usage := valid
		mutation(&usage)
		if issue := validateBenchmarkUsage(usage); issue == "" {
			t.Fatalf("invalid usage accepted: %#v", usage)
		}
	}
	invalid := valid
	invalid.TotalTokens++
	if _, known, issue := estimateAPICostWithIssue("gpt-5.3-codex", invalid); known || !strings.Contains(issue, "invalid usage") {
		t.Fatalf("invalid usage received a cost: known=%v issue=%q", known, issue)
	}
}

func TestBenchmarkUsageRejectsUnknownTokenFields(t *testing.T) {
	var usage BenchmarkUsage
	input := `{
		"totalTokens": 130,
		"inputTokens": 100,
		"cachedInputTokens": 20,
		"cacheWriteInputTokens": 10,
		"outputTokens": 30,
		"reasoningOutputTokens": 15,
		"vectorTokens": 2,
		"audioTokens": 1
	}`
	if err := json.Unmarshal([]byte(input), &usage); err != nil {
		t.Fatalf("decode usage: %v", err)
	}
	want := "unknown usage fields: audioTokens, vectorTokens"
	if issue := validateBenchmarkUsage(usage); issue != want {
		t.Fatalf("usage issue = %q, want %q", issue, want)
	}
	if _, known, issue := estimateAPICostWithIssue("gpt-5.6-sol", usage); known || !strings.Contains(issue, want) {
		t.Fatalf("unknown token fields received a cost: known=%v issue=%q", known, issue)
	}

	state := newBenchmarkTelemetry()
	state.recordCumulative(usage)
	var result BenchmarkResult
	state.apply(&result)
	if result.UsageKnown || !strings.Contains(result.UsageIssue, want) {
		t.Fatalf("unknown token fields did not fail telemetry closed: %#v", result)
	}
}

func TestBenchmarkUsageAcceptsDocumentedTokenFields(t *testing.T) {
	var usage BenchmarkUsage
	input := `{"totalTokens":130,"inputTokens":100,"cachedInputTokens":20,"cacheWriteInputTokens":10,"outputTokens":30,"reasoningOutputTokens":15}`
	if err := json.Unmarshal([]byte(input), &usage); err != nil {
		t.Fatalf("decode usage: %v", err)
	}
	if issue := validateBenchmarkUsage(usage); issue != "" {
		t.Fatalf("documented usage fields rejected: %s", issue)
	}
}

func TestExperimentalAPIUnsupported(t *testing.T) {
	for _, test := range []struct {
		err  error
		want bool
	}{
		{err: &benchmarkMethodError{code: -32602, message: "invalid params"}, want: true},
		{err: &benchmarkMethodError{code: -32000, message: "unknown experimentalRawEvents"}, want: true},
		{err: &benchmarkMethodError{code: -32000, message: "account unavailable"}, want: false},
		{err: errors.New("transport failed"), want: false},
	} {
		if got := experimentalAPIUnsupported(test.err); got != test.want {
			t.Errorf("experimentalAPIUnsupported(%v) = %v, want %v", test.err, got, test.want)
		}
	}
}

func TestEnvironmentHelpersReplaceAndScrubSecrets(t *testing.T) {
	environment := []string{"PATH=/usr/bin", "DIGBENCH_API_TOKEN=secret", "OPENAI_API_KEY=secret", "CODEX_HOME=/old", "OTHER=value", "malformed"}
	filtered := environmentWithout(environment, "digbench_api_token", "openai_api_key")
	filtered = environmentWith(filtered, "CODEX_HOME", "/isolated")
	want := []string{"PATH=/usr/bin", "OTHER=value", "malformed", "CODEX_HOME=/isolated"}
	if len(filtered) != len(want) {
		t.Fatalf("filtered environment = %#v", filtered)
	}
	for index := range want {
		if filtered[index] != want[index] {
			t.Fatalf("filtered environment = %#v", filtered)
		}
	}
}

func TestRunBenchmarkSuiteDiscoversAndRunsEveryCombination(t *testing.T) {
	message := string(rawJSON(map[string]string{"code": correctStarlarkSubmission}))
	server, _ := newFakeBenchmarkServer(
		benchmarkEnvelope{ID: rawJSON(1), Result: rawJSON(map[string]any{
			"data": []any{map[string]any{
				"model": "gpt-5.6-luna", "displayName": "GPT-5.6 Luna",
				"supportedReasoningEfforts": []any{
					map[string]string{"reasoningEffort": "low"},
					map[string]string{"reasoningEffort": "high"},
				},
			}},
		})},
		benchmarkEnvelope{ID: rawJSON(2), Result: rawJSON(map[string]any{"thread": map[string]string{"id": "thread-low"}})},
		benchmarkEnvelope{ID: rawJSON(3), Result: rawJSON(map[string]any{"turn": map[string]string{"id": "turn-low"}})},
		benchmarkEnvelope{Method: "item/completed", Params: rawJSON(map[string]any{
			"threadId": "thread-low", "turnId": "turn-low", "item": map[string]string{"type": "agentMessage", "text": message},
		})},
		benchmarkEnvelope{Method: "turn/completed", Params: rawJSON(map[string]any{
			"threadId": "thread-low", "turn": map[string]any{"id": "turn-low", "status": "completed"},
		})},
		benchmarkEnvelope{ID: rawJSON(4), Result: rawJSON(map[string]any{"thread": map[string]string{"id": "thread-high"}})},
		benchmarkEnvelope{ID: rawJSON(5), Result: rawJSON(map[string]any{"turn": map[string]string{"id": "turn-high"}})},
		benchmarkEnvelope{Method: "item/completed", Params: rawJSON(map[string]any{
			"threadId": "thread-high", "turnId": "turn-high", "item": map[string]string{"type": "agentMessage", "text": message},
		})},
		benchmarkEnvelope{Method: "turn/completed", Params: rawJSON(map[string]any{
			"threadId": "thread-high", "turn": map[string]any{"id": "turn-high", "status": "completed"},
		})},
	)
	original := openBenchmarkAppServer
	openBenchmarkAppServer = func(context.Context, string, string) (*appServerSession, error) { return server, nil }
	t.Cleanup(func() { openBenchmarkAppServer = original })

	var events []BenchmarkEvent
	Client{Binary: "ignored"}.RunBenchmarkSuite(context.Background(), []BenchmarkTaskID{BenchmarkMergeRanges}, func(event BenchmarkEvent) {
		events = append(events, event)
	})
	var efforts []string
	activeEfforts := make(map[string]bool)
	firstActive, firstResult := -1, -1
	for index, event := range events {
		if event.Active != nil {
			activeEfforts[event.Active.Effort] = true
			if firstActive < 0 {
				firstActive = index
			}
			if len(event.Active.Interactions) == 0 || event.Active.Interactions[0].Kind != BenchmarkInteractionPrompt {
				t.Fatalf("active event omitted the benchmark prompt: %#v", event.Active)
			}
		}
		if event.Result != nil {
			if firstResult < 0 {
				firstResult = index
			}
			if !event.Result.Correct {
				t.Fatalf("suite result failed: %#v", event.Result)
			}
			efforts = append(efforts, event.Result.Effort)
		}
	}
	if len(efforts) != 2 || efforts[0] != "low" || efforts[1] != "high" {
		t.Fatalf("suite efforts = %v, want [low high]", efforts)
	}
	if !activeEfforts["low"] || !activeEfforts["high"] || firstActive < 0 || firstActive >= firstResult {
		t.Fatalf("suite active events = %v, first active/result = %d/%d", activeEfforts, firstActive, firstResult)
	}
	last := events[len(events)-1]
	if !last.Done || last.Err != nil || last.Total != 2 || last.Completed != 2 {
		t.Fatalf("final suite event = %#v", last)
	}
}

func TestRunBenchmarkSuiteMultipliesSelectedTasksByCombinations(t *testing.T) {
	mergeMessage := string(rawJSON(map[string]string{"code": correctStarlarkSubmission}))
	lruMessage := string(rawJSON(map[string]string{"code": correctLRUSubmission}))
	server, _ := newFakeBenchmarkServer(
		benchmarkEnvelope{ID: rawJSON(1), Result: rawJSON(map[string]any{
			"data": []any{map[string]any{
				"model": "gpt-5.6-luna", "displayName": "GPT-5.6 Luna",
				"supportedReasoningEfforts": []any{map[string]string{"reasoningEffort": "low"}},
			}},
		})},
		benchmarkEnvelope{ID: rawJSON(2), Result: rawJSON(map[string]any{"thread": map[string]string{"id": "thread-merge"}})},
		benchmarkEnvelope{ID: rawJSON(3), Result: rawJSON(map[string]any{"turn": map[string]string{"id": "turn-merge"}})},
		benchmarkEnvelope{Method: "item/completed", Params: rawJSON(map[string]any{
			"threadId": "thread-merge", "turnId": "turn-merge", "item": map[string]string{"type": "agentMessage", "text": mergeMessage},
		})},
		benchmarkEnvelope{Method: "turn/completed", Params: rawJSON(map[string]any{
			"threadId": "thread-merge", "turn": map[string]any{"id": "turn-merge", "status": "completed"},
		})},
		benchmarkEnvelope{ID: rawJSON(4), Result: rawJSON(map[string]any{"thread": map[string]string{"id": "thread-lru"}})},
		benchmarkEnvelope{ID: rawJSON(5), Result: rawJSON(map[string]any{"turn": map[string]string{"id": "turn-lru"}})},
		benchmarkEnvelope{Method: "item/completed", Params: rawJSON(map[string]any{
			"threadId": "thread-lru", "turnId": "turn-lru", "item": map[string]string{"type": "agentMessage", "text": lruMessage},
		})},
		benchmarkEnvelope{Method: "turn/completed", Params: rawJSON(map[string]any{
			"threadId": "thread-lru", "turn": map[string]any{"id": "turn-lru", "status": "completed"},
		})},
	)
	original := openBenchmarkAppServer
	openBenchmarkAppServer = func(context.Context, string, string) (*appServerSession, error) { return server, nil }
	t.Cleanup(func() { openBenchmarkAppServer = original })

	var results []BenchmarkResult
	var final BenchmarkEvent
	Client{}.RunBenchmarkSuite(context.Background(), []BenchmarkTaskID{BenchmarkLRUCache, BenchmarkMergeRanges}, func(event BenchmarkEvent) {
		if event.Result != nil {
			results = append(results, *event.Result)
		}
		final = event
	})
	if len(results) != 2 || results[0].TaskID != BenchmarkMergeRanges || results[1].TaskID != BenchmarkLRUCache {
		t.Fatalf("task results = %#v", results)
	}
	if !results[0].Correct || !results[1].Correct || !final.Done || final.Total != 2 || final.Completed != 2 || final.Combinations != 1 {
		t.Fatalf("suite result = %#v, final = %#v", results, final)
	}
}

func TestRunBenchmarkSuiteReportsStartupFailure(t *testing.T) {
	original := openBenchmarkAppServer
	openBenchmarkAppServer = func(context.Context, string, string) (*appServerSession, error) {
		return nil, errors.New("offline")
	}
	t.Cleanup(func() { openBenchmarkAppServer = original })
	var final BenchmarkEvent
	Client{}.RunBenchmarkSuite(context.Background(), []BenchmarkTaskID{BenchmarkMergeRanges}, func(event BenchmarkEvent) { final = event })
	if !final.Done || final.Err == nil || final.Err.Error() != "offline" {
		t.Fatalf("startup failure event = %#v", final)
	}
}

func TestBenchmarkCombinationCountUsesVisibleCatalogWithoutTurns(t *testing.T) {
	server, requests := newFakeBenchmarkServer(
		benchmarkEnvelope{ID: rawJSON(1), Result: rawJSON(map[string]any{
			"data": []any{
				map[string]any{"model": "a", "supportedReasoningEfforts": []any{map[string]string{"reasoningEffort": "low"}, map[string]string{"reasoningEffort": "high"}}},
				map[string]any{"model": "b", "defaultReasoningEffort": "medium"},
			},
		})},
	)
	original := openBenchmarkAppServer
	var receivedAPIKey string
	openBenchmarkAppServer = func(_ context.Context, _, apiKey string) (*appServerSession, error) {
		receivedAPIKey = apiKey
		return server, nil
	}
	t.Cleanup(func() { openBenchmarkAppServer = original })
	count, err := (Client{BenchmarkAPIKey: "benchmark-secret"}).BenchmarkCombinationCount(context.Background())
	if err != nil || count != 3 {
		t.Fatalf("combination count = %d, %v; want 3", count, err)
	}
	if receivedAPIKey != "benchmark-secret" {
		t.Fatal("benchmark API key was not routed to the app-server")
	}
	if strings.Contains(requests.String(), `"method":"turn/start"`) {
		t.Fatalf("catalog planning unexpectedly started a model turn: %s", requests.String())
	}
}

func TestStartAppServerUsesEphemeralIsolatedAPIKeyLogin(t *testing.T) {
	t.Setenv("CODEXOMETER_FAKE_APP_SERVER", "1")
	t.Setenv("CODEXOMETER_FAKE_EXPECT_BENCHMARK_LOGIN", "1")
	t.Setenv("CODEXOMETER_BENCHMARK_API_KEY", "environment-secret")
	t.Setenv("OPENAI_API_KEY", "environment-openai-secret")
	t.Setenv("DIGBENCH_API_TOKEN", "digbench-secret")
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	server, err := startAppServer(context.Background(), executable, "benchmark-secret")
	if err != nil {
		t.Fatal(err)
	}
	temporaryHome := server.temporaryCodexHome
	if temporaryHome == "" {
		server.close()
		t.Fatal("benchmark API login did not create an isolated Codex home")
	}
	if _, err := os.Stat(temporaryHome); err != nil {
		server.close()
		t.Fatalf("isolated Codex home was unavailable during the session: %v", err)
	}
	server.close()
	if _, err := os.Stat(temporaryHome); !os.IsNotExist(err) {
		t.Fatalf("isolated Codex home survived session close: %v", err)
	}
}

func TestAppServerReadLoopAndClose(t *testing.T) {
	server, _ := newFakeBenchmarkServer()
	t.Cleanup(server.close)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	input := strings.NewReader("{\"method\":\"first\"}\n{\"method\":\"second\"}\n")
	go server.readLoop(json.NewDecoder(input))
	for _, want := range []string{"first", "second"} {
		envelope, err := server.nextEnvelope(ctx)
		if err != nil || envelope.Method != want {
			t.Fatalf("decoded envelope = %#v, %v; want %s", envelope, err, want)
		}
	}
	if _, err := server.nextEnvelope(ctx); err == nil || !strings.Contains(err.Error(), "closed unexpectedly") {
		t.Fatalf("decoder terminal error = %v, want unexpected-close diagnostic", err)
	}
	server.close()
}

func TestAppServerRetainsReadErrorWhileDrainingBufferedMessages(t *testing.T) {
	for _, terminal := range []error{io.EOF, errors.New("decoder failed")} {
		t.Run(terminal.Error(), func(t *testing.T) {
			server, _ := newFakeBenchmarkServer(benchmarkEnvelope{Method: "first"}, benchmarkEnvelope{Method: "second"})
			t.Cleanup(server.close)
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			// Reproduce the select race deterministically: a terminal error has
			// just been received, but final decoded messages are also buffered.
			first, heartbeat, err := server.nextEnvelopeAfterReadError(terminal)
			if err != nil || heartbeat || first.Method != "first" {
				t.Fatal("terminal error displaced the first buffered message", first, err)
			}
			second, err := server.nextEnvelope(ctx)
			if err != nil || second.Method != "second" {
				t.Fatal("terminal error displaced the second buffered message", second, err)
			}
			_, err = server.nextEnvelope(ctx)
			if terminal == io.EOF {
				if err == nil || !strings.Contains(err.Error(), "closed unexpectedly") {
					t.Fatal("EOF diagnostic lost after draining messages", err)
				}
			} else if !errors.Is(err, terminal) {
				t.Fatal("decoder error lost after draining messages", err)
			}
		})
	}
}

func TestLockedBufferAndFatalErrorClassification(t *testing.T) {
	buffer := &lockedBuffer{}
	if _, err := buffer.Write([]byte("diagnostic")); err != nil || buffer.String() != "diagnostic" {
		t.Fatalf("locked buffer = %q, %v", buffer.String(), err)
	}
	if err := fatalBenchmarkError(context.Background(), &benchmarkMethodError{method: "turn/start", code: -1, message: "rejected"}); err != nil {
		t.Fatalf("RPC method failure was classified fatal: %v", err)
	}
	transport := errors.New("transport")
	if err := fatalBenchmarkError(context.Background(), transport); !errors.Is(err, transport) {
		t.Fatalf("transport error = %v, want original", err)
	}
}

func TestModelsPaginatesAndOmitsHiddenRows(t *testing.T) {
	next := "page-2"
	server, _ := newFakeBenchmarkServer(
		benchmarkEnvelope{ID: rawJSON(1), Result: rawJSON(map[string]any{
			"data": []any{
				map[string]any{"model": "gpt-6.3-astra", "displayName": "GPT-6.3 Astra"},
				map[string]any{"model": "hidden", "displayName": "Hidden", "hidden": true},
			},
			"nextCursor": next,
		})},
		benchmarkEnvelope{ID: rawJSON(2), Result: rawJSON(map[string]any{
			"data":       []any{map[string]any{"model": "visible-b", "displayName": "B"}},
			"nextCursor": nil,
		})},
	)
	models, err := server.models(context.Background())
	if err != nil || len(models) != 2 || models[0].Model != "gpt-6.3-astra" || models[1].Model != "visible-b" {
		t.Fatalf("models = %#v, error = %v", models, err)
	}
}

func TestNextEnvelopeHonorsCancellation(t *testing.T) {
	server, _ := newFakeBenchmarkServer()
	ctx, cancel := context.WithTimeout(context.Background(), time.Millisecond)
	defer cancel()
	if _, err := server.nextEnvelope(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("nextEnvelope error = %v, want deadline exceeded", err)
	}
}

func TestLiveBenchmarkModelCatalog(t *testing.T) {
	if os.Getenv("CODEXOMETER_LIVE_TEST") != "1" {
		t.Skip("set CODEXOMETER_LIVE_TEST=1 to exercise the installed Codex app-server")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	server, err := startAppServer(ctx, "codex", "")
	if err != nil {
		t.Fatal(err)
	}
	defer server.close()
	models, err := server.models(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if combinations := benchmarkCombinations(models); len(combinations) == 0 {
		t.Fatalf("model catalog contained no benchmark combinations: %#v", models)
	} else {
		t.Logf("discovered %d visible model(s) and %d model/effort combination(s)", len(models), len(combinations))
		for _, model := range models {
			t.Logf("model %s efforts=%v", model.Model, model.SupportedReasoningEfforts)
		}
	}
}

func TestLiveBenchmarkThreadStart(t *testing.T) {
	if os.Getenv("CODEXOMETER_LIVE_TEST") != "1" {
		t.Skip("set CODEXOMETER_LIVE_TEST=1 to exercise the installed Codex app-server")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	server, err := startAppServer(ctx, "codex", "")
	if err != nil {
		t.Fatal(err)
	}
	defer server.close()
	workspace := t.TempDir()
	result, err := server.call(ctx, "thread/start", map[string]any{
		"cwd": workspace, "approvalPolicy": "never", "sandbox": "read-only", "ephemeral": true,
	}, nil)
	if err != nil {
		t.Fatalf("start ephemeral read-only benchmark thread: %v", err)
	}
	if !strings.Contains(string(result), `"thread"`) {
		t.Fatalf("thread/start returned %s", result)
	}
}

func TestLiveBenchmarkSingleLunaTrial(t *testing.T) {
	if os.Getenv("CODEXOMETER_LIVE_BENCHMARK") != "1" {
		t.Skip("set CODEXOMETER_LIVE_BENCHMARK=1 to consume quota for one live Luna/low trial")
	}
	ctx, cancel := context.WithTimeout(context.Background(), benchmarkTurnTimeout)
	defer cancel()
	server, err := startAppServer(ctx, "codex", "")
	if err != nil {
		t.Fatal(err)
	}
	defer server.close()
	models, err := server.models(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var selected *benchmarkCombination
	for _, combination := range benchmarkCombinations(models) {
		if combination.model.Model == "gpt-5.6-luna" && combination.effort == "low" {
			candidate := combination
			selected = &candidate
			break
		}
	}
	if selected == nil {
		t.Skip("gpt-5.6-luna/low is not visible to this account")
	}
	result, fatalErr := server.runBenchmark(ctx, *selected, benchmarkTaskDefinitions[0])
	if fatalErr != nil {
		t.Fatalf("live trial transport failure: %v", fatalErr)
	}
	if !result.Correct {
		t.Fatalf("live trial failed: %s (usage=%+v)", result.Failure, result.Usage)
	}
	if result.Usage.TotalTokens <= 0 {
		t.Fatalf("live trial passed without token telemetry: %+v", result)
	}
	t.Logf("live Luna/low passed in %s using %d tokens", result.Duration.Round(time.Millisecond), result.Usage.TotalTokens)
}

func TestVerifyMergeRangesRejectsWrongUnsafeAndMalformedSubmissions(t *testing.T) {
	tests := []struct {
		name string
		code string
		want string
	}{
		{name: "wrong answer", code: "def merge_ranges(ranges):\n    return ranges\n", want: "returned"},
		{name: "missing function", code: "answer = 42\n", want: "does not define"},
		{name: "not callable", code: "merge_ranges = 42\n", want: "not callable"},
		{name: "bad type", code: "def merge_ranges(ranges):\n    return 42\n", want: "expected list"},
		{name: "mutates input", code: "def merge_ranges(ranges):\n    ranges.append([99, 100])\n    return ranges\n", want: "mutated"},
		{name: "load denied", code: "load(\"outside.star\", \"x\")\ndef merge_ranges(ranges):\n    return []\n", want: "load not implemented"},
		{name: "step limit", code: "def merge_ranges(ranges):\n    x = 0\n    for i in range(10000000):\n        x += i\n    return []\n", want: "too many steps"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := verifyMergeRanges(test.code)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("verify error = %v, want containing %q", err, test.want)
			}
		})
	}
}

func TestBenchmarkCodeRequiresStrictStructuredOutput(t *testing.T) {
	code, err := benchmarkCode(`{"code":"def merge_ranges(ranges):\n    return []"}`)
	if err != nil || !strings.Contains(code, "merge_ranges") {
		t.Fatalf("valid code result = %q, %v", code, err)
	}
	for _, message := range []string{"", "```python\npass\n```", `{"code":""}`, `{"code":"pass","extra":true}`, `{"code":"pass"} {"code":"pass"}`} {
		if _, err := benchmarkCode(message); err == nil {
			t.Fatalf("benchmarkCode(%q) unexpectedly succeeded", message)
		}
	}
	oversized := `{"code":"` + strings.Repeat("x", benchmarkCodeLimit) + `"}`
	if _, err := benchmarkCode(oversized); err == nil {
		t.Fatal("oversized result unexpectedly succeeded")
	}
}

func TestBenchmarkCombinationsPreserveCatalogOrder(t *testing.T) {
	models := []benchmarkModel{
		{
			Model: "model-a", DisplayName: "Model A", DefaultReasoningEffort: "medium",
			SupportedReasoningEfforts: []benchmarkEffortOption{{ReasoningEffort: "low"}, {ReasoningEffort: "high"}},
		},
		{Model: "model-b", DefaultReasoningEffort: "medium"},
		{Model: ""},
	}
	got := benchmarkCombinations(models)
	if len(got) != 3 {
		t.Fatalf("got %d combinations, want 3", len(got))
	}
	if got[0].effort != "low" || got[1].effort != "high" || got[2].effort != "medium" {
		t.Fatalf("effort order = %q, %q, %q", got[0].effort, got[1].effort, got[2].effort)
	}
	if got[2].model.DisplayName != "model-b" {
		t.Fatalf("fallback display name = %q", got[2].model.DisplayName)
	}
}

func TestBenchmarkPlanFiltersCompatibleModelEffortPairs(t *testing.T) {
	models := []benchmarkModel{
		{Model: "model-a", DisplayName: "Model A", SupportedReasoningEfforts: []benchmarkEffortOption{{ReasoningEffort: "low"}, {ReasoningEffort: "high"}}},
		{Model: "model-b", DisplayName: "Model B", SupportedReasoningEfforts: []benchmarkEffortOption{{ReasoningEffort: "low"}}},
	}
	plan := benchmarkPlan(models)
	if len(plan.Models) != 2 || len(plan.Efforts) != 2 || plan.CombinationCount(plan.AllScope()) != 3 {
		t.Fatalf("benchmark plan = %#v", plan)
	}
	scope := BenchmarkScope{Models: []string{"model-a"}, Efforts: []string{"high"}}
	combinations := benchmarkCombinations(models, scope)
	if plan.CombinationCount(scope) != 1 || len(combinations) != 1 || combinations[0].model.Model != "model-a" || combinations[0].effort != "high" {
		t.Fatalf("scoped combinations = %#v", combinations)
	}
}

func TestEstimateAPICostUsesCachedAndOutputRates(t *testing.T) {
	usage := BenchmarkUsage{
		InputTokens: 2_000, CachedInputTokens: 500, CacheWriteInputTokens: 100,
		OutputTokens: 300, ReasoningOutputTokens: 200, TotalTokens: 2_300,
	}
	cost, ok := estimateAPICost("gpt-5.6-sol-2026-08-01", usage)
	if !ok {
		t.Fatal("known model was not priced")
	}
	want := (1_400*5.00 + 500*0.50 + 100*6.25 + 300*30.00) / 1_000_000
	if cost != want {
		t.Fatalf("cost = %.8f, want %.8f", cost, want)
	}
	if _, ok := estimateAPICost("future-unpriced-model", usage); ok {
		t.Fatal("unknown model received a guessed price")
	}
	if _, ok := estimateAPICost("gpt-5.3-codex-spark", usage); ok {
		t.Fatal("unlisted Spark pricing was guessed from a different model")
	}
}

func TestStandardAPIPricesMatchPublishedRates(t *testing.T) {
	want := map[string]apiPrice{
		"gpt-6.3-astra": {input: 8.00, cached: 0.40, cacheWrite: 10.00, cacheWriteKnown: true, output: 40.00, longInput: 16.00, longCached: 0.80, longCacheWrite: 20.00, longOutput: 60.00, longKnown: true},
		"gpt-6.2-astra": {input: 8.00, cached: 0.40, cacheWrite: 10.00, cacheWriteKnown: true, output: 40.00, longInput: 16.00, longCached: 0.80, longCacheWrite: 20.00, longOutput: 60.00, longKnown: true},
		"gpt-6.2-sol":   {input: 2.00, cached: 0.10, cacheWrite: 2.50, cacheWriteKnown: true, output: 10.00, longInput: 4.00, longCached: 0.20, longCacheWrite: 5.00, longOutput: 15.00, longKnown: true},
		"gpt-5.2":       {input: 1.75, cached: 0.175, output: 14.00},
		"gpt-6.1-sol":   {input: 2.00, cached: 0.10, cacheWrite: 2.50, cacheWriteKnown: true, output: 10.00, longInput: 4.00, longCached: 0.20, longCacheWrite: 5.00, longOutput: 15.00, longKnown: true},
		"gpt-6.1-terra": {input: 1.00, cached: 0.05, cacheWrite: 1.25, cacheWriteKnown: true, output: 5.00, longInput: 2.00, longCached: 0.10, longCacheWrite: 2.50, longOutput: 7.50, longKnown: true},
		"gpt-6-sol":     {input: 2.00, cached: 0.20, cacheWrite: 2.50, cacheWriteKnown: true, output: 10.00, longInput: 4.00, longCached: 0.40, longCacheWrite: 5.00, longOutput: 15.00, longKnown: true},
		"gpt-6-luna":    {input: 0.10, cached: 0.01, cacheWrite: 0.125, cacheWriteKnown: true, output: 0.50, longInput: 0.20, longCached: 0.02, longCacheWrite: 0.25, longOutput: 0.75, longKnown: true},
		"gpt-6-astra":   {input: 10.00, cached: 1.00, cacheWrite: 12.50, cacheWriteKnown: true, output: 50.00, longInput: 20.00, longCached: 2.00, longCacheWrite: 25.00, longOutput: 75.00, longKnown: true},
		"gpt-5.6-sol":   {input: 5.00, cached: 0.50, cacheWrite: 6.25, cacheWriteKnown: true, output: 30.00, longInput: 10.00, longCached: 1.00, longCacheWrite: 12.50, longOutput: 45.00, longKnown: true},
		"gpt-5.6-terra": {input: 2.00, cached: 0.20, cacheWrite: 2.50, cacheWriteKnown: true, output: 12.00, longInput: 4.00, longCached: 0.40, longCacheWrite: 5.00, longOutput: 18.00, longKnown: true},
		"gpt-5.6-luna":  {input: 0.20, cached: 0.02, cacheWrite: 0.25, cacheWriteKnown: true, output: 1.20, longInput: 0.40, longCached: 0.04, longCacheWrite: 0.50, longOutput: 1.80, longKnown: true},
		"gpt-5.5":       {input: 5.00, cached: 0.50, output: 30.00, longInput: 10.00, longCached: 1.00, longOutput: 45.00, longKnown: true},
		"gpt-5.4":       {input: 2.50, cached: 0.25, output: 15.00, longInput: 5.00, longCached: 0.50, longOutput: 22.50, longKnown: true},
		"gpt-5.4-mini":  {input: 0.75, cached: 0.075, output: 4.50},
		"gpt-5.3-codex": {input: 1.75, cached: 0.175, output: 14.00},
	}

	if len(standardAPIPrices) != len(want) {
		t.Fatalf("maintained price count = %d, want %d", len(standardAPIPrices), len(want))
	}
	for model, wantPrice := range want {
		got, ok := standardAPIPrices[model]
		if !ok {
			t.Errorf("maintained prices are missing %s", model)
			continue
		}
		if got != wantPrice {
			t.Errorf("%s price = %#v, want %#v", model, got, wantPrice)
		}
	}
}

func TestModernModelPricingBoundaries(t *testing.T) {
	for _, tc := range []struct {
		model                        string
		input, cached, write, output float64
		flex                         bool
	}{
		{"gpt-6.3-astra", 8, 0.4, 10, 40, false},
		{"gpt-6.2-astra", 8, 0.4, 10, 40, false},
		{"gpt-6.2-sol", 2, 0.1, 2.5, 10, false},
		{"gpt-6-sol", 2, 0.2, 2.5, 10, true},
		{"gpt-6.1-sol", 2, 0.1, 2.5, 10, true},
		{"gpt-6.1-terra", 1, 0.05, 1.25, 5, true},
		{"gpt-6-luna", 0.1, 0.01, 0.125, 0.5, true},
		{"gpt-5.6-sol", 5, 0.5, 6.25, 30, true},
	} {
		for _, input := range []int64{272000, 272001} {
			usage := BenchmarkUsage{InputTokens: input, CachedInputTokens: 1000, CacheWriteInputTokens: 2000, OutputTokens: 100, ReasoningOutputTokens: 50, TotalTokens: input + 100}
			inFactor, outFactor := 1.0, 1.0
			if input > 272000 {
				inFactor, outFactor = 2, 1.5
			}
			want := ((float64(input-3000)*tc.input+1000*tc.cached+2000*tc.write)*inFactor + 100*tc.output*outFactor) / 1e6
			for _, model := range []string{tc.model, tc.model + "-2026-09-30"} {
				got, known, issue := EstimateStandardAPIEqCost(model, usage)
				if !known || issue != "" || math.Abs(got-want) > 1e-12 {
					t.Fatalf("%s input %d: %g, %v, %s; want %g", model, input, got, known, issue, want)
				}
				for tier, factor := range map[string]float64{"default": 1, "fast": 2, "priority": 2, "flex": 0.5} {
					r := &LiveUsageReader{}
					call := LiveModelCall{Model: model, RequestedServiceTier: tier}
					r.finalizeCallPricing(&call, usage)
					if tier == "flex" && !tc.flex {
						if call.APIEqKnown || call.APIEqIssue == "" {
							t.Fatalf("%s input %d: unsupported Flex price: %+v", model, input, call)
						}
						continue
					}
					if !call.APIEqKnown || math.Abs(call.APIEqUSD+call.APIEqTierPremiumUSD-factor*want) > 1e-12 {
						t.Fatalf("%s %s input %d: incorrect tier cost: %+v", model, tier, input, call)
					}
				}
			}
		}
	}
	for _, model := range []string{"gpt-6.3-sol", "gpt-6.3-astra-preview", "gpt-6.2-terra", "gpt-6.2-luna", "gpt-6.2-astra-preview", "gpt-6.2-sol-preview", "gpt-6.2-sol-2026-99-99"} {
		if _, known := priceForModel(model); known {
			t.Fatalf("unpublished model %s was priced", model)
		}
	}
	for _, model := range []string{"gpt-6-terra", "gpt-6.1-terra-preview", "gpt-6.1-terra-2026-99-99", "gpt-6-sol-preview", "gpt-6-luna-preview", "gpt-6.1-sol-preview", "gpt-6.1-astra", "gpt-6.1-luna"} {
		if _, known := priceForModel(model); known {
			t.Fatalf("unpublished model %s was priced", model)
		}
	}
}

func TestEstimateAPICostUsesGPT6AstraShortAndLongContextRates(t *testing.T) {
	shortUsage := BenchmarkUsage{
		InputTokens: 2_000, CachedInputTokens: 500, CacheWriteInputTokens: 100,
		OutputTokens: 300, TotalTokens: 2_300,
	}
	shortCost, known, issue := EstimateStandardAPIEqCost("gpt-6-astra", shortUsage)
	wantShort := (1_400*10.00 + 500*1.00 + 100*12.50 + 300*50.00) / 1_000_000.0
	if !known || issue != "" || math.Abs(shortCost-wantShort) > 1e-12 {
		t.Fatalf("Astra short-context cost = %f, %v, %q; want %f", shortCost, known, issue, wantShort)
	}

	longUsage := BenchmarkUsage{
		InputTokens: 300_000, CachedInputTokens: 100_000, CacheWriteInputTokens: 20_000,
		OutputTokens: 10_000, TotalTokens: 310_000,
	}
	longCost, known, issue := EstimateStandardAPIEqCost("gpt-6-astra", longUsage)
	wantLong := (180_000*20.00 + 100_000*2.00 + 20_000*25.00 + 10_000*75.00) / 1_000_000.0
	if !known || issue != "" || math.Abs(longCost-wantLong) > 1e-12 {
		t.Fatalf("Astra long-context cost = %f, %v, %q; want %f", longCost, known, issue, wantLong)
	}
}

func TestEstimateAPICostUsesPublishedLongContextRates(t *testing.T) {
	usage := BenchmarkUsage{
		InputTokens: 300_000, CachedInputTokens: 100_000, CacheWriteInputTokens: 20_000,
		OutputTokens: 10_000, TotalTokens: 310_000,
	}
	cost, known, issue := EstimateStandardAPIEqCost("gpt-5.6-terra", usage)
	want := (180_000*4.00 + 100_000*0.40 + 20_000*5.00 + 10_000*18.00) / 1_000_000.0
	if !known || issue != "" || math.Abs(cost-want) > 1e-12 {
		t.Fatalf("long-context cost = %f, %v, %q; want %f", cost, known, issue, want)
	}
	olderUsage := usage
	olderUsage.CacheWriteInputTokens = 0
	for model, want := range map[string]float64{
		"gpt-5.4": (200_000*5.00 + 100_000*0.50 + 10_000*22.50) / 1_000_000.0,
		"gpt-5.5": (200_000*10.00 + 100_000*1.00 + 10_000*45.00) / 1_000_000.0,
	} {
		cost, known, issue := EstimateStandardAPIEqCost(model, olderUsage)
		if !known || issue != "" || math.Abs(cost-want) > 1e-12 {
			t.Errorf("%s long-context cost = %f, %v, %q; want %f", model, cost, known, issue, want)
		}
	}
}

func TestBenchmarkPricesLongContextThresholdPerRawResponse(t *testing.T) {
	response := BenchmarkUsage{InputTokens: 200_000, OutputTokens: 1_000, TotalTokens: 201_000}
	telemetry := newBenchmarkTelemetry()
	telemetry.recordRawResponse("response-1", &response)
	telemetry.recordRawResponse("response-2", &response)
	total := BenchmarkUsage{InputTokens: 400_000, OutputTokens: 2_000, TotalTokens: 402_000}
	telemetry.recordCumulative(total)
	result := BenchmarkResult{ActualModel: "gpt-5.6-terra"}
	applyBenchmarkMeasurements(&result, telemetry)
	want := 2 * (200_000*2.00 + 1_000*12.00) / 1_000_000.0
	if !result.CostKnown || math.Abs(result.CostUSD-want) > 1e-12 {
		t.Fatalf("per-response cost = %#v; want %f", result, want)
	}

	cumulativeOnly := newBenchmarkTelemetry()
	cumulativeOnly.recordCumulative(total)
	result = BenchmarkResult{ActualModel: "gpt-5.6-terra"}
	applyBenchmarkMeasurements(&result, cumulativeOnly)
	if result.CostKnown || !strings.Contains(result.CostIssue, "per-response") {
		t.Fatalf("ambiguous cumulative long-context cost = %#v", result)
	}
}

func TestEstimateAPICostRequiresPublishedCacheWriteRate(t *testing.T) {
	usage := BenchmarkUsage{InputTokens: 1_000, CacheWriteInputTokens: 100, OutputTokens: 50, TotalTokens: 1_050}
	if _, ok := estimateAPICost("gpt-5.5", usage); ok {
		t.Fatal("model with no published cache-write rate received a guessed price")
	}
	usage.CacheWriteInputTokens = 0
	cost, ok := estimateAPICost("gpt-5.5", usage)
	if !ok {
		t.Fatal("published GPT-5.5 rates were not used")
	}
	want := (1_000*5.00 + 50*30.00) / 1_000_000
	if cost != want {
		t.Fatalf("cost = %.8f, want %.8f", cost, want)
	}
}

func TestFormatIntervalsAndReferenceMerge(t *testing.T) {
	input := []interval{{5, 7}, {1, 3}, {2, 4}, {10, 10}, {8, 9}}
	got := mergeIntervals(input)
	if formatted := formatIntervals(got); formatted != "[[1,10]]" {
		t.Fatalf("merge result = %s", formatted)
	}
	if input[0] != (interval{5, 7}) {
		t.Fatal("reference merge mutated input")
	}
}

func TestBenchmarkExactResponsesOverrideSyntheticSnapshotsAndRetainModels(t *testing.T) {
	telemetry := newBenchmarkTelemetry()
	first := BenchmarkUsage{InputTokens: 100, OutputTokens: 10, TotalTokens: 110}
	second := BenchmarkUsage{InputTokens: 200, OutputTokens: 20, TotalTokens: 220}
	telemetry.recordRawResponseForModel("one", &first, "gpt-6-astra")
	telemetry.recordCumulative(BenchmarkUsage{TotalTokens: 128000}) // Context bookkeeping, not billable usage.
	telemetry.recordRawResponseForModel("two", &second, "gpt-5.2")
	telemetry.recordRawResponseForModel("two", &second, "gpt-5.2") // Identical transport replay.
	result := BenchmarkResult{ActualModel: "gpt-5.2"}
	applyBenchmarkMeasurements(&result, telemetry)
	a, _, _ := EstimateStandardAPIEqCost("gpt-6-astra", first)
	b, _, _ := EstimateStandardAPIEqCost("gpt-5.2", second)
	if !result.CostKnown || !result.UsageKnown || result.Usage.TotalTokens != 330 || len(result.ResponseUsage) != 2 || math.Abs(result.CostUSD-a-b) > 1e-12 {
		t.Fatal("exact usage depended on synthetic snapshots/final model", result)
	}
	applyBenchmarkMeasurements(&result, telemetry)
	if math.Abs(result.CostUSD-a-b) > 1e-12 {
		t.Fatal("repeated measurement added cost twice", result)
	}
	telemetry.recordRawResponse("two", &first)
	applyBenchmarkMeasurements(&result, telemetry)
	if result.UsageKnown || result.CostKnown || !strings.Contains(result.UsageIssue, "conflicting duplicate") {
		t.Fatal("conflicting response ID was accepted", result)
	}
}

func TestBenchmarkRawMissingUsageRetainsAttribution(t *testing.T) {
	telemetry := newBenchmarkTelemetry()
	usage := BenchmarkUsage{InputTokens: 100, OutputTokens: 10, TotalTokens: 110}
	telemetry.recordRawResponseForModel("missing", nil, "gpt-reserve")
	telemetry.recordRawResponseForModel("missing", nil, "gpt-reserve")
	telemetry.recordRawResponseForModel("later", &usage, "gpt-6-astra")
	result := BenchmarkResult{ActualModel: "gpt-6-astra"}
	applyBenchmarkMeasurements(&result, telemetry)
	if result.UsageKnown || result.CostKnown || len(result.ResponseUsage) != 2 || result.UsageSource != BenchmarkUsageRawResponses {
		t.Fatal("missing raw usage was priced or lost", result)
	}
	response := result.ResponseUsage[0]
	if response.ResponseID != "missing" || response.Model != "gpt-reserve" || !response.UsageMissing || response.UsageIssue != "raw response omitted usage" {
		t.Fatal("missing usage attribution lost", response)
	}
}

func TestBenchmarkRawReplayRejectsModelConflicts(t *testing.T) {
	for _, missing := range []bool{false, true} {
		telemetry := newBenchmarkTelemetry()
		usage := &BenchmarkUsage{InputTokens: 100, OutputTokens: 10, TotalTokens: 110}
		if missing {
			usage = nil
		}
		telemetry.recordRawResponseForModel("same-response", usage, "gpt-6-astra")
		telemetry.recordRawResponseForModel("same-response", usage, "gpt-6-astra")
		if len(telemetry.rawResponses) != 1 || telemetry.issue != "" {
			t.Fatal("identical replay was not idempotent", telemetry)
		}
		telemetry.recordRawResponseForModel("same-response", usage, "gpt-5.2")
		result := BenchmarkResult{ActualModel: "gpt-5.2"}
		applyBenchmarkMeasurements(&result, telemetry)
		if result.UsageKnown || result.CostKnown || (!strings.Contains(result.UsageIssue, "gpt-6-astra") || !strings.Contains(result.UsageIssue, "gpt-5.2") || !strings.Contains(result.UsageIssue, "conflicting duplicate")) || len(result.ResponseUsage) != 1 || result.ResponseUsage[0].UsageIssue != result.UsageIssue {
			t.Fatal("conflicting model replay was silently retained", missing, result)
		}
	}
}
