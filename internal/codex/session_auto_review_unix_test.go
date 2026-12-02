//go:build unix

package codex

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

func reviewNotification(id, status string, at int64) json.RawMessage {
	method := map[string]any{"threadId": "one", "turnId": "turn", "reviewId": id, "startedAtMs": at, "review": map[string]any{"status": status, "riskLevel": "high", "userAuthorization": "low", "rationale": "Writes outside the project."}, "action": map[string]any{"type": "command", "source": "unifiedExec", "command": "touch /outside/result", "cwd": "/work"}}
	if status != "inProgress" {
		method["completedAtMs"] = at + 1
		method["decisionSource"] = "agent"
	}
	data, _ := json.Marshal(method)
	return data
}

func TestNativeAutoReviewLifecycle(t *testing.T) {
	p := &daemonStatusProvider{}
	p.autoReviewNotificationLocked("item/autoApprovalReview/started", reviewNotification("first", "inProgress", 1))
	if !p.autoReviews["one"].latest.view.Active() {
		t.Fatal("review not active")
	}
	p.autoReviewNotificationLocked("item/autoApprovalReview/completed", reviewNotification("first", "denied", 1))
	p.autoReviewNotificationLocked("item/autoApprovalReview/started", reviewNotification("first", "inProgress", 1))
	if p.autoReviews["one"].latest.view.Status != "denied" || len(p.autoReviews["one"].denials) != 1 {
		t.Fatal("late start revived completed review")
	}
	p.autoReviewNotificationLocked("item/autoApprovalReview/started", reviewNotification("new", "inProgress", 100))
	p.autoReviewNotificationLocked("item/autoApprovalReview/completed", reviewNotification("old", "denied", 2))
	if p.autoReviews["one"].latest.view.ID != "new" {
		t.Fatal("old completion replaced new active review")
	}
	for i := 3; i < 18; i++ {
		p.autoReviewNotificationLocked("item/autoApprovalReview/completed", reviewNotification(fmt.Sprint(i), "denied", int64(i)))
	}
	if len(p.autoReviews["one"].denials) != autoReviewLimit {
		t.Fatal("unbounded denial inventory")
	}
	p.autoReviewNotificationLocked("thread/closed", json.RawMessage(`{"threadId":"one"}`))
	if len(p.autoReviews) != 0 {
		t.Fatal("closed session retained reviews")
	}
}

func TestCommandAssessmentFollowsItemNotRepeatedCommandText(t *testing.T) {
	p := &daemonStatusProvider{}
	notify := func(status string) {
		var n map[string]any
		_ = json.Unmarshal(reviewNotification("r", status, 1), &n)
		n["targetItemId"] = "first"
		data, _ := json.Marshal(n)
		method := "item/autoApprovalReview/completed"
		if status == "inProgress" {
			method = "item/autoApprovalReview/started"
		}
		p.autoReviewNotificationLocked(method, data)
	}
	notify("inProgress")
	c := SessionContext{ThreadID: "one", TurnID: "turn", Kind: SessionContextActivity, Activity: SessionActivity{commandKey: "turn/first", Command: "touch /outside/result", CommandStatus: "completed"}}
	notify("denied")
	c.AutoReview = p.autoReviews["one"].display()
	r := c.ReviewAssessment()
	if r == nil || !r.Attached || r.Subject != c.Activity.Command || r.Decision != "BLOCKED BY AUTO-REVIEW" {
		t.Fatal(r)
	}
	c.Activity.commandKey = "turn/second"
	if c.ReviewAssessment() != nil {
		t.Fatal("same command text endorsed a different item")
	}
	c.Activity.commandKey = "turn/first"
	c.ThreadID = "child"
	if c.ReviewAssessment() != nil {
		t.Fatal("assessment crossed threads")
	}
	c.ThreadID = "one"
	c.Kind = SessionContextReply
	if c.ReviewAssessment() != nil {
		t.Fatal("assessment leaked into last reply")
	}
	p.autoReviewNotificationLocked("item/started", json.RawMessage(`{"threadId":"one","turnId":"turn","item":{"id":"second","type":"commandExecution"}}`))
	notify("denied") // Out-of-order or duplicate completion cannot repin a superseded review.
	if s := p.autoReviews["one"]; s.display().ID != "" || len(s.denials) != 1 {
		t.Fatal("wrong live/denial lifetime", s.display(), len(s.denials))
	}
}

func TestReviewSubjectsDescribeActionNotJSON(t *testing.T) {
	for _, tc := range []struct{ raw, want string }{
		{`{"type":"command","command":"git status"}`, "git status"},
		{`{"type":"execve","program":"cat","argv":["cat","a b"]}`, `cat // argv: "cat" "a b"`},
		{`{"type":"networkAccess","target":"example.org:443"}`, "example.org:443"},
		{`{"type":"applyPatch","files":["a","b"]}`, "a\nb"},
		{`{"type":"mcpToolCall","server":"tools","toolName":"list"}`, "tools / list"},
		{`{"type":"writeStdin","processId":"p","stdin":"abc\n"}`, `p // "abc\n"`},
		{`{"type":"requestPermissions","reason":"Read files"}`, "Read files"},
	} {
		if _, got := reviewSubject(json.RawMessage(tc.raw)); got != tc.want {
			t.Errorf("%s: %q", tc.raw, got)
		}
	}
}

func TestGuardianTranscriptIsNotConversationButUsageStillCounts(t *testing.T) {
	meta := func(source, kind string) rolloutMetadata {
		raw := fmt.Sprintf(`{"type":"session_meta","payload":{"id":"child","parent_thread_id":"one","source":%s,"thread_source":%q}}`, source, kind)
		result, ok := rolloutMetadataRecord([]byte(raw))
		if !ok {
			t.Fatal("bad test metadata")
		}
		return result
	}
	for _, typ := range []rolloutMetadata{meta(`{"subagent":{"other":"guardian"}}`, ""), meta(`{"internal":"guardian"}`, ""), meta(`"exec"`, "guardian_review")} {
		if !typ.GuardianReviewer || !typ.NonRoot {
			t.Fatal("unrecognised native reviewer", typ)
		}
	}
	if meta(`{"subagent":{"other":"code-review"}}`, "subagent").GuardianReviewer {
		t.Fatal("ordinary code-review child was classified as Guardian")
	}
	now := time.Now()
	output := `{"risk_level":"low","user_authorization":"high","outcome":"allow","rationale":"Only reads files."}`
	line := contextRecord(t, "event_msg", map[string]string{"type": "task_complete", "last_agent_message": output})
	root := &rolloutCursor{threadID: "one", observedTokens: 3, lastModified: now, preview: SessionContext{ThreadID: "one", TurnID: "turn", Kind: SessionContextActivity, Text: "Checking files.", At: now}}
	child := &rolloutCursor{threadID: "child", parentThreadID: "one", nonRoot: true, guardianReviewer: true, observedTokens: 7, lastModified: now}
	if _, ok := rolloutContextRecord(line, child); ok {
		t.Fatal("private reviewer JSON became a reply")
	}
	if c, ok := rolloutContextRecord(line, root); !ok || c.Kind != SessionContextReply || c.Text != output {
		t.Fatal("legitimate JSON reply was filtered")
	}
	p := &daemonStatusProvider{}
	p.autoReviewNotificationLocked("item/autoApprovalReview/completed", reviewNotification("actual", "approved", 1))
	r := &LiveUsageReader{files: map[string]*rolloutCursor{"root": root, "child": child}, daemonContexts: map[string]SessionContext{
		"one":   {AutoReview: p.autoReviews["one"].display()},
		"child": {ThreadID: "child", Kind: SessionContextReply, At: now.Add(time.Second), Text: output},
	}}
	rows, _, _ := r.sessionSnapshots(now, nil, true, nil)
	if len(rows) != 1 || rows[0].TotalTokens != 10 || rows[0].Context.Text != "Checking files." {
		t.Fatal("private live reply displaced parent, or usage changed", rows)
	}
	if a := rows[0].Context.ReviewAssessment(); a == nil || a.Decision != "AUTO-APPROVED" {
		t.Fatal("native decision lost", a)
	}
}

func TestTurnEndRetiresAssessmentWithoutDroppingRetry(t *testing.T) {
	p := &daemonStatusProvider{}
	p.autoReviewNotificationLocked("item/autoApprovalReview/completed", reviewNotification("r", "denied", 1))
	p.autoReviewNotificationLocked("turn/completed", json.RawMessage(`{"threadId":"one","turn":{"id":"turn"}}`))
	p.autoReviewNotificationLocked("item/autoApprovalReview/completed", reviewNotification("r", "denied", 1))
	if s := p.autoReviews["one"]; s.display().ID != "" || len(s.denials) != 1 {
		t.Fatal("turn end did not separate display from retry")
	}
}

func TestNativeConcurrentReviewsRemainActive(t *testing.T) {
	p := &daemonStatusProvider{}
	p.autoReviewNotificationLocked("item/autoApprovalReview/started", reviewNotification("first", "inProgress", 1))
	p.autoReviewNotificationLocked("item/autoApprovalReview/started", reviewNotification("second", "inProgress", 2))
	p.autoReviewNotificationLocked("item/autoApprovalReview/completed", reviewNotification("second", "approved", 2))
	if r := p.autoReviews["one"].display(); r.ID != "first" || !r.Active() {
		t.Fatalf("completed newer review hid running assessment: %+v", r)
	}
	p.autoReviewNotificationLocked("item/autoApprovalReview/completed", reviewNotification("first", "denied", 1))
	if p.autoReviews["one"].display().Active() {
		t.Fatal("completed reviews still active")
	}
}

func TestNativeCompletedWatermarkRejectsEvictedLateStart(t *testing.T) {
	p := &daemonStatusProvider{}
	for i := 1; i <= 129; i++ {
		p.autoReviewNotificationLocked("item/autoApprovalReview/completed", reviewNotification(fmt.Sprint(i), "approved", int64(i)))
	}
	s := p.autoReviews["one"]
	if len(s.finished) != 128 || s.finishedThrough != 1 {
		t.Fatalf("missing completed watermark: %d / %d", len(s.finished), s.finishedThrough)
	}
	p.autoReviewNotificationLocked("item/autoApprovalReview/started", reviewNotification("1", "inProgress", 1))
	if len(s.running) != 0 || s.display().Active() {
		t.Fatal("evicted completed review resurrected")
	}
	p.autoReviewNotificationLocked("item/autoApprovalReview/started", reviewNotification("new", "inProgress", 130))
	if !s.display().Active() {
		t.Fatal("watermark blocked a genuinely new review")
	}
}

func TestNativeDenialReviewNeverUsesClippedTelemetry(t *testing.T) {
	p := &daemonStatusProvider{}
	var n map[string]any
	_ = json.Unmarshal(reviewNotification("long", "denied", 1), &n)
	rationale := strings.Repeat("Important context. ", 400) + "END OF COMPLETE RATIONALE"
	n["review"].(map[string]any)["rationale"] = rationale
	data, _ := json.Marshal(n)
	p.autoReviewNotificationLocked("item/autoApprovalReview/completed", data)
	menu, err := p.autoReviewMenu(commandThread{ID: "one"}, "approve/long")
	menu.Path = "approve/long"
	menu = normalizeCommandMenu(menu)
	if err != nil || len(menu.Choices) != 1 || !menu.Choices[0].Action || !strings.Contains(menu.Choices[0].Help, rationale) {
		t.Fatalf("full retry review lost text: %+v %v", menu, err)
	}
	if len(p.autoReviews["one"].latest.view.Rationale) >= len(rationale) {
		t.Fatal("ordinary telemetry no longer bounded")
	}
	for _, want := range []string{"COMMAND REVIEW // BLOCKED BY AUTO-REVIEW", `Command: "touch /outside/result"`, `Working directory: "/work"`, "Risk: high", "Scope: one retry"} {
		if !strings.Contains(menu.Choices[0].Help, want) {
			t.Errorf("missing %q in retry inspection", want)
		}
	}
	if strings.Contains(menu.Choices[0].Help, `"command":`) {
		t.Fatal("raw action leaked into retry inspection")
	}
}

func TestNativeAutoReviewExactRetryAndReplay(t *testing.T) {
	for _, fail := range []bool{false, true} {
		t.Run(fmt.Sprint(fail), func(t *testing.T) {
			p, f := newQuotaDaemon(t)
			ctx := context.Background()
			if err := p.ensureConnected(ctx); err != nil {
				t.Fatal(err)
			}
			p.mu.Lock()
			p.autoReviewNotificationLocked("item/autoApprovalReview/completed", reviewNotification("denial", "denied", 1))
			p.mu.Unlock()
			menu, err := p.SessionCommands(ctx, "one", "approve/denial")
			if err != nil || len(menu.Choices) != 1 || !menu.Choices[0].Action {
				t.Fatalf("menu: %+v %v", menu, err)
			}
			if menu.Choices[0].Reversible {
				t.Fatal("retry consent treated as reversible setting")
			}
			f.mu.Lock()
			if fail {
				f.fail = "approve"
			}
			f.mu.Unlock()
			err = p.ExecuteSessionCommand(ctx, "one", menu.Path, menu.Revision, menu.Choices[0].ID)
			if (err != nil) != fail {
				t.Fatalf("write: %v", err)
			}
			p.mu.Lock()
			p.autoReviewNotificationLocked("item/autoApprovalReview/completed", reviewNotification("denial", "denied", 1))
			p.mu.Unlock()
			if err := p.ExecuteSessionCommand(ctx, "one", menu.Path, menu.Revision, menu.Choices[0].ID); err == nil {
				t.Fatal("replayed spent consent")
			}
			f.mu.Lock()
			defer f.mu.Unlock()
			if len(f.denialWrites) != 1 || len(f.writes) != 0 {
				t.Fatalf("wrong mutations: %+v %+v", f.denialWrites, f.writes)
			}
			data, _ := json.Marshal(f.denialWrites[0]["event"])
			var event map[string]any
			_ = json.Unmarshal(data, &event)
			if event["id"] != "denial" || event["turn_id"] != "turn" || event["status"] != "denied" || event["decision_source"] != "agent" {
				t.Fatalf("not a core GuardianAssessmentEvent: %s", data)
			}
			a := event["action"].(map[string]any)
			if a["source"] != "unified_exec" || a["command"] != "touch /outside/result" {
				t.Fatalf("action changed: %s", data)
			}
		})
	}
}

func TestNativeReviewActionVariants(t *testing.T) {
	for _, tc := range []struct{ api, core, field, value string }{
		{`{"type":"command","source":"shell","command":"ls","cwd":"/work"}`, "command", "command", "ls"},
		{`{"type":"execve","source":"unifiedExec","program":"/bin/ls","argv":["ls"],"cwd":"/work"}`, "execve", "source", "unified_exec"},
		{`{"type":"writeStdin","approvalId":"a","processId":"p","stdin":"yes\n","cwd":"/work"}`, "write_stdin", "cwd", "file:///work"},
		{`{"type":"applyPatch","cwd":"/work","files":["/work/a"]}`, "apply_patch", "cwd", "/work"},
		{`{"type":"networkAccess","target":"url","host":"example.test","protocol":"socks5Tcp","port":80}`, "network_access", "protocol", "socks5_tcp"},
		{`{"type":"mcpToolCall","server":"s","toolName":"tool","connectorId":null}`, "mcp_tool_call", "tool_name", "tool"},
		{`{"type":"requestPermissions","reason":"build","permissions":{"network":{"enabled":true},"fileSystem":{"read":["/work"],"write":["/tmp"]}}}`, "request_permissions", "reason", "build"},
	} {
		t.Run(tc.core, func(t *testing.T) {
			a, err := nativeReviewAction(json.RawMessage(tc.api))
			if err != nil || a["type"] != tc.core || a[tc.field] != tc.value {
				t.Fatalf("conversion %+v %v", a, err)
			}
		})
	}
	for _, raw := range []string{`{"type":"future"}`, `{"type":"command","futurePermission":true}`, `{"type":"writeStdin","cwd":"relative"}`, `{"type":"requestPermissions","permissions":{"future":true}}`} {
		if _, err := nativeReviewAction(json.RawMessage(raw)); err == nil {
			t.Errorf("accepted unknown action: %s", raw)
		}
	}
}

func configureNativePermissions(f *quotaDaemonFixture) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.permissions = map[string]string{"one": ":workspace"}
	f.reviewers = map[string]string{"one": "user"}
	f.approvalPolicies = map[string]any{"one": "on-request"}
	f.catalogues = map[string]map[string]any{
		"permissionProfile/list": {"data": []any{
			map[string]any{"id": ":read-only", "description": nil, "allowed": true},
			map[string]any{"id": ":workspace", "allowed": true},
			map[string]any{"id": ":danger-full-access", "description": nil, "allowed": true},
		}},
		"configRequirements/read":  {"requirements": nil},
		"experimentalFeature/list": {"data": []any{map[string]any{"name": "guardian_approval", "enabled": true}}},
	}
}

func TestNativePermissionPickerUsesCLIOrderAndUpdatesCompletePreset(t *testing.T) {
	p, f := newQuotaDaemon(t)
	configureNativePermissions(f)
	ctx := t.Context()
	want := []struct{ label, profile, policy, reviewer string }{
		{"Ask for approval", ":workspace", "on-request", "user"},
		{"Approve for me", ":workspace", "on-request", "auto_review"},
		{"Full Access", ":danger-full-access", "never", "user"},
		{"Read Only", ":read-only", "on-request", "user"},
	}
	for selected, apply := range []int{1, 2, 3, 0} {
		menu, err := p.SessionCommands(ctx, "one", "permissions")
		if err != nil || len(menu.Choices) != len(want) {
			t.Fatalf("expected four native options: %+v %v", menu.Choices, err)
		}
		for i, choice := range menu.Choices {
			active := i == selected
			if choice.Label != want[i].label || choice.Selected != active || choice.NoOp != active || choice.Action == active || choice.Reversible || choice.Next != "" {
				t.Fatalf("unexpected preset at %d: %+v", i, choice)
			}
			if choice.AlwaysConfirm != (!active && choice.Label == "Full Access") {
				t.Fatalf("unexpected mandatory confirmation: %+v", choice)
			}
		}
		if err := p.ExecuteSessionCommand(ctx, "one", menu.Path, menu.Revision, menu.Choices[selected].ID); err == nil {
			t.Fatal("selecting the current preset must not issue a write")
		}
		if err := p.ExecuteSessionCommand(ctx, "one", menu.Path, menu.Revision, menu.Choices[apply].ID); err != nil {
			t.Fatal(err)
		}
		f.mu.Lock()
		got, count := f.writes[len(f.writes)-1], len(f.writes)
		f.mu.Unlock()
		preset := want[apply]
		if count != selected+1 || len(got) != 4 || got["threadId"] != "one" || got["permissions"] != preset.profile || got["approvalPolicy"] != preset.policy || got["approvalsReviewer"] != preset.reviewer {
			t.Fatalf("wrong complete update for %s: %v", preset.label, got)
		}
	}
	inline, err := p.SessionCommands(ctx, "one", "permissions :danger-full-access")
	if err != nil || len(inline.Choices) != 1 || !inline.Choices[0].AlwaysConfirm {
		t.Fatal("inline Full Access must also require confirmation", inline, err)
	}
}

func TestPermissionChangesSkipReviewOnlyForKnownNarrowing(t *testing.T) {
	for _, tc := range []struct {
		name, from, to, policy, newPolicy, reviewer, newReviewer string
		want                                                     bool
	}{
		{"workspace to read-only", ":workspace", ":read-only", `"on-request"`, `"on-request"`, "user", "user", true},
		{"leave full access", ":danger-full-access", ":workspace", `"never"`, `"on-request"`, "user", "user", true},
		{"reviewer also narrowed", ":workspace", ":read-only", `"on-request"`, `"on-request"`, "auto_review", "user", true},
		{"reviewer weakened", ":workspace", ":read-only", `"on-request"`, `"on-request"`, "user", "auto_review", false},
		{"sandbox expanded", ":read-only", ":workspace", `"on-request"`, `"on-request"`, "user", "user", false},
		{"reviewer-only edit", ":workspace", ":workspace", `"on-request"`, `"on-request"`, "auto_review", "user", false},
		{"new escalation path", ":workspace", ":read-only", `"never"`, `"on-request"`, "user", "user", false},
		{"sandbox permissions unknown", "managed", ":read-only", `"on-request"`, `"on-request"`, "user", "user", false},
		{"approval policies incomparable", ":workspace", ":read-only", `{"granular":{}}`, `"on-request"`, "user", "user", false},
		{"reviewer unknown", ":workspace", ":read-only", `"on-request"`, `"on-request"`, "", "user", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			current := &sessionPermissions{Profile: &struct{ ID string }{tc.from}, Policy: json.RawMessage(tc.policy), Reviewer: tc.reviewer}
			params := map[string]any{"permissions": tc.to, "approvalPolicy": json.RawMessage(tc.newPolicy), "approvalsReviewer": tc.newReviewer}
			if got := permissionChangeNarrows(current, params); got != tc.want {
				t.Fatalf("direct = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestNativePermissionPickerHonoursRestrictions(t *testing.T) {
	p, f := newQuotaDaemon(t)
	configureNativePermissions(f)
	ctx := t.Context()
	menu, err := p.SessionCommands(ctx, "one", "permissions")
	if err != nil || len(menu.Choices) != 4 {
		t.Fatal(menu, err)
	}
	f.mu.Lock()
	profiles := f.catalogues["permissionProfile/list"]
	profiles["data"] = append(profiles["data"].([]any), map[string]any{"id": "custom", "allowed": true})
	f.catalogues["configRequirements/read"]["requirements"] = map[string]any{
		"allowedPermissionProfiles": map[string]bool{":workspace": true, ":read-only": true, "custom": true},
		"allowedApprovalsReviewers": []string{"user"},
	}
	f.mu.Unlock()
	for _, i := range []int{1, 2} {
		if err := p.ExecuteSessionCommand(ctx, "one", menu.Path, menu.Revision, menu.Choices[i].ID); !errors.Is(err, ErrSessionCommand) {
			t.Fatalf("stale %s selection should be rejected before writing: %v", menu.Choices[i].Label, err)
		}
	}
	menu, err = p.SessionCommands(ctx, "one", "permissions")
	if err != nil || len(menu.Choices) != 5 || menu.Choices[4].Label != "custom" || !menu.Choices[4].Action {
		t.Fatal(menu, err)
	}
	for _, i := range []int{1, 2} {
		if o := menu.Choices[i]; o.Action || o.Unavailable == "" {
			t.Fatalf("blocked preset should be visible but not actionable: %+v", o)
		}
	}
	readOnly := menu.Choices[3]
	if readOnly.Label != "Read Only" || !readOnly.Action {
		t.Fatal("refresh did not offer an allowed alternative", readOnly)
	}
	if err := p.ExecuteSessionCommand(ctx, "one", menu.Path, menu.Revision, readOnly.ID); err != nil {
		t.Fatal("could not recover with a freshly reviewed preset", err)
	}
	f.mu.Lock()
	f.catalogues["experimentalFeature/list"] = map[string]any{"data": []any{map[string]any{"name": "guardian_approval", "enabled": false}}}
	writes, profile, reviewer := len(f.writes), f.permissions["one"], f.reviewers["one"]
	f.mu.Unlock()
	if writes != 1 || profile != ":read-only" || reviewer != "user" {
		t.Fatalf("only the refreshed Read Only change may apply: writes=%d profile=%s reviewer=%s", writes, profile, reviewer)
	}
	menu, err = p.SessionCommands(ctx, "one", "permissions")
	if err != nil || len(menu.Choices) != 4 || menu.Choices[1].Label != "Full Access" || !menu.Choices[2].Selected {
		t.Fatal("Guardian disabled should hide Approve for me and keep Read Only selected", menu, err)
	}
}

func TestNativePermissionsInlineAndVerification(t *testing.T) {
	p, f := newQuotaDaemon(t)
	configureNativePermissions(f)
	ctx := context.Background()
	menu, err := p.SessionCommands(ctx, "one", `permissions :workspace --approval-policy=on-request --reviewer auto_review`)
	if err != nil || len(menu.Choices) != 1 || !menu.Choices[0].Action {
		t.Fatalf("menu %+v %v", menu, err)
	}
	if !strings.Contains(menu.Help, "Current approval policy: On request") || !strings.Contains(menu.Choices[0].Help, "Reviewer: Codex auto-review") || strings.Contains(menu.Choices[0].Help, "--approval-policy") {
		t.Fatal(menu)
	}
	if err := p.ExecuteSessionCommand(ctx, "one", menu.Path, menu.Revision, menu.Choices[0].ID); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	if len(f.writes) != 1 || f.writes[0]["approvalsReviewer"] != "auto_review" || f.writes[0]["approvalPolicy"] != "on-request" || f.writes[0]["permissions"] != ":workspace" {
		t.Fatalf("wrong native settings: %+v", f.writes)
	}
	f.ignorePermissions = true
	f.mu.Unlock()
	menu, err = p.SessionCommands(ctx, "one", "permissions/reviewer")
	if err != nil {
		t.Fatal(err)
	}
	limited, cancel := context.WithTimeout(ctx, 150*time.Millisecond)
	defer cancel()
	if err := p.ExecuteSessionCommand(limited, "one", menu.Path, menu.Revision, menu.Choices[0].ID); err == nil || !strings.Contains(err.Error(), "unconfirmed") {
		t.Fatalf("ignored reviewer reported success: %v", err)
	}
}

func TestManagedPolicyOptionsExplainDifferencesWithoutChangingWireValues(t *testing.T) {
	p, f := newQuotaDaemon(t)
	configureNativePermissions(f)
	policy := func(on bool) map[string]any {
		return map[string]any{"granular": map[string]bool{"sandbox_approval": true, "rules": on, "mcp_elicitations": false}}
	}
	f.mu.Lock()
	f.catalogues["configRequirements/read"] = map[string]any{"requirements": map[string]any{"allowedApprovalPolicies": []any{policy(false), policy(true), map[string]any{"future": true}}}}
	f.mu.Unlock()
	menu, err := p.SessionCommands(context.Background(), "one", "permissions/policy")
	if err != nil || len(menu.Choices) != 3 {
		t.Fatalf("%+v %v", menu, err)
	}
	for i, o := range menu.Choices[:2] {
		if !o.Action || !equalPermissionPolicy(o.params["approvalPolicy"], policy(i == 1)) || !strings.Contains(o.Help, "Approval prompts disabled:") || strings.Contains(o.Help+o.Label, "{") {
			t.Fatal(o)
		}
	}
	if menu.Choices[0].Label == menu.Choices[1].Label || menu.Choices[2].Action || menu.Choices[2].Unavailable == "" {
		t.Fatal(menu.Choices)
	}
}

func TestNativePermissionsManagedAndStale(t *testing.T) {
	p, f := newQuotaDaemon(t)
	configureNativePermissions(f)
	ctx := context.Background()
	menu, err := p.SessionCommands(ctx, "one", "permissions/reviewer")
	if err != nil || len(menu.Choices) != 2 {
		t.Fatalf("reviewers %+v %v", menu, err)
	}
	f.mu.Lock()
	f.reviewers["one"] = "auto_review"
	f.mu.Unlock()
	if err := p.ExecuteSessionCommand(ctx, "one", menu.Path, menu.Revision, menu.Choices[0].ID); err == nil {
		t.Fatal("accepted stale reviewed settings")
	}
	f.mu.Lock()
	f.catalogues["configRequirements/read"] = map[string]any{"requirements": map[string]any{"allowedApprovalsReviewers": []string{}}}
	f.mu.Unlock()
	menu, err = p.SessionCommands(ctx, "one", "permissions/reviewer")
	if err != nil || len(menu.Choices) != 0 {
		t.Fatalf("empty allowlist became unrestricted: %+v %v", menu, err)
	}
	if _, err = p.SessionCommands(ctx, "one", `permissions :workspace --reviewer=user`); err == nil {
		t.Fatal("inline bypassed managed reviewer requirements")
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.writes) != 0 {
		t.Fatal("validation wrote settings")
	}
}

func TestNativeRetryDoesNotAnswerHumanCheckpoint(t *testing.T) {
	p, f := newQuotaDaemon(t)
	ctx := context.Background()
	if err := p.ensureConnected(ctx); err != nil {
		t.Fatal(err)
	}
	p.mu.Lock()
	p.autoReviewNotificationLocked("item/autoApprovalReview/completed", reviewNotification("denial", "denied", 1))
	p.contexts = map[string]*daemonContextState{"one": {requests: map[string]SessionContext{"human": {RequiredHumanApproval: true}}}}
	p.mu.Unlock()
	menu, err := p.SessionCommands(ctx, "one", "approve/denial")
	if err != nil {
		t.Fatal(err)
	}
	if err := p.ExecuteSessionCommand(ctx, "one", menu.Path, menu.Revision, menu.Choices[0].ID); err == nil {
		t.Fatal("retry consent crossed a mandatory human checkpoint")
	}
	p.mu.Lock()
	retained := len(p.autoReviews["one"].denials)
	p.mu.Unlock()
	if retained != 1 {
		t.Fatal("blocked request consumed denial")
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.denialWrites) != 0 {
		t.Fatal("sent marker while human approval pending")
	}
}

func TestNativeReviewSnapshotDoesNotReplaceConversation(t *testing.T) {
	p := &daemonStatusProvider{contexts: map[string]*daemonContextState{}, permissionSettings: map[string]string{"one": "auto_review"}}
	daemonContextEvent(p.contexts, "turn/started", nil, json.RawMessage(`{"threadId":"one","turn":{"id":"turn"}}`), time.Now())
	daemonContextEvent(p.contexts, "item/completed", nil, json.RawMessage(`{"threadId":"one","turnId":"turn","item":{"type":"agentMessage","id":"reply","text":"Reviewing the project."}}`), time.Now())
	p.autoReviewNotificationLocked("item/autoApprovalReview/started", reviewNotification("review", "inProgress", 1))
	c := p.statusSnapshotLocked([]string{"one"}).Contexts["one"]
	if c.Text != "Reviewing the project." || c.Reviewer != "auto_review" || !c.AutoReview.Active() {
		t.Fatalf("review lost prose/settings: %+v", c)
	}
	p.autoReviewNotificationLocked("turn/completed", json.RawMessage(`{"threadId":"one","turn":{"id":"turn"}}`))
	if p.autoReviews["one"].latest.view.Active() {
		t.Fatal("review stayed active after turn ended")
	}
}

func TestNativePermissionArguments(t *testing.T) {
	for _, args := range []string{`:workspace --approval-policy=on-request --reviewer=auto_review`, `':workspace' --reviewer user --approval-policy '{"granular":{"sandbox_approval":true,"rules":false,"mcp_elicitations":true}}'`} {
		path, err := permissionCommandPath("permissions " + args)
		if err != nil {
			t.Fatal(err)
		}
		parent, value, ok := SessionCommandInputValue(path)
		if !ok || parent != "permissions" || value != args {
			t.Fatalf("lost editable native args: %s", path)
		}
	}
	for _, args := range []string{`:workspace extra`, `:workspace --reviewer=custom`, `:workspace --reviewer=user --reviewer=auto_review`, `:workspace --approval-policy=maybe`, `:workspace --reviewer`, `:workspace --approval-policy '{"granular":{"rules":true}}'`} {
		if _, err := permissionCommandPath("permissions " + args); err == nil {
			t.Errorf("accepted invalid args %s", args)
		}
	}
}

func TestNativeHumanWaitGuards(t *testing.T) {
	for _, kind := range []string{"overflow", "approval", "input", "fresh-read-approval", "fresh-read-input", "arrives-during-settings-read"} {
		t.Run(kind, func(t *testing.T) {
			p, f := newQuotaDaemon(t)
			configureNativePermissions(f)
			ctx := context.Background()
			menu, err := p.SessionCommands(ctx, "one", "permissions/reviewer")
			if err != nil {
				t.Fatal(err)
			}
			p.mu.Lock()
			p.autoReviewNotificationLocked("item/autoApprovalReview/completed", reviewNotification("denial", "denied", 1))
			p.mu.Unlock()
			retry, err := p.SessionCommands(ctx, "one", "approve/denial")
			if err != nil {
				t.Fatal(err)
			}
			p.mu.Lock()
			switch kind {
			case "overflow":
				p.contexts = map[string]*daemonContextState{"one": {requests: map[string]SessionContext{}, approvalsLimited: true}}
			case "approval":
				p.statuses = map[string]sessionRuntimeStatus{"one": sessionRuntimeApproval}
			case "input":
				p.statuses = map[string]sessionRuntimeStatus{"one": sessionRuntimeInput}
			}
			p.mu.Unlock()
			f.mu.Lock()
			switch kind {
			case "fresh-read-approval":
				f.commandStatus = "active"
				f.commandFlags = []string{"waitingOnApproval"}
			case "fresh-read-input":
				f.commandStatus = "active"
				f.commandFlags = []string{"waitingOnUserInput"}
			case "arrives-during-settings-read":
				reads := 0
				f.resumeReadHook = func() {
					reads++
					if reads == 3 {
						p.mu.Lock()
						p.contexts = map[string]*daemonContextState{"one": {approvalsLimited: true}}
						p.mu.Unlock()
					}
				}
			}
			f.mu.Unlock()
			if err := p.ExecuteSessionCommand(ctx, "one", menu.Path, menu.Revision, menu.Choices[0].ID); err == nil {
				t.Fatal("permission change crossed pending human checkpoint")
			}
			if err := p.ExecuteSessionCommand(ctx, "one", retry.Path, retry.Revision, retry.Choices[0].ID); err == nil {
				t.Fatal("retry consent crossed pending human checkpoint")
			}
			f.mu.Lock()
			writes, retries := len(f.writes), len(f.denialWrites)
			f.mu.Unlock()
			p.mu.Lock()
			retained := len(p.autoReviews["one"].denials)
			p.mu.Unlock()
			if writes != 0 || retries != 0 || retained != 1 {
				t.Fatalf("mutated/reserved before guard: writes=%d retries=%d retained=%d", writes, retries, retained)
			}
		})
	}
}

func TestNativeReviewConnectionAdmissionBound(t *testing.T) {
	p := &daemonStatusProvider{}
	for i := range 300 {
		var n map[string]any
		_ = json.Unmarshal(reviewNotification("denial", "denied", 1), &n)
		n["threadId"] = fmt.Sprintf("thread-%d", i)
		data, _ := json.Marshal(n)
		p.autoReviewNotificationLocked("item/autoApprovalReview/completed", data)
	}
	if len(p.autoReviews) != 256 {
		t.Fatalf("unbounded connection ledger: %d", len(p.autoReviews))
	}
	if p.autoReviews["thread-0"] == nil || p.autoReviews["thread-299"] != nil {
		t.Fatal("admission evicted existing consent history")
	}
	p.autoReviewNotificationLocked("item/autoApprovalReview/completed", reviewNotification("update", "denied", 2))
	if len(p.autoReviews) != 256 {
		t.Fatal("admission cap exceeded on subsequent event")
	}
}

func TestNativeReviewProjectionKeepsRootOwnership(t *testing.T) {
	now := time.Now()
	r := &LiveUsageReader{files: map[string]*rolloutCursor{
		"root":  {threadID: "root", lastModified: now},
		"child": {threadID: "child", parentThreadID: "root", nonRoot: true, lastModified: now},
	}, daemonContexts: map[string]SessionContext{
		"root":  {ThreadID: "root", Text: "Root working", Kind: SessionContextActivity, At: now, AutoReview: SessionAutoReview{ID: "root-review", Status: "denied"}},
		"child": {ThreadID: "child", Text: "Child working", Kind: SessionContextActivity, At: now.Add(time.Second), AutoReview: SessionAutoReview{ID: "child-review", Status: "inProgress"}},
	}}
	rows, _, _ := r.sessionSnapshots(now, nil, true, map[string]sessionRuntimeStatus{"root": sessionRuntimeWorking, "child": sessionRuntimeWorking})
	if len(rows) != 1 || rows[0].Context.AutoReview.ID != "root-review" {
		t.Fatalf("child assessment crossed command routing ownership: %+v", rows)
	}
	delete(r.daemonContexts, "root")
	rows, _, _ = r.sessionSnapshots(now, nil, true, nil)
	if len(rows) != 1 || rows[0].Context.AutoReview.ID != "" {
		t.Fatal("child-only assessment projected onto root")
	}
}
