//go:build unix

package codex

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/gorilla/websocket"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

type quotaDaemonFixture struct {
	savedReads        []map[string]any
	savedReadDelay    time.Duration
	accountReads      int
	starts            []map[string]any
	turnStarts        []map[string]any
	startDelay        time.Duration
	turnStartError    map[string]any
	trustWrites       []map[string]any
	trustAfterWrite   map[string]any
	savedPages        map[[2]string]map[string]any // keyed by sort order and cursor
	approvalPolicies  map[string]any
	reviewers         map[string]string
	ignorePermissions bool
	denialWrites      []map[string]any
	resumeReadHook    func()
	beforeReadReply   []json.RawMessage // one-shot server events before the next thread/read response

	readReceipts     map[string]map[string]any
	readUpdates      []map[string]any
	readConflict     bool
	historyReadHook  func()
	initializeParams map[string]any
	mu               sync.Mutex
	sessions         map[string]QuotaSession
	writes           []map[string]any
	fail             string
	queued           bool
	notify           bool
	started          chan struct{}
	release          chan struct{}
	commandStatus    string
	commandFlags     []string
	catalogues       map[string]map[string]any
	providerModels   map[string]map[string]any
	modelReads       []map[string]any
	modelReadHook    func()
	attachments      map[string]string
	historyReads     []map[string]any
	itemReads        []map[string]any
	itemReadHook     func()
	itemNoReply      bool
	names            map[string]string
	nameWrites       []map[string]any
	cwds             map[string]string
	ignoreCwd        bool
	environments     []any
	permissions      map[string]string
	resumeReads      []map[string]any
	hookReads        []map[string]any
	threadHooks      map[string]any
	hookError        map[string]any
	goals            map[string]*SessionGoal
	goalReads        int
	goalWrites       []map[string]any
	goalMethods      []string
	ignoreGoal       bool
	goalReadError    map[string]any
	goalReadHook     func()
	goalNoReply      map[string]bool
	threadReads      int
	terminalReads    []map[string]any
}

func TestQuotaEffortDefaultFallback(t *testing.T) {
	for _, tc := range []struct {
		payload, effort string
		want            bool
	}{
		{`{"defaultReasoningEffort":"medium","supportedReasoningEfforts":[]}`, "medium", true},
		{`{"defaultReasoningEffort":"medium"}`, "medium", true},
		{`{"defaultReasoningEffort":"medium"}`, "high", false},
		{`{}`, "medium", false},
		{`{"defaultReasoningEffort":"medium","supportedReasoningEfforts":[{"reasoningEffort":"high"}]}`, "medium", false},
		{`{"defaultReasoningEffort":"medium","supportedReasoningEfforts":[{"reasoningEffort":"high"}]}`, "high", true},
	} {
		var model benchmarkModel
		if err := json.Unmarshal([]byte(tc.payload), &model); err != nil {
			t.Fatal(err)
		}
		if got := quotaEffortSupported(model, tc.effort); got != tc.want {
			t.Fatalf("payload %s effort %s: got %v want %v", tc.payload, tc.effort, got, tc.want)
		}
	}
}

func newQuotaDaemon(t *testing.T) (*daemonStatusProvider, *quotaDaemonFixture) {
	return newQuotaDaemonTransport(t, false)
}

func newQuotaDaemonTransport(t *testing.T, compressed bool) (*daemonStatusProvider, *quotaDaemonFixture) {
	t.Helper()
	fixture := &quotaDaemonFixture{sessions: map[string]QuotaSession{"one": {ID: "one", Model: "large", Effort: "high"}, "two": {ID: "two", Model: "large", Effort: "high"}}}
	dir, err := os.MkdirTemp("", "cxq-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Remove(dir) })
	socket := filepath.Join(dir, "q.sock")
	listener, err := net.Listen("unix", socket)
	if err != nil {
		if errors.Is(err, os.ErrPermission) {
			t.Skip("sandbox does not permit Unix-domain socket listeners")
		}
		t.Fatal(err)
	}
	upgrader := websocket.Upgrader{}
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		headers := http.Header{}
		if compressed {
			headers.Set(daemonCompressionHeader, daemonCompressionProtocol)
		}
		conn, err := upgrader.Upgrade(w, r, headers)
		if err != nil {
			return
		}
		wire, err := newDaemonWire(conn, headers)
		if err != nil {
			conn.Close()
			return
		}
		defer wire.close()
		for {
			var req struct {
				ID     *int64
				Method string
				Params map[string]any
			}
			if wire.readJSON(&req) != nil {
				return
			}
			if req.ID == nil {
				continue
			}
			fixture.mu.Lock()
			result := map[string]any{}
			failure := false
			noReply := false
			delay := time.Duration(0)
			var failureDetail map[string]any
			var settingsNotification map[string]any
			var events []json.RawMessage
			id, _ := req.Params["threadId"].(string)
			switch req.Method {
			case "initialize":
				fixture.initializeParams = req.Params
				result["userAgent"] = "test"
				if value, ok := fixture.catalogues["initialize"]; ok {
					result = value
				}
			case "model/list":
				fixture.modelReads = append(fixture.modelReads, req.Params)
				result["data"] = []any{map[string]any{"model": "small", "supportedReasoningEfforts": []any{map[string]any{"reasoningEffort": "medium"}}, "serviceTiers": []any{map[string]any{"id": "flex", "name": "Fast"}, map[string]any{"id": "priority", "name": "Slow"}}}}
				if fixture.providerModels != nil {
					provider, _ := req.Params["modelProvider"].(string)
					if cursor, _ := req.Params["cursor"].(string); cursor != "" {
						provider += "/" + cursor
					}
					result = fixture.providerModels[provider]
					failure = result == nil
				}
				if fixture.modelReadHook != nil {
					fixture.modelReadHook()
				}
			case "thread/loaded/list":
				ids := []string{}
				for id := range fixture.sessions {
					ids = append(ids, id)
				}
				result["data"] = ids
			case "config/batchWrite":
				fixture.trustWrites = append(fixture.trustWrites, req.Params)
				result = fixture.catalogues[req.Method]
				failure = result == nil
				if !failure && fixture.trustAfterWrite != nil {
					fixture.catalogues["config/read"] = fixture.trustAfterWrite
				}
			case "thread/start", "turn/start":
				if req.Method == "thread/start" {
					fixture.starts = append(fixture.starts, req.Params)
					delay = fixture.startDelay
				} else {
					fixture.turnStarts = append(fixture.turnStarts, req.Params)
					failureDetail = fixture.turnStartError
				}
				result = fixture.catalogues[req.Method]
				failure = result == nil || failureDetail != nil
			case "thread/resume":
				if fixture.resumeReadHook != nil {
					fixture.resumeReadHook()
				}
				fixture.resumeReads = append(fixture.resumeReads, req.Params)
				s, ok := fixture.sessions[id]
				failure = !ok || fixture.fail == id
				cwd := fixture.cwds[id]
				if cwd == "" {
					cwd = "/work"
				}
				result = map[string]any{"cwd": cwd, "model": s.Model, "modelProvider": s.ModelProvider, "reasoningEffort": s.Effort, "serviceTier": s.Tier, "thread": map[string]any{"id": id}, "activePermissionProfile": map[string]any{"id": fixture.permissions[id]}}
				if fixture.reviewers != nil {
					result["approvalsReviewer"] = fixture.reviewers[id]
					result["approvalPolicy"] = fixture.approvalPolicies[id]
				}
			case "thread/read":
				fixture.threadReads++
				events, fixture.beforeReadReply = fixture.beforeReadReply, nil
				result["readState"] = fixture.readReceipts[id]
				status := fixture.commandStatus
				if status == "" {
					status = "idle"
				}
				result["thread"] = map[string]any{"id": id, "cwd": "/work", "status": map[string]any{"type": status, "activeFlags": fixture.commandFlags}, "name": fixture.names[id], "environments": fixture.environments, "attachedToThreadId": fixture.attachments[id]}
			case "thread/readState/update":
				fixture.readUpdates = append(fixture.readUpdates, req.Params)
				receipt := fixture.readReceipts[id]
				if fixture.readConflict || receipt == nil || req.Params["operation"] != "read" || req.Params["expectedRevision"] != receipt["revision"] {
					failure = true
					failureDetail = map[string]any{"code": -32600, "message": "read state changed", "data": map[string]any{"reason": "readStateConflict"}}
				} else {
					receipt = map[string]any{"revision": receipt["revision"].(string) + "-read", "firstUnread": nil}
					fixture.readReceipts[id] = receipt
					result["readState"] = receipt
				}
			case "thread/goal/get":
				fixture.goalReads++
				noReply = fixture.goalNoReply[id]
				if fixture.goals == nil {
					failure = true
					failureDetail = map[string]any{"code": -32601, "message": "method unavailable"}
				} else if fixture.goalReadError != nil {
					failure, failureDetail = true, fixture.goalReadError
				} else {
					result["goal"] = fixture.goals[id].Clone()
				}
				if fixture.goalReadHook != nil {
					fixture.goalReadHook()
				}
			case "thread/goal/set", "thread/goal/clear":
				fixture.goalWrites = append(fixture.goalWrites, req.Params)
				fixture.goalMethods = append(fixture.goalMethods, req.Method)
				if fixture.goals == nil {
					failure = true
					break
				}
				goal := fixture.goals[id].Clone()
				if req.Method == "thread/goal/clear" {
					result["cleared"] = goal != nil
					if !fixture.ignoreGoal {
						delete(fixture.goals, id)
					}
					break
				}
				if goal == nil {
					goal = &SessionGoal{ThreadID: id, Status: "active", CreatedAt: 100}
				}
				if !fixture.ignoreGoal {
					if text, ok := req.Params["objective"].(string); ok {
						goal.Objective = text
					}
					if status, ok := req.Params["status"].(string); ok {
						goal.Status = status
					}
					if budget, exists := req.Params["tokenBudget"]; exists {
						goal.TokenBudget = nil
						if budget != nil {
							n := int64(budget.(float64))
							goal.TokenBudget = &n
						}
					}
					fixture.goals[id] = goal
				}
				result["goal"] = fixture.goals[id].Clone()
			case "thread/name/set":
				fixture.nameWrites = append(fixture.nameWrites, req.Params)
				failure = fixture.fail == "rename"
				if !failure {
					if fixture.names == nil {
						fixture.names = map[string]string{}
					}
					fixture.names[id], _ = req.Params["name"].(string)
				}
			case "thread/queue/list":
				result = map[string]any{"data": []any{}}
				if fixture.queued {
					result["data"] = []any{map[string]any{"id": "queued"}}
				}
			case "thread/approveGuardianDeniedAction":
				fixture.denialWrites = append(fixture.denialWrites, req.Params)
				failure = fixture.fail == "approve"
			case "thread/settings/update":
				fixture.writes = append(fixture.writes, req.Params)
				failure = fixture.fail == "cwd"
				if cwd, ok := req.Params["cwd"].(string); ok && !failure && !fixture.queued && !fixture.ignoreCwd {
					if fixture.cwds == nil {
						fixture.cwds = map[string]string{}
					}
					fixture.cwds[id] = cwd
				}
				desired := fixture.sessions[id]
				if v, ok := req.Params["model"].(string); ok {
					desired.Model = v
				}
				if v, ok := req.Params["effort"].(string); ok {
					desired.Effort = v
				}
				if v, ok := req.Params["serviceTier"]; ok {
					desired.Tier = nil
					if value, ok := v.(string); ok {
						desired.Tier = &value
					}
				}
				if !fixture.queued {
					if !fixture.ignorePermissions {
						if v, ok := req.Params["approvalPolicy"]; ok {
							if fixture.approvalPolicies == nil {
								fixture.approvalPolicies = map[string]any{}
							}
							fixture.approvalPolicies[id] = v
						}
						if v, ok := req.Params["approvalsReviewer"].(string); ok {
							if fixture.reviewers == nil {
								fixture.reviewers = map[string]string{}
							}
							fixture.reviewers[id] = v
						}
					}
					if permission, ok := req.Params["permissions"].(string); ok {
						if fixture.permissions == nil {
							fixture.permissions = make(map[string]string)
						}
						fixture.permissions[id] = permission
					}
					fixture.sessions[id] = desired
				}
				if fixture.notify {
					settingsNotification = map[string]any{
						"method": "thread/settings/updated",
						"params": map[string]any{"threadId": id, "threadSettings": map[string]any{
							"model": desired.Model, "modelProvider": desired.ModelProvider, "effort": desired.Effort, "serviceTier": desired.Tier,
						}},
					}
				}
				if fixture.started != nil {
					close(fixture.started)
					fixture.started = nil
					release := fixture.release
					fixture.mu.Unlock()
					<-release
					fixture.mu.Lock()
				}
			case "hooks/list":
				fixture.hookReads = append(fixture.hookReads, req.Params)
				result = fixture.catalogues["hooks/list"]
				if id != "" {
					if fixture.threadHooks != nil {
						result = fixture.threadHooks
					}
					failureDetail = fixture.hookError
					failure = failureDetail != nil
				}
			case "thread/list":
				fixture.savedReads = append(fixture.savedReads, req.Params)
				delay = fixture.savedReadDelay
				result = fixture.catalogues[req.Method]
				if fixture.savedPages != nil {
					order, _ := req.Params["sortKey"].(string)
					cursor, _ := req.Params["cursor"].(string)
					result = fixture.savedPages[[2]string{order, cursor}]
				}
				failure = result == nil
			default:
				if req.Method == "account/read" {
					fixture.accountReads++
				}
				if req.Method == "thread/backgroundTerminals/list" {
					fixture.terminalReads = append(fixture.terminalReads, req.Params)
				}
				if req.Method == "thread/items/read" {
					fixture.itemReads = append(fixture.itemReads, req.Params)
					if fixture.itemReadHook != nil {
						fixture.itemReadHook()
					}
					noReply = fixture.itemNoReply
				}
				if req.Method == "thread/turns/list" {
					fixture.historyReads = append(fixture.historyReads, req.Params)
					if fixture.historyReadHook != nil {
						fixture.historyReadHook()
					}
				}
				if value, ok := fixture.catalogues[req.Method]; ok {
					result = value
				} else {
					failure = true
				}
			}
			fixture.mu.Unlock()
			if delay > 0 {
				time.Sleep(delay)
			}
			if noReply {
				continue // Keep serving other RPCs while this goal read stalls.
			}
			for _, event := range events {
				if wire.writeJSON(event) != nil {
					return
				}
			}
			response := map[string]any{"id": *req.ID, "result": result}
			if failure {
				delete(response, "result")
				response["error"] = map[string]any{"code": -1, "message": "test failure"}
				if failureDetail != nil {
					response["error"] = failureDetail
				}
			}
			if wire.writeJSON(response) != nil {
				return
			}
			if settingsNotification != nil && wire.writeJSON(settingsNotification) != nil {
				return
			}
		}
	})}
	go server.Serve(listener)
	p := &daemonStatusProvider{socketPath: socket}
	t.Cleanup(func() { p.disconnect(nil); server.Close() })
	return p, fixture
}
func TestQuotaSettingsPersistAfterCloseAndFreshController(t *testing.T) {
	p, f := newQuotaDaemon(t)
	ctx := context.Background()
	sessions, err := p.QuotaSessions(ctx)
	if err != nil {
		t.Fatal(err)
	}
	step := QuotaStep{Model: "small", Effort: "medium", ServiceTier: "slow"}
	n, err := p.ApplyQuotaProfile(ctx, sessions, step)
	if err != nil || n != 2 {
		t.Fatalf("apply %d %v", n, err)
	}
	p.CloseQuotaProfiles()
	fresh := &daemonStatusProvider{socketPath: p.socketPath}
	t.Cleanup(func() { fresh.disconnect(nil) })
	resolved, err := fresh.ResolveQuotaStep(ctx, step)
	if err != nil || resolved.ServiceTier != "priority" {
		t.Fatalf("resolve %#v %v", resolved, err)
	}
	current, err := fresh.QuotaSessions(ctx)
	if err != nil || len(current) != 2 {
		t.Fatalf("read %#v %v", current, err)
	}
	for _, session := range current {
		if !session.MatchesQuotaStep(resolved) {
			t.Fatalf("profile did not persist: %#v", session)
		}
	}
	if _, err := p.ApplyQuotaProfile(ctx, sessions, step); err == nil {
		t.Fatal("write after close accepted")
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.writes) != 2 {
		t.Fatal("close issued settings writes")
	}
}
func TestQuotaSettingsRejectUnsupportedAndChangedTargets(t *testing.T) {
	p, f := newQuotaDaemon(t)
	ctx := context.Background()
	sessions, err := p.QuotaSessions(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, step := range []QuotaStep{{Model: "missing", Effort: "medium"}, {Model: "small", Effort: "ultra"}, {Model: "small", Effort: "medium", ServiceTier: "unknown"}} {
		if _, err := p.ApplyQuotaProfile(ctx, sessions, step); err == nil {
			t.Fatalf("accepted %#v", step)
		}
	}
	f.mu.Lock()
	s := f.sessions["one"]
	s.Effort = "low"
	f.sessions["one"] = s
	delete(f.sessions, "two")
	f.mu.Unlock()
	n, err := p.ApplyQuotaProfile(ctx, sessions, QuotaStep{Model: "small", Effort: "medium"})
	if n != 0 || err == nil {
		t.Fatalf("drift %d %v", n, err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.writes) != 0 {
		t.Fatal("wrote unapproved settings")
	}
}
func TestQuotaSettingsPreservesUnownedSpeedAndStandardClearsTier(t *testing.T) {
	p, f := newQuotaDaemon(t)
	ctx := context.Background()
	sessions, _ := p.QuotaSessions(ctx)
	if _, err := p.ApplyQuotaProfile(ctx, sessions, QuotaStep{Model: "small", Effort: "medium"}); err != nil {
		t.Fatal(err)
	}
	tier := "flex"
	f.mu.Lock()
	s := f.sessions["one"]
	s.Tier = &tier
	f.sessions["one"] = s
	f.mu.Unlock()
	if _, err := p.ApplyQuotaProfile(ctx, []QuotaSession{s}, QuotaStep{Model: "small", Effort: "medium"}); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	s = f.sessions["one"]
	f.mu.Unlock()
	if s.Tier == nil || *s.Tier != "flex" {
		t.Fatal("unowned speed overwritten")
	}
	sessions, _ = p.QuotaSessions(ctx)
	if _, err := p.ApplyQuotaProfile(ctx, sessions, QuotaStep{Model: "small", Effort: "medium", ServiceTier: "default"}); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.sessions["one"].Tier != nil {
		t.Fatal("standard must clear tier")
	}
}
func TestQuotaSettingsTreatsExplicitAndImplicitDefaultTierAsEquivalent(t *testing.T) {
	p, f := newQuotaDaemon(t)
	explicitDefault := "default"
	f.mu.Lock()
	s := f.sessions["one"]
	s.Tier = &explicitDefault
	f.sessions["one"] = s
	f.mu.Unlock()

	sessions, err := p.QuotaSessions(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !sessions[0].MatchesQuotaStep(QuotaStep{Model: sessions[0].Model, Effort: sessions[0].Effort, ServiceTier: "default"}) {
		t.Fatal("explicit default tier was offered as a redundant profile change")
	}
	if !sameQuotaSettings(sessions[0], QuotaSession{Model: sessions[0].Model, Effort: sessions[0].Effort}) {
		t.Fatal("explicit and implicit default tiers compare unequal")
	}
}
func TestQuotaSettingsNoopCloseDoesNotConnect(t *testing.T) {
	p := &daemonStatusProvider{socketPath: "/missing/no-socket"}
	p.CloseQuotaProfiles()
	if !p.settingsClosed {
		t.Fatal("controller not closed")
	}
}
func TestQuotaSettingsCloseDrainsInflightWrite(t *testing.T) {
	p, f := newQuotaDaemon(t)
	ctx := context.Background()
	sessions, _ := p.QuotaSessions(ctx)
	started, release := make(chan struct{}), make(chan struct{})
	f.mu.Lock()
	f.started = started
	f.release = release
	f.mu.Unlock()
	applied := make(chan error, 1)
	closed := make(chan error, 1)
	go func() {
		_, err := p.ApplyQuotaProfile(ctx, sessions[:1], QuotaStep{Model: "small", Effort: "medium"})
		applied <- err
	}()
	<-started
	go func() { p.CloseQuotaProfiles(); closed <- nil }()
	select {
	case <-closed:
		t.Fatal("close raced the write")
	case <-time.After(25 * time.Millisecond):
	}
	close(release)
	if err := <-applied; err != nil {
		t.Fatal(err)
	}
	if err := <-closed; err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.sessions["one"].Model != "small" {
		t.Fatal("close reverted approved profile")
	}
}
func TestQuotaSettingsQueuedAcknowledgementIsNotSuccess(t *testing.T) {
	p, f := newQuotaDaemon(t)
	sessions, _ := p.QuotaSessions(context.Background())
	f.mu.Lock()
	f.queued = true
	f.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	n, err := p.ApplyQuotaProfile(ctx, sessions[:1], QuotaStep{Model: "small", Effort: "medium"})
	if n != 0 || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("unverified write %d %v", n, err)
	}
	p.CloseQuotaProfiles()
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.writes) != 1 {
		t.Fatalf("unexpected rollback: %#v", f.writes)
	}
}

func TestQuotaSettingsOldNotificationCannotVerifyNewWrite(t *testing.T) {
	p, f := newQuotaDaemon(t)
	sessions, err := p.QuotaSessions(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	p.handleNotification("thread/settings/updated", json.RawMessage(`{"threadId":"one","threadSettings":{"model":"small","effort":"medium","serviceTier":null}}`))
	// Live readback has drifted from the previously observed target.
	f.mu.Lock()
	f.queued = true
	f.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	n, err := p.ApplyQuotaProfile(ctx, sessions[:1], QuotaStep{Model: "small", Effort: "medium"})
	if n != 0 || !errors.Is(err, ErrQuotaProfileUnverified) || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("stale observation verified write: %d %v", n, err)
	}
}

func TestQuotaSettingsLostAcknowledgementIsUncertain(t *testing.T) {
	p, f := newQuotaDaemon(t)
	sessions, err := p.QuotaSessions(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	started, release := make(chan struct{}), make(chan struct{})
	f.mu.Lock()
	f.started = started
	f.release = release
	f.mu.Unlock()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, err := p.ApplyQuotaProfile(ctx, sessions[:1], QuotaStep{Model: "small", Effort: "medium"})
		done <- err
	}()
	<-started
	cancel()
	err = <-done
	close(release)
	if !errors.Is(err, ErrQuotaProfileUncertain) || errors.Is(err, ErrQuotaProfileUnverified) {
		t.Fatalf("lost acknowledgement misclassified: %v", err)
	}
}

func TestQuotaSettingsUpdatedNotificationVerifiesQueuedWrite(t *testing.T) {
	p, f := newQuotaDaemon(t)
	sessions, _ := p.QuotaSessions(context.Background())
	f.mu.Lock()
	f.queued = true // thread/resume deliberately remains stale
	f.notify = true
	f.mu.Unlock()
	n, err := p.ApplyQuotaProfile(context.Background(), sessions[:1], QuotaStep{Model: "small", Effort: "medium"})
	if err != nil || n != 1 {
		t.Fatalf("authoritative notification was not accepted: %d %v", n, err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.sessions["one"].Model != "large" {
		t.Fatal("fixture no longer proves resume readback stayed stale")
	}
}
