package web

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/merefield/codexometer/internal/codex"
	"github.com/merefield/codexometer/internal/confirmation"
)

type commandsFake struct {
	calls                     int
	lists                     int
	listedPath, committedPath string
	revision                  string
	picker                    bool
}

type cachedCommandsFake struct {
	*commandsFake
	fresh int
}

type scheduledGoalCommandsFake struct {
	*commandsFake
	prepared int
	armErr   error
}

func (f *scheduledGoalCommandsFake) PrepareGoalResume(_ context.Context, id, account, revision, choice string) (codex.GoalResumeTarget, error) {
	if id != "parent" || account != "test-account" || revision != f.revision || choice != "choice" {
		return codex.GoalResumeTarget{}, codex.ErrSessionCommand
	}
	f.prepared++
	if f.armErr != nil {
		return codex.GoalResumeTarget{}, f.armErr
	}
	return codex.NewGoalResumeTarget(&codex.SessionGoal{ThreadID: id, Status: "active", Objective: "Verify the release"}), nil
}

func (f *scheduledGoalCommandsFake) ObserveScheduledGoal(context.Context, string) (*codex.SessionGoal, error) {
	return nil, codex.ErrScheduledGoalNotReady
}

func (f *scheduledGoalCommandsFake) ResumeScheduledGoal(context.Context, string, string, codex.GoalResumeTarget) error {
	return codex.ErrScheduledGoalNotReady
}

func TestGoalResumeWebCommitOnlyArmsTheTrigger(t *testing.T) {
	s, _, token := controlServer(t)
	f := &scheduledGoalCommandsFake{commandsFake: &commandsFake{revision: "current"}}
	s.control.commands = f
	s.store.scheduleQuota = codex.Snapshot{AccountFingerprint: "test-account", FetchedAt: time.Now(), RateLimits: codex.RateLimitSnapshot{Primary: &codex.Window{UsedPercent: 60}}}
	b := actionRequest{Session: "parent", Command: &commandRequest{Mode: "prepare", Path: codex.ScheduleGoalResumePath, Revision: "current", Choice: "choice"}}
	w := actionCall(s, token, "commands", b)
	var result struct{ Confirmation string }
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &result) != nil || result.Confirmation == "" || f.prepared != 0 {
		t.Fatal("review did not produce consent without arming", w.Code, w.Body)
	}
	b.Command = &commandRequest{Mode: "commit"}
	b.Confirmation = result.Confirmation
	if w := actionCall(s, token, "commands", b); w.Code != 200 || !strings.Contains(w.Body.String(), "GOAL RESUME SCHEDULED") || f.prepared != 1 || f.calls != 0 {
		t.Fatal("confirmation ran an ordinary command or did not arm", w.Code, w.Body)
	}
	w = actionCall(s, token, "schedules", actionRequest{Session: "parent"})
	var jobs []scheduledJob
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &jobs) != nil || len(jobs) != 1 || !jobs[0].ResumeGoal || !jobs[0].WaitingForGoalStop || jobs[0].CanSend {
		t.Fatal("unexpected job", w.Code, w.Body)
	}
	if w := actionCall(s, token, "commands", b); w.Code != 409 || f.prepared != 1 {
		t.Fatal("replayed goal confirmation was accepted", w.Code, w.Body)
	}
}

func TestGoalResumeWebReportsGatewaySpendCapBeforeArming(t *testing.T) {
	s, _, token := controlServer(t)
	f := &scheduledGoalCommandsFake{commandsFake: &commandsFake{revision: "current"}, armErr: codex.ErrScheduledGoalGatewaySpendCap}
	s.control.commands = f
	s.store.scheduleQuota = codex.Snapshot{AccountFingerprint: "test-account", FetchedAt: time.Now(), RateLimits: codex.RateLimitSnapshot{Primary: &codex.Window{UsedPercent: 60}}}
	b := actionRequest{Session: "parent", Command: &commandRequest{Mode: "prepare", Path: codex.ScheduleGoalResumePath, Revision: "current", Choice: "choice"}}
	w := actionCall(s, token, "commands", b)
	var result struct{ Confirmation string }
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &result) != nil || result.Confirmation == "" {
		t.Fatal("review did not produce a confirmation", w.Code, w.Body)
	}
	b.Confirmation, b.Command = result.Confirmation, &commandRequest{Mode: "commit"}
	if w = actionCall(s, token, "commands", b); w.Code != 409 ||
		!strings.Contains(w.Body.String(), "resolve the gateway limit before resuming manually") ||
		f.prepared != 1 || f.calls != 0 || len(s.control.schedules.List("parent")) != 0 {
		t.Fatal("gateway preflight rejection lost its guidance or armed a trigger", w.Code, w.Body)
	}
}

func (f *cachedCommandsFake) CachedSessionCommands(string, string) (codex.SessionCommandMenu, bool) {
	return codex.SessionCommandMenu{}, false
}

func (f *cachedCommandsFake) SessionCommandsFresh(ctx context.Context, id, path string) (codex.SessionCommandMenu, error) {
	f.fresh++
	return f.commandsFake.SessionCommands(ctx, id, path)
}

func TestCommandRefreshAndPreparationUseFreshCatalogue(t *testing.T) {
	s, _, token := controlServer(t)
	f := &cachedCommandsFake{commandsFake: &commandsFake{revision: "current"}}
	s.control.commands = f
	b := actionRequest{Session: "parent", Command: &commandRequest{Mode: "list", Path: "model"}}
	if w := actionCall(s, token, "commands", b); w.Code != 200 || f.fresh != 0 {
		t.Fatal("ordinary browsing did not use the cached client")
	}
	b.Command.Refresh = true
	if w := actionCall(s, token, "commands", b); w.Code != 200 || f.fresh != 1 {
		t.Fatal("explicit refresh did not bypass cache")
	}
	b.Command.Mode = "prepare"
	if w := actionCall(s, token, "commands", b); w.Code != 400 {
		t.Fatal("refresh flag accepted on a preparation request")
	}
	b.Command.Refresh, b.Command.Revision, b.Command.Choice = false, "current", "choice"
	if w := actionCall(s, token, "commands", b); w.Code != 200 || f.fresh != 2 || f.calls != 0 {
		t.Fatal("preparation did not freshly validate without writing")
	}
}

func (f *commandsFake) SessionCommands(_ context.Context, _ string, path string) (codex.SessionCommandMenu, error) {
	f.lists++
	f.listedPath = path
	return codex.SessionCommandMenu{Revision: f.revision, Picker: f.picker, Choices: []codex.SessionCommandChoice{{ID: "choice", Label: "Medium", Help: "Dynamic help", Action: true}}}, nil
}
func (f *commandsFake) ExecuteSessionCommand(_ context.Context, id, path, revision, choice string) error {
	if id != "parent" || revision != f.revision || choice != "choice" {
		return codex.ErrSessionCommand
	}
	f.calls++
	f.committedPath = path
	return nil
}
func TestCommandConfirmationIsBoundAndSingleUse(t *testing.T) {
	s, _, token := controlServer(t)
	f := &commandsFake{revision: "current"}
	s.control.commands = f
	b := actionRequest{Session: "parent", Command: &commandRequest{Mode: "prepare", Path: "rename/new-name", Revision: "current", Choice: "choice"}}
	w := actionCall(s, token, "commands", b)
	var response struct{ Confirmation string }
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &response) != nil || response.Confirmation == "" {
		t.Fatalf("prepare %d %s", w.Code, w.Body)
	}
	if f.calls != 0 {
		t.Fatal("prepare mutated settings")
	}
	wrong := actionRequest{Session: "parent", Confirmation: response.Confirmation}
	if w = actionCall(s, token, "commit", wrong); w.Code != 409 {
		t.Fatalf("normal route accepted command: %d", w.Code)
	}
	b.Confirmation = response.Confirmation
	b.Command = &commandRequest{Mode: "commit"}
	if w = actionCall(s, token, "commands", b); w.Code != 200 || f.calls != 1 {
		t.Fatalf("commit %d %s calls %d", w.Code, w.Body, f.calls)
	}
	var result struct{ Message string }
	if json.Unmarshal(w.Body.Bytes(), &result) != nil || result.Message != "Session renamed." {
		t.Fatal("confirmed rename reported as still pending", w.Body)
	}
	if w = actionCall(s, token, "commands", b); w.Code != 409 || f.calls != 1 {
		t.Fatal("replayed command")
	}
}

func TestConfirmationNoneDoesNotBypassServerCommandTickets(t *testing.T) {
	s, _, token := controlServer(t)
	s.store.state.ConfirmationMode = confirmation.None
	f := &commandsFake{revision: "current"}
	s.control.commands = f
	b := actionRequest{Session: "parent", Command: &commandRequest{Mode: "commit", Path: "model", Revision: "current", Choice: "choice"}}
	if w := actionCall(s, token, "commands", b); w.Code != 409 || f.calls != 0 {
		t.Fatal("single-click presentation bypassed the server preparation ticket")
	}
	b.Command.Mode = "prepare"
	r := actionCall(s, token, "commands", b)
	var prepared struct{ Confirmation string }
	if r.Code != 200 || json.Unmarshal(r.Body.Bytes(), &prepared) != nil || prepared.Confirmation == "" || f.calls != 0 {
		t.Fatal("preparation wrote a command or failed", r.Code)
	}
	b.Command.Mode, b.Confirmation = "commit", prepared.Confirmation
	w := actionCall(s, token, "commands", b)
	var result struct{ Message string }
	if w.Code != 200 || f.calls != 1 || json.Unmarshal(w.Body.Bytes(), &result) != nil || result.Message != "MODEL SET // NEXT TURN" {
		t.Fatal("prepared command did not return the next-turn acknowledgement", w.Code, w.Body.String())
	}
	if w := actionCall(s, token, "commands", b); w.Code != 409 || f.calls != 1 {
		t.Fatal("no-confirm allowed a replay")
	}
}

func TestCommandsRejectStaleAndMixedRequests(t *testing.T) {
	s, _, token := controlServer(t)
	f := &commandsFake{revision: "new"}
	s.control.commands = f
	b := actionRequest{Session: "parent", Command: &commandRequest{Mode: "prepare", Revision: "old", Choice: "choice"}}
	if w := actionCall(s, token, "commands", b); w.Code != 409 {
		t.Fatal("stale options accepted")
	}
	b.Command.Mode = "list"
	b.Answers = []string{"prompt"}
	if w := actionCall(s, token, "commands", b); w.Code != 400 {
		t.Fatal("mixed payload accepted")
	}
	if w := actionCall(s, token, "schedules", b); w.Code != 400 {
		t.Fatal("commands accepted on schedule route")
	}
	b.Answers = nil
	s.store.mu.Lock()
	s.store.state.SessionsAt = time.Now().Add(-time.Minute)
	s.store.mu.Unlock()
	if w := actionCall(s, token, "commands", b); w.Code != 409 {
		t.Fatal("stale sessions accepted")
	}
	if f.calls != 0 {
		t.Fatal("invalid request mutated settings")
	}
}

func TestDirectoryCommandReportsVerifiedSuccess(t *testing.T) {
	s, _, token := controlServer(t)
	f := &commandsFake{revision: "current"}
	s.control.commands = f
	b := actionRequest{Session: "parent", Command: &commandRequest{Mode: "prepare", Path: "cd/new", Revision: "current", Choice: "choice"}}
	w := actionCall(s, token, "commands", b)
	var response struct{ Confirmation string }
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &response) != nil {
		t.Fatal(w.Body)
	}
	b.Confirmation = response.Confirmation
	b.Command = &commandRequest{Mode: "commit"}
	w = actionCall(s, token, "commands", b)
	var result struct{ Message string }
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &result) != nil || result.Message != "Working directory changed." || f.calls != 1 {
		t.Fatal(w.Body)
	}
}

func TestCommandsLongEncodedInputConfirmation(t *testing.T) {
	for _, path := range []string{
		"rename/" + url.PathEscape(strings.Repeat("界", codex.SessionRenameInputLimit)),
		"rename/" + url.PathEscape(strings.Repeat("😀", codex.SessionRenameInputLimit)),
		"cd/" + url.PathEscape(strings.Repeat(" ", codex.SessionDirectoryInputLimit)),
		"cd/" + url.PathEscape(strings.Repeat("😀", codex.SessionDirectoryInputLimit)),
	} {
		t.Run(path[:strings.IndexByte(path, '/')]+fmt.Sprint(len(path)), func(t *testing.T) {
			s, _, token := controlServer(t)
			f := &commandsFake{revision: "current"}
			s.control.commands = f
			b := actionRequest{Session: "parent", Command: &commandRequest{Mode: "list", Path: path}}
			if w := actionCall(s, token, "commands", b); w.Code != 200 {
				t.Fatalf("list %d %s", w.Code, w.Body)
			}
			b.Command.Mode, b.Command.Revision, b.Command.Choice = "prepare", "current", "choice"
			w := actionCall(s, token, "commands", b)
			var response struct{ Confirmation string }
			if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &response) != nil || response.Confirmation == "" || f.calls != 0 || f.listedPath != path {
				t.Fatalf("prepare %d %s", w.Code, w.Body)
			}
			b.Confirmation, b.Command = response.Confirmation, &commandRequest{Mode: "commit"}
			if w := actionCall(s, token, "commands", b); w.Code != 200 || f.calls != 1 || f.committedPath != path {
				t.Fatalf("commit %d %s", w.Code, w.Body)
			}
		})
	}
}

func TestCommandsRejectInvalidDecodedInputBeforeAdapter(t *testing.T) {
	for _, path := range []string{
		"rename/" + url.PathEscape(strings.Repeat("界", codex.SessionRenameInputLimit+1)),
		"cd/" + url.PathEscape(strings.Repeat("界", codex.SessionDirectoryInputLimit+1)),
		"rename/%zz", "cd/%FF", "model/" + strings.Repeat("x", 2043),
	} {
		s, _, token := controlServer(t)
		f := &commandsFake{revision: "current"}
		s.control.commands = f
		b := actionRequest{Session: "parent", Command: &commandRequest{Mode: "list", Path: path}}
		if w := actionCall(s, token, "commands", b); w.Code != 400 || f.lists != 0 || f.calls != 0 {
			t.Fatalf("invalid path accepted: status %d lists %d calls %d", w.Code, f.lists, f.calls)
		}
	}
}

func TestSpeedPickerUsesBoundCommitAndReportsVerifiedSuccess(t *testing.T) {
	s, _, token := controlServer(t)
	f := &commandsFake{revision: "current", picker: true}
	s.control.commands = f
	b := actionRequest{Session: "parent", Command: &commandRequest{Mode: "prepare", Path: "fast", Revision: "current", Choice: "choice"}}
	w := actionCall(s, token, "commands", b)
	var prepared struct{ Confirmation string }
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &prepared) != nil || prepared.Confirmation == "" || f.calls != 0 {
		t.Fatal("prepare sent or lost the highlighted speed", w.Body)
	}
	b.Confirmation = prepared.Confirmation
	b.Command = &commandRequest{Mode: "commit"}
	w = actionCall(s, token, "commands", b)
	var result struct{ Message string }
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &result) != nil || result.Message != "Session speed changed. Applies to subsequent turns." || f.calls != 1 {
		t.Fatal("speed commit missing or success still pending", w.Body)
	}
	if w = actionCall(s, token, "commands", b); w.Code != 409 || f.calls != 1 {
		t.Fatal("speed token could be replayed")
	}
}
