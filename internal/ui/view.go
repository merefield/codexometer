package ui

import (
	"fmt"
	imagecolor "image/color"
	"math"
	"regexp"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/merefield/codexometer/internal/codex"
	"github.com/merefield/codexometer/internal/i18n"
)

func (m Model) View() tea.View {
	content := m.highlightMonitorSelection(m.render())
	if !m.inline && m.width > 0 && m.height > 0 {
		// Paint the complete alternate screen without changing the user's
		// terminal profile. Inline mode only paints its own content.
		content = lipgloss.NewStyle().Width(m.width).Height(m.height).Render(content)
	}
	view := tea.NewView(withDefaultBackground(content, paletteFor(m.theme).background))
	view.AltScreen = !m.inline
	view.MouseMode = tea.MouseModeAllMotion
	view.KeyboardEnhancements.ReportEventTypes = true
	return view
}

func (m Model) render() string {
	if m.startup.active() {
		return m.renderStartup()
	}
	if m.startup.pending && !m.inline && (m.width <= 0 || m.height <= 0) {
		return ""
	}
	m.geometry = &monitorGeometryCache{}
	colors := paletteFor(m.theme)
	layout := m.dashboardLayout()
	contentWidth := layout.contentWidth

	account := ""
	if !m.loading || len(m.snapshot.Meters()) > 0 {
		account = m.renderAccount(colors)
	}
	header := renderHeader(contentWidth, m.phase, m.renderSignalStatus(contentWidth, colors), account, m.appVersion, colors)
	parts := []string{header}
	if m.meterView != viewUsage && m.loading && len(m.snapshot.Meters()) == 0 {
		parts = append(parts, renderBoot(contentWidth, m.phase, colors))
	} else {
		if layout.headerSpacer {
			parts = append(parts, strings.Repeat(" ", contentWidth))
		}
		parts = append(parts, m.renderMainTabs(contentWidth, colors))
		if m.meterView.isQuota() {
			parts = append(parts, m.renderQuotaViewTabs(contentWidth, colors))
		}
		if isQuotaGraph(m.meterView) {
			parts = append(parts, m.renderQuotaGraphControls(contentWidth, colors))
		}
		if m.err != nil && m.meterView != viewUsage {
			errorView := renderError(contentWidth, m.err, colors)
			parts = append(parts, errorView)
		}
		if m.meterView.isQuota() && m.resetNotice != "" {
			parts = append(parts, m.renderResetNotice(contentWidth))
		}
		if diagnostic := m.renderQuotaAPIDiagnostic(contentWidth); diagnostic != "" {
			parts = append(parts, diagnostic)
		}
		meters := m.snapshot.Meters()
		if m.meterView.isQuota() && m.meterView != viewResets && m.meterView != viewThresholds {
			meters = m.quotaMetersWithInsights(contentWidth)
		}
		if len(meters) == 0 && m.meterView != viewUsage && m.meterView != viewResets && m.meterView != viewThresholds {
			emptyView := renderError(contentWidth, fmt.Errorf("no quota windows returned"), colors)
			parts = append(parts, emptyView)
		}
		footer := m.renderFooter(contentWidth, colors)
		var graphOptions []quotaPlotOptions
		if isQuotaGraph(m.meterView) {
			graphOptions = m.quotaPlotOptions()
		}
		if m.meterView == viewThresholds {
			parts = append(parts, m.renderThresholds(contentWidth, layout.meterHeight, colors))
		} else if m.meterView == viewResets {
			parts = append(parts, m.renderResets(contentWidth, layout.meterHeight, colors))
		} else if m.meterView == viewUsage {
			parts = append(parts, m.renderHistory(contentWidth, layout.meterHeight, colors))
		} else if m.meterView == viewMonitor {
			parts = append(parts, m.renderMonitorArea(contentWidth, layout.meterHeight, colors).view)
		} else if m.meterView == viewBenchmark {
			parts = append(parts, m.renderBenchmarkArea(contentWidth, layout.meterHeight, colors))
		} else if len(meters) > 1 {
			parts = append(parts, renderMeterGrid(contentWidth, layout.meterHeight, meters, m.meterView, colors, graphOptions...))
		} else if len(meters) == 1 {
			parts = append(parts, renderMeterArea(contentWidth, layout.meterHeight, meters[0], m.meterView, colors, graphOptions...))
		}
		if layout.footerSpacer {
			parts = append(parts, strings.Repeat(" ", contentWidth))
		}
		parts = append(parts, footer)
	}

	panel := lipgloss.JoinVertical(lipgloss.Left, parts...)
	rendered := strings.Split(lipgloss.NewStyle().Margin(1, 2).Render(panel), "\n")
	subtitleRow := strings.Count(header, "\n") + 1
	if subtitleRow < len(rendered) {
		rendered[subtitleRow] = linkHeaderVersion(rendered[subtitleRow], m.appVersion, m.versionHovered, colors)
	}
	return m.withMonitorSuggestions(strings.Join(rendered, "\n"), colors)
}

func renderHeader(width, phase int, signal, account, appVersion string, colors palette) string {
	displayedVersion := displayedHeaderVersion(appVersion)
	if width < 64 {
		title := colors.header().Render("▰ CODEXOMETER ▰")
		subtitle := colors.dimmed().Render(ansi.Truncate(i18n.Text("QUOTA TELEMETRY // VERSION ")+displayedVersion, width, ""))
		return joinRight(title, signal, width) + "\n" + joinRight(subtitle, account, width)
	}
	logo := headerLogo
	beacon := []string{"◉", "◎", "◌", "◎"}[phase%4]
	subtitle := colors.dimmed().Render(i18n.Format("%s QUOTA TELEMETRY CONSOLE · VERSION %s", beacon, displayedVersion))
	return joinRight(colors.header().Render(logo[0]), signal, width) + "\n" +
		colors.header().Render(logo[1]) + "\n" +
		joinRight(subtitle, account, width)
}

func renderBoot(width, phase int, colors palette) string {
	trackWidth := max(width-18, 8)
	position := phase % trackWidth
	track := strings.Repeat("·", position) + "◆" + strings.Repeat("·", trackWidth-position-1)
	return frame(width, i18n.Text("ACQUIRING SIGNAL"), colors.label().Render(track)+"\n"+colors.dimmed().Render(i18n.Text("HANDSHAKE WITH CODEX APP-SERVER IN PROGRESS")), colors.primary, colors)
}

func (m Model) renderAccount(colors palette) string {
	plan := i18n.Text("UNKNOWN PLAN")
	if m.snapshot.RateLimits.PlanType != nil {
		plan = codex.DisplayName(*m.snapshot.RateLimits.PlanType)
	}
	return colors.dimmed().Render(i18n.Text("ACCOUNT // ") + plan)
}

func (m Model) renderSignalStatus(width int, colors palette) string {
	if m.loading {
		return renderColoredSignal(i18n.Text("SCANNING"), colors.accent)
	}
	if m.err != nil {
		return renderColoredSignal(i18n.Text("STALE SIGNAL"), colors.warning)
	}
	signal := snapshotQuotaSignal(m.snapshot, time.Now())
	semantic := lipgloss.NewStyle().Bold(true).Foreground(signal.health.color(colors))
	online := lipgloss.NewStyle().Bold(true).Foreground(colors.primary)
	if width < 24 {
		return semantic.Render(ansi.Truncate("● "+signal.compactLabel(), width, ""))
	}
	if width < 48 {
		label := ansi.Truncate(signal.compactLabel(), max(width-8, 1), "")
		return semantic.Render("●") + online.Render(" ON // ") + semantic.Render(label)
	}
	label := ansi.Truncate(signal.label(), max(width-12, 1), "")
	return semantic.Render("●") + online.Render(i18n.Text(" ONLINE // ")) + semantic.Render(label)
}

func renderColoredSignal(label string, color imagecolor.Color) string {
	return lipgloss.NewStyle().Bold(true).Foreground(color).Render("● " + label)
}

func joinRight(left, right string, width int) string {
	if right == "" {
		return left
	}
	if lipgloss.Width(right) >= width {
		return ansi.Truncate(right, width, "")
	}
	availableLeft := max(width-lipgloss.Width(right)-1, 0)
	if lipgloss.Width(left) > availableLeft {
		left = ansi.Truncate(left, availableLeft, "")
	}
	gap := max(width-lipgloss.Width(left)-lipgloss.Width(right), 1)
	return left + strings.Repeat(" ", gap) + right
}

// Codex can report an expired balance as "0E-10". Match exact decimal
// zero without rounding or underflowing a small non-zero balance.
var zeroCreditBalance = regexp.MustCompile(`^[+-]?(?:0+(?:\.0*)?|\.0+)(?:[eE][+-]?[0-9]+)?$`)

func footerCreditBalance(raw *string) string {
	if raw == nil {
		return ""
	}
	balance := strings.TrimSpace(*raw)
	if zeroCreditBalance.MatchString(balance) {
		return "0"
	}
	return balance
}

func (m Model) renderFooter(width int, colors palette) string {
	remaining := time.Until(m.nextRefresh)
	if remaining < 0 {
		remaining = 0
	}
	left := i18n.Format("AUTO-SCAN %s", compactDuration(remaining))
	if m.sessionWebLinkError {
		left = i18n.Text("Could not open web link.")
	}
	if m.snapshot.RateLimitResetCredits != nil && m.snapshot.RateLimitResetCredits.AvailableCount > 0 {
		left += i18n.Format("  //  RESET TOKENS %d", m.snapshot.RateLimitResetCredits.AvailableCount)
	}
	if credits, ok := m.snapshot.CreditStatus(); ok {
		balance := footerCreditBalance(credits.Balance)
		switch {
		case credits.Unlimited:
			left += i18n.Text("  //  CREDITS UNLIMITED")
		case balance != "":
			left += i18n.Text("  //  CREDITS ") + balance
		case credits.HasCredits:
			left += i18n.Text("  //  CREDITS AVAILABLE")
		}
	}
	if m.threadLinkSource() {
		label := "  //  [L] " + i18n.Text("LINKS")
		if lipgloss.Width(left)+lipgloss.Width(label) <= width {
			left += label
		}
	}
	status := colors.dimmed().Render(ansi.Truncate(left, width, ""))
	if m.meterView == viewMonitor && !m.monitorCommands.open && !m.monitorSummaryFocused && !m.monitorAttentionFocused && !m.finder.include {
		hint := i18n.Text("←/→ DETAIL")
		if lipgloss.Width(status)+2+lipgloss.Width(hint) <= width {
			status = joinRight(status, colors.dimmed().Render(hint), width)
		}
	}
	if m.meterView == viewBenchmark || (m.meterView.isQuota() && m.meterView != viewResets && m.meterView != viewThresholds) {
		status = renderPricingFooter(status, width, colors)
	}
	buttons, separator := footerButtonLayoutWithTheme(width, colors.name, m.meterView)
	controls := make([]string, 0, len(buttons))
	for _, button := range buttons {
		controls = append(controls, footerButtonAppearance(
			colors,
			button.id == m.hoveredButton,
			button.id == m.flashedButton,
		).Render(button.label))
	}
	theme := colors.dimmed().Render(i18n.Format("THEME // %s", colors.name))
	controlLabels := strings.Join(controls, separator)
	controlRow := joinRight(controlLabels, theme, width)
	if m.meterView == viewMonitor && m.monitorSelectionCopied > 0 {
		label := ansi.Truncate(" "+i18n.Format("Copied %d chars", m.monitorSelectionCopied)+" ", width, "")
		badge := colors.header().Foreground(colors.background).Background(colors.primary).Render(label)
		badgeWidth := lipgloss.Width(badge)
		start := (width - badgeWidth) / 2
		leftGap := start - lipgloss.Width(controlLabels)
		rightGap := width - start - badgeWidth - lipgloss.Width(theme)
		if leftGap >= 1 && rightGap >= 1 {
			controlRow = controlLabels + strings.Repeat(" ", leftGap) + badge + strings.Repeat(" ", rightGap) + theme
		} else {
			// Keep the shortcut labels and their mouse targets in place on narrow terminals.
			status = strings.Repeat(" ", start) + badge
		}
	}
	return status + "\n" + controlRow
}

func renderPricingFooter(left string, width int, colors palette) string {
	const minimumWidth = 80
	if width < minimumWidth {
		return left
	}
	label := i18n.Text("PRICES RETRIEVED ") + codex.StandardAPIPricingRetrievedOn + " // OPENAI.COM"
	center := pricingHyperlink(label, colors)
	start := (width - lipgloss.Width(center)) / 2
	if lipgloss.Width(left)+2 > start {
		return left
	}
	return left + strings.Repeat(" ", start-lipgloss.Width(left)) + center
}

func pricingHyperlink(label string, colors palette) string {
	styled := colors.dimmed().Underline(true).Render(label)
	return ansi.SetHyperlink(codex.StandardAPIPricingSourceURL) + styled + ansi.ResetHyperlink()
}

func footerButtonAppearance(colors palette, hovered, flashed bool) lipgloss.Style {
	style := lipgloss.NewStyle().Foreground(colors.dim).Background(colors.background)
	if hovered {
		style = style.Bold(true).Foreground(colors.primary)
	}
	if flashed {
		style = style.Bold(true).Foreground(colors.background).Background(colors.primary)
	}
	return style
}

func renderError(width int, err error, colors palette) string {
	message := err.Error()
	if i18n.Code() != "en-GB" {
		message = ansi.Truncate(message, max(width-4, 0), "...")
	} else if len(message) > width-4 {
		message = message[:max(width-7, 0)] + "..."
	}
	return frame(width, i18n.Text("SIGNAL FAULT"), lipgloss.NewStyle().Foreground(colors.danger).Render(message), colors.danger, colors)
}

func frame(width int, title, body string, color imagecolor.Color, colors palette) string {
	return frameSized(width, 0, title, body, color, colors)
}

func frameSized(width, height int, title, body string, color imagecolor.Color, colors palette) string {
	return frameSizedWithTitleAction(width, height, title, "", body, color, colors)
}

func frameSizedWithTitleAction(width, height int, title, action, body string, color imagecolor.Color, colors palette) string {
	return frameSizedWithActions(width, height, title, action, "", body, color, colors)
}

func frameSizedWithActions(width, height int, title, titleAction, footerAction, body string, color imagecolor.Color, colors palette) string {
	width = max(width, 1)
	style := lipgloss.NewStyle().
		Width(width).
		Padding(0, 1).
		Border(lipgloss.RoundedBorder()).
		BorderTop(false).
		BorderForeground(color).
		BorderBackground(colors.background).
		Foreground(colors.primary).
		Background(colors.background)
	if height > 0 {
		// Lip Gloss v2 includes the bottom border in Height. The title is
		// rendered separately, so preserve the existing body allocation by
		// reserving one extra row for that border.
		style = style.Height(height + 1)
	}
	renderedBody := withDefaultBackground(style.Render(body), colors.background)
	if footerAction != "" {
		lines := strings.Split(renderedBody, "\n")
		lines[len(lines)-1] = renderFrameFooterWithAction(width, footerAction, color, colors)
		renderedBody = strings.Join(lines, "\n")
	}
	return renderFrameTitleWithAction(width, title, titleAction, color, colors) + "\n" + renderedBody
}

func renderFrameTitle(width int, title string, color imagecolor.Color, colors palette) string {
	return renderFrameTitleWithAction(width, title, "", color, colors)
}

func renderFrameTitleWithAction(width int, title, action string, color imagecolor.Color, colors palette) string {
	width = max(width, 1)
	border := lipgloss.RoundedBorder()
	borderStyle := lipgloss.NewStyle().Foreground(color).Background(colors.background)
	if width == 1 {
		return borderStyle.Render(border.Top)
	}
	if width == 2 {
		return borderStyle.Render(border.TopLeft + border.TopRight)
	}

	actionWidth := lipgloss.Width(action)
	if actionWidth > 0 && width < actionWidth+8 {
		action = ""
		actionWidth = 0
	}
	titleWidth := max(width-6, 0)
	if actionWidth > 0 {
		titleWidth = max(width-actionWidth-6, 0)
	}
	title = strings.TrimSpace(ansi.Truncate(title, titleWidth, ""))
	if title == "" {
		if actionWidth > 0 {
			return borderStyle.Render(border.TopLeft+strings.Repeat(border.Top, width-actionWidth-4)+" ") + action + borderStyle.Render(border.Top+border.TopRight)
		}
		return borderStyle.Render(border.TopLeft + strings.Repeat(border.Top, width-2) + border.TopRight)
	}
	prefix := border.TopLeft + border.Top + " "
	// Join the horizontal rule directly into the corner. Optional title actions
	// retain their leading padding, but must not leave a visual hole after them.
	suffix := borderStyle.Render(border.Top + border.TopRight)
	if actionWidth > 0 {
		suffix = borderStyle.Render(" ") + action + borderStyle.Render(border.Top+border.TopRight)
	}
	middleWidth := max(width-lipgloss.Width(prefix)-lipgloss.Width(title)-lipgloss.Width(suffix), 0)
	middle := ""
	if middleWidth > 0 {
		middle = " " + strings.Repeat(border.Top, middleWidth-1)
	}
	titleStyle := lipgloss.NewStyle().Bold(true).Foreground(color).Background(colors.background)
	return borderStyle.Render(prefix) + titleStyle.Render(title) + borderStyle.Render(middle) + suffix
}

func renderFrameFooterWithAction(width int, action string, color imagecolor.Color, colors palette) string {
	width = max(width, 1)
	border := lipgloss.RoundedBorder()
	borderStyle := lipgloss.NewStyle().Foreground(color).Background(colors.background)
	if width == 1 {
		return borderStyle.Render(border.Bottom)
	}
	if width == 2 {
		return borderStyle.Render(border.BottomLeft + border.BottomRight)
	}
	actionWidth := lipgloss.Width(action)
	if actionWidth == 0 || width < actionWidth+4 {
		return borderStyle.Render(border.BottomLeft + strings.Repeat(border.Bottom, width-2) + border.BottomRight)
	}
	middleWidth := width - actionWidth - 4
	return borderStyle.Render(border.BottomLeft+strings.Repeat(border.Bottom, middleWidth)+" ") + action + borderStyle.Render(" "+border.BottomRight)
}

func countdown(at time.Time) string {
	return countdownFrom(time.Now(), at)
}

func countdownFrom(now, at time.Time) string {
	d := at.Sub(now)
	if d <= 0 {
		return "00:00:00"
	}
	hours := int(d.Hours())
	minutes := int(d.Minutes()) % 60
	seconds := int(d.Seconds()) % 60
	if hours > 99 {
		return fmt.Sprintf("%dD %02d:%02d", hours/24, hours%24, minutes)
	}
	return fmt.Sprintf("%02d:%02d:%02d", hours, minutes, seconds)
}

func compactDuration(d time.Duration) string {
	seconds := int(math.Ceil(d.Seconds()))
	return fmt.Sprintf("%02d:%02d", max(seconds, 0)/60, max(seconds, 0)%60)
}
