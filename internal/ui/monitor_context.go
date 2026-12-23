package ui

import (
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/merefield/codexometer/internal/codex"
	"github.com/merefield/codexometer/internal/i18n"
)

func monitorSessionAttentionLabel(s monitorSession) string {
	return i18n.Text(codex.SessionAttentionLabel(s.attention, s.preview))
}

func contextTitle(c codex.SessionContext) string {
	if c.Text == "" {
		if c.CurrentTask != "" {
			return i18n.Text("CURRENT TASK")
		}
		if c.LatestGuidance != "" {
			return i18n.Text("LATEST GUIDANCE")
		}
		return i18n.Text("NO CONTEXT")
	}
	switch c.Kind {
	case codex.SessionContextFailure:
		return i18n.Text("TURN ERROR")
	case codex.SessionContextReply:
		if c.Streaming {
			return i18n.Text("REPLY") + " // " + i18n.Text("STREAMING")
		}
		return i18n.Text("LAST REPLY")
	case codex.SessionContextQuestion:
		return i18n.Text("QUESTION")
	case codex.SessionContextApproval:
		if review := c.ActionReview(); review != nil {
			return i18n.Text(review.Title)
		}
		if c.MCPTool.Server != "" {
			return i18n.Text("MCP TOOL APPROVAL")
		}
		if c.RequiredHumanApproval {
			return i18n.Text("HUMAN APPROVAL REQUIRED")
		}
		return i18n.Text("APPROVAL REQUEST")
	default:
		return i18n.Text("LAST ACTIVITY")
	}
}

func contextTaskTitle(c codex.SessionContext) string {
	if c.Kind == codex.SessionContextReply && !c.Streaming {
		return i18n.Text("TASK")
	}
	return i18n.Text("CURRENT TASK")
}

func (s monitorSession) hasConversation() bool {
	return s.preview.HasDisplayText() || s.preview.CurrentTask != "" || s.preview.LatestGuidance != ""
}

func (m Model) rowContextTitle(s monitorSession) string {
	if !s.hasConversation() && s.progress.Kind != "" && m.sessionObservedWorking(s) {
		return i18n.Text("LAST ACTIVITY")
	}
	return contextTitle(s.preview)
}

func (m Model) emptyContextLabel(s monitorSession) string {
	if s.progress.Kind != "" && m.sessionObservedWorking(s) {
		return "LIVE // " + shortSessionID(s.id)
	}
	return i18n.Text("NO CONTEXT")
}

func (m Model) monitorCycleLabel(widths ...int) string {
	g := m.monitorDashboardLayout()
	width := m.monitorArea(g.contentWidth, g.meterHeight).readoutWidth
	if len(widths) > 0 {
		width = widths[0]
	}
	label := i18n.Text("[ C(Y)CLE ]")
	if width >= lipgloss.Width(label)+8 {
		return label
	}
	return "[Y]"
}

func (m Model) renderContextAction(id, label string, colors palette) string {
	return m.renderContextActionStyled(id, label, colors.label(), colors)
}

func (m Model) renderContextActionStyled(id, label string, s lipgloss.Style, colors palette) string {
	if m.monitorContextHover == id {
		s = s.Foreground(colors.background).Background(colors.primary)
	}
	return s.Render(label)
}

func contextActionRect(width, y int, label string) (monitorRect, bool) {
	w := lipgloss.Width(label)
	return monitorRect{x: width - w - 2, y: y, width: w, height: 1}, width >= w+8
}

// Retain the metrics width so its dismiss target never shifts. Split only the
// space previously owned by the graph; narrow terminals prioritise the text.
func (m Model) contextColumns(width int, s monitorSession) (metrics, context, graph int) {
	metrics, graph, _ = monitorSessionColumnWidths(width)
	if m.rowContextMode(s.id) == contextGraph {
		return
	}
	if graph >= 24 {
		context = graph / 2
		graph -= context + 1
	} else {
		context, graph = graph, 0
	}
	return
}

func contextAge(c codex.SessionContext) string {
	if c.At.IsZero() {
		return "--"
	}
	return compactDuration(max(time.Since(c.At), 0))
}

func (m Model) renderMonitorContextRow(width, height int, metrics string, s monitorSession, colors palette) string {
	if m.rowContextMode(s.id) == contextWide {
		_, cw, _ := monitorSessionColumnWidths(width)
		return lipgloss.JoinHorizontal(lipgloss.Top, metrics, " ", m.renderExpandedContext(cw, height, s, colors))
	}
	_, cw, gw := m.contextColumns(width, s)
	join := func(panel string) string {
		parts := []string{metrics}
		if panel != "" {
			parts = append(parts, " ", panel)
		}
		if gw > 0 {
			graph := m.renderMonitorGraphWithAction(gw, height, s.samples, i18n.Text("TOKEN BARS"), m.renderMonitorNavigation(gw, s.id, false, colors), colors)
			parts = append(parts, " ", graph)
		}
		return lipgloss.JoinHorizontal(lipgloss.Top, parts...)
	}
	if cw == 0 {
		return join("")
	}
	if _, pending := m.sessionProfile(s); pending {
		return join(m.renderSessionProfile(cw, height, s, colors))
	}
	inner := max(cw-4, 1)
	bodyRows := max(height-2, 1)
	contentRows, dots := m.monitorSplitContextBody(s, inner, bodyRows)
	// Keep the preview compact while letting its text scroll independently.
	textRows := min(contentRows, 2)
	scroll, scrolled := m.partialContextScroll(s)
	var lines []string
	working := hasWorkingCommand(s.preview)
	if working {
		lines = m.partialWorkingLines(s.preview, inner, contentRows, true, scrolled)
		textRows = contentRows
	} else {
		lines = m.splitContextLines(s, inner)
	}
	lines, _ = contextWindow(lines, textRows, scroll, inner)
	if !working && contentRows > textRows && s.preview.Source != "" {
		lines = append(lines, terminalLabel(s.preview.Source)+" // "+shortSessionID(s.preview.ThreadID)+" // "+contextAge(s.preview))
	}
	style := colors.label().Bold(!s.prosePreview())
	for i := range lines {
		lines[i] = style.Render(ansi.Truncate(lines[i], inner, ""))
	}
	if dots != "" {
		for len(lines) < bodyRows-1 {
			lines = append(lines, "")
		}
		lines = append(lines, m.renderActivity(s, inner, colors))
	}
	action := ""
	if gw == 0 {
		action = m.renderMonitorNavigation(cw, s.id, false, colors)
	}
	panel := frameSizedWithActions(cw, max(height-2, 1), m.rowContextTitle(s), action, m.renderMonitorCopy(cw, s.id, colors), strings.Join(lines, "\n"), colors.primary, colors)
	return join(panel)
}

func (s monitorSession) prosePreview() bool {
	return s.preview.Text != "" && s.preview.Text == s.preview.AssistantProse()
}

func (m Model) splitContextLines(s monitorSession, inner int) []string {
	text := codex.SanitizeSessionContext(s.preview.Text)
	if text == "" {
		text = codex.SanitizeSessionContext(s.preview.CurrentTask)
	}
	if text == "" {
		text = codex.SanitizeSessionContext(s.preview.LatestGuidance)
	}
	if text == "" {
		text = m.emptyContextLabel(s)
	}
	wrap := sessionWebTextLines
	if s.prosePreview() {
		wrap = m.proseLines
	}
	if s.preview.Kind == codex.SessionContextApproval {
		wrap = sessionWebLiteralTextLines
	}
	return wrap(text, inner)
}

func (m Model) monitorSplitContextBody(s monitorSession, width, rows int) (int, string) {
	if rows < 3 || width < 3 {
		return rows, ""
	}
	dots := m.sessionActivityDots(s)
	if dots != "" {
		rows--
	}
	return rows, dots
}

func (m Model) contextDetailSession() (monitorSession, bool) {
	for _, s := range m.monitorSessionData {
		if s.id == m.monitorContextTarget() && m.monitorSessionVisible(s) {
			return s, true
		}
	}
	return monitorSession{}, false
}

func (m Model) renderMonitorContextDetail(width, height int, colors palette) string {
	if m.monitorQueue.compact != "" {
		return m.renderCompactFollowups(width, height, colors)
	}
	if m.monitorQueue.open {
		return m.renderQueueEditor()
	}
	if m.scheduleUI.open {
		panel := m.renderScheduleDetail(width, height, colors)
		if m.dashboardLayout().footerSpacer {
			return m.withMonitorStatusLine(panel, width, "", colors)
		}
		return panel
	}
	rows := max(height-2, 1)
	layout := m.layoutDetailControls(width, height)
	page := m.detailPage(width, height, layout.rows)
	document := page.document
	lines := make([]string, len(document))
	for i, line := range document {
		lines[i] = line.render(colors)
	}
	controls := layout.render(m, width, height, colors)
	start, end := m.detailVisibleRange(len(lines), page.rows)
	bodyLines := append([]string(nil), lines[start:end]...)
	if len(page.buttons) > 0 {
		timeline := m.renderMonitorNavigationButtons(page.buttons, colors.label(), colors) + colors.dimmed().Render(page.right)
		bodyLines = append([]string{timeline}, bodyLines...)
	}
	if controls != "" {
		for len(bodyLines) < rows-layout.rows {
			bodyLines = append(bodyLines, "")
		}
		bodyLines = append(bodyLines, controls)
	}
	body := strings.Join(bodyLines, "\n")
	action := m.renderMonitorNavigation(width, m.monitorContextDetail, true, colors)
	title := m.monitorDetailTitle(width, colors)
	copyLabel, _ := m.detailFollowupFooter(width, height, layout.queueRows, colors)
	panel := frameSizedWithActions(width, rows, title, action, copyLabel, body, colors.primary, colors)
	if m.dashboardLayout().footerSpacer {
		return m.withMonitorStatusLine(panel, width, copyLabel, colors)
	}
	return panel
}

func (m Model) monitorDetailTitle(width int, colors palette) string {
	title := i18n.Text("UNKNOWN")
	if s, ok := m.contextDetailSession(); ok {
		title = i18n.Text("IDLE")
		if s.active {
			title = i18n.Text("ACTIVE")
		}
		if badge := m.renderMonitorSessionBadge(s, max(width-4, 1), colors); badge != "" {
			title = badge
		}
		if m.monitorState != monitorRunning || m.monitorError != "" {
			title = i18n.Text("STALE")
		}
		if m.hasSessionProfile(s) {
			title = i18n.Text("QUOTA THRESHOLD")
		}
		if _, historical := m.historicalContext(); historical {
			title = i18n.Text("PREVIOUS TURN") + " // " + i18n.Text("LIVE SESSION") + ": " + title
		}
		// The badge ends with a reset; the identity belongs to the frame,
		// not to the badge or the terminal's default foreground.
		title += colors.header().Render(" // " + monitorSessionIdentity(s))
	}
	return title
}

// Reserve the footer before allocating the scroll viewport. Short terminals
// drop the spacer first, preserving at least three text rows for buttons.
func monitorContextBodyLayout(height, controls int) (textRows, gap, controlY int) {
	bodyRows := max(height-2, 1)
	textRows = max(bodyRows-controls, 0)
	if controls > 0 && textRows >= 4 {
		gap = 1
		textRows--
	}
	controlY = 1 + textRows + gap // one title row, relative to the detail frame
	return
}

func (m *Model) openMonitorContext(id string) {
	for _, s := range m.monitorSessionData {
		if s.id == id && (s.hasConversation() || s.progress.Kind != "" || s.preview.Kind == codex.SessionContextApproval || m.hasSessionProfile(s) || id == m.monitorContextExpanded) && m.monitorSessionVisible(s) {
			m.setRowContext(id, contextFull)
			m.monitorReadIntent = id
			return
		}
	}
}

func (m *Model) scrollMonitorContext(delta int) {
	if delta != 0 {
		m.monitorReadIntent = m.monitorContextDetail
	}
	limit := m.monitorContextScrollLimit()
	m.monitorContextScroll = min(max(min(m.monitorContextScroll, limit)+delta, 0), limit)
}

func (m Model) monitorContextScrollLimit() int {
	g := m.monitorDashboardLayout()
	layout := m.layoutDetailControls(g.contentWidth, g.meterHeight)
	page := m.detailPage(g.contentWidth, g.meterHeight, layout.rows)
	return max(len(page.document)-page.rows, 0)
}

func (m Model) updateMonitorContextKey(key string) (Model, tea.Cmd, bool) {
	if next, cmd, handled := m.updateProfileKey(key); handled {
		return next, cmd, true
	}
	if key == "c" {
		if len(m.visibleMonitorApprovalButtons()) > 0 {
			return m.updateMonitorApprovalKey(key)
		}
		id := m.monitorContextDetail
		if id == "" && m.rowContextMode(m.monitorSelectedID) > contextGraph {
			id = m.monitorSelectedID
		}
		if next, cmd := m.activateMonitorCopy(id); cmd != nil {
			return next, cmd, true
		}
	}
	if next, cmd, handled := m.updateMonitorApprovalKey(key); handled {
		return next, cmd, true
	}
	if key == "y" {
		m.cycleMonitorContext()
		return m, nil, true
	}
	if key == "left" || key == "right" {
		delta := 1
		if key == "left" {
			delta = -1
		}
		m.changeMonitorContext("", delta)
		return m, nil, true
	}
	if key == "enter" && m.monitorContextDetail == "" {
		w, h := m.monitorPromptSize()
		if m.monitorPromptRows(w, h) > 0 && m.monitorPromptOffer().Token != "" {
			cmd := m.focusMonitorPrompt()
			return m, cmd, true
		}
	}
	if m.monitorContextDetail != "" && !m.contextTargetHidden() {
		switch key {
		case "t":
			// Theme remains visible in the global footer. Keep detail
			// open and let the standard handler apply the action and flash.
			return m, nil, false
		case "enter":
			g := m.monitorDashboardLayout()
			if m.monitorPromptRows(g.contentWidth, g.meterHeight) > 0 && m.monitorPromptOffer().Token != "" {
				cmd := m.focusMonitorPrompt()
				return m, cmd, true
			}
			return m, nil, true
		case "esc", "x":
			m.stepBackMonitorContext()
			return m, nil, true
		case "home":
			m.monitorContextScroll = 0
		case "end":
			m.scrollMonitorContext(m.monitorContextScrollLimit())
		case "up":
			if m.monitorContextScroll == 0 {
				if !m.focusMonitorAttention(false) {
					m.focusMonitorHeaderSummary()
				}
			} else {
				m.scrollMonitorContext(-1)
			}
		case "down":
			m.scrollMonitorContext(1)
		case "pgup":
			m.scrollMonitorContext(-max(m.monitorDashboardLayout().meterHeight-4, 1))
		case "pgdown":
			m.scrollMonitorContext(max(m.monitorDashboardLayout().meterHeight-4, 1))
		case "q", "ctrl+c", "tab", "shift+tab":
			m.monitorContextDetail = ""
			m.monitorContextExpanded = ""
			return m, nil, false
		default:
			return m, nil, true
		}
		return m, nil, true
	}
	if key == "esc" && (m.monitorContextExpanded != "" || m.monitorSelectedID != "" && m.rowContextMode(m.monitorSelectedID) > contextGraph) {
		m.stepBackMonitorContext()
		return m, nil, true
	}
	return m, nil, false
}

func (m Model) monitorContextAt(x, y int) string {
	return m.monitorContextHitTester()(x, y)
}

// Reuse geometry only while probing one unchanged screen. Live input starts
// a new pass so a resize, telemetry update or approval expiry cannot reuse it.
func (m Model) monitorContextHitTester() func(x, y int) string {
	m.geometry = &monitorGeometryCache{}
	return m.monitorContextAtInPass
}

func (m Model) monitorContextAtInPass(x, y int) string {
	if m.meterView != viewMonitor || m.loading && len(m.snapshot.Meters()) == 0 {
		return ""
	}
	if hit := m.monitorFilterAt(x, y); hit != "" {
		return hit
	}
	if hit := m.monitorAttentionAt(x, y); hit != "" {
		return hit
	}
	g := m.monitorDashboardLayout()
	if m.monitorContextDetail == "" || m.contextTargetHidden() {
		a := m.monitorArea(g.contentWidth, g.meterHeight)
		if y < g.meterY+a.topHeight+a.gap-1 {
			if y == g.meterY {
				return m.monitorNavigationHit(a.readoutWidth, "", false, x-2, 0)
			}
			return ""
		}
	}
	if id := m.compactFollowupAt(x, y); id != "" {
		return "followups:" + id
	}
	if hit := m.monitorQueueAt(x, y); hit != "" {
		return hit
	}
	if b, hit := m.scheduleButtonAt(x, y); hit {
		if b.enabled {
			return "schedule:" + b.key
		}
		return "schedule:disabled"
	}
	x -= 2
	y -= g.meterY
	if hit := m.monitorCopyAt(x, y); hit != "" {
		return hit
	}
	if m.monitorContextDetail != "" && !m.contextTargetHidden() {
		if !m.monitorCommands.open && !m.monitorQueue.open && !m.scheduleUI.open {
			if hit := monitorNavigationButtonsHit(m.historyNavigationButtons(g.contentWidth, g.meterHeight), x, y); hit != "" {
				return hit
			}
		}
		if hit := m.monitorNavigationHit(g.contentWidth, m.monitorContextDetail, true, x, y); hit != "" {
			return hit
		}
		if m.monitorPromptOffer().Token != "" {
			if controls := m.layoutDetailControlsBase(g.contentWidth, g.meterHeight); controls.kind == "prompt" &&
				m.monitorPromptHit(g.contentWidth, g.meterHeight, controls.rows, x, y) {
				return "prompt"
			}
		}
		if s, ok := m.contextDetailSession(); ok {
			if hit := monitorButtonAt(m.profileButtons(g.contentWidth, g.meterHeight, s), g.meterHeight, x, y); hit != "" {
				return hit
			}
		}
		approvalButtons := m.geometry.approvalButtons.at(g.contentWidth, g.meterHeight, m.monitorApprovalButtons)
		if hit := monitorButtonAt(approvalButtons, g.meterHeight, x, y); hit != "" {
			return hit
		}
		if r, ok := contextActionRect(g.contentWidth, 0, monitorDismissLabel); ok && r.contains(x, y) {
			return "close"
		}
		if x >= 0 && x < g.contentWidth && y >= 0 && y < g.meterHeight {
			if x < g.contentWidth/2 {
				return "less:" + m.monitorContextDetail
			}
			return "more:" + m.monitorContextDetail
		}
		return ""
	}
	a := m.monitorArea(g.contentWidth, g.meterHeight)
	if hit := m.expandedContextAt(x, y); hit != "" {
		return hit
	}
	sessions, heights, _ := m.monitorSessionPage(a.graphHeight)
	rowY := a.topHeight + a.gap - 1
	mw, rightWidth, _ := monitorSessionColumnWidths(a.width)
	for i, s := range sessions {
		if y < rowY || y >= rowY+heights[i] {
			rowY += heights[i]
			continue
		}
		badge := m.renderMonitorSessionBadge(s, max(mw-4, 1), paletteFor(m.theme))
		if badge != "" && y == rowY+1 && x >= 2 && x < 2+lipgloss.Width(badge) && x < mw-2 {
			if m.sessionTriggerStatus(s) {
				return "attention-trigger:" + s.id
			}
			return "badge:" + s.id
		}
		boxX, boxWidth := mw+1, rightWidth
		if m.rowContextMode(s.id) == contextSplit {
			_, cw, gw := m.contextColumns(a.width, s)
			if gw > 0 {
				boxX += cw + 1
				boxWidth = gw
			}
		}
		if m.rowContextMode(s.id) != contextGraph {
			_, cw, _ := monitorSessionColumnWidths(a.width)
			if m.rowContextMode(s.id) == contextSplit {
				_, cw, _ = m.contextColumns(a.width, s)
			}
			if hit := monitorButtonAt(m.profileButtons(cw, heights[i], s), heights[i], x-mw-1, y-rowY); hit != "" {
				return hit
			}
		}
		navigation := m.monitorNavigationButtons(boxWidth, s.id, false)
		if m.rowContextMode(s.id) == contextWide {
			navigation = m.expandedContextNavigation(boxWidth, heights[i], s)
		}
		if hit := monitorNavigationButtonsHit(navigation, x-boxX, y-rowY); hit != "" {
			return hit
		}
		// Controls above take priority; the rest of this row's detail/graph
		// surface adjusts only this session, including when it is not selected.
		if x >= mw+1 && x < mw+1+rightWidth {
			if x-(mw+1) < rightWidth/2 {
				return "less:" + s.id
			}
			return "more:" + s.id
		}
		return ""
	}
	return ""
}

func (m Model) updateMonitorContextMouse(msg tea.MouseMsg) (Model, tea.Cmd, bool) {
	mouse := msg.Mouse()
	if _, wheel := msg.(tea.MouseWheelMsg); wheel && m.scrollMonitorPane(mouse) {
		return m, nil, true
	}
	_, click := msg.(tea.MouseClickMsg)
	m.monitorContextHover = m.monitorContextAt(mouse.X, mouse.Y)
	if click && mouse.Button == tea.MouseLeft && m.monitorContextHover != "" {
		if m.monitorContextHover != "session-up" && m.monitorContextHover != "session-down" {
			m.clearMonitorHeaderFocus()
		}
		if m.activateMonitorFilter(m.monitorContextHover) {
			return m, nil, true
		}
		if id, ok := strings.CutPrefix(m.monitorContextHover, "copy:"); ok {
			next, cmd := m.activateMonitorCopy(id)
			return next, cmd, true
		}
		if strings.HasPrefix(m.monitorContextHover, "profile-") {
			id := strings.TrimPrefix(m.monitorContextHover, "profile-apply:")
			return m.profileAction(m.monitorContextHover, m.profileArmed(id))
		}
		if strings.HasPrefix(m.monitorContextHover, "decision:") {
			return m.monitorApprovalAction(m.monitorContextHover)
		}
		switch m.monitorContextHover {
		case "resume-picker":
			cmd := m.openResumePicker()
			return m, cmd, true
		case "finder":
			cmd := m.focusFinder()
			return m, cmd, true
		case "navigation-disabled":
			return m, nil, true
		case "session-up":
			if !m.monitorFilterKey("up") {
				m.selectMonitorSession(-1)
			}
		case "session-down":
			if !m.monitorFilterKey("down") {
				m.selectMonitorSession(1)
			}
		case "prompt":
			m.showLiveMonitorHistory()
			cmd := m.focusMonitorPrompt()
			return m, cmd, true
		case "cycle":
			m.cycleMonitorContext()
		case "close":
			m.stepBackMonitorContext()
		case "history:previous":
			m.moveMonitorHistory(-1)
		case "history:next":
			m.moveMonitorHistory(1)
		case "history:live":
			m.showLiveMonitorHistory()
			m.monitorReadIntent = m.monitorContextDetail
		default:
			if page, ok := strings.CutPrefix(m.monitorContextHover, "attention-next:"); ok {
				m.monitorAttentionPage, _ = strconv.Atoi(page)
			} else if strings.HasPrefix(m.monitorContextHover, "attention:") || strings.HasPrefix(m.monitorContextHover, "attention-profile:") {
				m.openMonitorAttention(m.monitorContextHover)
			} else if id, ok := strings.CutPrefix(m.monitorContextHover, "badge:"); ok {
				m.setRowContext(id, contextFull)
				m.showLiveMonitorHistory()
				m.monitorReadIntent = id
				row := m.monitorContextRows[id]
				row.review = "context"
				m.monitorContextRows[id] = row
			} else if id, ok := strings.CutPrefix(m.monitorContextHover, "detail:"); ok {
				m.openMonitorContext(id)
			} else if id, ok := strings.CutPrefix(m.monitorContextHover, "less:"); ok {
				m.changeMonitorContext(id, -1)
			} else if id, ok := strings.CutPrefix(m.monitorContextHover, "more:"); ok {
				m.changeMonitorContext(id, 1)
			}
		}
		return m, nil, true
	}
	return m, nil, false
}
