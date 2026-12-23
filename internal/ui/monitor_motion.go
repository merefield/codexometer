package ui

import (
	"time"

	tea "charm.land/bubbletea/v2"
)

type hoverFrame struct{ latest tea.MouseMotionMsg }

// SessionMouseFilter runs on Bubble Tea's event loop, before Update and View.
// Sample passive movement once per display frame, including the last position
// of a burst. A click always goes straight through with its own coordinates.
func SessionMouseFilter() func(tea.Model, tea.Msg) tea.Msg {
	var pending *hoverFrame
	return func(model tea.Model, msg tea.Msg) tea.Msg {
		switch event := msg.(type) {
		case tea.MouseMotionMsg:
			m, ok := model.(Model)
			if !ok || event.Button != tea.MouseNone || !m.sampleSessionHover() {
				pending = nil
				return msg
			}
			if pending != nil {
				pending.latest = event
				return nil
			}
			frame := &hoverFrame{latest: event}
			pending = frame
			// A batch schedules the timer without rendering a placeholder frame.
			return tea.BatchMsg{tea.Tick(time.Second/60, func(time.Time) tea.Msg { return frame })}
		case *hoverFrame:
			if pending != event {
				return nil
			}
			latest := pending.latest
			pending = nil
			m, ok := model.(Model)
			if !ok || !m.sampleSessionHover() || m.sameSessionHover(latest.X, latest.Y) {
				return nil
			}
			return latest
		case tea.MouseMsg, tea.BlurMsg, tea.WindowSizeMsg:
			// Only newer coordinates or a lost surface invalidate the pointer.
			// Keyboard and paste input leave the final position to be hit-tested
			// against the current layout when the frame arrives.
			pending = nil
		}
		return msg
	}
}

// Clear the old target before routing input: selection, clicks and scrolling
// can all consume the event before the usual hover hit tests run.
func (m *Model) invalidateSessionHover(msg tea.Msg) {
	if m.meterView != viewMonitor {
		return
	}
	switch msg.(type) {
	case tea.MouseMsg, tea.BlurMsg, tea.WindowSizeMsg:
		m.hoveredButton = footerButtonNone
		m.monitorContextHover, m.monitorDismissHover = "", ""
		m.mainTabHovered, m.versionHovered, m.scheduleUI.toggleHover = false, false, false
	}
}

// Leave editors with their own pointer navigation and drag/selection recovery
// on the normal, ordered input path.
func (m *Model) sampleSessionHover() bool {
	return (m.monitorSelection == nil || m.monitorSelection.released) && m.sessionSurfaceActive()
}

func (m Model) sameSessionHover(x, y int) bool {
	m.geometry = &monitorGeometryCache{}
	tab, over := m.mainTabAt(x, y)
	if over != m.mainTabHovered || over && m.hoveredMainTab != tab || m.versionHovered != (m.headerActionAt(x, y) == "version") {
		return false
	}
	dismiss, _ := m.monitorSessionDismissAt(x, y)
	return m.monitorDismissHover == dismiss && m.hoveredButton == m.footerButtonAt(x, y) &&
		m.scheduleUI.toggleHover == m.scheduleToggleAt(x, y) && m.monitorContextHover == m.monitorContextAtInPass(x, y)
}
