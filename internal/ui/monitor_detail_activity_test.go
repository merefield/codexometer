package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
	"github.com/merefield/codexometer/internal/codex"
	"github.com/merefield/codexometer/internal/i18n"
)

func TestDetailSentWaveLifecycle(t *testing.T) {
	for _, notice := range []string{i18n.Text("Text sent ..."), i18n.Text("Decision sent ...")} {
		m := contextTestModel()
		m.monitorContextDetail = "root-one"
		m.recordDetailSent(notice)
		first := m.detailActivity()
		m.phase++
		if first == m.detailActivity() || !strings.HasPrefix(first, strings.TrimSuffix(notice, "...")) {
			t.Fatal("sent notice did not animate")
		}
		m.monitorSessionData[0].preview.Text = "new activity"
		if got := m.detailActivityAt(m.monitorDetailSent.visibleUntil.Add(-time.Nanosecond)); !strings.HasPrefix(got, strings.TrimSuffix(notice, "...")) {
			t.Fatal("fast update replaced the sent notice too soon")
		}
		if got := m.detailActivityAt(m.monitorDetailSent.visibleUntil); got != "·●·" {
			t.Fatalf("new context did not replace notice: %q", got)
		}
		for _, attention := range []codex.SessionAttention{codex.SessionAttentionComplete, codex.SessionAttentionInput, codex.SessionAttentionApproval, codex.SessionAttentionCheck} {
			m.monitorSessionData[0].attention = attention
			if m.detailActivity() != "" {
				t.Fatal("animation continued after stop/attention")
			}
		}
		m.monitorSessionData[0].attention = codex.SessionAttentionNone
		m.monitorError = "disconnected"
		if m.detailActivity() != "" {
			t.Fatal("stale telemetry animated")
		}
		m.monitorError = ""
		m.monitorSessionData[0].active = false
		if m.detailActivity() != "" {
			t.Fatal("inactive session animated")
		}
		m.monitorContextDetail = ""
		if m.detailActivity() != "" {
			t.Fatal("animation escaped detail")
		}
	}
}

func TestToolCompletionDoesNotReviveSentReceipt(t *testing.T) {
	for _, notice := range []string{"Text sent ...", "Decision sent ..."} {
		m := contextTestModel()
		m.setRowContext("root-one", contextFull)
		m.recordDetailSent(i18n.Text(notice))
		until := m.monitorDetailSent.visibleUntil
		row := codex.LiveUsageSession{ID: "root-one", Active: true, Working: true, Context: m.monitorSessionData[0].preview}
		other := codex.LiveUsageSession{ID: "root-two", Active: true, Working: true, Progress: codex.SessionProgress{Kind: "SEARCH"}}
		observe := func() {
			m.syncMonitorSessions(codex.LiveUsageSnapshot{Sessions: []codex.LiveUsageSession{row, other}}, time.Now())
		}
		observe()
		if !strings.Contains(m.detailFeedbackAt(until), "sent") {
			t.Fatal("unrelated activity retired the receipt")
		}
		row.Progress = codex.SessionProgress{Kind: "MCP", Message: "Reading records"}
		observe()
		row.Progress = codex.SessionProgress{}
		observe()
		if !strings.Contains(m.detailFeedbackAt(until.Add(-time.Nanosecond)), "sent") {
			t.Fatal("short activity cut the acknowledgement short")
		}
		if got := m.detailFeedbackAt(until); got != monitorDotWave(m.phase) {
			t.Fatalf("completed tool revived a receipt: %q", got)
		}
		m.monitorError = "offline"
		if got := m.detailFeedbackAt(until); got != "" {
			t.Fatalf("disconnect revived a receipt: %q", got)
		}
	}
}

func TestDetailWaveScrollReachesEnd(t *testing.T) {
	m := contextTestModel()
	m.monitorContextDetail = "root-one"
	m.monitorSessionData[0].preview.Text = strings.Repeat("activity\n", 100) + "FINAL LINE"
	m.scrollMonitorContext(10000)
	g := m.dashboardLayout()
	view := ansi.Strip(m.renderMonitorContextDetail(g.contentWidth, g.meterHeight, paletteFor(m.theme)))
	if !strings.Contains(view, "FINAL LINE") || !strings.Contains(view, "●··") {
		t.Fatal("activity row broke scrolling to the last line")
	}
}

func TestMainSessionContextDots(t *testing.T) {
	m := contextTestModel()
	s := m.monitorSessionData[0]
	idle := s
	idle.working = false
	if m.sessionActivityDots(idle) != "" {
		t.Fatal("recently active but idle session animated")
	}
	colors := paletteFor(m.theme)
	for _, expanded := range []bool{false, true} {
		if expanded {
			m.monitorContextExpanded = s.id
		}
		for _, size := range [][2]int{{80, 5}, {120, 8}, {200, 12}} {
			render := func() string { return ansi.Strip(m.renderMonitorContextRow(size[0], size[1], "", s, colors)) }
			m.phase = 0
			lines := strings.Split(render(), "\n")
			if !strings.Contains(lines[len(lines)-2], "●··") {
				t.Fatalf("expanded=%v %v: dots not on bottom body row: %q", expanded, size, lines)
			}
			m.phase = 1
			if !strings.Contains(render(), "·●·") {
				t.Fatal("row dots did not animate")
			}
			for _, attention := range []codex.SessionAttention{codex.SessionAttentionComplete, codex.SessionAttentionInput, codex.SessionAttentionApproval, codex.SessionAttentionCheck} {
				s.attention = attention
				if strings.Contains(render(), "·●·") {
					t.Fatal("stopped session still animated")
				}
			}
			s.attention = codex.SessionAttentionNone
			m.monitorError = "unavailable"
			if strings.Contains(render(), "·●·") {
				t.Fatal("observation error still animated")
			}
			m.monitorError = ""
		}
	}
	other := m.monitorSessionData[1]
	other.attention = codex.SessionAttentionComplete
	if m.sessionActivityDots(s) == "" || m.sessionActivityDots(other) != "" {
		t.Fatal("dots not session-specific")
	}
	m.monitorState = monitorIdle
	if m.sessionActivityDots(s) != "" {
		t.Fatal("idle monitor animated")
	}
	m.monitorState = monitorRunning
	m.cycleMonitorContext()
	m.cycleMonitorContext()
	if m.sessionActivityDots(s) != "" {
		t.Fatal("hidden context animated")
	}
}

func TestWorkingSignalReachesMonitor(t *testing.T) {
	m := contextTestModel()
	now := time.Now()
	u := codex.LiveUsageSnapshot{Sessions: []codex.LiveUsageSession{{ID: "root-one", Active: true, Working: true}}}
	m.startMonitorSessions(u, now)
	if !m.monitorSessionData[0].working {
		t.Fatal("start dropped working state")
	}
	u.Sessions[0].Working = false
	m.syncMonitorSessions(u, now)
	if m.monitorSessionData[0].working {
		t.Fatal("idle update retained working state")
	}
	m.syncMonitorSessions(codex.LiveUsageSnapshot{}, now)
	if m.monitorSessionData[0].working {
		t.Fatal("missing session retained working state")
	}
}

func TestLiveActivityFitsWaveRow(t *testing.T) {
	m := contextTestModel()
	colors := paletteFor(m.theme)
	s := &m.monitorSessionData[0]
	s.progress = codex.SessionProgress{Kind: "MCP", Tool: "warehouse.query", Message: "Fetching page 3", More: 1}
	line := func(w int) string { return ansi.Strip(m.renderActivity(*s, w, colors)) }
	if got := line(100); got != "●·· MCP // warehouse.query // Fetching page 3 // +1 RUNNING" {
		t.Fatal(got)
	}
	if got := line(27); got != "●·· MCP // Fetching page 3" {
		t.Fatal(got)
	}
	s.progress.Message = strings.Repeat("試験", 100)
	for width := 3; width <= 120; width++ {
		if got := line(width); ansi.StringWidth(got) > width || strings.Contains(got, "\n") {
			t.Fatal(width, got)
		}
	}
	s.progress = codex.SessionProgress{Kind: "PLAN", Steps: "■▣□", Step: 2, Total: 3, Message: "Review"}
	if got := line(100); got != "●·· PLAN // ■▣□ // STEP 2/3 // Review" {
		t.Fatal(got)
	}
	s.preview = codex.SessionContext{}
	for _, mode := range []int{contextSplit, contextWide, contextFull} {
		m.setRowContext(s.id, mode)
		view := ansi.Strip(m.render())
		if strings.Count(view, "●·· PLAN") != 1 || strings.Contains(view, "NO CONTEXT") {
			t.Fatalf("mode %d: %s", mode, view)
		}
	}
	m.recordDetailSent(i18n.Text("Text sent ..."))
	if got := ansi.Strip(m.render()); !strings.Contains(got, "Text sent") || strings.Contains(got, "●·· PLAN") {
		t.Fatal(got)
	}
	m.monitorDetailSent.visibleUntil = time.Now().Add(-time.Second)
	if !strings.Contains(ansi.Strip(m.render()), "●·· PLAN") {
		t.Fatal("progress hidden by old receipt")
	}
}

func TestLiveActivityLeavesQueueAndComposerInPlace(t *testing.T) {
	for _, inline := range []bool{true, false} {
		m, _ := queueTestModel(inline)
		for _, width := range []int{80, 160} {
			m.width = width
			s := &m.monitorSessionData[0]
			s.progress = codex.SessionProgress{}
			before := strings.Split(ansi.Strip(m.render()), "\n")
			s.progress = codex.SessionProgress{Kind: "MCP", Tool: "github.search", Message: strings.Repeat("searching ", 25)}
			after := strings.Split(ansi.Strip(m.render()), "\n")
			if len(before) != len(after) {
				t.Fatal("new row added")
			}
			found := false
			for i, row := range before {
				if strings.Contains(row, monitorDotWave(m.phase)) {
					found = true
					if !strings.Contains(after[i], "MCP // searching") || !strings.Contains(after[i+1], "FOLLOW-UPS") {
						t.Fatal(after[i])
					}
				} else if row != after[i] {
					t.Fatalf("displaced row %d: %q vs %q", i, row, after[i])
				}
			}
			if !found {
				t.Fatal("missing wave")
			}
		}
	}
}

func TestSuppressedActivityKeepsPlainAcknowledgement(t *testing.T) {
	t.Run("prompt footer", func(t *testing.T) {
		m, _ := promptTestModel()
		m.monitorPrompt.notice = i18n.Text("Text sent ...")
		m.recordDetailSent(m.monitorPrompt.notice)
		m.monitorState = monitorIdle
		layout := m.layoutDetailControls(100, 30)
		if layout.kind != "prompt" || !strings.Contains(ansi.Strip(layout.render(m, 100, 30, paletteFor(m.theme))), m.monitorPrompt.notice) {
			t.Fatal("prompt footer lost the successful acknowledgement")
		}
	})
	for _, text := range []string{i18n.Text("Text sent ..."), i18n.Text("Decision sent ...")} {
		for name, suppress := range map[string]func(*Model){
			"idle":         func(m *Model) { m.monitorSessionData[0].working = false },
			"idle monitor": func(m *Model) { m.monitorState = monitorIdle },
			"error":        func(m *Model) { m.monitorError = "observation unavailable" },
			"inactive":     func(m *Model) { m.monitorSessionData[0].active = false },
			"complete":     func(m *Model) { m.monitorSessionData[0].attention = codex.SessionAttentionComplete },
			"input":        func(m *Model) { m.monitorSessionData[0].attention = codex.SessionAttentionInput },
			"approval":     func(m *Model) { m.monitorSessionData[0].attention = codex.SessionAttentionApproval },
			"check":        func(m *Model) { m.monitorSessionData[0].attention = codex.SessionAttentionCheck },
		} {
			t.Run(text+"/"+name, func(t *testing.T) {
				m := contextTestModel()
				m.monitorContextDetail = "root-one"
				m.recordDetailSent(text)
				suppress(&m)
				if got := m.detailFeedback(); got != text {
					t.Fatalf("plain acknowledgement lost: %q", got)
				}
				if layout := m.layoutDetailControls(100, 30); layout.notice != text || layout.rows != 1 {
					t.Fatal("acknowledgement missing from layout")
				}
				m.monitorSessionData[0].preview.Text = "replacement context"
				if got := m.detailFeedbackAt(m.monitorDetailSent.visibleUntil); got != "" {
					t.Fatalf("expired acknowledgement leaked into new context: %q", got)
				}
				m.monitorContextDetail = "root-two"
				m.monitorState = monitorIdle
				if got := m.detailFeedback(); got != "" {
					t.Fatal("acknowledgement leaked into another session")
				}
			})
		}
	}
}

func TestDetailControlLayoutMatchesRender(t *testing.T) {
	prompt, _ := promptTestModel()
	activity := contextTestModel()
	activity.monitorContextDetail = "root-one"
	for _, m := range []Model{approvalTestModel(), prompt, activity} {
		for _, width := range []int{20, 40, 80, 120} {
			for _, height := range []int{6, 12, 30} {
				layout := m.layoutDetailControls(width, height)
				rendered := layout.render(m, width, height, paletteFor(m.theme))
				rows := 0
				if rendered != "" {
					rows = strings.Count(rendered, "\n") + 1
				}
				if rows != layout.rows {
					t.Fatalf("%s %dx%d: layout %d rows, rendered %d", layout.kind, width, height, layout.rows, rows)
				}
			}
		}
	}
}

func TestDetailSuccessResultStartsWave(t *testing.T) {
	m := approvalTestModel()
	m, _, _ = m.monitorApprovalAction("decision:0")
	m, cmd, _ := m.monitorApprovalAction("decision:0")
	next, _ := m.Update(cmd())
	m = next.(Model)
	if !strings.HasPrefix(m.detailActivity(), strings.TrimSuffix(i18n.Text("Decision sent ..."), "...")) {
		t.Fatal("decision result did not start the wave")
	}
	p, _ := promptTestModel()
	p.focusMonitorPrompt()
	p.monitorPrompt.input.SetValue("next task")
	p, cmd, _ = p.submitMonitorPrompt()
	if cmd == nil {
		t.Fatal("missing send command")
	}
	next, _ = p.Update(cmd())
	p = next.(Model)
	if !strings.HasPrefix(p.detailActivity(), strings.TrimSuffix(i18n.Text("Text sent ..."), "...")) {
		t.Fatal("text result did not start the wave")
	}
}
