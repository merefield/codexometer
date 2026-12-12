package ui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// viewportRange is shared by drawing and input. Always start scrolling from
// the clamped position so resizing or replacing content cannot strand a pane.
func viewportRange(total, rows, offset int) (start, end int) {
	rows = max(rows, 0)
	start = min(max(offset, 0), max(total-rows, 0))
	return start, min(start+rows, total)
}

func verticalWheelDirection(button tea.MouseButton) int {
	switch button {
	case tea.MouseWheelUp:
		return -1
	case tea.MouseWheelDown:
		return 1
	default:
		return 0
	}
}

// Route scrolls only to the panel under the pointer. Sessions owns its own
// routing so slash menus, queues and other overlays retain first refusal.
func (m *Model) scrollDashboardWheel(wheel tea.MouseWheelMsg) bool {
	delta := verticalWheelDirection(wheel.Button)
	if delta == 0 || m.meterView == viewMonitor {
		return false
	}
	g := m.dashboardLayout()
	panel := monitorRect{x: 2, y: g.meterY, width: g.contentWidth, height: g.meterHeight}
	if !panel.contains(wheel.X, wheel.Y) {
		return false
	}
	switch m.meterView {
	case viewBenchmark:
		switch {
		case m.benchmarkScopeOpen:
			m.scrollBenchmarkScope(delta)
		case m.benchmarkDetail != nil:
			m.scrollBenchmarkDetail(delta * 3)
		default:
			area := layoutBenchmarkArea(g.contentWidth, g.meterHeight)
			if wheel.Y >= g.meterY+area.topHeight {
				m.scrollBenchmarkRows(-delta * min(m.benchmarkPageSize(), 3))
			}
		}
		m.benchmarkRunHovered = false
		m.benchmarkHoveredRun = ""
		m.hoveredButton = footerButtonNone
	case viewResets, viewThresholds:
		m.scrollQuotaPanel(delta * 3)
	case viewUsage:
		if m.history.mode >= 7 && wheel.Y >= g.meterY+2 {
			m.scrollUsageReport(delta * 3)
		}
	default:
		return false
	}
	return true
}

func (m *Model) scrollQuotaPanel(delta int) {
	g := m.dashboardLayout()
	width, rows, colors := max(g.contentWidth-4, 1), max(g.meterHeight-2, 1), paletteFor(m.theme)
	var lines []string
	var offset *int
	if m.meterView == viewThresholds {
		lines, offset = m.thresholdDetailLines(width, colors), &m.thresholdScroll
	} else {
		lines, offset = m.resetDetailLines(width, colors), &m.resetScroll
	}
	start, _ := viewportRange(len(lines), rows, *offset)
	*offset, _ = viewportRange(len(lines), rows, start+delta)
}

func renderScrollableQuotaPanel(width, height int, title string, lines []string, offset int, colors palette) string {
	rows := max(height-2, 1)
	start, end := viewportRange(len(lines), rows, offset)
	if len(lines) > rows {
		title += " // ↑↓ PgUp/PgDn"
	}
	body := strings.Join(lines[start:end], "\n")
	return lipgloss.NewStyle().MaxWidth(width).MaxHeight(height).Render(frameSized(width, rows, title, body, colors.primary, colors))
}
