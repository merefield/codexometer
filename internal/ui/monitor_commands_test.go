package ui

import (
	"context"
	"errors"
	"image"
	"net/url"
	"os"
	"os/exec"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
	"github.com/merefield/codexometer/internal/codex"
	"github.com/merefield/codexometer/internal/confirmation"
	"github.com/merefield/codexometer/internal/i18n"
	"github.com/merefield/codexometer/internal/schedule"
)

type commandTestClient struct {
	*promptTestClient
	calls int
}

func (f *commandTestClient) SessionCommands(context.Context, string, string) (codex.SessionCommandMenu, error) {
	return codex.SessionCommandMenu{Title: "/ COMMANDS", Path: "model/test", Revision: "r", Choices: []codex.SessionCommandChoice{{ID: "choice", Label: "Medium", Help: "Live effort help", Action: true}}}, nil
}
func (f *commandTestClient) ExecuteSessionCommand(context.Context, string, string, string, string) error {
	f.calls++
	return nil
}

func commandTestModel(t *testing.T) (Model, *commandTestClient) {
	t.Helper()
	m, p := promptTestModel()
	f := &commandTestClient{promptTestClient: p}
	m.fetcher = f
	m.monitorPrompt.input = newMonitorEditor()
	m, cmd, _ := m.openMonitorCommands("")
	if cmd == nil {
		t.Fatal("no catalogue request")
	}
	n, _ := m.Update(cmd())
	return n.(Model), f
}

func TestMonitorScheduledGoalShowsGatewaySpendCapGuidance(t *testing.T) {
	m, f := commandTestModel(t)
	p := m.monitorCommands
	next, _ := m.Update(monitorCommandsResult{session: p.session, path: codex.ScheduleGoalResumePath,
		request: p.request, applied: true, err: codex.ErrScheduledGoalGatewaySpendCap})
	if notice := next.(Model).monitorCommands.notice; !strings.Contains(notice, "resolve the gateway limit before resuming manually") || f.calls != 0 {
		t.Fatalf("gateway preflight rejection lost its guidance: %q", notice)
	}
}

func TestMonitorCommandsApplyReversibleChoicesWithoutExtraConfirmation(t *testing.T) {
	for _, noConfirm := range []bool{false, true} {
		for _, reversible := range []bool{false, true} {
			m, f := commandTestModel(t)
			m.SetConfirmationMode(testConfirmationMode(noConfirm))
			m.monitorCommands.menu.Choices[0].Reversible = reversible
			m.monitorPrompt.input.SetValue("keep draft")
			next, cmd, _ := m.chooseMonitorCommand()
			if direct := noConfirm || reversible; (cmd != nil) != direct {
				t.Fatal("wrong confirmation policy", noConfirm, reversible)
			}
			if cmd != nil {
				if _, duplicate, _ := next.chooseMonitorCommand(); duplicate != nil {
					t.Fatal("busy action could be sent twice")
				}
				n, _ := next.Update(cmd())
				next = n.(Model)
				if f.calls != 1 || next.monitorCommands.open || next.monitorPrompt.input.Value() != "keep draft" {
					t.Fatal("direct action did not close its stale menu and preserve draft")
				}
			}
		}
	}
}

func TestGoalPauseCancelsPendingResumeAndReportsIt(t *testing.T) {
	m, f := commandTestModel(t)
	m.SetConfirmationMode(confirmation.Balanced)
	m.monitorCommands.menu.Path = codex.GoalPauseActivationPath
	m.monitorCommands.menu.Choices[0].DirectInBalanced = true
	m.monitorPrompt.input.SetValue("/goal pause")
	now := time.Now()
	duration := int64(60)
	m.snapshot = codex.Snapshot{AccountFingerprint: "account", FetchedAt: now, RateLimits: codex.RateLimitSnapshot{Primary: &codex.Window{UsedPercent: 10, WindowDurationMins: &duration}}}
	m.scheduleUI.queue = schedule.New()
	if err := m.scheduleUI.queue.ArmGoalResume(t.Context(), compactGoalFixture{}, m.snapshot, now, "root-one", "revision", "choice"); err != nil {
		t.Fatal(err)
	}
	m, cmd, _ := m.chooseMonitorCommand()
	if cmd == nil {
		t.Fatal("Balanced mode must submit pause immediately")
	}
	m, _, _ = m.updateMonitorCommands(cmd())
	if f.calls != 1 || m.scheduleUI.queue.HasPendingGoalResume() || m.monitorPrompt.notice != "Goal paused. Scheduled resume cancelled." {
		t.Fatal("pause did not report a real cancellation", m.monitorPrompt.notice, f.calls)
	}
}

func TestActivePermissionPresetClosesWithoutConfirmingOrWriting(t *testing.T) {
	m, f := commandTestModel(t)
	m.SetConfirmationMode(confirmation.Require)
	m.monitorCommands.menu.Path = "permissions"
	m.monitorCommands.menu.Choices[0] = codex.SessionCommandChoice{Label: "Ask for approval", NoOp: true, Selected: true}
	m.monitorPrompt.input.SetValue("/permissions")
	m, _, _ = m.chooseMonitorCommand()
	if m.monitorCommands.open || f.calls != 0 || m.monitorPrompt.notice != "Permission preset already active." {
		t.Fatal("selecting the active preset was not a no-op")
	}
}

func TestConfirmationNoneDoesNotApplyUnavailableOrHiddenCommands(t *testing.T) {
	for _, blocked := range []string{"unavailable", "tiny", "busy", "notice", "closed"} {
		m, f := commandTestModel(t)
		m.SetConfirmationMode(confirmation.None)
		switch blocked {
		case "unavailable":
			m.monitorCommands.menu.Choices[0].Unavailable = "Waiting for idle."
		case "tiny":
			m.height = 2
		case "busy":
			m.monitorCommands.busy = true
		case "notice":
			m.monitorCommands.notice = "Outcome uncertain; do not retry."
		case "closed":
			m.monitorCommands.open = false
		}
		if _, cmd, _ := m.chooseMonitorCommand(); cmd != nil || f.calls != 0 {
			t.Fatal("confirmation flag bypassed availability", blocked)
		}
	}
}

func TestReversibleCommandClickSurfacesUseTheRenderedLayout(t *testing.T) {
	for _, width := range []int{60, 120, 180} {
		for _, label := range []string{"Medium", "[ ENTER APPLY ]"} {
			m, f := commandTestModel(t)
			m.width = width
			m.monitorCommands.menu.Choices[0].Reversible = true
			x, y := renderedTextStart(t, m, label)
			n, cmd := m.Update(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
			if cmd == nil || !n.(Model).monitorCommands.busy || f.calls != 0 {
				t.Fatal("reversible action missed its click target", width, label)
			}
			cmd()
			if f.calls != 1 {
				t.Fatal("click did not send exactly one command", width, label)
			}
		}
	}
}
func TestMonitorCommandsConfirmationAndDraft(t *testing.T) {
	m, f := commandTestModel(t)
	m.monitorPrompt.input.SetValue("keep draft")
	m, _, _ = m.chooseMonitorCommand()
	if !m.monitorCommands.detail || f.calls != 0 {
		t.Fatal("selection should show help, not execute")
	}
	n, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = n.(Model)
	if cmd != nil || f.calls != 0 {
		t.Fatal("Enter bypassed explicit confirmation")
	}
	n, cmd = m.Update(key('c'))
	m = n.(Model)
	if cmd == nil {
		t.Fatal("missing confirmation command")
	}
	msg := cmd()
	n, _ = m.Update(msg)
	m = n.(Model)
	if f.calls != 1 || m.monitorPrompt.input.Value() != "keep draft" {
		t.Fatal("wrong command/draft handling")
	}
	_, again, _ := m.confirmMonitorCommand()
	if again != nil {
		t.Fatal("success notice allowed a second send")
	}
	n, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	m = n.(Model)
	if m.monitorCommands.open || m.monitorContextDetail != "root-one" {
		t.Fatal("Escape failed to restore detail")
	}
}
func TestMonitorCommandsRenderedClickTargets(t *testing.T) {
	for _, width := range []int{60, 120, 180} {
		m, f := commandTestModel(t)
		m.width = width
		x, y := renderedTextStart(t, m, "Medium")
		n, _ := m.Update(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
		m = n.(Model)
		if !m.monitorCommands.detail {
			t.Fatalf("width %d choice missed: %s", width, ansi.Strip(m.render()))
		}
		x, y = renderedTextStart(t, m, "[ C CONFIRM ]")
		n, cmd := m.Update(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
		m = n.(Model)
		if cmd == nil {
			t.Fatalf("width %d confirm missed", width)
		}
		cmd()
		if f.calls != 1 {
			t.Fatal("wrong click action")
		}
	}
}
func TestMonitorCommandsIgnoreStaleResultsAndExpiredConfirmation(t *testing.T) {
	m, f := commandTestModel(t)
	m, _, _ = m.chooseMonitorCommand()
	m.monitorCommands.until = time.Now().Add(-time.Second)
	_, cmd, _ := m.confirmMonitorCommand()
	if cmd != nil || f.calls != 0 {
		t.Fatal("expired confirmation sent")
	}
	m.closeMonitorCommands()
	n, _ := m.Update(monitorCommandsResult{session: "root-one", request: m.monitorCommands.request - 1, menu: codex.SessionCommandMenu{Title: "stale"}})
	if n.(Model).monitorCommands.open {
		t.Fatal("late result reopened menu")
	}
}

type revisionCommandClient struct {
	*commandTestClient
	revision, reads int
	reject          bool
}

func (f *revisionCommandClient) SessionCommands(ctx context.Context, id, path string) (codex.SessionCommandMenu, error) {
	f.reads++
	menu, err := f.commandTestClient.SessionCommands(ctx, id, path)
	menu.Revision = strconv.Itoa(f.revision)
	return menu, err
}

func (f *revisionCommandClient) ExecuteSessionCommand(_ context.Context, _, _, revision, _ string) error {
	f.calls++
	if f.reject || revision != strconv.Itoa(f.revision) {
		return errors.New("stale or rejected command")
	}
	f.revision++
	return nil
}

func TestMonitorCommandsSuccessfulChangesDiscardOldCatalogues(t *testing.T) {
	m, base := commandTestModel(t)
	f := &revisionCommandClient{commandTestClient: base}
	m.fetcher = f
	for attempt := 0; attempt < 2; attempt++ {
		var cmd tea.Cmd
		m.focusMonitorPrompt()
		m.monitorPrompt.input.SetValue("/model")
		m, cmd, _ = m.openMonitorCommands("model/test")
		m, _ = approvalEvent(m, cmd())
		if m.monitorCommands.menu.Revision != strconv.Itoa(attempt) {
			t.Fatal("reopened commands did not fetch a fresh revision")
		}
		m.monitorSuggestions = monitorSuggestionState{active: true, busy: true, session: "root-one", request: 42, menu: m.monitorCommands.menu}
		m, _, _ = m.chooseMonitorCommand()
		m, cmd, _ = m.confirmMonitorCommand()
		if cmd == nil {
			t.Fatal("missing confirmed change")
		}
		m, _ = approvalEvent(m, cmd())
		if m.monitorCommands.open || m.monitorCommands.detail || m.monitorCommands.menu.Revision != "" || len(m.monitorCommands.menu.Choices) > 0 || m.monitorSuggestions.active || len(m.monitorSuggestions.menu.Choices) > 0 {
			t.Fatal("successful change retained old menus")
		}
		if m.monitorPrompt.input.Value() != "" || !m.monitorPrompt.input.Focused() || !strings.Contains(ansi.Strip(m.render()), "MODEL SET // NEXT TURN") {
			t.Fatal("success did not clear and focus composer with a visible notice")
		}
		m, _ = approvalEvent(m, monitorSuggestionResult{session: "root-one", request: 42, menu: codex.SessionCommandMenu{Revision: "stale"}})
		if m.monitorSuggestions.menu.Revision != "" {
			t.Fatal("late suggestions restored an invalidated revision")
		}
		m.monitorPrompt.input.SetValue("/")
		cmd = m.syncMonitorSuggestions()
		if cmd == nil {
			t.Fatal("typing slash reused the invalidated catalogue")
		}
		m, _ = approvalEvent(m, cmd())
		if m.monitorSuggestions.menu.Revision != strconv.Itoa(attempt+1) {
			t.Fatal("suggestions did not fetch the new revision")
		}
	}
	if f.calls != 2 || f.reads != 4 {
		t.Fatalf("expected two independent confirmations and fresh reads: calls=%d reads=%d", f.calls, f.reads)
	}
}

func TestMonitorCommandsFailedChangeRetainsDraftAndError(t *testing.T) {
	m, base := commandTestModel(t)
	f := &revisionCommandClient{commandTestClient: base, reject: true}
	m.fetcher = f
	m.monitorPrompt.input.SetValue("/model")
	m, _, _ = m.chooseMonitorCommand()
	m, cmd, _ := m.confirmMonitorCommand()
	m, _ = approvalEvent(m, cmd())
	if !m.monitorCommands.open || !m.monitorCommands.detail || m.monitorPrompt.input.Value() != "/model" || !strings.Contains(ansi.Strip(m.render()), "Command unavailable or unconfirmed") {
		t.Fatal("failed change lost its draft or error context")
	}
	_, cmd, _ = m.confirmMonitorCommand()
	if cmd != nil || f.calls != 1 {
		t.Fatal("failed change allowed an automatic retry")
	}
}

func TestMonitorCommandsLateSuccessCannotClearAnotherSessionDraft(t *testing.T) {
	m, _ := commandTestModel(t)
	m, _, _ = m.chooseMonitorCommand()
	m, cmd, _ := m.confirmMonitorCommand()
	result := cmd()
	m.monitorContextDetail = "root-two"
	m.monitorPrompt.session = "root-two"
	m.monitorPrompt.input.SetValue("/keep this other draft")
	m, cmd = approvalEvent(m, result)
	if cmd != nil || m.monitorCommands.open || m.monitorPrompt.session != "root-two" || m.monitorPrompt.input.Value() != "/keep this other draft" || m.monitorPrompt.notice != "" {
		t.Fatal("late success modified the newly selected session")
	}
}

type renameTestClient struct {
	*commandTestClient
	path string
}

func (f *renameTestClient) SessionCommands(_ context.Context, _ string, path string) (codex.SessionCommandMenu, error) {
	f.path = path
	m := codex.SessionCommandMenu{Title: "/rename", Path: path, Revision: "rename-revision"}
	if path == "rename" {
		m.Input = true
		m.Value = "Current name"
	} else {
		name, _ := url.PathUnescape(strings.TrimPrefix(path, "rename/"))
		m.Choices = []codex.SessionCommandChoice{{ID: "rename-choice", Label: "Rename to " + name, Help: "Only the saved name changes.", Action: true}}
	}
	return m, nil
}
func TestMonitorRenameEditorReviewAndConfirmation(t *testing.T) {
	m, base := commandTestModel(t)
	f := &renameTestClient{commandTestClient: base}
	m.fetcher = f
	m.monitorPrompt.input.SetValue("unsent ordinary draft")
	m, cmd, _ := m.openMonitorCommands("rename")
	next, _ := m.Update(cmd())
	m = next.(Model)
	if !m.monitorCommands.menu.Input || !m.monitorCommands.input.Focused() || m.monitorCommands.input.Value() != "Current name" {
		t.Fatal("rename editor missing or not focused")
	}
	m.monitorCommands.input.SetValue("quota / review")
	// Letters used as global shortcuts belong to the name editor.
	next, _ = m.Update(key('r'))
	m = next.(Model)
	if !strings.Contains(m.monitorCommands.input.Value(), "r") || !m.monitorCommands.open {
		t.Fatal("name editor lost input")
	}
	m.monitorCommands.input.SetValue("quota / review")
	m, cmd, _ = m.updateMonitorCommands(tea.KeyPressMsg{Code: tea.KeyEnter})
	if cmd == nil || !m.monitorCommands.busy || f.calls != 0 {
		t.Fatal("review missing or rename sent before confirmation")
	}
	next, _ = m.Update(cmd())
	m = next.(Model)
	if f.path != "rename/"+url.PathEscape("quota / review") || !m.monitorCommands.detail || !strings.Contains(ansi.Strip(m.render()), "quota / review") {
		t.Fatal("new name not reviewed", f.path)
	}
	m, cmd, _ = m.updateMonitorCommands(tea.KeyPressMsg{Code: tea.KeyEnter})
	if cmd != nil || f.calls != 0 {
		t.Fatal("Enter bypassed rename confirmation")
	}
	m, cmd, _ = m.confirmMonitorCommand()
	if cmd == nil {
		t.Fatal("missing confirmed rename")
	}
	next, _ = m.Update(cmd())
	m = next.(Model)
	if f.calls != 1 || m.monitorCommands.open || m.monitorPrompt.input.Value() != "unsent ordinary draft" || m.monitorPrompt.notice != "Session renamed." {
		t.Fatal("rename did not restore draft and notice")
	}
}

func renameEditorTestModel(t *testing.T) Model {
	t.Helper()
	m, base := commandTestModel(t)
	m.fetcher = &renameTestClient{commandTestClient: base}
	m, cmd, _ := m.openMonitorCommands("rename")
	next, _ := m.Update(cmd())
	m = next.(Model)
	if !m.monitorCommands.menu.Input || !m.monitorCommands.input.Focused() {
		t.Fatal("rename editor did not open")
	}
	return m
}

func TestMonitorRenameEditorKeepsBackgroundUpdates(t *testing.T) {
	t.Run("poll ticker", func(t *testing.T) {
		m := renameEditorTestModel(t)
		phase := m.phase
		next, cmd := m.Update(secondMsg(time.Now()))
		m = next.(Model)
		if m.phase != phase+1 || cmd == nil || !m.monitorFetchActive {
			t.Fatal("rename editor swallowed the ticker: animation and polling will never resume")
		}
		if !m.monitorCommands.open || m.monitorCommands.input.Value() != "Current name" {
			t.Fatal("background tick changed the rename draft")
		}
	})
	t.Run("telemetry and steer reconciliation", func(t *testing.T) {
		m := renameEditorTestModel(t)
		m.monitorRequest, m.monitorFetchActive = 7, true
		m.recordMonitorSteer(monitorSteerReceipt{session: "root-one", thread: "root-one", turn: "turn", text: "new guidance", clientID: "sent-guidance"})
		next, _ := m.Update(monitorFetchedMsg{kind: monitorFetchSample, sequence: 7, at: time.Now(), usage: codex.LiveUsageSnapshot{
			TotalTokens: 100,
			Sessions: []codex.LiveUsageSession{{ID: "root-one", Name: "Renamed root", TotalTokens: 100, Active: true,
				Attention: codex.SessionAttentionApproval,
				Context:   codex.SessionContext{Kind: codex.SessionContextApproval, ThreadID: "root-one", TurnID: "turn", Text: "new approval", LatestGuidance: "new guidance", LatestGuidanceID: "guidance-2", CompletedSteerIDs: "sent-guidance"},
			}},
		}})
		m = next.(Model)
		if m.monitorFetchActive || m.monitorLatest != 100 || m.monitorSessionData[0].name != "Renamed root" || m.monitorSessionData[0].preview.Text != "new approval" || m.monitorSessionData[0].attention != codex.SessionAttentionApproval || len(m.monitorSteers) != 0 {
			t.Fatal("rename editor swallowed telemetry: name, approvals and sent-steer receipts remain stale")
		}
		// The editor can close normally even in the buggy version. Verify that
		// the completed fetch was released so later ticks schedule another read.
		m.closeMonitorCommands()
		phase := m.phase
		next, cmd := m.Update(secondMsg(time.Now().Add(2 * time.Second)))
		m = next.(Model)
		if cmd == nil || m.phase != phase+1 || m.monitorRequest != 8 || !m.monitorFetchActive {
			t.Fatal("polling did not continue after leaving the rename editor")
		}
	})
	t.Run("window resize", func(t *testing.T) {
		m := renameEditorTestModel(t)
		next, _ := m.Update(tea.WindowSizeMsg{Width: 180, Height: 50})
		m = next.(Model)
		if m.width != 180 || m.height != 50 {
			t.Fatal("rename editor swallowed window size")
		}
	})
}

// Directory input uses the same event-preserving editor as rename, with its own
// label, length and confirmation notice. The ordinary composer draft survives.
type directoryTestClient struct {
	*commandTestClient
	path string
}

func (f *directoryTestClient) SessionCommands(_ context.Context, _ string, path string) (codex.SessionCommandMenu, error) {
	f.path = path
	m := codex.SessionCommandMenu{Title: "/cd", Path: path, Revision: "directory-revision"}
	if path == "cd" {
		m.Input, m.InputLabel, m.InputLimit, m.Value = true, "Working directory", 1024, "/old"
	} else {
		m.Choices = []codex.SessionCommandChoice{{ID: "directory", Label: "Change working directory", Help: "New directory: /new  path 界", Action: true}}
	}
	return m, nil
}
func TestMonitorDirectoryEditorReviewAndConfirmation(t *testing.T) {
	m, base := commandTestModel(t)
	f := &directoryTestClient{commandTestClient: base}
	m.fetcher = f
	m.monitorPrompt.input.SetValue("unsent directory draft")
	m, cmd, _ := m.openMonitorCommands("cd")
	next, _ := m.Update(cmd())
	m = next.(Model)
	if m.monitorCommands.input.Value() != "/old" || m.monitorCommands.input.CharLimit != 1024 || !strings.Contains(ansi.Strip(m.render()), "WORKING DIRECTORY") {
		t.Fatal("directory editor missing")
	}
	m.monitorCommands.input.SetValue("/new  path 界")
	m, cmd, _ = m.reviewMonitorCommandInput()
	next, _ = m.Update(cmd())
	m = next.(Model)
	if f.path != "cd/"+url.PathEscape("/new  path 界") || !m.monitorCommands.detail || f.calls != 0 {
		t.Fatal("directory not reviewed")
	}
	_, cmd, _ = m.updateMonitorCommands(tea.KeyPressMsg{Code: tea.KeyEnter})
	if cmd != nil {
		t.Fatal("Enter bypassed confirmation")
	}
	m, cmd, _ = m.confirmMonitorCommand()
	next, _ = m.Update(cmd())
	m = next.(Model)
	if f.calls != 1 || m.monitorCommands.open || m.monitorPrompt.input.Value() != "unsent directory draft" || m.monitorPrompt.notice != "Working directory changed." {
		t.Fatal("directory change lost draft or notice")
	}
}

type speedCommandTestClient struct {
	*commandTestClient
	choice string
}

func (f *speedCommandTestClient) SessionCommands(context.Context, string, string) (codex.SessionCommandMenu, error) {
	return codex.SessionCommandMenu{Title: "/fast", Path: "tier/flex", Revision: "speed-revision", Picker: true, Choices: []codex.SessionCommandChoice{
		{ID: "default", Label: "Standard (default)", Help: "Server default speed", Action: true},
		{ID: "fast", Label: "Fast", Help: "Advertised faster speed", Action: true},
		{ID: "slow", Label: "Slow", Help: "Advertised slower speed", Action: true, Selected: true},
	}}, nil
}
func (f *speedCommandTestClient) ExecuteSessionCommand(_ context.Context, _, path, revision, choice string) error {
	if path != "tier/flex" || revision != "speed-revision" {
		return codex.ErrSessionCommand
	}
	f.calls++
	f.choice = choice
	return nil
}
func speedCommandTestModel(t *testing.T) (Model, *speedCommandTestClient) {
	t.Helper()
	m, base := commandTestModel(t)
	f := &speedCommandTestClient{commandTestClient: base}
	m.fetcher = f
	m, cmd, _ := m.openMonitorCommands("fast")
	next, _ := m.Update(cmd())
	return next.(Model), f
}

func TestMonitorSpeedPickerEnterReviewThenCConfirm(t *testing.T) {
	m, f := speedCommandTestModel(t)
	m.monitorPrompt.input.SetValue("/fast")
	view := ansi.Strip(m.render())
	for _, text := range []string{"Standard (default)", "Fast", "> Slow // CURRENT", "[ ENTER REVIEW ]"} {
		if !strings.Contains(view, text) {
			t.Fatalf("missing %q in %s", text, view)
		}
	}
	if m.monitorCommands.selected != 2 || m.monitorCommands.detail {
		t.Fatal("current speed not highlighted in the list")
	}
	next, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyUp})
	m = next.(Model)
	if cmd != nil || f.calls != 0 || m.monitorCommands.selected != 1 || m.monitorCommands.detail || !strings.Contains(ansi.Strip(m.render()), "> Fast") {
		t.Fatal("Up from bottom did not highlight the preceding speed")
	}
	next, cmd = m.Update(key('c'))
	m = next.(Model)
	if cmd != nil || f.calls != 0 {
		t.Fatal("C applied an unreviewed speed")
	}
	for _, code := range []rune{tea.KeyEnter, tea.KeyEnter, tea.KeyRight} {
		next, cmd = m.Update(tea.KeyPressMsg{Code: code})
		m = next.(Model)
		if cmd != nil || f.calls != 0 || m.monitorCommands.detail {
			t.Fatal("Enter/Right left the list or applied without C")
		}
	}
	if m.monitorCommands.reviewedChoice != "fast" || !strings.Contains(ansi.Strip(m.render()), "[ C CONFIRM ]") || !strings.Contains(ansi.Strip(m.render()), "Standard (default)") {
		t.Fatal("Enter did not provisionally review the speed while retaining all choices")
	}
	next, cmd = m.Update(key('c'))
	m = next.(Model)
	if cmd == nil || !m.monitorCommands.busy {
		t.Fatal("C Confirm did not send the reviewed speed")
	}
	_, duplicate := m.Update(key('c'))
	if duplicate != nil {
		t.Fatal("busy picker allowed duplicate C Apply")
	}
	next, _ = m.Update(cmd())
	m = next.(Model)
	if f.calls != 1 || f.choice != "fast" || m.monitorCommands.open || m.monitorPrompt.input.Value() != "" || !strings.Contains(m.monitorPrompt.notice, "Session speed changed.") {
		t.Fatal("wrong applied speed, draft or success state")
	}
}

func TestMonitorSpeedPickerFooterReviewsThenConfirms(t *testing.T) {
	for _, width := range []int{60, 120} {
		m, f := speedCommandTestModel(t)
		m.width = width
		x, y := renderedTextStart(t, m, "Standard (default)")
		next, cmd := m.Update(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
		m = next.(Model)
		if cmd != nil || f.calls != 0 || m.monitorCommands.selected != 0 || m.monitorCommands.detail {
			t.Fatal("click applied speed or hid the list")
		}
		x, y = renderedTextStart(t, m, "[ ENTER REVIEW ]")
		next, cmd = m.Update(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
		m = next.(Model)
		if cmd != nil || f.calls != 0 || m.monitorCommands.reviewedChoice != "default" {
			t.Fatal("footer review applied or failed to stage the choice")
		}
		x, y = renderedTextStart(t, m, "[ C CONFIRM ]")
		next, cmd = m.Update(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
		m = next.(Model)
		if cmd == nil {
			t.Fatal("footer Apply is not clickable")
		}
		cmd()
		if f.calls != 1 || f.choice != "default" {
			t.Fatal("footer applied the wrong highlighted speed")
		}
	}
}

func TestMonitorSlashListsHaveOneVisibleSelection(t *testing.T) {
	m, _ := commandTestModel(t)
	m.monitorCommands.menu.Choices = append(m.monitorCommands.menu.Choices, codex.SessionCommandChoice{ID: "high", Label: "High", Action: true})
	if !strings.Contains(ansi.Strip(m.render()), "> Medium") {
		t.Fatal("selected option has no visible highlight marker")
	}
	next, _ := m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	m = next.(Model)
	view := ansi.Strip(m.render())
	if !strings.Contains(view, "> High") || strings.Contains(view, "> Medium") {
		t.Fatal("selection highlight did not follow Down")
	}
}

func TestMonitorSlashSelectionUsesHighlightColors(t *testing.T) {
	m, _ := commandTestModel(t)
	m.monitorCommands.menu.Choices = append(m.monitorCommands.menu.Choices, codex.SessionCommandChoice{ID: "high", Label: "High", Action: true})
	for _, selected := range []int{0, 1} {
		m.monitorCommands.selected = selected
		view := m.render()
		cells := uv.NewScreenBuffer(m.width, m.height)
		uv.NewStyledString(view).Draw(&cells, image.Rect(0, 0, m.width, m.height))
		expected := uv.NewScreenBuffer(2, 1)
		colors := paletteFor(m.theme)
		uv.NewStyledString(colors.label().Foreground(colors.accent).Bold(true).Render("x")+colors.dimmed().Render("x")).Draw(&expected, image.Rect(0, 0, 2, 1))
		for index, label := range []string{"Medium", "High"} {
			x, y := renderedTextStart(t, m, label)
			got := cells.CellAt(x, y).Style
			want := expected.CellAt(1, 0).Style
			if index == selected {
				want = expected.CellAt(0, 0).Style
			}
			if !reflect.DeepEqual(got.Fg, want.Fg) {
				t.Fatalf("%s did not use the appropriate selected/subdued colours", label)
			}
		}
		mx, my := renderedTextStart(t, m, "Medium")
		hx, hy := renderedTextStart(t, m, "High")
		if !reflect.DeepEqual(cells.CellAt(mx, my).Style.Bg, cells.CellAt(hx, hy).Style.Bg) {
			t.Fatal("selection added a background highlight")
		}
	}
}

func TestMonitorSpeedReviewIsBoundToChoiceAndExpires(t *testing.T) {
	m, f := speedCommandTestModel(t)
	next, _ := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = next.(Model)
	if m.monitorCommands.reviewedChoice != "slow" {
		t.Fatal("Enter did not stage current choice")
	}
	next, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyUp})
	m = next.(Model)
	if m.monitorCommands.reviewedChoice != "" {
		t.Fatal("changing highlight retained old review")
	}
	_, cmd := m.Update(key('c'))
	if cmd != nil || f.calls != 0 {
		t.Fatal("different choice applied without review")
	}
	next, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = next.(Model)
	m.monitorCommands.until = time.Now().Add(-time.Second)
	next, cmd = m.Update(key('c'))
	m = next.(Model)
	if cmd != nil || f.calls != 0 || m.monitorCommands.reviewedChoice != "" {
		t.Fatal("expired review applied")
	}
	next, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = next.(Model)
	_, cmd = m.Update(key('c'))
	if cmd == nil {
		t.Fatal("fresh review could not confirm")
	}
	cmd()
	if f.calls != 1 || f.choice != "fast" {
		t.Fatal("confirmed wrong choice")
	}
}

func TestMonitorModelReasoningEnterReviewBeforeC(t *testing.T) {
	m, f := commandTestModel(t)
	_, cmd := m.Update(key('c'))
	if cmd != nil || f.calls != 0 {
		t.Fatal("unreviewed model/reasoning applied")
	}
	next, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = next.(Model)
	if cmd != nil || f.calls != 0 || !m.monitorCommands.detail || !strings.Contains(ansi.Strip(m.render()), "[ C CONFIRM ]") {
		t.Fatal("Enter did not provisionally review reasoning")
	}
	_, cmd = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if cmd != nil || f.calls != 0 {
		t.Fatal("second Enter confirmed")
	}
	_, cmd = m.Update(key('c'))
	if cmd == nil {
		t.Fatal("C did not confirm reviewed model/reasoning")
	}
	cmd()
	if f.calls != 1 {
		t.Fatal("incorrect mutation count")
	}
}

func TestMonitorSpeedBackOnlyAfterReviewAndCancelRestoresComposer(t *testing.T) {
	m, f := speedCommandTestModel(t)
	m.monitorPrompt.session = m.monitorCommands.session
	m.monitorPrompt.input.SetValue("/fast")
	view := ansi.Strip(m.render())
	if strings.Contains(view, "BACK") || strings.Contains(view, "C CONFIRM") || strings.Contains(view, "C confirm") {
		t.Fatal("direct picker advertises unavailable actions", view)
	}
	next, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyLeft})
	m = next.(Model)
	if cmd != nil || m.monitorCommands.menu.Path != "tier/flex" {
		t.Fatal("Back invented an unvisited parent")
	}
	next, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = next.(Model)
	if !strings.Contains(ansi.Strip(m.render()), "[ ← BACK ]") {
		t.Fatal("review has no Back action")
	}
	next, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyLeft})
	m = next.(Model)
	if m.monitorCommands.reviewedChoice != "" || strings.Contains(ansi.Strip(m.render()), "BACK") {
		t.Fatal("Back did not clear review")
	}
	_, cmd = m.Update(key('c'))
	if cmd != nil || f.calls != 0 {
		t.Fatal("Back retained confirmation")
	}
	x, y := renderedTextStart(t, m, "[ ESC CANCEL ]")
	next, _ = m.Update(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
	m = next.(Model)
	if m.monitorCommands.open || m.monitorPrompt.input.Value() != "/fast" || !m.monitorPrompt.input.Focused() {
		t.Fatal("Cancel lost composer draft or focus")
	}
}

func TestMonitorUnavailableChoicesHaveReasonAndRefresh(t *testing.T) {
	m, f := speedCommandTestModel(t)
	for i := range m.monitorCommands.menu.Choices {
		m.monitorCommands.menu.Choices[i].Action = false
		m.monitorCommands.menu.Choices[i].Unavailable = "Waiting for idle. Refresh options when this turn finishes."
	}
	view := ansi.Strip(m.render())
	for _, bad := range []string{"// HELP", "ENTER REVIEW", "C CONFIRM"} {
		if strings.Contains(view, bad) {
			t.Fatal("unavailable option advertises", bad, view)
		}
	}
	if !strings.Contains(view, "WAITING FOR IDLE") || !strings.Contains(view, "[ F REFRESH ]") {
		t.Fatal("missing availability feedback", view)
	}
	_, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if cmd != nil || f.calls != 0 {
		t.Fatal("blocked option was reviewed")
	}
	next, cmd := m.Update(key('f'))
	m = next.(Model)
	if cmd == nil {
		t.Fatal("refresh unavailable")
	}
	next, _ = m.Update(cmd())
	m = next.(Model)
	if !strings.Contains(ansi.Strip(m.render()), "[ ENTER REVIEW ]") {
		t.Fatal("fresh available options retained blocked state")
	}
}

func TestMonitorRenameBackPreservesEditedInput(t *testing.T) {
	m, base := commandTestModel(t)
	f := &renameTestClient{commandTestClient: base}
	m.fetcher = f
	m, cmd, _ := m.openMonitorCommands("rename")
	next, _ := m.Update(cmd())
	m = next.(Model)
	m.monitorCommands.input.SetValue("Edited / name 界")
	m, cmd, _ = m.reviewMonitorCommandInput()
	next, _ = m.Update(cmd())
	m = next.(Model)
	next, cmd = m.Update(tea.KeyPressMsg{Code: tea.KeyLeft})
	m = next.(Model)
	if cmd == nil {
		t.Fatal("Back did not request the editor")
	}
	next, _ = m.Update(cmd())
	m = next.(Model)
	if !m.monitorCommands.menu.Input || m.monitorCommands.input.Value() != "Edited / name 界" || !m.monitorCommands.input.Focused() || strings.Contains(ansi.Strip(m.render()), "BACK") {
		t.Fatal("Back lost input or invented a parent")
	}
}

func TestMonitorBackUsesVisitedMenus(t *testing.T) {
	m, _ := commandTestModel(t)
	m.monitorCommands.menu.Path = "model"
	m.monitorCommands.menu.Choices = []codex.SessionCommandChoice{{ID: "model", Label: "test", Next: "model/test"}}
	m, cmd, _ := m.chooseMonitorCommand()
	next, _ := m.Update(cmd())
	m = next.(Model)
	if !strings.Contains(ansi.Strip(m.render()), "[ ← BACK ]") {
		t.Fatal("nested choices lost Back")
	}
	m, _, _ = m.chooseMonitorCommand()
	next, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyLeft})
	m = next.(Model)
	if m.monitorCommands.detail || len(m.monitorCommands.history) != 1 {
		t.Fatal("review Back skipped choices")
	}
	cmd = m.backMonitorCommands()
	if cmd == nil || m.monitorCommands.restore.path != "model" || len(m.monitorCommands.history) != 0 {
		t.Fatal("Back did not return to visited model menu")
	}
}

func TestMonitorBlockedReasonVisibleInShortPanels(t *testing.T) {
	for _, size := range [][2]int{{80, 8}, {40, 8}, {24, 8}, {40, 6}} {
		m, _ := speedCommandTestModel(t)
		for i := range m.monitorCommands.menu.Choices {
			m.monitorCommands.menu.Choices[i].Action = false
			m.monitorCommands.menu.Choices[i].Unavailable = "Waiting for idle. Refresh options when this turn finishes."
		}
		rows := m.monitorCommandRows(size[0], size[1])
		if len(rows) > size[1]-5 {
			t.Fatal("rows exceed panel capacity", size, rows)
		}
		selected, recovery := false, false
		for _, row := range rows {
			selected = selected || row.choice == m.monitorCommands.selected
			recovery = recovery || strings.Contains(row.text, "Refresh")
		}
		if !recovery || (size[1] > 6 && !selected) {
			t.Fatal("selected option or recovery instruction hidden", size, rows)
		}
		view := ansi.Strip(m.renderMonitorCommands(size[0], size[1], paletteFor(m.theme)))
		if !strings.Contains(view, "Refresh") {
			t.Fatal("reserved reason clipped by renderer", size, view)
		}
	}
}

func TestMonitorCommandLocaleFeedback(t *testing.T) {
	if os.Getenv("CODEXOMETER_COMMAND_LOCALE_HELPER") != "1" {
		exe, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		for _, locale := range []string{"de", "ja", "fi"} {
			cmd := exec.Command(exe, "-test.run=^TestMonitorCommandLocaleFeedback$", "-test.timeout=30s")
			for _, env := range os.Environ() {
				if !strings.HasPrefix(env, i18n.EnvironmentVariable+"=") && !strings.HasPrefix(env, "CODEXOMETER_COMMAND_LOCALE_HELPER=") {
					cmd.Env = append(cmd.Env, env)
				}
			}
			cmd.Env = append(cmd.Env, i18n.EnvironmentVariable+"="+locale, "CODEXOMETER_COMMAND_LOCALE_HELPER=1")
			if output, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("%s: %v\n%s", locale, err, output)
			}
		}
		return
	}
	m, _ := speedCommandTestModel(t)
	for i := range m.monitorCommands.menu.Choices {
		m.monitorCommands.menu.Choices[i].Action = false
		m.monitorCommands.menu.Choices[i].Unavailable = "Waiting for idle. Refresh options when this turn finishes."
	}
	view := ansi.Strip(m.renderMonitorCommands(300, 16, paletteFor(m.theme)))
	for _, key := range []string{"WAITING FOR IDLE", "Waiting for idle. Refresh options when this turn finishes.", "[ F REFRESH ]", "[ ESC CANCEL ]"} {
		if !strings.Contains(view, i18n.Text(key)) || strings.Contains(view, key) {
			t.Fatal("fixed command feedback was not translated", key, view)
		}
	}
	custom := "Unadvertised model. Consult the server-specific documentation."
	m.monitorCommands.menu.Choices[m.monitorCommands.selected].Unavailable = custom
	view = ansi.Strip(m.renderMonitorCommands(300, 16, paletteFor(m.theme)))
	if !strings.Contains(view, custom) || !strings.Contains(view, i18n.Text("UNAVAILABLE")) {
		t.Fatal("server-provided reason was altered or label untranslated", view)
	}
}
