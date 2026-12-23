package ui

import (
	"maps"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/merefield/codexometer/internal/codex"
)

type monitorRowScroll struct {
	turn, request string
	kind          codex.SessionContextKind
	offset        int
	profile, used bool
}

func (m Model) rowScrollKey(s monitorSession) monitorRowScroll {
	return monitorRowScroll{turn: s.preview.TurnID, request: s.preview.RequestID,
		kind: s.preview.Kind, profile: m.hasSessionProfile(s), used: true}
}

func (m Model) partialContextScroll(s monitorSession) (int, bool) {
	scroll := m.monitorContextRows[s.id].scroll
	if !scroll.used {
		return 0, false
	}
	offset := scroll.offset
	scroll.offset = 0
	if scroll != m.rowScrollKey(s) {
		return 0, false // A new turn/request starts at its own beginning.
	}
	return offset, true
}

func contextWindow(lines []string, rows, offset, width int) ([]string, int) {
	start, end := viewportRange(len(lines), rows, offset)
	visible := lines[start:end:end]
	if end < len(lines) && len(visible) > 0 {
		visible[len(visible)-1] = ansi.Truncate(visible[len(visible)-1], max(width-1, 0), "") + "…"
	}
	return visible, start
}

// Keep the concise working preview until the user scrolls it. Its expanded
// document includes both the full commentary and the entire current command.
func (m Model) partialWorkingLines(c codex.SessionContext, width, rows int, compact, scrolled bool) []string {
	if !scrolled {
		return m.workingContextLines(c, width, rows, compact)
	}
	a := c.Activity
	var lines []string
	if a.Prose != "" {
		lines = append(m.proseLines(codex.SanitizeSessionContext(a.Prose), width), "")
	}
	lines = append(lines, ansi.Truncate(m.workingCommandTitle(a), width, "…"))
	return append(lines, sessionWebLiteralTextLines(codex.SanitizeSessionContext(a.Command), width)...)
}

func (m *Model) scrollMonitorPane(mouse tea.Mouse) bool {
	delta := verticalWheelDirection(mouse.Button)
	if delta == 0 || m.finder.include || m.newSession.open() || m.inspector.root != "" ||
		m.actionReview != nil || m.hasThreadLinkPanel() || m.scheduleUI.open || m.monitorQueue.open ||
		m.monitorQueue.compact != "" {
		return false
	}
	// Wheel handling mutates the model. Never leave this pass's rectangles
	// on it for the next click, especially after a resize or layout change.
	m.geometry = &monitorGeometryCache{}
	defer func() { m.geometry = nil }()
	g := m.monitorDashboardLayout()
	x, y := mouse.X-2, mouse.Y-g.meterY
	if m.monitorContextDetail != "" && !m.contextTargetHidden() {
		if (monitorRect{width: g.contentWidth, height: g.meterHeight}).contains(x, y) {
			if body, ok := m.monitorResultRect(m.monitorContextDetail); ok {
				m.clearMonitorHeaderFocus()
				m.scrollMonitorContext(delta * min(body.height, 3))
			}
			return true
		}
		return false
	}
	for _, pane := range m.monitorPartialContextPanes() {
		if pane.frame.contains(x, y) {
			m.scrollPartialContext(pane, g.meterY, delta)
			return true
		}
	}
	a := m.monitorArea(g.contentWidth, g.meterHeight)
	if (monitorRect{y: a.topHeight + a.gap - 1, width: a.width, height: a.graphHeight}).contains(x, y) {
		m.scrollMonitorRows(delta)
		return true
	}
	return false
}

func (m *Model) scrollPartialContext(pane monitorContextPane, meterY, delta int) {
	s, frame := pane.session, pane.frame
	width := max(frame.width-4, 1)
	rows := m.monitorPartialResultRect(pane, meterY).height
	if rows <= 0 {
		return
	}
	var total int
	switch {
	case m.hasSessionProfile(s):
		total = len(m.profileDocument(s, width))
	case m.rowContextMode(s.id) == contextWide:
		composer := s.id == m.monitorContextTarget() && !m.monitorApprovalHasOutcome() &&
			len(m.expandedApprovalButtons(frame.width, frame.height, s)) == 0 && m.monitorPromptRows(frame.width, frame.height) > 0
		total = len(m.expandedContextText(frame.width, rows, s, composer, true))
	case hasWorkingCommand(s.preview):
		total = len(m.partialWorkingLines(s.preview, width, rows, true, true))
	default:
		total = len(m.splitContextLines(s, width))
	}
	offset, _ := m.partialContextScroll(s)
	start, _ := viewportRange(total, rows, offset)
	next, _ := viewportRange(total, rows, start+delta*min(rows, 3))
	if next == offset {
		return
	}
	m.monitorContextRows = maps.Clone(m.monitorContextRows)
	if m.monitorContextRows == nil {
		m.monitorContextRows = make(map[string]rowContextState)
	}
	state := m.monitorContextRows[s.id]
	state.mode = m.rowContextMode(s.id)
	state.scroll = m.rowScrollKey(s)
	state.scroll.offset = next
	m.monitorContextRows[s.id] = state
}
