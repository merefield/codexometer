package ui

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/merefield/codexometer/internal/codex"
	"github.com/merefield/codexometer/internal/i18n"
)

type monitorRect struct {
	x      int
	y      int
	width  int
	height int
}

func (r monitorRect) contains(x, y int) bool {
	return x >= r.x && x < r.x+r.width && y >= r.y && y < r.y+r.height
}

type monitorView struct {
	view         string
	resetRect    monitorRect
	closeAllRect monitorRect
}

type monitorGeometry struct {
	attention      []monitorNavigationButton
	attentionRows  int
	finderRows     int
	width          int
	height         int
	gap            int
	topHeight      int
	graphHeight    int
	readoutWidth   int
	resetRect      monitorRect
	closeAllRect   monitorRect
	clearCheckRect monitorRect
	newRect        monitorRect
}

const monitorDismissLabel = "[×]"

func layoutMonitorArea(width, height int, newButton ...bool) monitorGeometry {
	width = max(width, 1)
	height = max(height, 1)
	gap := 1
	topHeight := min(max(height/5, 5), 8)
	if height < 10 {
		topHeight = max(height/2, 3)
	}
	graphHeight := max(height-topHeight-gap, 1)

	// Fit the full group only when its shortcut labels have room. On very
	// narrow terminals keep the existing controls and leave Clear Check on K.
	controlsWidth := min(max(width/4, 22), max(width*2/5, 3))
	showNew := len(newButton) > 0 && newButton[0] && width >= 27
	showClear := width >= 43 && (!showNew || width >= 46)
	count := 2
	if showClear {
		count++
		controlsWidth = min(max(width/3+5, 34), width*2/5)
	}
	if showNew {
		count++
		controlsWidth = min(max(width/3, 30), width/2)
		if showClear {
			controlsWidth = min(max(width*2/5, 42), width/2)
		}
	}
	buttonWidth := max((controlsWidth-(count-1)*gap)/count, 1)
	// Give spare cells to the readout rather than widening individual buttons.
	readoutWidth := max(width-count*(buttonWidth+gap), 1)
	if height >= 12 {
		topHeight = min(monitorSummaryHeight(readoutWidth), height-7)
		graphHeight = max(height-topHeight-gap, 1)
	}
	a := monitorGeometry{
		width:        width,
		height:       height,
		gap:          gap,
		topHeight:    topHeight,
		graphHeight:  graphHeight,
		readoutWidth: readoutWidth,
	}
	x := readoutWidth + gap
	next := func() monitorRect {
		r := monitorRect{x: x, width: buttonWidth, height: topHeight}
		x += buttonWidth + gap
		return r
	}
	a.resetRect, a.closeAllRect = next(), next()
	if showClear {
		a.clearCheckRect = next()
	}
	if showNew {
		a.newRect = next()
	}
	return a
}

func (m Model) renderMonitorArea(width, height int, colors palette) monitorView {
	if m.actionReview != nil {
		return monitorView{view: m.renderActionReview(width, height, colors)}
	}
	if m.hasThreadLinkPanel() {
		return monitorView{view: m.renderThreadLinks(width, height, colors)}
	}
	if m.newSession.open() && !m.finder.include {
		return monitorView{view: m.renderNewSession(width, height, colors)}
	}
	if m.inspector.root != "" {
		return monitorView{view: m.renderSessionInspector(width, height, colors)}
	}
	if m.monitorQueue.compact != "" && m.monitorContextDetail == "" {
		return monitorView{view: m.renderCompactFollowups(width, height, colors)}
	}
	if m.monitorContextDetail != "" && !m.contextTargetHidden() {
		summary, rows, buttons := m.monitorDetailHeader(width, height)
		var parts []string
		if summary > 0 {
			parts = append(parts, m.renderMonitorSummary(width, summary, colors, false))
		}
		if rows > 0 {
			parts = append(parts, m.renderMonitorAttention(width, rows, buttons, colors))
		}
		parts = append(parts, m.renderMonitorContextDetail(width, height-summary-rows, colors))
		return monitorView{view: strings.Join(parts, "\n")}
	}
	layout := m.monitorArea(width, height)

	readout := m.renderMonitorReadout(layout.readoutWidth, layout.topHeight, colors)
	resetLabel := fitMonitorButtonLabel(layout.resetRect, i18n.Text("(Z)ERO"), "0 (Z)", "0\n(Z)", "(Z)", "Z")
	resetButton := m.renderMonitorButton(layout.resetRect.width, layout.topHeight, resetLabel, footerButtonMonitorReset, m.monitorResetEnabled(), colors)
	closeAllLabel := fitMonitorButtonLabel(layout.closeAllRect, i18n.Text("CL(O)SE\nALL"), "[××]\n(O)", "××\n(O)", "×\nO", "(O)", "O")
	if m.monitorCloseAllArmed() {
		closeAllLabel = fitMonitorButtonLabel(layout.closeAllRect, i18n.Text("C(O)NFIRM")+"\nEsc", "(O)?\nEsc", "(O)\nEsc", "?\nO", "(O)", "O")
	}
	closeAllButton := m.renderMonitorButton(layout.closeAllRect.width, layout.topHeight, closeAllLabel, footerButtonMonitorCloseAll, m.monitorCloseAllEnabled(), colors)
	top := lipgloss.JoinHorizontal(lipgloss.Top, readout, strings.Repeat(" ", layout.resetRect.x-layout.readoutWidth), resetButton, strings.Repeat(" ", layout.closeAllRect.x-layout.resetRect.x-layout.resetRect.width), closeAllButton)
	if r := layout.clearCheckRect; r.width > 0 {
		full := i18n.Text("CLEAR CHEC(K)")
		label := fitMonitorButtonLabel(r, full, strings.Replace(full, " ", "\n", 1), "CHK\n(K)", "(K)", "K")
		if m.monitorBulkDismissArmed(true) {
			label = fitMonitorButtonLabel(r, i18n.Text("CONFIRM (K)")+"\nEsc", "(K)?\nEsc", "(K)\nEsc", "(K)", "K")
		}
		button := m.renderMonitorButton(r.width, r.height, label, footerButtonMonitorClearCheck, m.monitorClearCheckEnabled(), colors)
		top = lipgloss.JoinHorizontal(lipgloss.Top, top, " ", button)
	}
	if layout.newRect.width > 0 {
		full := i18n.Text("(N)EW SESSION")
		label := fitMonitorButtonLabel(layout.newRect, full, strings.Replace(full, " ", "\n", 1), "(N)", "N")
		button := m.renderMonitorButton(layout.newRect.width, layout.topHeight, label, footerButtonMonitorNew, true, colors)
		top = lipgloss.JoinHorizontal(lipgloss.Top, top, " ", button)
	}
	parts := []string{top}
	if layout.attentionRows > 0 {
		parts = append(parts, m.renderMonitorAttention(width, layout.attentionRows, layout.attention, colors))
	}
	if layout.finderRows > 0 {
		parts = append(parts, m.renderSessionFinder(width, layout.finderRows, colors))
	}
	if layout.graphHeight > 0 {
		parts = append(parts, m.renderMonitorSessions(layout.width, layout.graphHeight, colors))
	}
	view := lipgloss.JoinVertical(lipgloss.Left, parts...)
	if padding := layout.height - lipgloss.Height(view); padding > 0 {
		view += strings.Repeat("\n", padding)
	}

	return monitorView{
		view: view, resetRect: layout.resetRect, closeAllRect: layout.closeAllRect,
	}
}

func fitMonitorButtonLabel(r monitorRect, labels ...string) string {
	for _, label := range labels {
		if lipgloss.Width(label)+2 <= r.width && lipgloss.Height(label)+2 <= r.height {
			return label
		}
	}
	return ""
}

func (m Model) renderMonitorReadout(width, height int, colors palette) string {
	return m.renderMonitorSummary(width, height, colors, true)
}

func (m Model) renderMonitorSummary(width, height int, colors palette, navigation bool) string {
	state := i18n.Text("STARTING")
	hint := i18n.Text("INITIALIZING LOCAL SESSION MONITOR")
	switch m.monitorState {
	case monitorStarting:
		state, hint = i18n.Text("STARTING"), i18n.Text("SCANNING LOCAL CODEX TELEMETRY")
	case monitorRunning:
		state, hint = i18n.Text("MONITORING ●"), i18n.Format("LIVE LOCAL SESSIONS %d", m.monitorSessions)
	case monitorResetting:
		state, hint = i18n.Text("ZEROING"), i18n.Text("ESTABLISHING A FRESH BASELINE")
	}
	if m.monitorError != "" {
		state, hint = i18n.Text("NO TOKEN SIGNAL"), m.monitorError
	}

	elapsed := m.monitorElapsed(time.Now())

	stateColor := colors.primary
	if m.monitorState == monitorRunning {
		stateColor = m.monitorIndicatorColor(colors)
	}
	if m.monitorError != "" {
		stateColor = colors.danger
	}
	innerWidth := max(width-4, 1)
	lines := m.monitorSummaryLines(innerWidth, max(height-3, 1), colors)
	// Extremely short/narrow panes may not fit every category. Never let the
	// summary enlarge its frame and push session controls outside the viewport.
	lines = lines[:min(len(lines), max(height-2, 1))]
	status := " // " + i18n.Format("ELAPSED %s  //  AVG TOK/MIN %s", formatElapsed(elapsed), formatTokens(m.monitorAverageRate))
	if m.monitorError != "" {
		status = " // " + terminalLabel(hint)
	}
	if m.monitorError == "" && m.quota.scanError != "" {
		status = " // " + terminalLabel(m.quota.scanError)
		stateColor = colors.warning
	}
	if len(lines) < height-2 {
		lines = append(lines, ansi.Truncate(lipgloss.NewStyle().Bold(true).Foreground(stateColor).Render(state)+colors.dimmed().Render(status), innerWidth, ""))
	}
	action := ""
	if navigation {
		action = m.renderMonitorNavigation(width, "", false, colors)
	}
	title := i18n.Text("SESSION TOTALS")
	if m.monitorSummaryFocused {
		title += " // ← →"
	}
	return frameSizedWithTitleAction(width, max(height-2, 1), title, action, strings.Join(lines, "\n"), colors.primary, colors)
}

func (m Model) renderMonitorButton(width, height int, label string, id footerButtonID, enabled bool, colors palette) string {
	border := colors.dim
	foreground := colors.dim
	if enabled {
		border = colors.primary
		foreground = colors.primary
	}
	style := lipgloss.NewStyle().
		Width(width).
		Height(height).
		Align(lipgloss.Center).
		AlignVertical(lipgloss.Center).
		Border(lipgloss.RoundedBorder()).
		BorderForeground(border).
		Foreground(foreground).
		Background(colors.background)
	if id == m.hoveredButton && enabled {
		style = style.Bold(true).Foreground(colors.accent).BorderForeground(colors.accent)
	}
	if id == m.flashedButton {
		style = style.Bold(true).Foreground(colors.background).Background(colors.primary).BorderForeground(colors.primary)
	}
	return withDefaultBackground(style.BorderBackground(colors.background).Render(label), style.GetBackground())
}

func (m Model) renderMonitorGraph(width, height int, colors palette) string {
	return m.renderMonitorGraphSamples(width, height, m.monitorSamples, i18n.Text("LOCAL TOKEN BARS"), colors)
}

func (m Model) renderMonitorSessions(width, height int, colors palette) string {
	visible, rowHeights, pageLabel := m.monitorSessionPage(height)
	if len(visible) == 0 {
		if m.monitorFilter != monitorFilterAll || m.finder.liveQuery() != "" {
			message := ansi.Truncate(i18n.Text("NO RESULTS MATCH THE ACTIVE FILTER"), max(width-4, 1), "…")
			return frameSized(width, max(height-2, 1), i18n.Text("SESSIONS"), colors.dimmed().Render(message), colors.primary, colors)
		}
		return m.renderMonitorGraph(width, height, colors)
	}
	rows := make([]string, 0, len(visible))
	for index, session := range visible {
		rowPageLabel := ""
		if index == len(visible)-1 {
			rowPageLabel = pageLabel
		}
		rows = append(rows, m.renderMonitorSessionRow(width, rowHeights[index], session, rowPageLabel, colors))
	}
	view := strings.Join(rows, "\n")
	if padding := height - lipgloss.Height(view); padding > 0 {
		view += strings.Repeat("\n", padding)
	}
	return view
}

// Dismiss, copy, navigation and inline controls all probe the same rows.
// Share the filtered page only within one render or hit-test pass.
type monitorPage struct {
	height  int
	rows    []monitorSession
	heights []int
	label   string
}

func (m Model) monitorSessionPage(height int) ([]monitorSession, []int, string) {
	if height <= 0 {
		return nil, nil, ""
	}
	if m.geometry != nil && m.geometry.page.height == height {
		page := &m.geometry.page
		return page.rows, page.heights, page.label
	}
	visible := make([]monitorSession, 0, len(m.monitorSessionData))
	for _, session := range m.monitorSessionData {
		if m.monitorSessionInList(session) {
			visible = append(visible, session)
		}
	}
	if len(visible) == 0 {
		return nil, nil, ""
	}

	// Every row needs a title, body, and bottom border. When the terminal is too
	// short, show a scrollable window and report its position.
	visibleCount := len(visible)
	rowCount := min(visibleCount, max(height/3, 1))
	start := min(max(m.monitorScroll, 0), max(visibleCount-rowCount, 0))
	// Keep the expanded target on screen as new sessions arrive. It never
	// follows a newer approval to a different row implicitly.
	if m.monitorContextExpanded != "" && !m.contextTargetHidden() {
		for i, s := range visible {
			if s.id == m.monitorContextExpanded {
				if i < start {
					start = i
				}
				if i >= start+rowCount {
					start = i - rowCount + 1
				}
				break
			}
		}
	}
	visible = visible[start : start+rowCount]
	pageLabel := ""
	if rowCount < visibleCount {
		pageLabel = i18n.Format("ROWS %d-%d/%d", start+1, start+rowCount, visibleCount)
	}
	// Joining framed rows with a newline adds no blank row. Allocate the full
	// height so no row falls below the three lines its frame actually renders.
	rowHeights := distributeSpace(max(height, rowCount), rowCount)
	if rowCount > 1 && height >= 3*rowCount {
		for selected, row := range visible {
			if row.id != m.monitorSelectedID {
				continue
			}
			// Give selection twice the normal share without dropping another
			// row below its title, body and bottom border, or changing paging.
			selectedHeight := min(2*height/(rowCount+1), height-3*(rowCount-1))
			others := distributeSpace(height-selectedHeight, rowCount-1)
			for i, j := 0, 0; i < rowCount; i++ {
				if i == selected {
					rowHeights[i] = selectedHeight
				} else {
					rowHeights[i] = others[j]
					j++
				}
			}
			break
		}
	}
	if m.geometry != nil {
		m.geometry.page = monitorPage{height, visible, rowHeights, pageLabel}
	}
	return visible, rowHeights, pageLabel
}

func (m Model) renderMonitorSessionRow(width, height int, session monitorSession, pageLabel string, colors palette) string {
	rowColors := colors
	if session.id == m.monitorSelectedID || session.id == m.monitorContextExpanded {
		rowColors.primary = colors.accent
	}
	metricsWidth, _, ok := monitorSessionColumnWidths(width)
	if !ok {
		return m.renderMonitorGraphSamples(width, height, session.samples, i18n.Text("TOKENS"), rowColors)
	}
	metrics := m.renderMonitorSessionMetrics(metricsWidth, height, session, pageLabel, rowColors)
	return m.renderMonitorContextRow(width, height, metrics, session, rowColors)
}

func monitorNeedsAttention(attention codex.SessionAttention) bool {
	return codex.SessionNeedsAttention(attention)
}

func monitorSessionColumnWidths(width int) (int, int, bool) {
	const gap = 1
	if width <= gap+1 {
		return 0, width, false
	}
	available := max(width-gap, 2)
	// Keep rows aligned and give spare space to context/graphs. All rendering
	// and hit targets share this split, including the inline composer/menus.
	metricsWidth := min(max(available/3, 1), 40)
	return metricsWidth, max(available-metricsWidth, 1), true
}

func (m Model) renderMonitorSessionMetrics(width, height int, session monitorSession, pageLabel string, colors palette) string {
	return m.renderSessionMetrics(width, height, session, pageLabel, colors, nil)
}

func (m Model) renderSessionMetrics(width, height int, session monitorSession, pageLabel string, colors palette, target *monitorRect) string {
	title := i18n.Text("SESSION // ") + shortSessionID(session.id)
	if session.workingDirectory != "" {
		title = shortSessionID(session.id) + " // " + codex.SessionDirectoryDisplay(strings.ToUpper(codex.SessionDirectoryBase(session.workingDirectory)))
	}
	if session.name != "" {
		title = shortSessionID(session.id) + " // " + terminalLabel(session.name)
	}
	if session.unattributed {
		title = "UNATTRIBUTED // INTERNAL"
	}
	total := max(session.latest-session.baseline, int64(0))
	status := i18n.Text("IDLE")
	if session.active {
		status = i18n.Text("ACTIVE")
	}
	if session.attention != codex.SessionAttentionNone {
		status = monitorAttentionStatus(session.attention)
	}
	if m.monitorError != "" || m.monitorState != monitorRunning {
		status = i18n.Text("STALE")
	}
	innerWidth := max(width-4, 1)
	memberLabel := ""
	if session.agentCount > 0 {
		memberLabel = fmt.Sprintf("%d %s", session.agentCount, plural(session.agentCount, "AGENT", "AGENTS"))
	}
	if session.unattributed {
		memberLabel = "UNLINKED ACTIVITY"
	}
	bodyRows := max(height-2, 1)
	_, canInspect := m.fetcher.(codex.SessionAgentClient)
	inspectAgents := canInspect && !session.unattributed && session.agentCount > 0 && m.monitorError == "" && m.monitorState == monitorRunning && innerWidth >= lipgloss.Width(memberLabel)+2
	share := m.monitorSessionShare(total)
	usageLine := i18n.Format("%s TOKENS // %.0f%% LOCAL", formatTokens(total), share*100)
	lines := make([]string, 0, bodyRows)
	badge := m.renderMonitorSessionBadge(session, innerWidth, colors)
	if badge != "" {
		lines = append(lines, badge)
	} else {
		lines = append(lines, colors.label().Bold(true).Render(ansi.Truncate(status, innerWidth, "")))
	}
	fields, selectedFields := m.monitorPriorityFields(session)
	agentField := fmt.Sprintf("%d agents", session.agentCount)
	appendAgentTarget := func() {
		if len(lines) >= bodyRows {
			return
		}
		label := "[" + memberLabel + "]"
		if target != nil {
			*target = monitorRect{x: 2, y: len(lines) + 1, width: lipgloss.Width(label), height: 1}
		}
		lines = append(lines, colors.label().Foreground(colors.primary).Render(label))
	}
	for _, field := range fields {
		if len(lines) < bodyRows {
			if inspectAgents && field == agentField {
				appendAgentTarget()
			} else {
				lines = append(lines, colors.label().Bold(true).Render(ansi.Truncate(field, innerWidth, "…")))
			}
		}
	}
	if goal := m.monitorGoalStatus(session, innerWidth, colors); goal != "" && len(lines) < bodyRows {
		lines = append(lines, ansi.Truncate(goal, innerWidth, "…"))
	}
	appendPriority := func(value string) {
		if value != "" && len(lines) < bodyRows {
			lines = append(lines, colors.label().Bold(true).Render(ansi.Truncate(value, innerWidth, "")))
		}
	}
	if !selectedFields["used-tokens"] {
		appendPriority(usageLine)
	}
	appendLine := func(value string) {
		if value != "" && len(lines) < bodyRows {
			lines = append(lines, colors.dimmed().Render(ansi.Truncate(value, innerWidth, "")))
		}
	}
	model := formatMonitorSessionModel(session)
	if !selectedFields["model"] && !selectedFields["model-with-reasoning"] {
		appendPriority(model)
	}
	if inspectAgents && !selectedFields["agents"] {
		appendAgentTarget()
	}
	priorityRows := len(lines)
	switch session.preview.Reviewer {
	case "user":
		appendLine(i18n.Text("DEFAULT REVIEW // HUMAN"))
	case "auto_review":
		appendLine(i18n.Text("DEFAULT REVIEW // AUTO"))
	}
	if estimate := m.monitorSessionQuotaEstimate(share); estimate != "" {
		appendLine(estimate)
	}
	if session.name != "" && !selectedFields["current-dir"] {
		appendLine(codex.SessionDirectoryDisplay(session.workingDirectory))
	}
	if !inspectAgents && !selectedFields["agents"] {
		appendLine(memberLabel)
	}
	appendLine(formatMonitorCallActivity(session, time.Now()))
	if session.latestTTFTOK || session.peakTTFTOK {
		appendLine(formatMonitorTTFT(session))
	}
	if session.latestOutputOK || session.peakOutputOK {
		appendLine(formatMonitorOutput(session))
	}
	appendLine(i18n.Text("AVG TOK/MIN ") + formatTokens(session.averageRate))
	pageAction := ""
	if pageLabel != "" {
		if len(lines) > priorityRows {
			lines[len(lines)-1] = colors.dimmed().Render(ansi.Truncate(pageLabel+" // PGUP/PGDN", innerWidth, ""))
		} else {
			pageAction = colors.dimmed().Render(ansi.Truncate(pageLabel, max(width-4, 0), "…"))
		}
	}
	if m.compactFollowups() {
		_, rightWidth, _ := monitorSessionColumnWidths(m.dashboardLayout().contentWidth)
		if label := m.rowFollowupBadge(width, height, rightWidth, session); label != "" {
			pageAction = m.renderFollowupBadge(session.id, label, colors)
		}
	}
	borderColor := colors.primary
	if monitorNeedsAttention(session.attention) && session.id != m.monitorSelectedID {
		borderColor = colors.warning
	}
	action := ""
	if _, ok := monitorSessionDismissRect(width, 0); ok {
		action = m.renderMonitorSessionDismiss(session.id, colors)
	}
	return frameSizedWithActions(width, max(height-2, 1), title, action, pageAction, strings.Join(lines, "\n"), borderColor, colors)
}

func formatMonitorSessionModel(session monitorSession) string {
	s := session.modelSettings
	if strings.TrimSpace(s.Model) == "" {
		return ""
	}
	parts := []string{terminalLabel(s.Model)}
	if s.ReasoningEffort != "" {
		parts = append(parts, terminalLabel(s.ReasoningEffort))
	}
	switch strings.ToLower(s.ServiceTier) {
	case "fast", "priority":
		parts = append(parts, "fast")
	case "", "default", "standard":
	default:
		parts = append(parts, terminalLabel(s.ServiceTier))
	}
	return strings.Join(parts, " ")
}

func (m Model) renderMonitorSessionDismiss(id string, colors palette) string {
	label := monitorDismissLabel
	if m.monitorSelectedID == id {
		label = "[X]"
	}
	style := lipgloss.NewStyle().Foreground(colors.dim).Background(colors.background)
	if m.monitorSelectedID == id {
		style = style.Bold(true).Foreground(colors.accent)
	}
	if m.monitorDismissHover == id {
		style = style.Bold(true).Foreground(colors.accent)
	}
	if m.monitorDismissFlash == id {
		style = style.Bold(true).Foreground(colors.background).Background(colors.primary)
	}
	return style.Render(label)
}

func monitorSessionDismissRect(metricsWidth, rowY int) (monitorRect, bool) {
	const minimumTitleWidth = 2
	labelWidth := lipgloss.Width(monitorDismissLabel)
	if metricsWidth < labelWidth+6+minimumTitleWidth {
		return monitorRect{}, false
	}
	return monitorRect{x: metricsWidth - labelWidth - 2, y: rowY, width: labelWidth, height: 1}, true
}

func (m Model) renderMonitorSessionBadge(session monitorSession, width int, colors palette) string {
	badgeLabel := ""
	trigger := m.sessionTriggerStatus(session)
	if trigger {
		badgeLabel = i18n.Text("TRIGGER SET")
	} else if session.attention != codex.SessionAttentionNone {
		badgeLabel = monitorSessionAttentionLabel(session)
	} else if m.sessionObservedWorking(session) {
		badgeLabel = i18n.Text("WORKING")
		if session.preview.AutoReview.Active() {
			badgeLabel = i18n.Text("AUTO REVIEWING")
		}
	}
	if badgeLabel != "" {
		badgeColor := colors.primary
		if monitorNeedsAttention(session.attention) {
			badgeColor = colors.warning
		} else if session.attention == codex.SessionAttentionNone && !trigger {
			badgeColor = colors.success
		} else if session.id != "" && (session.id == m.monitorSelectedID || session.id == m.monitorContextExpanded) {
			// Selection accents the frame, not the meaning of the status badge.
			badgeColor = paletteFor(m.theme).primary
		}
		badge := lipgloss.NewStyle().Bold(true).Foreground(colors.background).Background(badgeColor)
		if session.attention == codex.SessionAttentionComplete && session.readState.Known() && !session.readState.Unread && !trigger {
			badge = colors.dimmed()
		}
		if m.monitorContextHover == "badge:"+session.id || (m.sessionTriggerStatus(session) && m.monitorContextHover == "attention-trigger:"+session.id) {
			badge = badge.Underline(true)
		}
		ball := "●"
		if session.attention == codex.SessionAttentionNone && !trigger && m.phase%2 == 1 {
			ball = " " // Blink only WORKING, reserving its cell to avoid layout movement.
		}
		return badge.Render(ansi.Truncate(" "+ball+" "+badgeLabel+" ", width, ""))
	}
	return ""
}

func monitorAttentionStatus(attention codex.SessionAttention) string {
	switch attention {
	case codex.SessionAttentionComplete:
		return i18n.Text("TURN COMPLETE")
	case codex.SessionAttentionApproval:
		return i18n.Text("APPROVAL")
	case codex.SessionAttentionCheck:
		return i18n.Text("CHECK")
	case codex.SessionAttentionError:
		return i18n.Text("TURN FAILED")
	default:
		return i18n.Text("INPUT")
	}
}

func formatMonitorCallActivity(session monitorSession, now time.Time) string {
	last := "--"
	if !session.lastCallAt.IsZero() {
		last = formatMonitorAge(now.Sub(session.lastCallAt)) + " AGO"
	}
	return i18n.Format("CALLS %d // LAST %s", session.modelCalls, last)
}

func formatMonitorTTFT(session monitorSession) string {
	latest := "N/A"
	if session.latestTTFTOK {
		latest = formatMonitorLatency(session.latestTTFT)
	}
	peak := "N/A"
	if session.peakTTFTOK {
		peak = formatMonitorLatency(session.peakTTFT)
	}
	return "TTFT " + latest + i18n.Text(" // PEAK ") + peak
}

func formatMonitorOutput(session monitorSession) string {
	latest := "N/A"
	if session.latestOutputOK {
		latest = formatTokens(session.latestOutput)
	}
	peak := "N/A"
	if session.peakOutputOK {
		peak = formatTokens(session.peakOutput)
	}
	return i18n.Text("LAST OUT ") + latest + i18n.Text(" // PEAK ") + peak
}

func formatMonitorAge(duration time.Duration) string {
	if duration < 0 {
		duration = 0
	}
	seconds := int(math.Ceil(duration.Seconds()))
	switch {
	case seconds < 60:
		return fmt.Sprintf("%dS", seconds)
	case seconds < 3600:
		return fmt.Sprintf("%dM%02dS", seconds/60, seconds%60)
	default:
		return fmt.Sprintf("%dH%02dM", seconds/3600, seconds/60%60)
	}
}

func formatMonitorLatency(duration time.Duration) string {
	if duration < 0 {
		duration = 0
	}
	if duration < time.Second {
		return fmt.Sprintf("%dMS", duration.Milliseconds())
	}
	if duration < time.Minute {
		return strings.TrimSuffix(fmt.Sprintf("%.1f", duration.Seconds()), ".0") + "S"
	}
	return fmt.Sprintf("%dM%02dS", int(duration/time.Minute), int(duration/time.Second)%60)
}

func (m Model) monitorRecordedTokens() int64 {
	if m.monitorStartedAt.IsZero() || m.monitorLatest < m.monitorBaseline {
		return 0
	}
	return m.monitorLatest - m.monitorBaseline
}

func (m Model) monitorSessionShare(tokens int64) float64 {
	total := m.monitorRecordedTokens()
	if total <= 0 || tokens <= 0 {
		return 0
	}
	return min(float64(tokens)/float64(total), 1)
}

func (m Model) monitorQuotaReadout() string {
	if m.monitorStartedAt.IsZero() {
		return ""
	}
	if len(m.monitorQuotaWindows) == 0 {
		if m.monitorQuotaError != "" {
			return i18n.Text("ACCOUNT QUOTA Δ // UNAVAILABLE")
		}
		return i18n.Text("ACCOUNT QUOTA Δ // NO WINDOWS")
	}
	parts := []string{i18n.Text("ACCOUNT QUOTA Δ")}
	for _, window := range m.monitorQuotaWindows {
		value := i18n.Text("RESET")
		if m.monitorQuotaError != "" || window.stale {
			value = i18n.Text("STALE")
		} else if !window.resetDetected {
			value = fmt.Sprintf("%+dPP", window.latestUsed-window.baselineUsed)
			if window.partial {
				value += " PARTIAL"
			}
		}
		parts = append(parts, window.label+" "+value)
	}
	return strings.Join(parts, " // ")
}

func (m Model) monitorSessionQuotaEstimate(share float64) string {
	if len(m.monitorQuotaWindows) == 0 {
		return ""
	}
	window := m.monitorQuotaWindows[0]
	prefix := i18n.Text("EST LOCAL-ONLY ") + compactMonitorQuotaLabel(window.label)
	if m.monitorError != "" {
		return prefix + i18n.Text(" // LOCAL STALE")
	}
	if m.monitorQuotaError != "" || window.stale {
		return prefix + i18n.Text(" // STALE")
	}
	if window.resetDetected {
		return prefix + i18n.Text(" // RESET")
	}
	if window.partial {
		return prefix + " // PARTIAL"
	}
	delta := window.latestUsed - window.baselineUsed
	if delta == 0 {
		return prefix + i18n.Text(" // NO INTEGER Δ")
	}
	estimate := float64(delta) * share
	switch {
	case estimate == 0:
		return prefix + " 0PP"
	case estimate < 1:
		return prefix + " <1PP"
	default:
		return fmt.Sprintf("%s ~%.0fPP", prefix, math.Round(estimate))
	}
}

func compactMonitorQuotaLabel(label string) string {
	for _, unit := range []struct{ suffix, compact string }{
		{" MINUTES", "M"}, {" MINUTE", "M"}, {" HOURS", "H"}, {" HOUR", "H"},
		{" DAYS", "D"}, {" DAY", "D"}, {" WEEKS", "W"}, {" WEEK", "W"},
	} {
		if strings.HasSuffix(label, unit.suffix) {
			return strings.TrimSuffix(label, unit.suffix) + unit.compact
		}
	}
	return label
}

func shortSessionID(id string) string {
	id = terminalLabel(id)
	if id == "" {
		return i18n.Text("UNKNOWN")
	}
	runes := []rune(id)
	if len(runes) <= 5 {
		return strings.ToUpper(id)
	}
	return strings.ToUpper(string(runes[len(runes)-5:]))
}

func monitorSessionIdentity(s monitorSession) string {
	identity := shortSessionID(s.id)
	name := terminalLabel(s.name)
	if name == "" && s.workingDirectory != "" {
		name = codex.SessionDirectoryDisplay(codex.SessionDirectoryBase(s.workingDirectory))
	}
	if name != "" {
		identity += " // " + name
	}
	return identity
}

func plural(count int, singular, plural string) string {
	if count == 1 {
		return singular
	}
	return plural
}

func (m Model) renderMonitorGraphSamples(width, height int, samples []monitorSample, heading string, colors palette) string {
	return m.renderMonitorGraphWithAction(width, height, samples, heading, "", colors)
}

func (m Model) renderMonitorGraphWithAction(width, height int, samples []monitorSample, heading, action string, colors palette) string {
	innerWidth := max(width-4, 1)
	plotHeight := max(height-2, 1)
	const sampleWidth = 2 // one block-wide bar plus one cell of breathing room
	visibleSamples := max((innerWidth+1)/sampleWidth, 1)
	if len(samples) > visibleSamples {
		samples = samples[len(samples)-visibleSamples:]
	}
	maximum := int64(0)
	for _, sample := range samples {
		maximum = max(maximum, sample.Tokens)
	}
	yMax := niceTokenCeiling(maximum)
	span := monitorSampleInterval
	if len(samples) > 0 && samples[len(samples)-1].Duration > 0 {
		span = samples[len(samples)-1].Duration
	}
	spanSeconds := max(int(math.Ceil(span.Seconds())), 1)
	title := fmt.Sprintf("%d SEC %s // AUTO 0-%s", spanSeconds, heading, formatCompactTokens(yMax))

	canvas := make([][]rune, plotHeight)
	for row := range canvas {
		canvas[row] = []rune(strings.Repeat(" ", innerWidth))
	}
	if len(samples) == 0 {
		message := i18n.Text("WAITING FOR FIRST SAMPLE")
		if m.monitorState == monitorIdle || m.monitorState == monitorStarting {
			message = i18n.Text("STARTING MONITOR")
		}
		message = ansi.Truncate(message, innerWidth, "")
		row := plotHeight / 2
		messageWidth := lipgloss.Width(message)
		column := max((innerWidth-messageWidth)/2, 0)
		canvas[row] = []rune(strings.Repeat(" ", column) + message + strings.Repeat(" ", innerWidth-column-messageWidth))
	} else {
		chartWidth := len(samples)*sampleWidth - 1
		startX := innerWidth - chartWidth
		for index, sample := range samples {
			ratio := float64(sample.Tokens) / float64(yMax)
			filledRows := int(math.Round(ratio * float64(plotHeight)))
			if sample.Tokens > 0 {
				filledRows = max(filledRows, 1)
			}
			filledRows = min(filledRows, plotHeight)
			x := startX + index*sampleWidth
			for row := range plotHeight {
				canvas[row][x] = '░'
				if row >= plotHeight-filledRows {
					canvas[row][x] = '█'
				}
			}
		}
	}
	lines := make([]string, plotHeight)
	for row, runes := range canvas {
		if row == plotHeight-1 {
			runes = []rune(strings.Map(func(r rune) rune {
				if r == ' ' {
					return '·'
				}
				return r
			}, string(runes)))
		}
		lines[row] = renderMonitorBarRow(runes, colors)
	}
	return frameSizedWithTitleAction(width, max(height-2, 1), ansi.Truncate(title, max(innerWidth-4, 1), ""), action, strings.Join(lines, "\n"), colors.primary, colors)
}

func renderMonitorBarRow(cells []rune, colors palette) string {
	active := lipgloss.NewStyle().Foreground(colors.primary)
	dimmed := lipgloss.NewStyle().Foreground(colors.dim)
	var row strings.Builder
	for _, cell := range cells {
		switch cell {
		case '░', '·':
			row.WriteString(dimmed.Render(string(cell)))
		case '█':
			row.WriteString(active.Render(string(cell)))
		default:
			row.WriteRune(cell)
		}
	}
	return row.String()
}

func (m Model) monitorButtonAt(x, y int) footerButtonID {
	if (m.newSession.open() && !m.finder.include) || (m.monitorContextDetail != "" && !m.contextTargetHidden()) {
		return footerButtonNone
	}
	if m.loading && len(m.snapshot.Meters()) == 0 {
		return footerButtonNone
	}
	dashboard := m.monitorDashboardLayout()
	area := m.monitorArea(dashboard.contentWidth, dashboard.meterHeight)
	localX, localY := x-2, y-dashboard.meterY
	switch {
	case area.resetRect.contains(localX, localY) && m.monitorResetEnabled():
		return footerButtonMonitorReset
	case area.closeAllRect.contains(localX, localY) && m.monitorCloseAllEnabled():
		return footerButtonMonitorCloseAll
	case area.clearCheckRect.contains(localX, localY) && m.monitorClearCheckEnabled():
		return footerButtonMonitorClearCheck
	case area.newRect.contains(localX, localY):
		return footerButtonMonitorNew
	}
	return footerButtonNone
}

func (m Model) monitorSessionDismissAt(x, y int) (string, bool) {
	if m.monitorContextDetail != "" && !m.contextTargetHidden() {
		return "", false
	}
	if m.meterView != viewMonitor || (m.loading && len(m.snapshot.Meters()) == 0) {
		return "", false
	}
	dashboard := m.monitorDashboardLayout()
	area := m.monitorArea(dashboard.contentWidth, dashboard.meterHeight)
	metricsWidth, _, ok := monitorSessionColumnWidths(area.width)
	if !ok {
		return "", false
	}
	localX := x - 2
	localY := y - dashboard.meterY - area.topHeight - area.gap + 1
	if localY < 0 || localY >= area.graphHeight || localX < 0 || localX >= metricsWidth {
		return "", false
	}
	sessions, rowHeights, _ := m.monitorSessionPage(area.graphHeight)
	rowY := 0
	for index, session := range sessions {
		rect, visible := monitorSessionDismissRect(metricsWidth, rowY)
		if visible && rect.contains(localX, localY) {
			return session.id, true
		}
		rowY += rowHeights[index]
	}
	return "", false
}

func (m Model) monitorResetEnabled() bool {
	return m.monitorState == monitorRunning
}

func (m Model) monitorCloseAllEnabled() bool {
	return m.monitorState == monitorRunning && m.monitorListSessionCount() > 0
}

func (m Model) monitorElapsed(now time.Time) time.Duration {
	if m.monitorStartedAt.IsZero() {
		return 0
	}
	end := now
	if end.Before(m.monitorStartedAt) {
		return 0
	}
	return end.Sub(m.monitorStartedAt)
}

func (m Model) monitorSessionElapsed(session monitorSession, now time.Time) time.Duration {
	start := session.startedAt
	if start.IsZero() {
		start = m.monitorStartedAt
	}
	end := now
	if start.IsZero() || end.Before(start) {
		return 0
	}
	return end.Sub(start)
}

func (m Model) monitorNextLabel() string {
	if m.monitorState != monitorRunning || m.monitorNextSample.IsZero() {
		return "--:--"
	}
	return compactDuration(time.Until(m.monitorNextSample))
}

func niceTokenCeiling(value int64) int64 {
	if value <= 0 {
		return 1
	}
	power := int64(1)
	for value/power > 10 {
		if power > math.MaxInt64/10 {
			return math.MaxInt64
		}
		power *= 10
	}
	for _, multiple := range []int64{1, 2, 5, 10} {
		if power > math.MaxInt64/multiple {
			return math.MaxInt64
		}
		ceiling := multiple * power
		if value <= ceiling {
			return ceiling
		}
	}
	return 10 * power
}

func formatTokens(value int64) string {
	digits := strconv.FormatInt(value, 10)
	negative := strings.HasPrefix(digits, "-")
	if negative {
		digits = digits[1:]
	}
	for index := len(digits) - 3; index > 0; index -= 3 {
		digits = digits[:index] + "," + digits[index:]
	}
	if negative {
		return "-" + digits
	}
	return digits
}

func formatCompactTokens(value int64) string {
	abs := math.Abs(float64(value))
	suffix := ""
	divisor := float64(1)
	switch {
	case abs >= 1_000_000_000:
		suffix, divisor = "B", 1_000_000_000
	case abs >= 1_000_000:
		suffix, divisor = "M", 1_000_000
	case abs >= 1_000:
		suffix, divisor = "K", 1_000
	default:
		return formatTokens(value)
	}
	return strings.TrimSuffix(fmt.Sprintf("%.1f", float64(value)/divisor), ".0") + suffix
}

func formatElapsed(duration time.Duration) string {
	if duration < 0 {
		duration = 0
	}
	totalSeconds := int64(duration / time.Second)
	return fmt.Sprintf("%02d:%02d:%02d", totalSeconds/3600, totalSeconds/60%60, totalSeconds%60)
}
