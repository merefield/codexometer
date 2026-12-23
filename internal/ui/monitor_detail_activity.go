package ui

import (
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"
	"github.com/merefield/codexometer/internal/codex"
	"github.com/merefield/codexometer/internal/i18n"
	"github.com/merefield/codexometer/internal/statusline"
)

type detailSentState struct {
	session      string
	preview      codex.SessionContext
	text         string
	attention    codex.SessionAttention
	visibleUntil time.Time
	superseded   bool
}

func (n detailSentState) unchanged(s *monitorSession) bool {
	return !n.superseded && s.progress.Kind == "" && n.attention == s.attention && n.preview == s.preview
}

func (m *Model) recordDetailSent(text string) {
	if m.monitorContextDetail == "" {
		return
	}
	if s, ok := m.contextDetailSession(); ok {
		m.monitorDetailSent = detailSentState{
			session: s.id, preview: s.preview, text: text, attention: s.attention,
			visibleUntil: time.Now().Add(3 * time.Second), superseded: s.progress.Kind != "",
		}
	}
}

func (m Model) detailActivity() string {
	return m.detailActivityAt(time.Now())
}

// An acknowledgement confirms delivery, not ongoing activity. Preserve it
// without animation when observation is stopped or unavailable.
func (m Model) detailFeedback() string {
	return m.detailFeedbackAt(time.Now())
}

func (m Model) detailFeedbackAt(now time.Time) string {
	if activity := m.detailActivityAt(now); activity != "" {
		return activity
	}
	if m.meterView != viewMonitor || m.monitorContextDetail == "" || m.contextTargetHidden() {
		return ""
	}
	s, ok := m.contextDetailSession()
	n := m.monitorDetailSent
	if ok && n.session == s.id && (now.Before(n.visibleUntil) || n.unchanged(&s)) {
		return n.text
	}
	return ""
}

func (m Model) detailActivityAt(now time.Time) string {
	if m.meterView != viewMonitor || m.monitorContextDetail == "" || m.contextTargetHidden() {
		return ""
	}
	s, ok := m.contextDetailSession()
	wave := m.sessionActivityDots(s)
	if !ok || wave == "" {
		return ""
	}
	if n := m.monitorDetailSent; n.session == s.id && n.text != "" {
		// Keep the acknowledgement readable through fast activity updates,
		// but never postpone a fresh stop or attention-needed state.
		if now.Before(n.visibleUntil) || n.unchanged(&s) {
			return strings.TrimSuffix(n.text, "...") + wave
		}
	}
	return wave
}

func sentNotice(text string) bool {
	return text == i18n.Text("Text sent ...") || text == i18n.Text("Decision sent ...")
}

func monitorDotWave(phase int) string {
	return []string{"●··", "·●·", "··●", "·●·"}[phase%4]
}

// Keep the wave and its geometry independent of the changing progress text.
func (m Model) sessionActivityDots(s monitorSession) string {
	if m.meterView != viewMonitor || m.rowContextMode(s.id) == contextGraph || !m.sessionObservedWorking(s) {
		return ""
	}
	return monitorDotWave(m.phase)
}

func (m Model) sessionObservedWorking(s monitorSession) bool {
	return m.monitorState == monitorRunning && m.monitorError == "" && s.active && s.working && s.attention == codex.SessionAttentionNone
}

// Decorate the existing wave, never add another row or move a hit target.
// Long messages take precedence over tool names and optional plan markers.
func (m Model) renderActivity(s monitorSession, width int, colors palette) string {
	dots := m.sessionActivityDots(s)
	if width < 3 || dots == "" {
		return colors.label().Render(ansi.Truncate(dots, max(width, 0), ""))
	}
	wave := colors.label().Render(dots)
	if s.progress.Kind == "" || m.monitorHistory[m.monitorContextDetail].selected != nil {
		return wave
	}
	a := statusline.Activity(s.progress)
	const sep = " // "
	primary := colors.label().Foreground(colors.primary)
	remaining := width - 4 - ansi.StringWidth(a.Label)
	if remaining < 0 {
		return wave
	}
	header := wave + " " + primary.Render(a.Label)
	body := ""
	if a.Message != "" {
		body = sep + a.Message
	}
	space := remaining - ansi.StringWidth(body)
	add := func(text string) {
		if n := ansi.StringWidth(text) + len(sep); text != "" && n <= space {
			header += primary.Render(sep + text)
			remaining -= n
			space -= n
		}
	}
	if ansi.StringWidth(a.Subject)+len(sep)*2+ansi.StringWidth(a.Steps) <= space {
		add(a.Steps)
	}
	add(a.Subject)
	if a.Extra != "" && ansi.StringWidth(a.Extra)+len(sep) <= space {
		body += sep + a.Extra
	}
	if remaining <= len(sep)+1 {
		return header
	}
	return header + colors.label().Bold(false).Render(ansi.Truncate(body, remaining, "…"))
}

type detailControlLayout struct {
	kind      string
	rows      int
	notice    string
	queueRows int
}

// Scroll geometry needs only layout, not a styled rendering of the controls.
func (m Model) layoutDetailControls(width, height int) detailControlLayout {
	layout := m.layoutDetailControlsBase(width, height)
	layout.queueRows = m.monitorQueueRows(width, height, layout.rows)
	layout.rows += layout.queueRows
	return layout
}

func (m Model) layoutDetailControlsBase(width, height int) detailControlLayout {
	if m.geometry != nil {
		return m.geometry.detailControls.at(width, height, m.computeDetailControlsBase)
	}
	return m.computeDetailControlsBase(width, height)
}

func (m Model) computeDetailControlsBase(width, height int) detailControlLayout {
	if s, ok := m.contextDetailSession(); ok {
		if buttons := m.profileButtons(width, height, s); len(buttons) > 0 {
			return detailControlLayout{kind: "profile", rows: buttons[len(buttons)-1].y + 1}
		}
	}
	if rows := m.monitorApprovalControlRows(width, height); rows > 0 {
		return detailControlLayout{kind: "approval", rows: rows}
	}
	if s, ok := m.contextDetailSession(); ok && s.preview.Kind == codex.SessionContextApproval && !m.monitorApprovalHasOutcome() {
		notice := i18n.Text("REPLY IN CODEX") + " // " + m.monitorApprovalBlockReason(s.preview)
		rows := len(strings.Split(ansi.Hardwrap(notice, max(width-4, 1), true), "\n"))
		return detailControlLayout{kind: "approval-blocked", rows: min(rows, max(min(height-5, 3), 1)), notice: notice}
	}
	if m.monitorContextDetail != "" && m.hasSchedule(m.monitorContextDetail) && len(m.monitorPromptOffer().Questions) == 0 && (m.scheduleUI.confirmID != "" || m.scheduleUI.notice != "") {
		if width < 24 || height < 8 {
			return detailControlLayout{kind: "notice", rows: 1, notice: i18n.Text("Ctrl+S: EDIT")}
		}
		return detailControlLayout{kind: "schedule", rows: len(m.schedulePanelLines(width))}
	}
	if rows := m.monitorPromptRows(width, height); rows > 0 {
		return detailControlLayout{kind: "prompt", rows: rows}
	}
	notice := m.detailFeedback()
	if m.monitorApprovalHasOutcome() && !sentNotice(m.monitorApprovalNotice) {
		notice = m.monitorApprovalNotice
	}
	if notice == "" {
		return detailControlLayout{}
	}
	return detailControlLayout{kind: "notice", rows: 1, notice: notice}
}

func (layout detailControlLayout) render(m Model, width, height int, colors palette) string {
	body := layout.renderBase(m, width, height, colors)
	if layout.queueRows > 0 {
		queue := m.renderMonitorQueue(width, layout.queueRows, colors)
		return stackMonitorQueue(queue, body, m.monitorQueueActivityFirst(width, height, layout.rows-layout.queueRows))
	}
	return body
}

func (layout detailControlLayout) renderBase(m Model, width, height int, colors palette) string {
	switch layout.kind {
	case "schedule":
		return strings.Join(m.schedulePanelLines(width), "\n")
	case "profile":
		s, _ := m.contextDetailSession()
		return m.renderProfileControls(m.profileButtons(width, height, s), colors)
	case "approval":
		return m.renderMonitorApprovalControls(width, height, colors)
	case "prompt":
		return m.renderMonitorPrompt(width, height, colors)
	case "approval-blocked":
		lines := strings.Split(ansi.Hardwrap(layout.notice, max(width-4, 1), true), "\n")
		lines = lines[:min(len(lines), layout.rows)]
		for i := range lines {
			lines[i] = colors.label().Foreground(colors.warning).Render(ansi.Truncate(lines[i], max(width-4, 1), ""))
		}
		return strings.Join(lines, "\n")
	case "notice":
		if s, ok := m.contextDetailSession(); ok && layout.notice == m.sessionActivityDots(s) {
			return m.renderActivity(s, max(width-4, 1), colors)
		}
		return colors.label().Render(ansi.Truncate(layout.notice, max(width-4, 1), ""))
	default:
		return ""
	}
}
