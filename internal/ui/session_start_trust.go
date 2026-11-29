package ui

import (
	"context"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/merefield/codexometer/internal/codex"
	"github.com/merefield/codexometer/internal/i18n"
)

type newSessionTrustLayout struct {
	path, warning []string
	buttons       []monitorNavigationButton
	ready         bool
}

func (m Model) layoutNewSessionTrust(width, height int) newSessionTrustLayout {
	inner := max(width-4, 1)
	g := newSessionTrustLayout{
		path:    wrapProse(m.newSession.trust.Directory, inner),
		warning: wrapProse(i18n.Text("Trust is saved. Folder settings and hooks may run code before the first message."), inner),
	}
	trust := monitorNavigationButton{label: i18n.Text("[ (T) Trust & send ]"), action: "new:trust", enabled: true}
	back := monitorNavigationButton{label: i18n.Text("[ Esc Back ]"), action: "new:back", enabled: true}
	row := 1 + len(g.path) + len(g.warning)
	if width-4 >= ansi.StringWidth(trust.label)+1+ansi.StringWidth(back.label) && row < height-1 {
		g.buttons = []monitorNavigationButton{trust, back}
		layoutNavigationButtons(g.buttons, 2, row)
		g.ready = true
	}
	return g
}

func (m Model) renderNewSessionTrust(g newSessionTrustLayout, width, height int, colors palette) string {
	title := i18n.Text("TRUST THIS FOLDER?")
	if height <= 2 {
		return renderFrameTitle(width, title, colors.warning, colors) + strings.Repeat("\n", max(height-1, 0))
	}
	var body []string
	if g.ready {
		for _, line := range g.path {
			body = append(body, colors.label().Bold(true).Render(line))
		}
		for _, line := range g.warning {
			body = append(body, colors.label().Foreground(colors.warning).Render(line))
		}
		body = append(body, m.renderMonitorNavigationButtons(g.buttons, colors.label(), colors))
	} else {
		body = wrapProse(i18n.Text("Enlarge the terminal to review folder trust, or press Esc to go back."), max(width-4, 1))
	}
	return frameSized(width, height-2, title, strings.Join(body[:min(len(body), height-2)], "\n"), colors.warning, colors)
}

func (m Model) updateNewSessionTrust(message tea.Msg, width, height, y int) (Model, tea.Cmd, bool) {
	g := m.layoutNewSessionTrust(width, height)
	action := ""
	switch event := message.(type) {
	case tea.KeyPressMsg:
		switch event.String() {
		case "ctrl+c":
			return m, nil, false
		case "esc":
			action = "new:back"
		case "t":
			if !event.IsRepeat && g.ready {
				action = "new:trust"
			}
		}
	case tea.MouseClickMsg:
		if event.Button == tea.MouseLeft {
			action = monitorNavigationButtonsHit(g.buttons, event.X-2, event.Y-y)
		}
	case tea.MouseMotionMsg:
		hover := monitorNavigationButtonsHit(g.buttons, event.X-2, event.Y-y)
		if hover != "" || strings.HasPrefix(m.monitorContextHover, "new:") {
			m.monitorContextHover = hover
			return m, nil, true
		}
		return m, nil, false
	case tea.PasteMsg:
	default:
		return m, nil, false
	}
	d := &m.newSession
	switch action {
	case "new:back":
		d.trust, m.monitorContextHover = nil, ""
	case "new:trust":
		starter, ok := m.fetcher.(codex.SessionTrustClient)
		if !ok || d.scope != m.finder.scope {
			d.trust = nil
			d.notice = i18n.Text("Codex connection changed. Close this draft and open a new one.")
			return m, nil, true
		}
		review := *d.trust
		m.monitorContextHover = ""
		cmd := m.sendNewSession(func(ctx context.Context, scope, directory, value string) (string, error) {
			return starter.TrustAndStartSession(ctx, scope, directory, value, review)
		})
		return m, cmd, true
	}
	return m, nil, true
}
