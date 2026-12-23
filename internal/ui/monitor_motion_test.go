package ui

import (
	"fmt"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/merefield/codexometer/internal/codex"
)

func busySessionList() (Model, tea.MouseMotionMsg) {
	m := New(&newSessionProbe{}, time.Minute)
	m.startup.pending = false
	m.width, m.height, m.theme = 149, 45, themeBlueSteel
	m.meterView, m.monitorState, m.monitorContextView = viewMonitor, monitorRunning, "wide"
	m.loading, m.snapshot = false, codex.DemoSnapshot()
	m.finder.setScope("account")
	now := time.Now()
	var usage codex.LiveUsageSnapshot
	for i := range 11 {
		id := fmt.Sprintf("01a29f7e-b570-7d21-8904-bcc06c%06d", i)
		text := strings.Repeat(fmt.Sprintf("**Result %d**: review the changes and test again.\n", i), 42)
		s := codex.LiveUsageSession{ID: id, Name: fmt.Sprintf("Project %d", i), Active: true,
			Context: codex.SessionContext{ThreadID: id, Kind: codex.SessionContextReply, Source: "LOCAL", Text: text, At: now}}
		switch i {
		case 0, 3, 6:
			s.Attention = codex.SessionAttentionCheck
		case 1:
			s.Working = true
		case 2, 4, 5, 8:
			s.Attention = codex.SessionAttentionComplete
		case 7:
			s.Active = false
		}
		usage.Sessions = append(usage.Sessions, s)
	}
	m.startMonitorSessions(usage, now)
	m.monitorSelectedID = usage.Sessions[8].ID
	g := m.monitorDashboardLayout()
	r := m.monitorArea(g.contentWidth, g.meterHeight).clearCheckRect
	return m, tea.MouseMotionMsg{X: 2 + r.x + r.width/2, Y: g.meterY + r.y + r.height/2}
}

func TestBusySessionsPrioritiseReadableReplies(t *testing.T) {
	m, _ := busySessionList()
	view := ansi.Strip(m.View().Content)
	if !strings.Contains(view, "Result 0: review the changes") || strings.Contains(view, " // LOCAL…") {
		t.Fatalf("metadata displaced the reply:\n%s", view)
	}
	s := m.monitorSessionData[0]
	s.preview.CurrentTask, s.preview.LatestGuidance = "Build", "Check"
	s.preview.Text = "**First**\n\nSecond"
	for _, size := range [][2]int{{80, 1}, {30, 2}} {
		lines := m.expandedContextText(size[0], size[1], s, false, false)
		if got := ansi.Strip(strings.Join(lines, "\n")); !strings.HasPrefix(got, "First") || !strings.Contains(got, "Second") {
			t.Fatalf("short preview lost scrollable text: %q", got)
		}
	}
	full := ansi.Strip(strings.Join(m.expandedContextText(80, 12, s, false, false), "\n"))
	if !strings.Contains(full, s.id) || !strings.Contains(full, "Build") || !strings.Contains(full, "Second") {
		t.Fatalf("metadata did not return in tall row: %q", full)
	}
	s.preview.Kind = codex.SessionContextApproval
	if got := m.expandedContextText(80, 1, s, false, false); !strings.Contains(strings.Join(got, "\n"), s.id) {
		t.Fatal("shortened an approval")
	}
}

func TestBusySessionsKeepLiveTextAsRowsGrow(t *testing.T) {
	m, _ := busySessionList()
	s := m.monitorSessionData[1] // Working, including the activity animation when it fits.
	for _, preview := range []codex.SessionContext{
		{Kind: codex.SessionContextReply, Text: "Live reply", Streaming: true},
		{Kind: codex.SessionContextActivity, Text: "Live reply", Activity: codex.SessionActivity{Prose: "Live reply"}},
		{Kind: codex.SessionContextActivity, Text: "Live reply"},
		{Kind: codex.SessionContextNone},
	} {
		preview.ThreadID, preview.Source = s.id, "LIVE"
		preview.CurrentTask, preview.LatestGuidance = "Build", "Check"
		s.preview = preview
		want := preview.Text
		if want == "" {
			want = preview.CurrentTask
		}
		for _, width := range []int{34, 85} {
			for height := 3; height <= 11; height++ {
				view := ansi.Strip(m.renderExpandedContext(width, height, s, paletteFor(m.theme)))
				if !strings.Contains(view, want) {
					t.Fatalf("kind %d at %dx%d lost %q:\n%s", preview.Kind, width, height, want, view)
				}
				if height == 11 && (!strings.Contains(view, preview.LatestGuidance) || !strings.Contains(view, preview.CurrentTask)) {
					t.Fatalf("task or guidance did not return:\n%s", view)
				}
			}
		}
	}
}

func TestSessionHoverBurstAndClearCheck(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m, target := busySessionList()
		filter := SessionMouseFilter()
		start := func(motion tea.MouseMotionMsg) tea.Cmd {
			t.Helper()
			batch, ok := filter(m, motion).(tea.BatchMsg)
			if !ok || len(batch) != 1 {
				t.Fatal("expected one frame timer")
			}
			return batch[0]
		}
		first := target
		first.X -= 60
		flush := start(first)
		for x := first.X + 1; x <= target.X; x++ {
			if filter(m, tea.MouseMotionMsg{X: x, Y: target.Y}) != nil {
				t.Fatal("intermediate movement triggered a redraw")
			}
		}
		msg := filter(m, flush())
		if msg != target {
			t.Fatalf("lost final hover: %v", msg)
		}
		next, _ := m.Update(msg)
		m = next.(Model)
		if m.hoveredButton != footerButtonMonitorClearCheck {
			t.Fatal("Clear Check did not highlight")
		}
		if filter(m, start(tea.MouseMotionMsg{X: target.X + 1, Y: target.Y})()) != nil {
			t.Fatal("redrew inside the same button")
		}
		old := start(first)
		click := tea.MouseClickMsg{X: target.X, Y: target.Y, Button: tea.MouseLeft}
		if filter(m, click) != click {
			t.Fatal("press was delayed")
		}
		next, _ = m.Update(click)
		m = next.(Model)
		if len(m.monitorDismissed) != 3 {
			t.Fatalf("dismissals after click: %d", len(m.monitorDismissed))
		}
		for _, s := range m.monitorSessionData {
			if _, ok := m.monitorDismissed[s.id]; ok != (s.attention == codex.SessionAttentionCheck) {
				t.Fatalf("incorrect dismissal for %s", s.id)
			}
		}
		if filter(m, old()) != nil {
			t.Fatal("hover was replayed after a click")
		}
	})
}

func TestSessionHoverInterruptedFrame(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		base, clear := busySessionList()
		x, y := renderedTextStart(t, base, "Result 0:")
		away := tea.MouseMotionMsg{X: x, Y: y}
		for _, tc := range []struct {
			event tea.Msg
			keep  bool
		}{
			{key('t'), true}, {tea.KeyReleaseMsg{Code: 't'}, true}, {tea.PasteMsg{Content: "paste"}, true},
			{key('r'), false}, {key('n'), false}, {tea.KeyPressMsg{Code: tea.KeyTab}, false},
			{tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft}, false},
			{tea.MouseReleaseMsg{X: x, Y: y, Button: tea.MouseLeft}, false},
			{tea.MouseWheelMsg{X: x, Y: y, Button: tea.MouseWheelDown}, false},
			{tea.WindowSizeMsg{Width: 180, Height: 40}, false}, {tea.BlurMsg{}, false},
		} {
			event := tc.event
			filter := SessionMouseFilter()
			m, _ := base.Update(clear)
			timer := filter(m, away).(tea.BatchMsg)[0]
			if got := filter(m, event); got != event {
				t.Fatalf("%T was delayed or swallowed", event)
			}
			m, _ = m.Update(event)
			last := filter(m, timer())
			if tc.keep {
				if m.(Model).hoveredButton != footerButtonMonitorClearCheck {
					t.Fatalf("%v cleared a valid hover before the next frame", event)
				}
				if last != away {
					t.Fatalf("%v dropped the final position: %v", event, last)
				}
				m, _ = m.Update(last)
			} else if last != nil {
				t.Fatalf("%v replayed old coordinates: %v", event, last)
			}
			if m.(Model).hoveredButton == footerButtonMonitorClearCheck {
				t.Errorf("%v left Clear Check highlighted", event)
			}
		}
	})
}

func TestSessionHoverLeavesOtherInputInOrder(t *testing.T) {
	m, motion := busySessionList()
	filter := SessionMouseFilter()
	for _, msg := range []tea.Msg{
		tea.MouseMotionMsg{Button: tea.MouseLeft}, tea.MouseReleaseMsg{Button: tea.MouseLeft},
		tea.MouseWheelMsg{Button: tea.MouseWheelDown}, key('k'), tea.WindowSizeMsg{Width: 100, Height: 60},
	} {
		if got := filter(m, msg); got != msg {
			t.Fatalf("%T intercepted", msg)
		}
	}
	for _, change := range []func(*Model){
		func(m *Model) { m.monitorSelection = &monitorTextSelection{} },
		func(m *Model) { m.scheduleUI.open = true },
		func(m *Model) { m.monitorCommands.open = true },
		func(m *Model) { m.finder.include = true },
		func(m *Model) { m.meterView = viewBenchmark },
	} {
		other := m
		change(&other)
		if filter(other, motion) != motion {
			t.Fatal("coalesced outside ordinary Sessions hover")
		}
	}
}

func TestSessionHoverTracksControlChanges(t *testing.T) {
	m, clearCheck := busySessionList()
	for _, label := range []string{"(K)", "(C)OPY", "BENCHMARK", "(T)HEME", "CHEC(K)"} {
		x, y := renderedTextStart(t, m, label)
		if m.sameSessionHover(x, y) {
			t.Fatalf("suppressed hover entering %s", label)
		}
		next, _ := m.Update(tea.MouseMotionMsg{X: x, Y: y})
		m = next.(Model)
		if !m.sameSessionHover(x, y) {
			t.Fatalf("didn't recognise existing hover for %s", label)
		}
	}
	if !m.sameSessionHover(clearCheck.X, clearCheck.Y) {
		t.Fatal("button text and interior disagree")
	}
}

func TestSessionHoverAfterScrollAndResize(t *testing.T) {
	m, _ := busySessionList()
	x, y := renderedTextStart(t, m, "Result 0:")
	next, _ := m.Update(tea.MouseWheelMsg{Button: tea.MouseWheelDown, X: x, Y: y})
	next, _ = next.Update(tea.WindowSizeMsg{Width: 180, Height: 40})
	m = next.(Model)
	x, y = renderedTextStart(t, m, "CHEC(K)")
	next, _ = m.Update(tea.MouseMotionMsg{X: x, Y: y})
	if next.(Model).hoveredButton != footerButtonMonitorClearCheck {
		t.Fatal("Clear Check hit area did not follow the resized screen after scrolling")
	}
	next, _ = next.Update(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
	if len(next.(Model).monitorDismissed) != 3 {
		t.Fatal("click used the old dimensions after scrolling")
	}
}

func BenchmarkSessionList(b *testing.B) {
	m, motion := busySessionList()
	next, _ := m.Update(motion)
	m = next.(Model)
	_ = m.View()
	b.Run("same-hover", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if !m.sameSessionHover(motion.X, motion.Y) {
				b.Fatal("changed")
			}
		}
	})
	b.Run("row-hover", func(b *testing.B) {
		row := tea.MouseMotionMsg{X: motion.X, Y: m.height / 2}
		next, _ := m.Update(row)
		model := next.(Model)
		for b.Loop() {
			if !model.sameSessionHover(row.X, row.Y) {
				b.Fatal("changed")
			}
		}
	})
	b.Run("warm-view", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			_ = m.View()
		}
	})
}
