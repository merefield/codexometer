package ui

import (
	"context"
	"fmt"
	"image/color"
	"math"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/merefield/codexometer/internal/codex"
	"github.com/merefield/codexometer/internal/i18n"
)

type accountUsageFetcher interface {
	FetchAccountUsage(context.Context) (codex.AccountUsage, error)
}

type accountHistoryState struct {
	data      codex.AccountUsage
	err       error
	loading   bool
	sequence  uint64
	mode      int
	sixMonths bool
	offset    int // periods back from the newest page
	hovered   int // action + 1; zero means none
	group     int
	rowOffset int
}

type accountHistoryMsg struct {
	data     codex.AccountUsage
	err      error
	sequence uint64
}

func (h accountHistoryState) weeks() int {
	if h.sixMonths {
		return 26
	}
	return 52
}

func (m *Model) requestHistory() tea.Cmd {
	if m.meterView != viewUsage || m.history.loading {
		return nil
	}
	fetcher, ok := m.fetcher.(accountUsageFetcher)
	if !ok {
		m.history.err = fmt.Errorf("Account usage is unavailable from this data source")
		return nil
	}
	m.history.loading = true
	m.history.sequence++
	sequence := m.history.sequence
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		data, err := fetcher.FetchAccountUsage(ctx)
		return accountHistoryMsg{data: data, err: err, sequence: sequence}
	}
}

type historyPoint struct {
	date   time.Time
	tokens int64
}

func addTokens(a, b int64) int64 {
	if b > math.MaxInt64-a {
		return math.MaxInt64
	}
	return a + b
}

// Like Codex /usage, use Sunday-based weeks ending in the current UTC
// week. Missing days within a supplied history are zero; future days are not
// plotted. Cumulative totals cover this window, not the lifetime summary.
func historyPoints(data codex.AccountUsage, now time.Time, mode, weekCount int) []historyPoint {
	today := time.Date(now.UTC().Year(), now.UTC().Month(), now.UTC().Day(), 0, 0, 0, 0, time.UTC)
	start := today.AddDate(0, 0, -int(today.Weekday())-(weekCount-1)*7)
	days := int(today.Sub(start)/(24*time.Hour)) + 1
	points := make([]historyPoint, days)
	for i := range points {
		points[i].date = start.AddDate(0, 0, i)
	}
	for _, day := range data.DailyUsageBuckets {
		date, err := time.Parse("2006-01-02", day.StartDate)
		if err != nil || day.Tokens < 0 || date.Before(start) || date.After(today) {
			continue
		}
		i := int(date.Sub(start) / (24 * time.Hour))
		points[i].tokens = addTokens(points[i].tokens, day.Tokens)
	}
	if mode == 0 {
		return points
	}
	weeks := make([]historyPoint, weekCount)
	for i := range weeks {
		weeks[i].date = start.AddDate(0, 0, i*7)
	}
	for i, p := range points {
		weeks[i/7].tokens = addTokens(weeks[i/7].tokens, p.tokens)
	}
	if mode == 2 {
		for i := 1; i < len(weeks); i++ {
			weeks[i].tokens = addTokens(weeks[i].tokens, weeks[i-1].tokens)
		}
	}
	return weeks
}

type historyButton struct {
	action, x int
	label     string
	row       int
}

// Reuse the existing translated chart labels without their former hotkey markup.
func historyTabLabel(key string) string {
	label := strings.NewReplacer("[", "", "]", "", "(", "", ")", "").Replace(i18n.Text(key))
	return "╭ " + strings.TrimSpace(label) + " ╮"
}

func historyButtons(width int, modes ...int) []historyButton {
	report := len(modes) > 0 && modes[0] >= 7
	group := "SURFACE"
	if len(modes) > 1 {
		group = strings.ToUpper(reportDimensions[modes[1]%len(reportDimensions)])
	}
	variants := [][]string{
		{"[ (G) GROUP: " + group + " ]", "[6M]", "[12M]", "[←]", "[→]"},
		{"[G:" + group + "]", "[6M]", "[12M]", "[←]", "[→]"},
		{"G", "6", "12", "←", "→"},
	}
	allActions := []int{9, 5, 6, 3, 4}
	actions := []int{}
	for variant, labels := range variants {
		filtered := []string{}
		for i, action := range allActions {
			// Group and range controls belong below the view tabs.
			if action == 9 && !report || (action == 5 || action == 6) && report {
				continue
			}
			filtered = append(filtered, labels[i])
			if variant == 0 {
				actions = append(actions, action)
			}
		}
		variants[variant] = filtered
	}
	labels, separator := responsiveTabLabels(width, variants)
	tabLabels, tabSeparator := responsiveTabLabels(width, [][]string{
		{historyTabLabel("[ (D)AILY ]"), historyTabLabel("[ (W)EEKLY ]"), historyTabLabel("[ (C)UMULATIVE ]"), i18n.Text("╭ BREAKDOWN ╮"), i18n.Text("╭ WINDOWS ╮")},
		{"╭DAY╮", "╭WEEK╮", "╭SUM╮", "╭BRK╮", "╭WIN╮"},
		{"D", "W", "C", "B", "P"},
	})
	buttons := []historyButton{}
	tabActions := []int{0, 1, 2, 7, 8}
	tabX := 0
	for i, label := range tabLabels {
		if tabX+lipgloss.Width(label) > width {
			break
		}
		buttons = append(buttons, historyButton{action: tabActions[i], x: tabX, label: label})
		tabX += lipgloss.Width(label) + len(tabSeparator)
	}
	x := 0
	for i, label := range labels {
		if x+lipgloss.Width(label) > width {
			break
		}
		buttons = append(buttons, historyButton{action: actions[i], x: x, label: label, row: 1})
		x += lipgloss.Width(label) + len(separator)
	}
	return buttons
}

func historyKey(key string) (int, bool) {
	switch key {
	case "g":
		return 9, true
	case "up":
		return 10, true
	case "down":
		return 11, true
	case "left", "pgup":
		return 3, true
	case "right", "pgdown":
		return 4, true
	case "6":
		return 5, true
	case "1":
		return 6, true
	}
	return 0, false
}

func historyBarGeometry(width, weeks int) historyCalendarLayout {
	available := max(width-8, 1)
	layout := historyCalendarLayout{cellWidth: 1, cellHeight: 1, columns: min(available, weeks)}
	if available >= weeks*2-1 {
		layout.gap = 1
	}
	if available >= weeks*3-1 {
		layout.cellWidth = (available - (weeks - 1)) / weeks
	}
	return layout
}

func (m *Model) activateHistory(action int) {
	if action == 9 {
		if m.history.mode < 7 {
			return
		}
		m.history.group = (m.history.group + 1) % 4
		m.history.rowOffset = 0
		return
	}
	if action == 10 || action == 11 {
		delta := 1
		if action == 10 {
			delta = -1
		}
		m.scrollUsageReport(delta)
		return
	}
	if action == 7 || action == 8 {
		m.history.mode = action
		m.history.offset = 0
		m.history.rowOffset = 0
		return
	}
	if m.history.mode >= 7 && (action == 3 || action == 4) {
		count := 0
		if r := m.history.data.Reports; r != nil {
			if m.history.mode == 7 && r.Daily != nil {
				count = len(r.Daily.Days)
			}
			if m.history.mode == 8 && r.Plan != nil {
				count = len(r.Plan.Periods)
			}
		}
		if action == 3 {
			m.history.offset = min(m.history.offset+1, max(count-1, 0))
		} else {
			m.history.offset = max(m.history.offset-1, 0)
		}
		m.history.rowOffset = 0
		return
	}
	if action == 5 || action == 6 {
		if m.history.mode >= 7 {
			return
		}
		m.history.sixMonths = action == 5
		m.history.offset = 0
		return
	}
	if action < 3 {
		m.history.mode = action
		m.history.offset = 0
		return
	}
	layout := m.dashboardLayout()
	count := m.history.weeks()
	step := historyBarGeometry(layout.contentWidth, count).columns
	if m.history.mode == 0 {
		step = historyCalendarGeometry(layout.contentWidth, layout.meterHeight-3, count).columns
	}
	m.history.offset = min(m.history.offset, max(count-step, 0))
	if action == 3 {
		m.history.offset = min(m.history.offset+step, max(count-step, 0))
	}
	if action == 4 {
		m.history.offset = max(m.history.offset-step, 0)
	}
}

func (m Model) historyButtonAt(x, y int) (int, bool) {
	layout := m.dashboardLayout()
	if y < layout.meterY || y > layout.meterY+1 || y >= layout.meterY+layout.meterHeight {
		return 0, false
	}
	for _, button := range historyButtons(layout.contentWidth, m.history.mode, m.history.group) {
		if y != layout.meterY+button.row {
			continue
		}
		if x >= 2+button.x && x < 2+button.x+lipgloss.Width(button.label) {
			return button.action, true
		}
	}
	return 0, false
}

func usageNumber(n int64) string {
	if n >= 1_000_000_000 {
		return fmt.Sprintf("%.1fB", float64(n)/1e9)
	}
	if n >= 1_000_000 {
		return fmt.Sprintf("%.1fM", float64(n)/1e6)
	}
	if n >= 1_000 {
		return fmt.Sprintf("%.1fK", float64(n)/1e3)
	}
	return fmt.Sprint(n)
}

func optionalUsage(n *int64) string {
	if n == nil || *n < 0 {
		return "—"
	}
	return usageNumber(*n)
}

func optionalUsageDuration(seconds *int64) string {
	if seconds == nil || *seconds < 0 {
		return "—"
	}
	return (time.Duration(*seconds) * time.Second).Round(time.Second).String()
}

func (m Model) historyHeader(width int, colors palette) []string {
	lines := []string{}
	buttons := ""
	row := 0
	for _, button := range historyButtons(width, m.history.mode, m.history.group) {
		if button.row != row {
			lines = append(lines, buttons)
			buttons = ""
			row = button.row
		}
		buttons += strings.Repeat(" ", max(button.x-lipgloss.Width(buttons), 0))
		label := colors.dimmed().Render(button.label)
		if button.action == m.history.mode || (button.action == 5 && m.history.sixMonths) || (button.action == 6 && !m.history.sixMonths) {
			label = colors.label().Bold(true).Render(button.label)
		}
		if m.history.hovered == button.action+1 {
			label = colors.label().Reverse(true).Render(button.label)
		}
		if button.row == 0 {
			style, _ := tabAppearance(button.action == m.history.mode, m.history.hovered == button.action+1, false, colors)
			label = style.Render(button.label)
		}
		buttons += label
	}
	return append(lines, buttons)
}

func (m *Model) scrollUsageReport(delta int) {
	if m.history.mode < 7 {
		return
	}
	g := m.dashboardLayout()
	colors := paletteFor(m.theme)
	_, limit := m.renderUsageReport(g.contentWidth, g.meterHeight, colors, m.historyHeader(g.contentWidth, colors))
	m.history.rowOffset = min(max(min(m.history.rowOffset, limit)+delta, 0), limit)
}

func (m Model) renderHistory(width, height int, colors palette) string {
	lines := m.historyHeader(width, colors)
	if m.history.mode >= 7 {
		report, _ := m.renderUsageReport(width, height, colors, lines)
		return report
	}
	data := m.history.data
	lines = append(lines, colors.label().Render(i18n.Format("LIFETIME // %s TOKENS   PEAK DAY // %s   STREAK // %s DAYS", optionalUsage(data.Summary.LifetimeTokens), optionalUsage(data.Summary.PeakDailyTokens), optionalUsage(data.Summary.CurrentStreakDays))))
	if height >= 8 {
		lines = append(lines, colors.label().Render(i18n.Format("LONGEST TURN // %s   LONGEST STREAK // %s DAYS", optionalUsageDuration(data.Summary.LongestRunningTurnSec), optionalUsage(data.Summary.LongestStreakDays))))
	}
	status := i18n.Format("ACCOUNT HISTORY // UTC // %d WEEKS", m.history.weeks())
	if !data.FetchedAt.IsZero() {
		status = i18n.Text("ACCOUNT HISTORY // UTC // UPDATED ") + data.FetchedAt.Local().Format("15:04:05")
	}
	if m.history.loading {
		status = i18n.Text("FETCHING ACCOUNT HISTORY…")
	}
	if m.history.err != nil {
		status = i18n.Text("UNAVAILABLE // ") + m.history.err.Error()
	}
	if m.history.err != nil && !data.FetchedAt.IsZero() {
		status = i18n.Text("STALE // ") + m.history.err.Error()
	}
	lines = append(lines, colors.dimmed().Render(status))
	if data.TokenStatus == "UNAVAILABLE" {
		lines = append(lines, colors.dimmed().Render("Token history unavailable; other reports may still be available."))
	}
	if data.DailyUsageBuckets == nil {
		lines = append(lines, colors.dimmed().Render(i18n.Text("Token activity history unavailable. Requires a supported Codex CLI and ChatGPT login.")))
	} else if m.history.mode == 0 {
		lines = append(lines, m.renderHistoryCalendar(width, height-len(lines), colors)...)
	} else {
		points := historyPoints(data, time.Now(), m.history.mode, m.history.weeks())
		barLayout := historyBarGeometry(width, m.history.weeks())
		capacity := barLayout.columns
		offset := min(m.history.offset, max(len(points)-capacity, 0))
		end := len(points) - offset
		start := max(end-capacity, 0)
		visible := points[start:end]
		var peak int64
		for _, p := range visible {
			peak = max(peak, p.tokens)
		}
		caption := i18n.Format("%s // %d WEEKS", []string{i18n.Text("DAILY TOKENS"), i18n.Text("WEEKLY TOKENS"), i18n.Text("CUMULATIVE TOKENS")}[m.history.mode], m.history.weeks())
		lines = append(lines, colors.dimmed().Render(caption+i18n.Text(" // SCALE ")+usageNumber(peak)))
		chartHeight := max(height-len(lines)-2, 0)
		for row := chartHeight - 1; row >= 0; row-- {
			axis := ""
			if row == chartHeight-1 {
				axis = usageNumber(peak)
			}
			if row == 0 && chartHeight > 1 {
				axis = "0"
			}
			line := colors.dimmed().Render(fmt.Sprintf("%7s│", axis))
			for i, p := range visible {
				fraction := 0.0
				if peak > 0 {
					fraction = float64(p.tokens)/float64(peak)*float64(chartHeight) - float64(row)
				}
				level := min(max(int(math.Ceil(fraction*8)), 0), 8)
				cell := string([]rune(" ▁▂▃▄▅▆▇█")[level])
				line += colors.label().Render(strings.Repeat(cell, barLayout.cellWidth))
				if i+1 < len(visible) {
					line += strings.Repeat(" ", barLayout.gap)
				}
			}
			lines = append(lines, line)
		}
		plotWidth := len(visible)*(barLayout.cellWidth+barLayout.gap) - barLayout.gap
		lines = append(lines, colors.dimmed().Render("        "+strings.Repeat("─", min(plotWidth, max(width-8, 0)))))
		first, last := historyDate(visible[0].date), historyDate(visible[len(visible)-1].date)
		lines = append(lines, colors.dimmed().Render(first+" → "+last+" // ←/→ OR PGUP/PGDN"))
	}
	for len(lines) < height {
		lines = append(lines, "")
	}
	lines = lines[:min(len(lines), height)]
	for i := range lines {
		lines[i] = ansi.Truncate(lines[i], width, "")
	}
	return strings.Join(lines, "\n")
}

type historyCalendarLayout struct {
	cellWidth, cellHeight, gap, columns int
}

// Prioritise the full selected range over cell size; page only when even
// single-column cells cannot fit beside weekday labels.
func historyCalendarGeometry(width, height, weeks int) historyCalendarLayout {
	available := max(width-4, 1)
	layout := historyCalendarLayout{cellWidth: 1, cellHeight: 1, columns: min(available, weeks)}
	if available >= weeks*2-1 {
		layout.gap = 1
	}
	if available >= weeks*3-1 {
		layout.cellHeight = max(min((height-4)/7, (available-(weeks-1))/(weeks*2)), 1)
		layout.cellWidth = layout.cellHeight * 2
	}
	return layout
}

func historyHeatLevel(tokens, peak int64) int {
	if tokens <= 0 || peak <= 0 {
		return 0
	}
	return min(max(int(math.Ceil(float64(tokens)/float64(peak)*4)), 1), 4)
}

func historyHeatColors(colors palette) []color.Color {
	return []color.Color{blendColors(colors.background, colors.dim), colors.dim, blendColors(colors.dim, colors.primary), colors.primary, colors.accent}
}

func (m Model) renderHistoryCalendar(width, height int, colors palette) []string {
	if height < 11 || width < 12 {
		return []string{colors.dimmed().Render(i18n.Text("Enlarge terminal for daily activity grid (7 weekday rows)."))}
	}
	weeks := m.history.weeks()
	points := historyPoints(m.history.data, time.Now(), 0, weeks)
	layout := historyCalendarGeometry(width, height, weeks)
	cellHeight, columns := layout.cellHeight, layout.columns
	offset := min(m.history.offset, weeks-columns)
	end := weeks - offset
	start := max(end-columns, 0)
	var peak int64
	for _, p := range points {
		peak = max(peak, p.tokens)
	}
	heatColors := historyHeatColors(colors)
	lines := []string{colors.dimmed().Render(i18n.Format("DAILY ACTIVITY // %d WEEKS // UTC", weeks))}
	stride := layout.cellWidth + layout.gap
	monthLabels := ""
	monthWidth := columns*stride - layout.gap
	labelEnd := 0
	lastMonth := ""
	for week := start; week < end; week++ {
		month := i18n.Text(points[week*7].date.Format("Jan"))
		x := (week - start) * stride
		if month != lastMonth && x >= labelEnd && x+lipgloss.Width(month) <= monthWidth {
			monthLabels += strings.Repeat(" ", max(x-lipgloss.Width(monthLabels), 0)) + month
			labelEnd = x + lipgloss.Width(month) + 1
		}
		lastMonth = month
	}
	monthLabels += strings.Repeat(" ", max(monthWidth-lipgloss.Width(monthLabels), 0))
	lines = append(lines, colors.dimmed().Render("    "+monthLabels))
	for day, label := range []string{"Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"} {
		for row := 0; row < cellHeight; row++ {
			prefix := "    "
			if row == 0 {
				prefix = i18n.Text(label) + strings.Repeat(" ", max(4-lipgloss.Width(i18n.Text(label)), 0))
			}
			line := colors.dimmed().Render(prefix)
			for week := start; week < end; week++ {
				i := week*7 + day
				cell := strings.Repeat(" ", layout.cellWidth)
				if i < len(points) {
					level := historyHeatLevel(points[i].tokens, peak)
					glyph := "█"
					if layout.cellWidth == 1 {
						glyph = "■"
					}
					cell = lipgloss.NewStyle().Foreground(heatColors[level]).Render(strings.Repeat(glyph, layout.cellWidth))
				}
				line += cell
				if week+1 < end {
					line += strings.Repeat(" ", layout.gap)
				}
			}
			lines = append(lines, line)
		}
	}
	legend := i18n.Text("LESS ")
	for _, c := range heatColors {
		legend += lipgloss.NewStyle().Foreground(c).Render("██") + " "
	}
	legend += i18n.Format("MORE // PEAK DAY %s", usageNumber(peak))
	lines = append(lines, legend)
	first, last := points[start*7].date, points[min(end*7, len(points))-1].date
	lines = append(lines, colors.dimmed().Render(historyDate(first)+" → "+historyDate(last)))
	return lines
}

func historyDate(at time.Time) string {
	if i18n.Code() == "en-GB" {
		return at.Format("02 Jan 2006")
	}
	return at.Format("2006-01-02")
}
