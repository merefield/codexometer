package ui

import (
	"maps"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/merefield/codexometer/internal/codex"
	"github.com/merefield/codexometer/internal/i18n"
)

func (m Model) monitorContextTarget() string {
	if m.monitorQueue.compact != "" {
		return m.monitorQueue.compact
	}
	if m.monitorContextDetail != "" {
		return m.monitorContextDetail
	}
	return m.monitorContextExpanded
}

func (m Model) initialMonitorContextTarget() string {
	var first, newest string
	var at time.Time
	for _, s := range m.monitorSessionData {
		if !m.monitorSessionInList(s) {
			continue
		}
		if s.id == m.monitorSelectedID {
			return s.id
		}
		if s.preview.Text == "" && s.preview.CurrentTask == "" && s.preview.LatestGuidance == "" {
			continue
		}
		if first == "" {
			first = s.id
		}
		if s.attention == codex.SessionAttentionApproval && (newest == "" || s.preview.At.After(at)) {
			newest = s.id
			at = s.preview.At
		}
	}
	if newest != "" {
		return newest
	}
	return first
}

func (m *Model) changeMonitorContext(id string, delta int) {
	if id == "" {
		id = m.monitorContextTarget()
		if m.monitorContextDetail == "" && m.monitorSelectedID != "" {
			id = m.initialMonitorContextTarget()
		}
		if id == "" {
			id = m.initialMonitorContextTarget()
		}
	}
	if id == "" {
		return
	}
	for _, s := range m.monitorSessionData {
		if s.id == id && m.monitorSessionVisible(s) {
			mode := m.rowContextMode(id)
			next := min(max(mode+delta, contextGraph), contextFull)
			if next > mode && next >= contextSplit {
				m.monitorReadIntent = id
			}
			if next != mode || m.monitorSelectedID != id {
				m.setRowContext(id, next)
			}
			return
		}
	}
}

func (m *Model) stepBackMonitorContext() {
	m.changeMonitorContext("", -1)
}

type rowContextState struct {
	mode   int
	review string // empty: automatic; context or profile: explicitly selected pill
	scroll monitorRowScroll
}

const (
	contextGraph = iota
	contextSplit
	contextWide
	contextFull
)

func (m Model) rowContextMode(id string) int {
	if id != "" && m.monitorContextDetail == id {
		return contextFull
	}
	if state, ok := m.monitorContextRows[id]; ok {
		return state.mode
	}
	if id != "" && m.monitorContextExpanded == id {
		return contextWide
	}
	return m.defaultMonitorContextMode()
}

var sessionContextViewNames = map[int]string{
	contextGraph: "graph", contextSplit: "split", contextWide: "wide",
}

func (m Model) defaultMonitorContextMode() int {
	switch m.monitorContextView {
	case "graph":
		return contextGraph
	case "wide":
		return contextWide
	default:
		return contextSplit
	}
}

// Mixed rows first converge on the most detailed listed row. Once uniform,
// cycle only the three overview layouts; full-screen detail is independent.
func (m *Model) cycleMonitorContext() {
	if m.monitorContextDetail != "" {
		return
	}
	least, most, count := contextWide, contextGraph, 0
	for _, s := range m.monitorSessionData {
		if m.monitorSessionInList(s) {
			mode := m.rowContextMode(s.id)
			least, most, count = min(least, mode), max(most, mode), count+1
		}
	}
	if count == 0 {
		return
	}
	next := most
	if least == most {
		next = (most + 1) % contextFull
	}
	rows := maps.Clone(m.monitorContextRows)
	if rows == nil {
		rows = make(map[string]rowContextState)
	}
	for _, s := range m.monitorSessionData {
		if m.monitorSessionInList(s) {
			delete(rows, s.id)
		} else {
			// Changing the default must not change filtered or dismissed rows.
			state := rows[s.id]
			state.mode = m.rowContextMode(s.id)
			rows[s.id] = state
		}
	}
	m.clearMonitorHeaderFocus()
	m.clearQuotaConfirmation()
	m.clearMonitorCloseAllConfirmation()
	m.stashMonitorDraft()
	m.monitorPrompt = monitorPromptState{}
	m.monitorApprovalConfirm, m.monitorApprovalNotice = "", ""
	m.monitorContextView = sessionContextViewNames[next]
	m.monitorContextRows = rows
	m.monitorContextExpanded, m.monitorContextHover = "", ""
	m.monitorContextScroll = 0
	m.monitorReadIntent = "" // A bulk layout change is not a review of each reply.
	m.monitorReadDwell = monitorReadDwell{}
	if next == contextWide {
		for _, s := range m.monitorSessionData {
			if s.id == m.monitorSelectedID && m.monitorSessionInList(s) {
				m.monitorContextExpanded = s.id
				break
			}
		}
	}
	m.persistPreferences()
}

func (m Model) contextTargetHidden() bool {
	return m.rowContextMode(m.monitorContextTarget()) == contextGraph
}

func (m *Model) setRowContext(id string, mode int) {
	m.monitorQueue.compact, m.monitorQueue.compactFocus = "", ""
	m.clearMonitorHeaderFocus()
	m.finder.closeDetail()
	for _, s := range m.monitorSessionData {
		if s.id == id && !m.monitorSessionInList(s) {
			if !codex.SessionMatches(m.finder.liveQuery(), s.id, s.name, s.workingDirectory) {
				m.finder.clearQuery()
			}
			m.monitorFilter, m.monitorScroll = monitorFilterAll, 0
			break
		}
	}
	m.clearQuotaConfirmation()
	m.monitorContextRows = maps.Clone(m.monitorContextRows)
	if m.monitorContextRows == nil {
		m.monitorContextRows = make(map[string]rowContextState)
	}
	m.monitorContextRows[id] = rowContextState{mode: min(max(mode, contextGraph), contextWide), review: m.monitorContextRows[id].review}
	m.monitorSelectedID = id
	m.monitorContextDetail, m.monitorContextExpanded = "", ""
	if mode == contextFull {
		m.monitorContextDetail = id
	}
	if mode == contextWide {
		m.monitorContextExpanded = id
	}
	if m.monitorPrompt.session != id {
		m.stashMonitorDraft()
		m.monitorPrompt = monitorPromptState{}
	} else {
		// Changing presentation is not changing the prompt's owner. Keep the
		// draft/capability, but release keyboard focus for navigation.
		m.monitorPrompt.input.Blur()
	}
	m.monitorApprovalConfirm, m.monitorApprovalNotice = "", ""
	m.monitorContextScroll = 0
	m.restoreMonitorDraft()
}

func (m Model) expandedContextLines(width int, s monitorSession) []string {
	wrap, sanitize := sessionWebTextLines, codex.SanitizeSessionContext
	if s.preview.Kind == codex.SessionContextApproval {
		wrap, sanitize = sessionWebLiteralTextLines, codex.SanitizeApprovalText
	}
	if s.preview.FileChanges != "" {
		lines := wrap(sanitize(s.preview.Text), max(width-4, 1))
		for _, line := range fileApprovalDocument(s.preview.FileChanges, max(width-4, 1)) {
			lines = append(lines, line.text)
		}
		return lines
	}
	if s.preview.Text == "" && s.preview.CurrentTask == "" && s.preview.LatestGuidance == "" {
		return []string{i18n.Text("NO CONTEXT")}
	}
	header := terminalLabel(s.preview.ThreadID) + " // " + terminalLabel(s.preview.Source)
	if s.preview.CurrentTask != "" || s.preview.LatestGuidance != "" {
		if s.preview.CurrentTask != "" {
			header += "\n" + ansi.Truncate(contextTaskTitle(s.preview)+" // "+strings.Join(strings.Fields(codex.SanitizeSessionContext(s.preview.CurrentTask)), " "), max(width-4, 1), "…")
		}
		if s.preview.LatestGuidance != "" {
			header += "\n" + ansi.Truncate(i18n.Text("LATEST GUIDANCE")+" // "+strings.Join(strings.Fields(codex.SanitizeSessionContext(s.preview.LatestGuidance)), " "), max(width-4, 1), "…")
		}
		header += "\n"
	}
	if prose := s.preview.AssistantProse(); prose != "" && prose == s.preview.Text {
		return append(wrap(header, max(width-4, 1)), m.proseLines(sanitize(prose), max(width-4, 1))...)
	}
	return wrap(header+"\n"+sanitize(s.preview.Text), max(width-4, 1))
}

// Inline decisions are only offered when the complete source/request fits
// above them. Long commands and rules must be reviewed in the full detail.
func (m Model) expandedApprovalButtons(width, height int, s monitorSession) []monitorApprovalButton {
	if s.id != m.monitorContextTarget() {
		return nil
	}
	buttons := m.monitorApprovalButtons(width, height)
	if len(buttons) == 0 {
		return nil
	}
	n := buttons[len(buttons)-1].y + 1
	rows, _, _ := monitorContextBodyLayout(height, n)
	if len(m.expandedContextLines(width, s)) > rows {
		return nil
	}
	return buttons
}

func (m Model) renderExpandedContext(width, height int, s monitorSession, colors palette) string {
	if m.hasSessionProfile(s) {
		return m.renderSessionProfile(width, height, s, colors)
	}
	buttons := m.expandedApprovalButtons(width, height, s)
	n := 0
	controls := ""
	composer := false
	if len(buttons) > 0 {
		n = buttons[len(buttons)-1].y + 1
		controls = m.renderMonitorApprovalControls(width, height, colors)
	} else if s.id == m.monitorContextTarget() && m.monitorApprovalHasOutcome() {
		n = 1
		controls = colors.label().Render(ansi.Truncate(m.monitorApprovalNotice, max(width-4, 1), ""))
	}
	if n == 0 && s.id == m.monitorContextTarget() {
		if rows := m.monitorPromptRows(width, height); rows > 0 {
			n = rows
			controls = m.renderMonitorPrompt(width, height, colors)
			composer = true
		}
	}
	if dots := m.sessionActivityDots(s); n == 0 && dots != "" && height >= 5 && width >= 7 {
		n = 1
		controls = colors.label().Render(dots)
	}
	if s.id == m.monitorContextTarget() {
		if queueRows := m.monitorQueueRows(width, height, n); queueRows > 0 {
			queue := m.renderMonitorQueue(width, queueRows, colors)
			controls = stackMonitorQueue(queue, controls, m.monitorQueueActivityFirst(width, height, n))
			n += queueRows
		}
	}
	textRows, gap, _ := monitorContextBodyLayout(height, n)
	scroll, scrolled := m.partialContextScroll(s)
	lines := m.expandedContextText(width, textRows, s, composer, scrolled)
	total := len(lines)
	lines, start := contextWindow(lines, textRows, scroll, width-4)
	for i := range lines {
		lines[i] = colors.label().Bold(s.preview.AssistantProse() == "").Render(lines[i])
	}
	if s.preview.FileChanges != "" {
		document := fileApprovalDocument(s.preview.FileChanges, max(width-4, 1))
		offset := len(m.expandedContextLines(width, s)) - len(document) - start
		for i, line := range document {
			if i+offset >= 0 && i+offset < len(lines) {
				if i+offset == len(lines)-1 && start+len(lines) < total {
					line.text = ansi.Truncate(line.text, max(width-5, 0), "") + "…"
				}
				lines[i+offset] = line.render(colors)
			}
		}
	}
	// A preview uses only spare rows: never displace the exact request or
	// change the geometry of existing approval controls.
	if review := s.preview.ReviewAssessment(); review != nil && len(lines) < textRows {
		extra := assessmentLines(review, max(width-4, 1), false)
		if len(lines)+len(extra) <= textRows {
			for _, line := range spaceCommandReview(extra, textRows-len(lines), review.Attached) {
				lines = append(lines, line.render(colors))
			}
		}
	}
	if n > 0 {
		for len(lines) < textRows+gap {
			lines = append(lines, "")
		}
		lines = append(lines, controls)
	}
	action := m.renderMonitorNavigationButtons(m.expandedContextNavigation(width, height, s), colors.header(), colors)
	return frameSizedWithActions(width, max(height-2, 1), contextTitle(s.preview), action, m.renderMonitorCopy(width, s.id, colors), strings.Join(lines, "\n"), colors.primary, colors)
}

func (m Model) expandedContextText(width, textRows int, s monitorSession, composer, scrolled bool) []string {
	if hasWorkingCommand(s.preview) {
		return m.partialWorkingLines(s.preview, max(width-4, 1), textRows, false, scrolled)
	}
	lines := m.expandedContextLines(width, s)
	if s.preview.Kind == codex.SessionContextReply && !s.preview.Streaming && len(lines) > textRows {
		// Keep the reply readable in short rows. Full detail retains the task.
		withoutTask := s
		withoutTask.preview.CurrentTask, withoutTask.preview.LatestGuidance = "", ""
		lines = m.expandedContextLines(width, withoutTask)
	}
	if notice := m.quota.notices[s.id]; notice != "" {
		lines = append(lines, strings.Split(ansi.Hardwrap(codex.SanitizeSessionContext(notice), max(width-4, 1), true), "\n")...)
	}
	if composer && textRows <= 5 && len(lines) > 1 && s.preview.Kind == codex.SessionContextReply &&
		(m.monitorCommands.open || m.suggestionsActive()) {
		lines = lines[1:] // Give the first row to the reply under the popup.
	}
	return lines
}

// Keep the queue's geometry aligned with the controls already rendered in a row.
func (m Model) expandedControlRows(width, height int, s monitorSession) int {
	if buttons := m.expandedApprovalButtons(width, height, s); len(buttons) > 0 {
		return buttons[len(buttons)-1].y + 1
	}
	if s.id == m.monitorContextTarget() {
		if m.monitorApprovalHasOutcome() {
			return 1
		}
		if rows := m.monitorPromptRows(width, height); rows > 0 {
			return rows
		}
	}
	if m.sessionActivityDots(s) != "" && height >= 5 && width >= 7 {
		return 1
	}
	return 0
}

// Keep an explicit route to the complete request when inline decisions cannot
// be safely offered. The warning never grants approval; it only opens detail.
func (m Model) expandedContextNavigation(width, height int, s monitorSession) []monitorNavigationButton {
	buttons := m.monitorNavigationButtons(width, s.id, false)
	if m.hasSessionProfile(s) || s.preview.Kind != codex.SessionContextApproval || len(m.expandedApprovalButtons(width, height, s)) > 0 ||
		(s.id == m.monitorContextTarget() && m.monitorApprovalHasOutcome()) {
		return buttons
	}
	// The provider consumes a live request before the next context snapshot
	// arrives. A stale preview must not turn vanished controls into a warning.
	// Tokenless local/unsupported requests still need the diagnostic route.
	if p, ok := m.fetcher.(codex.SessionApprovalClient); ok && s.preview.ApprovalToken != "" && !p.SessionApprovalPending(s.preview.ApprovalToken) {
		return buttons
	}
	labels := []string{i18n.Text("APPROVAL — OPEN DETAIL →"), i18n.Text("APPROVAL →"), "!→"}
	end := width - 2
	if len(buttons) > 0 {
		end = buttons[0].rect.x - 1
	}
	for _, label := range labels {
		x := end - lipgloss.Width(label)
		if x >= 6 {
			warning := monitorNavigationButton{label: label, action: "detail:" + s.id, enabled: true, rect: monitorRect{x: x, y: 0, width: lipgloss.Width(label), height: 1}}
			return append([]monitorNavigationButton{warning}, buttons...)
		}
	}
	// On the smallest boxes prioritise the warning; arrow keys and half-clicks
	// remain available even when the visible arrow pair must be omitted.
	if width >= 10 {
		return []monitorNavigationButton{{label: "!→", action: "detail:" + s.id, enabled: true, rect: monitorRect{x: width - 4, y: 0, width: 2, height: 1}}}
	}
	return buttons
}

func (m Model) expandedContextAt(x, y int) string {
	g := m.monitorDashboardLayout()
	a := m.monitorArea(g.contentWidth, g.meterHeight)
	sessions, heights, _ := m.monitorSessionPage(a.graphHeight)
	rowY := a.topHeight + a.gap - 1
	for i, s := range sessions {
		if m.rowContextMode(s.id) == contextWide && y >= rowY && y < rowY+heights[i] {
			mw, cw, _ := monitorSessionColumnWidths(a.width)
			x -= mw + 1
			y -= rowY
			if s.id == m.monitorContextTarget() && !m.monitorApprovalHasOutcome() && m.monitorPromptOffer().Token != "" {
				if rows := m.monitorPromptRows(cw, heights[i]); rows > 0 && m.monitorPromptHit(cw, heights[i], rows, x, y) {
					return "prompt"
				}
			}
			if hit := monitorButtonAt(m.expandedApprovalButtons(cw, heights[i], s), heights[i], x, y); hit != "" {
				return hit
			}
			return ""
		}
		rowY += heights[i]
	}
	return ""
}

// These frames are shared by Copy hit testing and explicit result review.
// Coordinates are relative to the dashboard content, including its header rows.
type monitorContextPane struct {
	session monitorSession
	frame   monitorRect
}

func (m Model) monitorPartialContextPanes() []monitorContextPane {
	g := m.monitorDashboardLayout()
	area := m.monitorArea(g.contentWidth, g.meterHeight)
	sessions, heights, _ := m.monitorSessionPage(area.graphHeight)
	metrics, wideWidth, _ := monitorSessionColumnWidths(area.width)
	top := area.topHeight + area.gap - 1
	var panes []monitorContextPane
	for i, row := range sessions {
		width := wideWidth
		mode := m.rowContextMode(row.id)
		if mode == contextSplit {
			_, width, _ = m.contextColumns(area.width, row)
		}
		if mode == contextSplit || mode == contextWide {
			panes = append(panes, monitorContextPane{row, monitorRect{x: metrics + 1, y: top, width: width, height: heights[i]}})
		}
		top += heights[i]
	}
	return panes
}
