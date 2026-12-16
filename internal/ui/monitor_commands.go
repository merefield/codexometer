package ui

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"time"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/merefield/codexometer/internal/codex"
	"github.com/merefield/codexometer/internal/confirmation"
	"github.com/merefield/codexometer/internal/i18n"
	"github.com/merefield/codexometer/internal/schedule"
	"github.com/merefield/codexometer/internal/statusline"
)

type monitorCommandLevel struct {
	path     string
	selected int
	input    string
	draft    string
}

type monitorCommandsState struct {
	open, busy, detail      bool
	session                 string
	request                 uint64
	menu                    codex.SessionCommandMenu
	selected, scroll, hover int
	notice                  string
	reviewedChoice          string
	until                   time.Time
	footerHover             string
	input                   textinput.Model
	history                 []monitorCommandLevel
	restore                 *monitorCommandLevel
	inline                  bool
	prefix                  string
	preserveDraft           *string
	escapeUntil             time.Time
}
type monitorCommandsResult struct {
	session  string
	path     string
	request  uint64
	menu     codex.SessionCommandMenu
	applied  bool
	disarmed bool
	err      error
}

func (m *Model) loadMonitorCommands(path string, fresh ...bool) tea.Cmd {
	p := &m.monitorCommands
	p.reviewedChoice = ""
	p.until = time.Time{}
	path = strings.TrimPrefix(strings.TrimSpace(path), "/")
	if path == "commands" {
		path = ""
	}
	if p.inline && !commandInputReview(path) {
		p.prefix = m.inlineCommandPrefix(path)
		draft := p.prefix
		if p.preserveDraft != nil {
			draft = *p.preserveDraft
			p.preserveDraft = nil
		}
		m.monitorPrompt.input.SetValue(draft)
		m.monitorPrompt.input.CursorEnd()
	}
	p.menu.Path = path
	if menu, local := m.localMonitorMenu(path); local {
		if p.inline && path == "statusline" {
			menu.Help = strings.Replace(menu.Help, "Space/Enter toggles; C applies", "Space toggles; Enter applies", 1)
		}
		p.input.Blur()
		p.busy = false
		p.detail = false
		p.notice = ""
		p.selected = 0
		p.scroll = 0
		p.request++
		p.menu = menu
		if path == "theme" {
			p.selected = int(m.theme)
		}
		if p.restore != nil {
			p.selected = min(p.restore.selected, max(len(menu.Choices)-1, 0))
			m.restoreCommandDraft()
			p.restore = nil
		}
		if p.inline && !menu.Multiple {
			m.moveInlineCommandSelection(0)
		}
		return nil
	}
	c, ok := m.fetcher.(codex.SessionCommandsClient)
	if !ok {
		if path == "" || path == "help" {
			p.menu = m.localCommandsMenu()
			p.detail = false
			p.scroll = 0
			if p.restore != nil {
				p.selected = min(p.restore.selected, len(p.menu.Choices)-1)
				m.restoreCommandDraft()
				p.restore = nil
			}
			p.busy = false
			p.notice = ""
			return nil
		}
		p.notice = "Shared app-server commands unavailable."
		return nil
	}
	p.input.Blur()
	p.busy = true
	p.detail = false
	p.notice = ""
	p.selected = 0
	p.scroll = 0
	p.hover = -1
	p.request++
	id, seq := p.session, p.request
	force := len(fresh) > 0 && fresh[0]
	cache, cached := c.(codex.CachedSessionCommandsClient)
	if cached && !force {
		if menu, hit := cache.CachedSessionCommands(id, path); hit {
			// Use the same result handler for cached and asynchronously loaded
			// menus, including restored drafts, selected options and input focus.
			updated, cmd, _ := m.updateMonitorCommands(monitorCommandsResult{session: id, path: path, request: seq, menu: menu})
			*m = updated
			return cmd
		}
	}
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		if cached && force {
			menu, err := cache.SessionCommandsFresh(ctx, id, path)
			return monitorCommandsResult{session: id, path: path, request: seq, menu: menu, err: err}
		}
		menu, err := c.SessionCommands(ctx, id, path)
		return monitorCommandsResult{session: id, path: path, request: seq, menu: menu, err: err}
	}
}

// History records visited screens, not RPC path segments (tier/flex is one screen).
func (m *Model) navigateMonitorCommands(path string) tea.Cmd {
	p := &m.monitorCommands
	p.history = append(append([]monitorCommandLevel(nil), p.history...), monitorCommandLevel{path: p.menu.Path, selected: p.selected, input: p.input.Value(), draft: m.monitorPrompt.input.Value()})
	return m.loadMonitorCommands(path)
}

func (m Model) monitorCommandsCanBack() bool {
	p := m.monitorCommands
	inputReview := commandInputReview(p.menu.Path)
	return (p.detail && !inputReview) || p.reviewedChoice != "" || len(p.history) > 0
}

func (m *Model) backMonitorCommands() tea.Cmd {
	p := &m.monitorCommands
	if p.reviewedChoice != "" {
		p.reviewedChoice = ""
		p.until = time.Time{}
		p.notice = ""
		return nil
	}
	inputReview := commandInputReview(p.menu.Path)
	if p.detail && !inputReview {
		p.detail = false
		p.scroll = 0
		p.notice = ""
		p.until = time.Time{}
		p.request++
		p.busy = false
		return nil
	}
	if len(p.history) == 0 {
		return nil
	}
	level := p.history[len(p.history)-1]
	p.history = append([]monitorCommandLevel(nil), p.history[:len(p.history)-1]...)
	p.restore = &level
	return m.loadMonitorCommands(level.path)
}

func (m *Model) cancelMonitorCommands() tea.Cmd {
	m.closeMonitorCommands()
	// Preserve the composer verbatim and suppress re-opening its slash suggestions.
	m.monitorSuggestions = monitorSuggestionState{request: m.monitorSuggestions.request + 1, dismissed: m.monitorPrompt.input.Value()}
	if !m.monitorPrompt.input.ready || m.monitorPrompt.session != m.monitorCommands.session {
		return nil // Completed sessions can have display settings but no composer.
	}
	return m.monitorPrompt.input.Focus()
}

func (m *Model) escapeMonitorCommands() tea.Cmd {
	cmd := m.cancelMonitorCommands()
	m.monitorCommands.escapeUntil = time.Now().Add(monitorCommandEscapeQuietPeriod)
	return cmd
}

func (m Model) openMonitorCommands(path string, draft ...string) (Model, tea.Cmd, bool) {
	path = strings.TrimPrefix(strings.TrimSpace(path), "/")
	if path == "commands" {
		path = ""
	}
	if path == "plan" && len(draft) == 0 {
		path = "plan/activate"
	}
	if strings.EqualFold(path, "goal pause") && len(draft) == 0 {
		path = codex.GoalPauseActivationPath
	}
	if updated, cmd, local := m.runLocalMonitorCommand(path); local {
		return updated, cmd, true
	}
	if _, ok := m.fetcher.(codex.SessionCommandsClient); !ok && !codex.IsLocalSessionCommand(path) && path != "" && path != "help" {
		m.monitorPrompt.notice = "Slash commands require the shared app-server."
		return m, nil, true
	}
	id := m.monitorContextTarget()
	if id == "" {
		return m, nil, true
	}
	m.clearMonitorHeaderFocus()
	var history []monitorCommandLevel
	if path != "" && m.suggestionsActive() && m.monitorSuggestions.session == id {
		for i, choice := range m.monitorSuggestions.menu.Choices {
			if choice.Next == path {
				history = []monitorCommandLevel{{path: "", selected: i, draft: m.monitorPrompt.input.Value()}}
				break
			}
		}
	}
	inline := m.monitorPrompt.input.Focused() && codex.IsSessionCommand(m.monitorPrompt.input.Value())
	if !inline {
		m.monitorPrompt.input.Blur()
	}
	m.monitorApprovalConfirm = ""
	m.clearQuotaConfirmation()
	m.monitorCommands = monitorCommandsState{open: true, session: id, request: m.monitorCommands.request, hover: -1, history: history, inline: inline}
	if len(draft) > 0 {
		m.monitorCommands.preserveDraft = &draft[0]
	}
	cmd := m.loadMonitorCommands(path)
	return m, cmd, true
}

func (m *Model) closeMonitorCommands() {
	m.monitorCommands.input.Blur()
	m.monitorCommands.open = false
	m.monitorCommands.request++
	m.monitorCommands.busy = false
}

func (m Model) commandChoice() (codex.SessionCommandChoice, bool) {
	p := m.monitorCommands
	if p.selected < 0 || p.selected >= len(p.menu.Choices) {
		return codex.SessionCommandChoice{}, false
	}
	if p.inline {
		found := false
		for _, i := range m.commandChoiceIndices() {
			found = found || i == p.selected
		}
		if !found {
			return codex.SessionCommandChoice{}, false
		}
	}
	return p.menu.Choices[p.selected], true
}

func (m Model) commandNeedsConfirmation(o codex.SessionCommandChoice) bool {
	return o.AlwaysConfirm || m.confirmations.Required(confirmation.Command(o.Reversible || o.DirectInBalanced))
}

func (m Model) chooseMonitorCommand() (Model, tea.Cmd, bool) {
	o, ok := m.commandChoice()
	if !ok || m.monitorCommands.busy || o.Unavailable != "" || m.monitorCommands.notice != "" {
		return m, nil, true
	}
	if o.NoOp {
		cmd := m.finishLocalMonitorCommand()
		m.monitorPrompt.notice = "Permission preset already active."
		return m, cmd, true
	}
	if o.Next != "" {
		if updated, cmd, local := m.runLocalMonitorCommand(o.Next); local {
			return updated, cmd, true
		}
		path := o.Next
		if path == "plan" {
			path = "plan/activate"
		} else if path == "goal/pause" {
			path = codex.GoalPauseActivationPath
		}
		cmd := m.navigateMonitorCommands(path)
		return m, cmd, true
	}
	if o.Action && strings.HasPrefix(m.monitorCommands.menu.Path, "approve/") {
		// Exact-action consent must expose the complete scrollable document,
		// not the bounded inline preview over the composer.
		m.monitorCommands.inline = false
		m.monitorPrompt.input.Blur()
		m.monitorCommands.detail = true
		m.monitorCommands.scroll = 0
		m.monitorCommands.until = time.Now().Add(30 * time.Second)
		return m, nil, true
	}
	if o.Action && !m.commandNeedsConfirmation(o) {
		return m.executeMonitorCommand(o)
	}
	if m.monitorCommands.menu.Picker {
		p := &m.monitorCommands
		if o.Action && p.notice == "" && (p.reviewedChoice != o.ID || time.Now().After(p.until)) {
			p.reviewedChoice = o.ID
			p.until = time.Now().Add(30 * time.Second)
		}
		return m, nil, true
	}
	if m.monitorCommands.menu.Multiple {
		p := &m.monitorCommands
		p.menu.Choices = append([]codex.SessionCommandChoice(nil), p.menu.Choices...)
		p.menu.Choices[p.selected].Selected = !o.Selected
		return m, nil, true
	}
	m.monitorCommands.detail = true
	m.monitorCommands.scroll = 0
	m.monitorCommands.until = time.Now().Add(30 * time.Second)
	return m, nil, true
}

func (m Model) confirmMonitorCommand() (Model, tea.Cmd, bool) {
	p := &m.monitorCommands
	if p.menu.Picker && !p.until.IsZero() && time.Now().After(p.until) {
		p.reviewedChoice = ""
	}
	popup := m.monitorCommandPopup()
	visible := false
	for _, button := range m.commandFooter(popup.width) {
		visible = visible || button.action == "confirm"
	}
	if !p.open || popup.height < 4 || !visible {
		return m, nil, true
	}
	if p.open && p.menu.Multiple && p.menu.Path == "statusline" {
		m.monitorStatusLine = statusline.Normalize(statusLineSelection(p.menu))
		if codex.IsSessionCommand(m.monitorPrompt.input.Value()) {
			m.monitorPrompt.input.Reset()
		}
		m.persistPreferences()
		cmd := m.finishLocalMonitorCommand()
		return m, cmd, true
	}
	o, ok := m.commandChoice()
	reviewed := p.detail || (p.menu.Picker && p.reviewedChoice == o.ID)
	if !reviewed || !ok || !o.Action || p.busy || p.notice != "" {
		return m, nil, true
	}
	if time.Now().After(p.until) {
		if p.menu.Picker {
			p.reviewedChoice = ""
			return m, nil, true
		}
		// Keep Enter Review available so expiration uses the same recovery path.
		return m, nil, true
	}
	return m.executeMonitorCommand(o)
}

func (m Model) executeMonitorCommand(o codex.SessionCommandChoice) (Model, tea.Cmd, bool) {
	p := &m.monitorCommands
	if !p.open || p.busy || p.notice != "" || !o.Action || o.Unavailable != "" || m.monitorCommandPopup().height < 4 {
		return m, nil, true
	}
	c, ok := m.fetcher.(codex.SessionCommandsClient)
	if !ok {
		return m, nil, true
	}
	p.busy = true
	p.request++
	id, seq, path, rev := p.session, p.request, p.menu.Path, p.menu.Revision
	if path == codex.ScheduleGoalResumePath && m.scheduleUI.queue == nil {
		m.scheduleUI.queue = schedule.New()
	}
	q, snapshot := m.scheduleUI.queue, m.snapshot
	goals, _ := m.fetcher.(codex.ScheduledGoalClient)
	return m, func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		var err error
		disarmed := false
		if path == codex.ScheduleGoalResumePath {
			err = codex.ErrSessionCommand
			if goals != nil && m.err == nil {
				err = q.ArmGoalResume(ctx, goals, snapshot, time.Now(), id, rev, o.ID)
			}
		} else {
			disarm := ""
			if q != nil && codex.IsGoalMutation(path) {
				disarm = q.PendingGoalResumeID(id)
			}
			err = c.ExecuteSessionCommand(ctx, id, path, rev, o.ID)
			if err == nil && disarm != "" {
				disarmed = q.DisarmGoalResume(disarm)
			}
		}
		return monitorCommandsResult{session: id, path: path, request: seq, applied: true, disarmed: disarmed, err: err}
	}, true
}

type commandDisplayRow struct {
	text   string
	help   string
	choice int
	action string
}

func (m Model) monitorCommandRows(width, height int) []commandDisplayRow {
	p := m.monitorCommands
	w := max(width-4, 1)
	capacity := max(m.commandContentRows(height), 1)
	if !p.inline {
		capacity = max(height-5, 1)
		if p.menu.Multiple {
			capacity = max(height-6, 1)
		}
	}
	var rows []commandDisplayRow
	if p.busy {
		return []commandDisplayRow{{text: "Loading / sending…", choice: -1}}
	}
	if p.notice != "" {
		for _, line := range strings.Split(ansi.Hardwrap(p.notice, w, true), "\n") {
			rows = append(rows, commandDisplayRow{text: line, choice: -1})
		}
		return rows
	}
	if p.menu.Input {
		label := p.menu.InputLabel
		if label == "" {
			label = "Session name"
		}
		if capacity > 1 {
			rows = append(rows, commandDisplayRow{text: strings.ToUpper(label), choice: -1})
		}
		if !p.inline {
			p.input.SetWidth(max(w-2, 1))
			rows = append(rows, commandDisplayRow{text: p.input.View(), choice: -1})
		}
		for _, line := range strings.Split(ansi.Hardwrap(p.menu.Help, w, true), "\n") {
			if len(rows) >= capacity {
				break
			}
			rows = append(rows, commandDisplayRow{text: line, choice: -1})
		}
		return rows
	}
	if p.detail && !p.inline {
		o, ok := m.commandChoice()
		if !ok {
			return nil
		}
		text := o.Label + "\n\n" + p.menu.Help + "\n\n" + o.Help
		if o.Action {
			text += "\n\nTARGET // " + p.session
			family, _, _ := strings.Cut(p.menu.Path, "/")
			switch family {
			case "rename":
				text += "\nOnly this session's saved name changes. Confirm after reviewing the new name."
			case "cd":
				text += "\nOnly this session’s directory changes; project configuration is not reloaded. Confirm after reviewing both paths."
			case "goal":
				if p.menu.Path == codex.ScheduleGoalResumePath {
					break
				}
				text += "\nOnly this session's goal changes."
			case "approve":
				text += "\nRecords consent for one exact retry, not execution. The retry still goes through Codex's native reviewer."
			case "permissions":
				text += "\nChanges this session's native permissions for subsequent turns, subject to managed policy. Review carefully."
			default:
				text += "\nNo change sent yet. Model, reasoning and speed settings can change token usage and cost."
				text += "\nChanges apply to subsequent turns of this session. They are not global defaults. Confirm only after reviewing the option. Automatic quota thresholds may later supersede model settings."
			}
		}
		if o.Action && time.Now().After(p.until) {
			text += "\n\nReview expired. Press Enter to review again."
		}
		lines := strings.Split(ansi.Hardwrap(text, w, true), "\n")
		start := min(p.scroll, max(len(lines)-capacity, 0))
		for _, line := range lines[start:min(start+capacity, len(lines))] {
			rows = append(rows, commandDisplayRow{text: line, choice: -1})
		}
		return rows
	}
	// The goal overview is information, not an option. Keep at least one
	// selectable row on short terminals and elide long objectives to one line.
	if p.menu.Path == "goal" && !p.detail {
		for _, line := range strings.Split(p.menu.Help, "\n") {
			if len(rows) >= min(2, capacity-1) {
				break
			}
			rows = append(rows, commandDisplayRow{text: ansi.Truncate(line, w, "…"), choice: -1})
		}
	}
	summaryRows := len(rows)
	// Keep the selected choice and its recovery instructions visible, even
	// when the option list would otherwise use every available row.
	var reasonRows []string
	if o, ok := m.commandChoice(); ok && o.Unavailable != "" {
		reason := o.Unavailable
		if reason == "Waiting for idle. Refresh options when this turn finishes." {
			reason = i18n.Text("Waiting for idle. Refresh options when this turn finishes.")
		}
		reasonRows = strings.Split(ansi.Hardwrap(reason, w, true), "\n")
		limit := max(capacity-1, 1)
		if len(reasonRows) > limit && o.Unavailable == "Waiting for idle. Refresh options when this turn finishes." {
			reasonRows = strings.Split(ansi.Hardwrap(i18n.Text("Refresh when this turn finishes."), w, true), "\n")
		}
		reasonRows = reasonRows[:min(len(reasonRows), limit)]
	}
	choiceCapacity := capacity - len(reasonRows) - summaryRows
	if (p.reviewedChoice != "" || p.inline && p.detail) && choiceCapacity > 1 {
		choiceCapacity--
	}
	indices := m.commandChoiceIndices()
	position := 0
	for i, index := range indices {
		if index == p.selected {
			position = i
		}
	}
	start := max(position-choiceCapacity+1, 0)
	for _, i := range indices[start:min(start+max(choiceCapacity, 0), len(indices))] {
		o := p.menu.Choices[i]
		label := o.Label
		if (p.menu.Picker || p.menu.Path == "theme" || p.menu.Path == "permissions") && o.Selected {
			label += " // CURRENT"
		}
		if p.menu.Multiple {
			mark := "[ ] "
			if o.Selected {
				mark = "[x] "
			}
			label = mark + label
		} else if o.Next != "" && o.Unavailable == "" && p.menu.Path != "theme" {
			label += " →"
		} else if o.Unavailable != "" {
			if strings.HasPrefix(o.Unavailable, "Waiting for idle.") {
				label += " // " + i18n.Text("WAITING FOR IDLE")
			} else {
				label += " // " + i18n.Text("UNAVAILABLE")
			}
		} else if !o.Action && o.Next == "" && !o.NoOp {
			label += " // HELP"
		}
		rows = append(rows, commandDisplayRow{text: ansi.Truncate(label, w, "…"), help: o.Help, choice: i, action: "choose"})
	}
	if len(rows) == summaryRows && len(reasonRows) == 0 {
		text := "No available options. Use Codex for unsupported commands."
		if p.inline && len(p.menu.Choices) > 0 {
			text = "No matching slash commands."
		}
		rows = append(rows, commandDisplayRow{text: text, choice: -1})
	}
	for _, line := range reasonRows {
		rows = append(rows, commandDisplayRow{text: line, choice: -1})
	}
	if p.menu.Picker || p.inline && p.detail {
		if o, ok := m.commandChoice(); ok && (p.reviewedChoice == o.ID || p.detail) {
			message := "REVIEW // " + o.Label + " — no change sent."
			if !o.Action {
				message = strings.Join(strings.Fields(o.Help), " ")
			} else if time.Now().After(p.until) {
				message = "Review expired. Press Enter to review again."
			}
			if len(rows) < capacity {
				rows = append(rows, commandDisplayRow{text: ansi.Truncate(message, w, "…"), choice: -1})
			}
		}
	}

	if p.menu.Multiple {
		preview := statusline.Text(statusLineSelection(p.menu), m.monitorStatusValues())
		if preview == "" {
			preview = "—"
		}
		rows = append(rows, commandDisplayRow{text: ansi.Truncate("Preview // "+preview, w, "…"), choice: -1})
	}
	return rows
}

func (m Model) commandFooter(width int) []commandDisplayRow {
	p := m.monitorCommands
	var buttons []commandDisplayRow
	if p.menu.Input && !p.busy && p.notice == "" && strings.TrimSpace(p.input.Value()) != "" {
		label := "[ ENTER REVIEW ]"
		if !m.confirmations.Required(confirmation.Command(p.menu.ReversibleInput)) {
			label = "[ ENTER APPLY ]"
		}
		buttons = append(buttons, commandDisplayRow{text: i18n.Text(label), action: "review"})
	} else if p.menu.Multiple {
		label := "[ C APPLY ]"
		if p.inline {
			label = "[ ENTER APPLY ]"
		}
		buttons = append(buttons, commandDisplayRow{text: i18n.Text(label), action: "confirm"})
	} else if o, ok := m.commandChoice(); ok && o.Action && !p.busy && p.notice == "" {
		if !m.commandNeedsConfirmation(o) {
			action := "stage"
			label := "[ ENTER APPLY ]"
			if strings.HasPrefix(p.menu.Path, "approve/") {
				if p.detail && time.Now().Before(p.until) {
					action = "confirm"
				} else {
					label = "[ ENTER REVIEW ]"
				}
			}
			buttons = append(buttons, commandDisplayRow{text: i18n.Text(label), action: action})
		} else if (p.detail || (p.menu.Picker && p.reviewedChoice == o.ID)) && time.Now().Before(p.until) {
			buttons = append(buttons, commandDisplayRow{text: i18n.Text("[ C CONFIRM ]"), action: "confirm"})
		} else {
			buttons = append(buttons, commandDisplayRow{text: i18n.Text("[ ENTER REVIEW ]"), action: "stage"})
		}
	}
	if o, ok := m.commandChoice(); ok && !p.detail && !p.menu.Multiple && !p.busy && p.notice == "" && o.Unavailable == "" && !o.Action {
		if o.Next != "" {
			label := i18n.Text("[ ENTER OPEN ]")
			if p.menu.Path == "theme" {
				label = i18n.Text("[ ENTER APPLY ]")
			}
			buttons = append(buttons, commandDisplayRow{text: label, action: "stage"})
		} else if !o.NoOp {
			buttons = append(buttons, commandDisplayRow{text: i18n.Text("[ ENTER HELP ]"), action: "stage"})
		}
	}
	if m.monitorCommandsCanBack() {
		buttons = append(buttons, commandDisplayRow{text: i18n.Text("[ ← BACK ]"), action: "back"})
	}
	if o, ok := m.commandChoice(); !p.busy && (p.notice != "" || (ok && o.Unavailable != "")) {
		label := i18n.Text("[ F REFRESH ]")
		if p.inline {
			label = strings.Replace(label, " F ", " CTRL+R ", 1)
		}
		buttons = append(buttons, commandDisplayRow{text: label, action: "refresh"})
	}
	buttons = append(buttons, commandDisplayRow{text: i18n.Text("[ ESC CANCEL ]"), action: "close"})
	used := 0
	for i, b := range buttons {
		if used+ansi.StringWidth(b.text) > max(width-4, 0) {
			return buttons[:i]
		}
		used += ansi.StringWidth(b.text) + 2
	}
	return buttons
}

func (m Model) monitorCommandHint() string {
	p := m.monitorCommands
	switch {
	case p.menu.Input:
		return ""
	case p.detail:
		return "↑/↓ scroll"
	case p.menu.Multiple:
		return "↑/↓ select • Space toggle • ←/→ order"
	default:
		return "↑/↓ select"
	}
}

func (m Model) monitorCommandTitle() string {
	p := m.monitorCommands
	if p.inline {
		return ""
	}
	identity := shortSessionID(p.session)
	if s, ok := m.contextDetailSession(); ok {
		identity = monitorSessionIdentity(s)
	}
	return fmt.Sprintf("%s // %s", p.menu.Title, identity)
}

func (m Model) renderMonitorCommands(width, height int, colors palette) string {
	p := m.monitorCommands
	rows := m.monitorCommandRows(width, height)
	body := make([]string, max(height-2, 1))
	for i, r := range rows {
		if i >= m.commandContentRows(height) {
			break
		}
		style := colors.label()
		text := r.text
		if r.action != "" {
			style = colors.dimmed()
			if r.choice == p.selected {
				style = style.Foreground(colors.accent).Bold(true)
				if !p.inline {
					text = "> " + text
				}
			} else {
				if !p.inline {
					text = "  " + text
				}
				if r.choice == p.hover {
					style = style.Underline(true)
				}
			}
		}
		text = ansi.Truncate(text, max(width-4, 1), "…")
		body[i] = style.Render(text)
		if r.help != "" {
			help := ansi.Truncate(" // "+strings.Join(strings.Fields(r.help), " "), max(width-4-ansi.StringWidth(text), 0), "…")
			body[i] += colors.dimmed().Render(help)
		}
	}
	var footer []string
	for _, b := range m.commandFooter(width) {
		style := colors.label()
		if p.footerHover == b.action {
			style = style.Foreground(colors.primary).Bold(true).Reverse(true)
		}
		footer = append(footer, style.Render(b.text))
	}
	if len(body) > 0 {
		if height >= 6 && !p.inline {
			body[len(body)-2] = colors.label().Render(ansi.Truncate(m.monitorCommandHint(), max(width-4, 1), ""))
		}
		body[len(body)-1] = strings.Join(footer, "  ")
	}
	for i := range body {
		body[i] = " " + body[i] + " "
	}
	return renderMonitorPopup(m.monitorCommandTitle(), strings.Join(body, "\n"), width, colors)
}

func (m Model) updateMonitorCommands(msg tea.Msg) (Model, tea.Cmd, bool) {
	p := &m.monitorCommands
	if m.consumeMonitorCommandEscape(msg) {
		return m, nil, true
	}
	if r, ok := msg.(monitorCommandsResult); ok {
		if p.open && p.session == r.session && p.request == r.request {
			if m.meterView != viewMonitor || m.monitorContextTarget() != r.session {
				m.closeMonitorCommands()
				return m, nil, true
			}
			p.busy = false
			p.notice = ""
			if r.err != nil {
				if !r.applied && (r.path == "" || r.path == "help") {
					p.menu = m.localCommandsMenu()
					if p.restore != nil {
						p.selected = min(p.restore.selected, len(p.menu.Choices)-1)
						m.restoreCommandDraft()
						p.restore = nil
					}
				} else if r.err == schedule.ErrGoalSlotOccupied || r.err == schedule.ErrGoalQuotaUnavailable || r.err == codex.ErrScheduledGoalGatewaySpendCap {
					p.notice = r.err.Error()
				} else {
					p.notice = "Command unavailable or unconfirmed. Check Codex before retrying."
				}
			} else if r.applied {
				speed := p.menu.Picker
				// Applying settings invalidates both the option revision and
				// the root suggestion catalogue. Reopen only from a fresh read.
				m.monitorCommands = monitorCommandsState{request: p.request + 1}
				m.monitorSuggestions = monitorSuggestionState{request: m.monitorSuggestions.request + 1}
				if codex.IsSessionCommand(m.monitorPrompt.input.Value()) {
					m.monitorPrompt.input.Reset()
				}
				if offer := m.monitorPromptOffer(); offer.Token != "" && len(offer.Questions) == 0 && len(m.monitorPrompt.offer.Questions) == 0 {
					m.monitorPrompt.offer = offer
					m.monitorPrompt.session = r.session
				}
				cmd := m.focusMonitorPrompt()
				m.monitorPrompt.session = r.session
				m.monitorPrompt.notice = codex.SessionCommandSuccess(r.path, speed, r.disarmed)
				return m, cmd, true
			} else {
				if p.inline && r.menu.Picker {
					// The public alias is supplied by the catalogue, not its
					// internal tier/<id> navigation path.
					query := m.commandQuery()
					p.prefix = r.menu.Title + " "
					m.monitorPrompt.input.SetValue(p.prefix + query)
					m.monitorPrompt.input.CursorEnd()
				}
				p.menu = r.menu
				if parent, value, ok := codex.SessionCommandInputValue(p.menu.Path); ok && p.inline {
					p.prefix = m.inlineCommandPrefix(parent)
					m.monitorPrompt.input.SetValue(p.prefix + value)
					m.monitorPrompt.input.CursorEnd()
				}
				if p.menu.Path == "" || p.menu.Path == "help" {
					p.menu = m.withLocalCommands(p.menu)
				}
				restore := p.restore
				p.restore = nil
				if restore != nil {
					p.selected = min(restore.selected, max(len(p.menu.Choices)-1, 0))
					if p.inline {
						m.monitorPrompt.input.SetValue(restore.draft)
						m.monitorPrompt.input.CursorEnd()
					}
				}
				if p.menu.Picker && restore == nil {
					for i, o := range p.menu.Choices {
						if o.Selected {
							p.selected = i
							break
						}
					}
				}
				if p.inline && !p.menu.Input {
					m.moveInlineCommandSelection(0)
				}
				if p.menu.Input {
					p.input = textinput.New()
					p.input.CharLimit = p.menu.InputLimit
					if p.input.CharLimit <= 0 {
						p.input.CharLimit = 512
					}
					p.input.SetWidth(max(m.monitorDashboardLayout().contentWidth-6, 1))
					p.input.SetValue(p.menu.Value)
					if restore != nil {
						p.input.SetValue(restore.input)
					} else if p.inline && m.commandQuery() != "" {
						// Keep argument text entered while the catalogue loaded.
						p.input.SetValue(m.commandQuery())
					}
					if p.inline {
						m.monitorPrompt.input.SetValue(p.prefix + p.input.Value())
						m.monitorPrompt.input.CursorEnd()
						return m, nil, true
					}
					cmd := p.input.Focus()
					return m, cmd, true
				}
				if commandInputReview(p.menu.Path) && len(p.menu.Choices) == 1 {
					if o := p.menu.Choices[0]; o.Action && !m.commandNeedsConfirmation(o) {
						return m.executeMonitorCommand(o)
					}
					p.detail = true
					p.until = time.Now().Add(30 * time.Second)
				}
				if restore == nil {
					cmd := m.advanceInlineCommand()
					return m, cmd, true
				}
			}
		}
		return m, nil, true
	}
	if !p.open {
		if key, ok := msg.(tea.KeyPressMsg); ok && key.String() == "/" && m.meterView == viewMonitor && m.monitorContextDetail != "" && !m.monitorPrompt.input.Focused() && !m.scheduleUI.open && !m.monitorQueue.open {
			focus := m.focusMonitorPrompt()
			if m.monitorPrompt.input.Focused() {
				if m.monitorPrompt.input.Value() == "" {
					m.monitorPrompt.input.SetValue("/")
				}
				if codex.IsSessionCommand(m.monitorPrompt.input.Value()) {
					return m, tea.Batch(focus, m.syncMonitorSuggestions()), true
				}
				// An unfocused ordinary draft must not be overwritten by '/'.
			}
			return m.openMonitorCommands("")
		}
		return m, nil, false
	}
	// Only suppress repeats that can submit/open a choice. Right still belongs
	// to text editors (including inline filters) and local checkbox reordering.
	if key, ok := msg.(tea.KeyPressMsg); ok && key.IsRepeat && (key.String() == "enter" ||
		key.String() == "right" && !p.inline && !p.menu.Input && !p.menu.Multiple) {
		return m, nil, true
	}
	if m.meterView != viewMonitor || m.monitorContextTarget() != p.session {
		m.closeMonitorCommands()
		return m, nil, false
	}

	if p.inline {
		if next, cmd, handled := m.updateInlineCommands(msg); handled {
			return next, cmd, true
		} else {
			m = next
			p = &m.monitorCommands
		}
	}
	if p.menu.Input && !p.busy && !p.inline {
		if key, ok := msg.(tea.KeyPressMsg); ok {
			switch key.String() {
			case "esc":
				cmd := m.escapeMonitorCommands()
				return m, cmd, true
			case "enter":
				return m.reviewMonitorCommandInput()
			case "ctrl+c":
				m.closeMonitorCommands()
				return m, nil, false
			}
		}
		if _, mouse := msg.(tea.MouseMsg); !mouse {
			before := p.input.Value()
			var cmd tea.Cmd
			p.input, cmd = p.input.Update(msg)
			switch msg.(type) {
			case tea.KeyPressMsg, tea.PasteMsg:
				return m, cmd, true
			}
			// Private clipboard/cursor events belong to the widget. Dashboard
			// ticks, telemetry, resize and action results must keep flowing;
			// swallowing one tick permanently stops its self-scheduling loop.
			if cmd != nil || p.input.Value() != before {
				return m, cmd, true
			}
		}
	}
	if key, ok := msg.(tea.KeyPressMsg); ok {
		if p.menu.Multiple {
			switch key.String() {
			case "space":
				return m.chooseMonitorCommand()
			case "left", "right":
				d := 1
				if key.String() == "left" {
					d = -1
				}
				target := p.selected + d
				if target >= 0 && target < len(p.menu.Choices) {
					p.menu.Choices = append([]codex.SessionCommandChoice(nil), p.menu.Choices...)
					p.menu.Choices[p.selected], p.menu.Choices[target] = p.menu.Choices[target], p.menu.Choices[p.selected]
					p.selected = target
				}
				return m, nil, true
			}
		}
		switch key.String() {
		case "esc":
			cmd := m.escapeMonitorCommands()
			return m, cmd, true
		case "q", "ctrl+c", "tab", "shift+tab":
			m.closeMonitorCommands()
			return m, nil, false
		case "t":
			return m, nil, false
		case "left", "backspace":
			cmd := m.backMonitorCommands()
			return m, cmd, true
		case "f":
			if !p.busy {
				cmd := m.loadMonitorCommands(p.menu.Path, true)
				return m, cmd, true
			}
		case "/":
			cmd := m.navigateMonitorCommands("")
			return m, cmd, true
		case "enter", "right":
			if p.menu.Picker && key.String() == "right" {
				return m, nil, true
			}
			if p.detail && p.notice == "" && time.Now().After(p.until) {
				p.detail = false
			}
			if !p.detail {
				return m.chooseMonitorCommand()
			}
			if key.String() == "enter" && strings.HasPrefix(p.menu.Path, "approve/") && !m.confirmations.Required(confirmation.Command(false)) {
				return m.confirmMonitorCommand()
			}
		case "c", "C":
			return m.confirmMonitorCommand()
		case "up", "down", "pgup", "pgdown":
			d := 1
			if key.String() == "up" || key.String() == "pgup" {
				d = -1
			}
			if strings.HasPrefix(key.String(), "pg") {
				d *= 10
			}
			m.moveMonitorCommandCursor(d)
		}
		return m, nil, true
	}
	if mouse, ok := msg.(tea.MouseMsg); ok {
		popup := m.monitorCommandPopup()
		v := mouse.Mouse()
		if popup.height == 0 || !popup.contains(v.X, v.Y) {
			p.hover, p.footerHover = -1, ""
			if _, click := msg.(tea.MouseClickMsg); click && v.Button == tea.MouseLeft {
				area := m.monitorComposerPopupArea()
				w, h := m.monitorPromptSize()
				if p.inline && v.X >= area.x && v.X < area.x+area.width && v.Y >= area.y+area.height && v.Y < area.y+h && m.monitorPromptRows(w, h) > 0 {
					return m, nil, false // Keep the expansion while editing its query.
				}
				m.closeMonitorCommands()
				m.monitorSuggestions = monitorSuggestionState{request: m.monitorSuggestions.request + 1, dismissed: m.monitorPrompt.input.Value()}
			}
			return m, nil, false
		}
		x, y := v.X-popup.x-2, v.Y-popup.y-1
		if v.Button == tea.MouseWheelUp || v.Button == tea.MouseWheelDown {
			d := 3
			if v.Button == tea.MouseWheelUp {
				d = -3
			}
			m.moveMonitorCommandCursor(d)
			return m, nil, true
		}
		rows := m.monitorCommandRows(popup.width, popup.height)
		p.hover = -1
		p.footerHover = ""
		_, click := msg.(tea.MouseClickMsg)
		if x >= 0 && y >= 0 && y < min(len(rows), m.commandContentRows(popup.height)) && rows[y].action == "choose" {
			p.hover = rows[y].choice
			if click && v.Button == tea.MouseLeft {
				if p.menu.Picker {
					if p.selected != p.hover {
						p.reviewedChoice = ""
					}
					p.selected = p.hover
					if o, ok := m.commandChoice(); ok && o.Action && !m.commandNeedsConfirmation(o) {
						return m.chooseMonitorCommand()
					}
					return m, nil, true
				}
				p.selected = p.hover
				return m.chooseMonitorCommand()
			}
		}
		if y == popup.height-3 {
			for _, b := range m.commandFooter(popup.width) {
				w := ansi.StringWidth(b.text)
				if x >= 0 && x < w {
					p.footerHover = b.action
					if click && v.Button == tea.MouseLeft {
						switch b.action {
						case "review":
							return m.reviewMonitorCommandInput()
						case "stage":
							return m.chooseMonitorCommand()
						case "confirm":
							return m.confirmMonitorCommand()
						case "back":
							cmd := m.backMonitorCommands()
							return m, cmd, true
						case "refresh":
							cmd := m.loadMonitorCommands(p.menu.Path, true)
							return m, cmd, true
						case "close":
							cmd := m.cancelMonitorCommands()
							return m, cmd, true
						}
					}
					break
				}
				x -= w + 2
			}
		}
		return m, nil, true
	}
	return m, nil, false
}

func (m *Model) moveMonitorCommandCursor(delta int) {
	p := &m.monitorCommands
	switch {
	case p.inline:
		m.moveInlineCommandSelection(delta)
	case p.detail:
		p.scroll = max(0, p.scroll+delta)
	default:
		selected := min(max(0, p.selected+delta), max(len(p.menu.Choices)-1, 0))
		if selected != p.selected {
			p.selected, p.reviewedChoice = selected, ""
		}
	}
}

func (m Model) reviewMonitorCommandInput() (Model, tea.Cmd, bool) {
	p := &m.monitorCommands
	if !p.menu.Input || !codex.SessionCommandInputPath(p.menu.Path) || p.busy {
		return m, nil, true
	}
	name := strings.TrimSpace(p.input.Value())
	if name == "" {
		return m, nil, true
	}
	cmd := m.navigateMonitorCommands(p.menu.Path + "/" + url.PathEscape(name))
	return m, cmd, true
}
