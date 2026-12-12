package ui

import (
	tea "charm.land/bubbletea/v2"
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/merefield/codexometer/internal/codex"
	"github.com/merefield/codexometer/internal/i18n"
)

type benchmarkGeometry struct {
	width          int
	height         int
	topHeight      int
	tableHeight    int
	controlsHeight int
	statusHeight   int
	controlsWidth  int
	statusWidth    int
	stacked        bool
}

type benchmarkSortColumn int

const (
	benchmarkSortNone benchmarkSortColumn = iota
	benchmarkSortRank
	benchmarkSortModel
	benchmarkSortEffort
	benchmarkSortTask
	benchmarkSortResult
	benchmarkSortTime
	benchmarkSortTokens
	benchmarkSortCost
)

type benchmarkColumn struct {
	sort  benchmarkSortColumn
	title string
	x     int
	width int
}

type benchmarkControlSegment struct {
	text    string
	button  footerButtonID
	enabled bool
	active  bool
}

type benchmarkDetailTranscriptCache struct {
	valid            bool
	run              string
	width            int
	theme            themeID
	correct          bool
	interactionCount int
	lastInteraction  codex.BenchmarkInteraction
	lines            []string
}

var (
	benchmarkDetailCopyLabel  = i18n.Text("[ (C)OPY ]")
	benchmarkDetailCloseLabel = i18n.Text("[ (X) CLOSE ]")
	benchmarkClearAllLabel    = i18n.Text("[ (L) CLEAR ALL ]")
	benchmarkScopeCancelLabel = i18n.Text("[ (X) CANCEL ]")
	benchmarkScopeDoneLabel   = i18n.Text("[ (D) DONE ]")
)

func layoutBenchmarkArea(width, height int) benchmarkGeometry {
	width = max(width, 1)
	height = max(height, 1)
	// Keep three status rows available for runtime state, current trial detail,
	// and evaluator limits while still giving the matrix most vertical space.
	topHeight := min(5, height)
	controlsWidth := min(max(width*3/5, 38), max(width-1, 1))
	statusWidth := max(width-controlsWidth-1, 1)
	// A framed status panel needs enough room for useful content. Once that is no
	// longer true, stack it below the controls instead of letting Lip Gloss grow
	// the row beyond the terminal width.
	if statusWidth < 12 {
		controlsHeight := min(5, height)
		statusHeight := 0
		if height-controlsHeight >= 10 {
			statusHeight = 5
		}
		return benchmarkGeometry{
			width: width, height: height, topHeight: controlsHeight + statusHeight,
			tableHeight:    max(height-controlsHeight-statusHeight, 0),
			controlsHeight: controlsHeight, statusHeight: statusHeight,
			controlsWidth: width, statusWidth: width, stacked: true,
		}
	}
	return benchmarkGeometry{
		width: width, height: height, topHeight: topHeight,
		tableHeight:    max(height-topHeight, 0),
		controlsHeight: topHeight, statusHeight: topHeight,
		controlsWidth: controlsWidth, statusWidth: statusWidth,
	}
}

func (m Model) renderBenchmarkArea(width, height int, colors palette) string {
	width, height = max(width, 1), max(height, 1)
	if height < 3 {
		lines := []string{fitTableCell(i18n.Text("BENCHMARK // TERMINAL TOO SHORT"), width)}
		for len(lines) < height {
			lines = append(lines, strings.Repeat(" ", width))
		}
		return colors.dimmed().Render(strings.Join(lines, "\n"))
	}
	if m.benchmarkScopeOpen {
		return m.renderBenchmarkScope(width, height, colors)
	}
	if m.benchmarkDetail != nil {
		return m.renderBenchmarkDetail(width, height, colors)
	}
	layout := layoutBenchmarkArea(width, height)
	controls := m.renderBenchmarkControls(layout.controlsWidth, layout.controlsHeight, colors)
	top := controls
	if layout.statusHeight > 0 {
		status := m.renderBenchmarkStatus(layout.statusWidth, layout.statusHeight, colors)
		if layout.stacked {
			top = lipgloss.JoinVertical(lipgloss.Left, controls, status)
		} else {
			top = lipgloss.JoinHorizontal(lipgloss.Top, controls, " ", status)
		}
	}
	view := top
	if layout.tableHeight >= 3 {
		view = lipgloss.JoinVertical(lipgloss.Left, top, m.renderBenchmarkTable(width, layout.tableHeight, colors))
	}
	if padding := height - lipgloss.Height(view); padding > 0 {
		view += strings.Repeat("\n", padding)
	}
	return view
}

func (m Model) renderBenchmarkDetail(width, height int, colors palette) string {
	width, height = max(width, 1), max(height, 1)
	if m.benchmarkDetail == nil {
		return ""
	}
	innerWidth := max(width-4, 1)
	bodyHeight := max(height-2, 1)
	header, transcript := m.benchmarkDetailSections(innerWidth, colors)
	lineCount := len(header) + len(transcript)
	maximum := max(lineCount-bodyHeight, 0)
	scroll := min(max(m.benchmarkDetailScroll, 0), maximum)
	end := min(scroll+bodyHeight, lineCount)
	visible := benchmarkDetailLineRange(header, transcript, scroll, end)
	for len(visible) < bodyHeight {
		visible = append(visible, strings.Repeat(" ", innerWidth))
	}
	detailState := i18n.Text("RUN DETAIL")
	if m.benchmarkDetailActive {
		detailState = i18n.Text("LIVE RUN DETAIL // IN PROGRESS")
	}
	title := i18n.Format("%s // BENCHMARK-ONLY // LINES %d-%d/%d", detailState, min(scroll+1, lineCount), end, lineCount)
	return frameSizedWithActions(
		width,
		bodyHeight,
		ansi.Truncate(title, max(innerWidth-4, 1), ""),
		m.renderBenchmarkDetailControl(benchmarkDetailCloseLabel, footerButtonBenchmarkClose, colors),
		m.renderBenchmarkDetailControl(benchmarkDetailCopyLabel, footerButtonBenchmarkCopy, colors),
		strings.Join(visible, "\n"),
		colors.primary,
		colors,
	)
}

func (m Model) benchmarkDetailLines(width int, colors palette) []string {
	result, ok := m.benchmarkDetailResult()
	if !ok {
		return nil
	}
	header := benchmarkDetailHeaderLines(result, m.benchmarkDetailActive, width, colors)
	transcript := m.benchmarkDetailTranscriptLines(result, width, colors)
	lines := make([]string, 0, len(header)+len(transcript))
	lines = append(lines, header...)
	lines = append(lines, transcript...)
	return lines
}

func (m Model) benchmarkDetailSections(width int, colors palette) ([]string, []string) {
	result, ok := m.benchmarkDetailResult()
	if !ok {
		return nil, nil
	}
	return benchmarkDetailHeaderLines(result, m.benchmarkDetailActive, width, colors), m.benchmarkDetailTranscriptLines(result, width, colors)
}

func benchmarkDetailHeaderLines(result codex.BenchmarkResult, active bool, width int, colors palette) []string {
	model := result.DisplayName
	if model == "" {
		model = result.Model
	}
	if result.ActualModel != "" && result.ActualModel != result.Model {
		model += " → " + result.ActualModel
	}
	outcome := i18n.Text("FAIL")
	outcomeStyle := lipgloss.NewStyle().Bold(true).Foreground(colors.danger)
	if result.Stopped {
		outcome = i18n.Text("STOPPED")
		outcomeStyle = lipgloss.NewStyle().Bold(true).Foreground(colors.warning)
	} else if active {
		outcome = i18n.Text("IN PROGRESS")
		outcomeStyle = lipgloss.NewStyle().Bold(true).Foreground(colors.accent)
	} else if result.Correct {
		outcome = i18n.Text("PASS")
		outcomeStyle = lipgloss.NewStyle().Bold(true).Foreground(colors.primary)
	}
	if result.Provider == "digbench" && !active && !result.Stopped {
		if result.Correct {
			outcome = "WIN"
		} else if result.Failure != "" {
			outcome = i18n.Text("INCOMPLETE")
		} else {
			outcome = "LOSS"
		}
	}
	lines := []string{
		outcomeStyle.Render(fitTableCell(i18n.Text("RESULT // ")+outcome, width)),
		colors.label().Render(fitTableCell(i18n.Text("MODEL // ")+model+i18n.Text(" // EFFORT // ")+strings.ToUpper(result.Effort), width)),
		colors.label().Render(fitTableCell(i18n.Text("TASK // ")+result.TaskName+i18n.Text(" // TIME // ")+formatBenchmarkDuration(result.Duration), width)),
	}
	if result.Provider == "digbench" {
		level := fmt.Sprintf("%d", result.CurrentLevel)
		if result.MaxLevel > 0 {
			level = fmt.Sprintf("%d/%d", result.CurrentLevel, result.MaxLevel)
		}
		lines = append(lines, colors.label().Render(fitTableCell(fmt.Sprintf(
			"DIGBENCH // LEVEL %s // BEATEN %d // STEPS %d // STATUS %s",
			level, result.LevelsBeaten, result.Steps, result.GameStatus,
		), width)))
		lines = append(lines, colors.dimmed().Render(fitTableCell(
			"WORKFLOW // POLICY → PROMPT → TOOLS → TOOL REQUEST/RESPONSE → MOVE → STATE → FINAL RESPONSE",
			width,
		)))
	}
	usage := i18n.Text("TOKENS // N/A")
	if result.UsageKnown {
		usage = i18n.Text("TOKENS // ") + benchmarkUsageDetail(result)
	}
	lines = append(lines, colors.dimmed().Render(fitTableCell(usage, width)))
	cost := "API EQ // N/A"
	if result.CostKnown {
		cost = fmt.Sprintf("API EQ // ~$%.4f", result.CostUSD)
	} else if result.CostIssue != "" {
		cost += " // " + result.CostIssue
	}
	lines = append(lines, colors.dimmed().Render(fitTableCell(cost, width)))
	if result.Failure != "" {
		label := i18n.Text("FAILURE // ")
		if result.Stopped {
			label = i18n.Text("STOP ISSUE // ")
		}
		lines = append(lines, lipgloss.NewStyle().Foreground(colors.danger).Render(fitTableCell(label+result.Failure, width)))
	}
	lines = append(lines, colors.dimmed().Render(strings.Repeat("─", width)))
	return lines
}

func (m Model) benchmarkDetailTranscriptLines(result codex.BenchmarkResult, width int, colors palette) []string {
	if len(result.Interactions) == 0 {
		return benchmarkDetailUnavailableLines(width, colors)
	}
	cache := m.benchmarkDetailCache
	if cache.matches(result, width, m.theme) {
		return cache.lines
	}
	return buildBenchmarkDetailTranscriptLines(result.Interactions, 0, width, colors, result.Correct)
}

func benchmarkDetailUnavailableLines(width int, colors palette) []string {
	return []string{
		colors.label().Render(fitTableCell(i18n.Text("BENCHMARK TRANSCRIPT // UNAVAILABLE"), width)),
		colors.dimmed().Render(fitTableCell("This result predates detail capture or was supplied by demo data.", width)),
	}
}

func buildBenchmarkDetailTranscriptLines(interactions []codex.BenchmarkInteraction, start, width int, colors palette, correct bool) []string {
	lines := make([]string, 0, max(len(interactions)-start, 0)*3)
	for index := start; index < len(interactions); index++ {
		interaction := interactions[index]
		if index > 0 {
			lines = append(lines, colors.dimmed().Render(strings.Repeat("─", width)))
		}
		heading := fmt.Sprintf("%s // +%s", strings.ToUpper(string(interaction.Kind)), formatBenchmarkDuration(interaction.Elapsed))
		headingStyle := colors.label()
		if interaction.Kind == codex.BenchmarkInteractionVerifier && !correct {
			headingStyle = lipgloss.NewStyle().Bold(true).Foreground(colors.danger)
		}
		lines = append(lines, headingStyle.Render(fitTableCell(heading, width)))
		contentStyle := lipgloss.NewStyle().Foreground(colors.primary)
		if interaction.Kind == codex.BenchmarkInteractionPolicy {
			contentStyle = lipgloss.NewStyle().Foreground(colors.warning)
		}
		for _, line := range benchmarkDetailWrap(interaction.Content, width) {
			lines = append(lines, contentStyle.Render(fitTableCell(line, width)))
		}
	}
	return lines
}

func (cache benchmarkDetailTranscriptCache) matches(result codex.BenchmarkResult, width int, theme themeID) bool {
	if !cache.valid || cache.run != benchmarkDetailCacheKey(result) || cache.width != width || cache.theme != theme || cache.correct != result.Correct || cache.interactionCount != len(result.Interactions) {
		return false
	}
	return cache.interactionCount == 0 || cache.lastInteraction == result.Interactions[cache.interactionCount-1]
}

func benchmarkDetailCacheKey(result codex.BenchmarkResult) string {
	return benchmarkRunKey(result) + "\x00" + strings.ToLower(result.Provider) + "\x00" + strings.ToLower(result.TaskName)
}

func benchmarkDetailLineRange(header, transcript []string, start, end int) []string {
	if start >= end {
		return nil
	}
	visible := make([]string, 0, end-start)
	if start < len(header) {
		headerEnd := min(end, len(header))
		visible = append(visible, header[start:headerEnd]...)
	}
	transcriptStart := max(start-len(header), 0)
	transcriptEnd := min(max(end-len(header), 0), len(transcript))
	if transcriptStart < transcriptEnd {
		visible = append(visible, transcript[transcriptStart:transcriptEnd]...)
	}
	return visible
}

func (m Model) benchmarkDetailResult() (codex.BenchmarkResult, bool) {
	if m.benchmarkDetail == nil {
		return codex.BenchmarkResult{}, false
	}
	result := *m.benchmarkDetail
	if m.benchmarkDetailActive {
		if active := m.currentBenchmarkActive(); active != nil && benchmarkRunKey(*active) == benchmarkRunKey(result) {
			result = *active
		}
	}
	return result, true
}

func (m Model) renderBenchmarkDetailControl(label string, button footerButtonID, colors palette) string {
	style := lipgloss.NewStyle().Foreground(colors.dim).Background(colors.background)
	if button == footerButtonBenchmarkCopy {
		style = style.Foreground(colors.primary)
	}
	if m.hoveredButton == button {
		style = style.Bold(true).Foreground(colors.accent)
	}
	if m.flashedButton == button {
		style = style.Bold(true).Foreground(colors.background).Background(colors.primary)
	}
	return style.Render(label)
}

func (m Model) benchmarkDetailClipboardText() string {
	result, ok := m.benchmarkDetailResult()
	if !ok {
		return ""
	}
	status := i18n.Text("FAIL")
	if result.Stopped {
		status = i18n.Text("STOPPED")
	} else if m.benchmarkDetailActive {
		status = i18n.Text("IN PROGRESS")
	} else if result.Correct {
		status = i18n.Text("PASS")
	}
	if result.Provider == "digbench" && !m.benchmarkDetailActive && !result.Stopped {
		if result.Correct {
			status = "WIN"
		} else if result.Failure != "" {
			status = i18n.Text("INCOMPLETE")
		} else {
			status = "LOSS"
		}
	}
	model := result.DisplayName
	if model == "" {
		model = result.Model
	}

	var output strings.Builder
	output.WriteString(i18n.Text("CODEXOMETER BENCHMARK RUN DETAIL\n"))
	output.WriteString(i18n.Text("TRANSCRIPT: BENCHMARK-ONLY\n"))
	fmt.Fprintf(&output, i18n.Text("RESULT: %s\n"), status)
	fmt.Fprintf(&output, i18n.Text("MODEL: %s\n"), model)
	if result.ActualModel != "" && result.ActualModel != result.Model {
		fmt.Fprintf(&output, i18n.Text("ACTUAL MODEL: %s\n"), result.ActualModel)
	}
	fmt.Fprintf(&output, i18n.Text("EFFORT: %s\n"), strings.ToUpper(result.Effort))
	fmt.Fprintf(&output, i18n.Text("TASK: %s\n"), result.TaskName)
	fmt.Fprintf(&output, i18n.Text("TIME: %s\n"), formatBenchmarkDuration(result.Duration))
	if result.Provider == "digbench" {
		level := fmt.Sprintf("%d", result.CurrentLevel)
		if result.MaxLevel > 0 {
			level = fmt.Sprintf("%d/%d", result.CurrentLevel, result.MaxLevel)
		}
		fmt.Fprintf(&output, "DIGBENCH: LEVEL %s // BEATEN %d // STEPS %d // STATUS %s\n",
			level, result.LevelsBeaten, result.Steps, result.GameStatus)
		output.WriteString("WORKFLOW: POLICY -> PROMPT -> TOOLS -> TOOL REQUEST/RESPONSE -> MOVE -> STATE -> FINAL RESPONSE\n")
	}
	if result.UsageKnown {
		fmt.Fprintf(&output, i18n.Text("TOKENS: %s\n"), benchmarkUsageDetail(result))
	} else {
		output.WriteString(i18n.Text("TOKENS: N/A\n"))
	}
	if result.CostKnown {
		fmt.Fprintf(&output, "API EQ: ~$%.4f\n", result.CostUSD)
	} else if result.CostIssue != "" {
		fmt.Fprintf(&output, "API EQ: N/A // %s\n", result.CostIssue)
	} else {
		output.WriteString("API EQ: N/A\n")
	}
	if result.Failure != "" {
		label := i18n.Text("FAILURE")
		if result.Stopped {
			label = i18n.Text("STOP ISSUE")
		}
		fmt.Fprintf(&output, "%s: %s\n", label, result.Failure)
	}
	if len(result.Interactions) == 0 {
		output.WriteString(i18n.Text("\nBENCHMARK TRANSCRIPT: UNAVAILABLE\n"))
		return output.String()
	}
	for _, interaction := range result.Interactions {
		fmt.Fprintf(&output, "\n[%s +%s]\n", strings.ToUpper(string(interaction.Kind)), formatBenchmarkDuration(interaction.Elapsed))
		if interaction.Content == "" {
			output.WriteString("(empty)\n")
			continue
		}
		output.WriteString(interaction.Content)
		if !strings.HasSuffix(interaction.Content, "\n") {
			output.WriteByte('\n')
		}
	}
	return output.String()
}

func benchmarkUsageDetail(result codex.BenchmarkResult) string {
	detail := i18n.Format("TOTAL %d // INPUT %d // CACHED %d // OUTPUT %d // REASONING %d",
		result.Usage.TotalTokens, result.Usage.InputTokens, result.Usage.CachedInputTokens,
		result.Usage.OutputTokens, result.Usage.ReasoningOutputTokens)
	if result.UsageSource != "" {
		detail += " // SOURCE " + string(result.UsageSource)
	}
	return detail
}

func benchmarkDetailWrap(content string, width int) []string {
	width = max(width, 1)
	content = strings.ReplaceAll(content, "\t", "    ")
	if content == "" {
		return []string{"(empty)"}
	}
	wrapped := ansi.Wrap(content, width, " \t")
	lines := strings.Split(wrapped, "\n")
	for index := range lines {
		lines[index] = ansi.Truncate(lines[index], width, "")
	}
	return lines
}

func (m Model) benchmarkDetailPageSize() int {
	layout := m.dashboardLayout()
	return max(layout.meterHeight-2, 1)
}

func (m Model) benchmarkDetailMaximumScroll() int {
	if m.benchmarkDetail == nil {
		return 0
	}
	layout := m.dashboardLayout()
	header, transcript := m.benchmarkDetailSections(max(layout.contentWidth-4, 1), paletteFor(m.theme))
	return max(len(header)+len(transcript)-max(layout.meterHeight-2, 1), 0)
}

type benchmarkScopeItemKind int

const (
	benchmarkScopeAllModels benchmarkScopeItemKind = iota
	benchmarkScopeModel
	benchmarkScopeAllEfforts
	benchmarkScopeEffort
	benchmarkScopeAllGames
	benchmarkScopeGame
	benchmarkScopeAllTasks
	benchmarkScopeTask
)

type benchmarkSuite struct {
	id       codex.BenchmarkSuiteID
	name     string
	external bool
}

type benchmarkScopeItem struct {
	kind     benchmarkScopeItemKind
	value    string
	label    string
	efforts  []string
	selected bool
}

func (m Model) renderBenchmarkScope(width, height int, colors palette) string {
	width, height = max(width, 1), max(height, 1)
	innerWidth := max(width-4, 1)
	bodyHeight := max(height-2, 1)
	items := m.benchmarkScopeItems()
	selectedEfforts := stringSetUI(m.benchmarkScope.Efforts)
	start, end := viewportRange(len(items), bodyHeight, m.benchmarkScopeScroll)
	lines := make([]string, 0, bodyHeight)
	for index := start; index < end; index++ {
		lines = append(lines, m.renderBenchmarkScopeItem(items[index], index, innerWidth, colors, selectedEfforts))
	}
	for len(lines) < bodyHeight {
		lines = append(lines, strings.Repeat(" ", innerWidth))
	}
	title := i18n.Format("BENCHMARK SCOPE // %d MODELS // %d EFFORTS // %d PAIRS",
		len(m.benchmarkScope.Models), len(m.benchmarkScope.Efforts), m.benchmarkCombinations)
	if m.benchmarkSelectedSuiteExternal() {
		title += fmt.Sprintf(" // %d/%d GAMES", len(m.benchmarkScope.Games), len(m.benchmarkPlan.Games))
	} else {
		title += fmt.Sprintf(" // %d/%d BENCHMARKS", len(m.benchmarkSelectedTaskIDs()), len(m.benchmarkTasksForSuite(m.benchmarkSelectedSuiteOption().id)))
	}
	title += i18n.Text(" // SPACE TOGGLE // ESC CANCEL")
	if len(items) > bodyHeight {
		title = fmt.Sprintf("%d–%d/%d ↑↓ // ", start+1, end, len(items)) + title
	}
	return frameSizedWithActions(
		width,
		bodyHeight,
		ansi.Truncate(title, max(innerWidth-4, 1), ""),
		m.renderBenchmarkDetailControl(benchmarkScopeCancelLabel, footerButtonBenchmarkClose, colors),
		m.renderBenchmarkDetailControl(benchmarkScopeDoneLabel, footerButtonBenchmarkDone, colors),
		strings.Join(lines, "\n"),
		colors.primary,
		colors,
	)
}

func (m Model) renderBenchmarkScopeItem(item benchmarkScopeItem, index, width int, colors palette, selectedEfforts map[string]bool) string {
	label := item.label
	if len(item.efforts) > 0 {
		label += " // " + strings.ToUpper(strings.Join(item.efforts, ", "))
	}
	if m.benchmarkScopeKeyboard && index == m.benchmarkScopeCursor {
		style := lipgloss.NewStyle().Bold(true).Foreground(colors.background).Background(colors.accent)
		return style.Render(fitTableCell(label, width))
	}

	if item.kind == benchmarkScopeModel && len(item.efforts) > 0 {
		modelStyle := colors.dimmed()
		if item.selected {
			modelStyle = lipgloss.NewStyle().Foreground(colors.primary)
		}
		line := modelStyle.Render(item.label) + colors.dimmed().Render(" // ")
		for effortIndex, effort := range item.efforts {
			if effortIndex > 0 {
				line += colors.dimmed().Render(", ")
			}
			effortStyle := colors.dimmed()
			if item.selected && selectedEfforts[effort] {
				effortStyle = lipgloss.NewStyle().Foreground(colors.primary)
			}
			line += effortStyle.Render(strings.ToUpper(effort))
		}
		return fitTableCell(line, width)
	}

	style := colors.dimmed()
	if item.selected {
		style = lipgloss.NewStyle().Foreground(colors.primary)
	}
	if item.kind == benchmarkScopeAllModels || item.kind == benchmarkScopeAllEfforts || item.kind == benchmarkScopeAllGames || item.kind == benchmarkScopeAllTasks {
		style = style.Bold(true).Foreground(colors.accent)
	}
	return style.Render(fitTableCell(label, width))
}

func (m Model) benchmarkScopeItems() []benchmarkScopeItem {
	allModels := len(m.benchmarkPlan.Models) > 0 && len(m.benchmarkScope.Models) == len(m.benchmarkPlan.Models)
	allEfforts := len(m.benchmarkPlan.Efforts) > 0 && len(m.benchmarkScope.Efforts) == len(m.benchmarkPlan.Efforts)
	items := []benchmarkScopeItem{{
		kind: benchmarkScopeAllModels, selected: allModels,
		label: scopeCheckLabel(allModels) + i18n.Text(" MODELS // ") + scopeAllAction(allModels),
	}}
	selectedModels := stringSetUI(m.benchmarkScope.Models)
	for _, model := range m.benchmarkPlan.Models {
		selected := selectedModels[model.Model]
		label := "  " + scopeCheckLabel(selected) + " " + model.DisplayName
		if m.benchmarkSelectedSuiteExternal() && strings.EqualFold(model.Model, "gpt-5.6-sol") {
			label += i18n.Text(" // PUBLISHED CONDITION WITH HIGH")
		}
		items = append(items, benchmarkScopeItem{
			kind: benchmarkScopeModel, value: model.Model, label: label,
			efforts: append([]string(nil), model.Efforts...), selected: selected,
		})
	}
	items = append(items, benchmarkScopeItem{
		kind: benchmarkScopeAllEfforts, selected: allEfforts,
		label: scopeCheckLabel(allEfforts) + i18n.Text(" REASONING LEVELS // ") + scopeAllAction(allEfforts),
	})
	selectedEfforts := stringSetUI(m.benchmarkScope.Efforts)
	for _, effort := range m.benchmarkPlan.Efforts {
		selected := selectedEfforts[effort]
		label := "  " + scopeCheckLabel(selected) + " " + strings.ToUpper(effort)
		if m.benchmarkSelectedSuiteExternal() {
			switch strings.ToLower(effort) {
			case "high":
				label += " // PUBLISHED CONDITION WITH GPT-5.6 SOL"
			case "xhigh":
				label += " // ENHANCED // NOT PAPER CONDITION"
			}
		}
		items = append(items, benchmarkScopeItem{
			kind: benchmarkScopeEffort, value: effort, selected: selected,
			label: label,
		})
	}
	if m.benchmarkSelectedSuiteExternal() {
		allGames := len(m.benchmarkPlan.Games) > 0 && len(m.benchmarkScope.Games) == len(m.benchmarkPlan.Games)
		items = append(items, benchmarkScopeItem{
			kind: benchmarkScopeAllGames, selected: allGames,
			label: scopeCheckLabel(allGames) + " DIGBENCH GAMES // " + scopeAllAction(allGames),
		})
		selectedGames := stringSetUI(m.benchmarkScope.Games)
		for _, game := range m.benchmarkPlan.Games {
			selected := selectedGames[game]
			items = append(items, benchmarkScopeItem{
				kind: benchmarkScopeGame, value: game, selected: selected,
				label: "  " + scopeCheckLabel(selected) + " " + strings.ToUpper(game),
			})
		}
	} else {
		suite := m.benchmarkSelectedSuiteOption()
		suiteTasks := m.benchmarkTasksForSuite(suite.id)
		selectedTaskIDs := benchmarkTaskIDSet(m.benchmarkSelectedTaskIDs())
		allTasks := len(suiteTasks) > 0 && len(selectedTaskIDs) == len(suiteTasks)
		items = append(items, benchmarkScopeItem{
			kind: benchmarkScopeAllTasks, selected: allTasks,
			label: scopeCheckLabel(allTasks) + " " + strings.TrimPrefix(suite.name, "CODEXOMETER ") + " BENCHMARKS // " + scopeAllAction(allTasks),
		})
		for _, task := range suiteTasks {
			selected := selectedTaskIDs[task.ID]
			items = append(items, benchmarkScopeItem{
				kind: benchmarkScopeTask, value: string(task.ID), selected: selected,
				label: "  " + scopeCheckLabel(selected) + " " + task.Name,
			})
		}
	}
	return items
}

func scopeCheckLabel(selected bool) string {
	if selected {
		return "[x]"
	}
	return "[ ]"
}

func scopeAllAction(selected bool) string {
	if selected {
		return i18n.Text("CLEAR ALL")
	}
	return i18n.Text("CHECK ALL")
}

func stringSetUI(values []string) map[string]bool {
	set := make(map[string]bool, len(values))
	for _, value := range values {
		set[value] = true
	}
	return set
}

func (m *Model) openBenchmarkScope() {
	if m.benchmarkRunActive() || len(m.benchmarkPlan.Models) == 0 {
		return
	}
	m.benchmarkScopeBeforeEdit = cloneBenchmarkScope(m.benchmarkScope)
	m.benchmarkTasksBeforeEdit = cloneBenchmarkScopeTasks(m.benchmarkScopeTasks)
	m.benchmarkPairsBeforeEdit = m.benchmarkCombinations
	m.benchmarkScopeOpen = true
	m.benchmarkScopeKeyboard = false
	m.benchmarkScopeCursor = min(max(m.benchmarkScopeCursor, 0), max(len(m.benchmarkScopeItems())-1, 0))
	m.revealBenchmarkScopeCursor()
}

func (m *Model) cancelBenchmarkScope() {
	m.benchmarkScope = cloneBenchmarkScope(m.benchmarkScopeBeforeEdit)
	m.benchmarkScopeTasks = cloneBenchmarkScopeTasks(m.benchmarkTasksBeforeEdit)
	m.benchmarkCombinations = m.benchmarkPairsBeforeEdit
	m.closeBenchmarkScopeEditor()
}

func (m *Model) finishBenchmarkScope() {
	m.closeBenchmarkScopeEditor()
}

func (m *Model) closeBenchmarkScopeEditor() {
	m.benchmarkScopeOpen = false
	m.benchmarkScopeKeyboard = false
	m.benchmarkScopeBeforeEdit = codex.BenchmarkScope{}
	m.benchmarkTasksBeforeEdit = nil
	m.benchmarkPairsBeforeEdit = 0
}

func cloneBenchmarkScope(scope codex.BenchmarkScope) codex.BenchmarkScope {
	return codex.BenchmarkScope{
		Models:  slices.Clone(scope.Models),
		Efforts: slices.Clone(scope.Efforts),
		Games:   slices.Clone(scope.Games),
	}
}

func cloneBenchmarkScopeTasks(tasks map[codex.BenchmarkSuiteID][]codex.BenchmarkTaskID) map[codex.BenchmarkSuiteID][]codex.BenchmarkTaskID {
	if tasks == nil {
		return nil
	}
	cloned := make(map[codex.BenchmarkSuiteID][]codex.BenchmarkTaskID, len(tasks))
	for suite, selected := range tasks {
		cloned[suite] = slices.Clone(selected)
	}
	return cloned
}

func (m *Model) moveBenchmarkScopeCursor(direction int) {
	items := m.benchmarkScopeItems()
	if len(items) == 0 {
		return
	}
	m.benchmarkScopeCursor = min(max(m.benchmarkScopeCursor+direction, 0), len(items)-1)
	m.revealBenchmarkScopeCursor()
}

func (m *Model) revealBenchmarkScopeCursor() {
	pageSize := m.benchmarkScopePageSize()
	if m.benchmarkScopeCursor < m.benchmarkScopeScroll {
		m.benchmarkScopeScroll = m.benchmarkScopeCursor
	} else if m.benchmarkScopeCursor >= m.benchmarkScopeScroll+pageSize {
		m.benchmarkScopeScroll = m.benchmarkScopeCursor - pageSize + 1
	}
	m.benchmarkScopeScroll, _ = viewportRange(len(m.benchmarkScopeItems()), pageSize, m.benchmarkScopeScroll)
}

func (m *Model) scrollBenchmarkScope(delta int) {
	rows := m.benchmarkScopePageSize()
	total := len(m.benchmarkScopeItems())
	start, _ := viewportRange(total, rows, m.benchmarkScopeScroll)
	start, end := viewportRange(total, rows, start+delta*min(rows, 3))
	m.benchmarkScopeScroll = start
	m.benchmarkScopeCursor = min(max(m.benchmarkScopeCursor, start), max(end-1, start))
	m.benchmarkScopeKeyboard = false
}

func (m Model) benchmarkScopePageSize() int {
	return max(m.dashboardLayout().meterHeight-2, 1)
}

func (m *Model) toggleBenchmarkScopeCursor() {
	m.toggleBenchmarkScopeItem(m.benchmarkScopeCursor)
}

func (m *Model) toggleBenchmarkScopeItem(index int) {
	items := m.benchmarkScopeItems()
	if index < 0 || index >= len(items) {
		return
	}
	item := items[index]
	switch item.kind {
	case benchmarkScopeAllModels:
		if item.selected {
			m.benchmarkScope.Models = nil
		} else {
			m.benchmarkScope.Models = m.benchmarkPlan.AllScope().Models
		}
	case benchmarkScopeModel:
		m.benchmarkScope.Models = toggleScopeValue(m.benchmarkScope.Models, item.value)
	case benchmarkScopeAllEfforts:
		if item.selected {
			m.benchmarkScope.Efforts = nil
		} else {
			m.benchmarkScope.Efforts = m.benchmarkPlan.AllScope().Efforts
		}
	case benchmarkScopeEffort:
		m.benchmarkScope.Efforts = toggleScopeValue(m.benchmarkScope.Efforts, item.value)
	case benchmarkScopeAllGames:
		if item.selected {
			m.benchmarkScope.Games = nil
		} else {
			m.benchmarkScope.Games = m.benchmarkPlan.AllScope().Games
		}
	case benchmarkScopeGame:
		m.benchmarkScope.Games = toggleScopeValue(m.benchmarkScope.Games, item.value)
	case benchmarkScopeAllTasks:
		if item.selected {
			m.setBenchmarkSelectedTaskIDs(nil)
		} else {
			m.selectAllBenchmarkTasks()
		}
	case benchmarkScopeTask:
		m.setBenchmarkSelectedTaskIDs(toggleBenchmarkTaskID(m.benchmarkSelectedTaskIDs(), codex.BenchmarkTaskID(item.value)))
	}
	m.benchmarkCombinations = m.benchmarkPlan.CombinationCount(m.benchmarkScope)
	m.benchmarkAllArmed = false
	m.benchmarkSelectedArmed = false
}

func toggleBenchmarkTaskID(values []codex.BenchmarkTaskID, value codex.BenchmarkTaskID) []codex.BenchmarkTaskID {
	for index, existing := range values {
		if existing == value {
			return append(append([]codex.BenchmarkTaskID(nil), values[:index]...), values[index+1:]...)
		}
	}
	return append(append([]codex.BenchmarkTaskID(nil), values...), value)
}

func benchmarkTaskIDSet(values []codex.BenchmarkTaskID) map[codex.BenchmarkTaskID]bool {
	set := make(map[codex.BenchmarkTaskID]bool, len(values))
	for _, value := range values {
		set[value] = true
	}
	return set
}

func toggleScopeValue(values []string, value string) []string {
	for index, existing := range values {
		if existing == value {
			return append(append([]string(nil), values[:index]...), values[index+1:]...)
		}
	}
	return append(append([]string(nil), values...), value)
}

func (m Model) benchmarkScopeItemAt(x, y int) (int, bool) {
	if m.meterView != viewBenchmark || !m.benchmarkScopeOpen || x < 0 || y < 0 {
		return 0, false
	}
	dashboard := m.dashboardLayout()
	localY := y - dashboard.meterY - 1
	rows := m.benchmarkScopePageSize()
	if x < 4 || x >= dashboard.contentWidth || localY < 0 || localY >= rows {
		return 0, false
	}
	start, end := viewportRange(len(m.benchmarkScopeItems()), rows, m.benchmarkScopeScroll)
	index := start + localY
	if index >= end {
		return 0, false
	}
	return index, true
}

func (m Model) renderBenchmarkControls(width, height int, colors palette) string {
	innerWidth := max(width-4, 1)
	lines := make([]string, 0, max(height-2, 0))
	for _, segments := range m.benchmarkVisibleControlLines(innerWidth, height) {
		lines = append(lines, m.renderBenchmarkSegments(segments, innerWidth, colors))
	}
	return frameSized(width, max(height-2, 1), i18n.Text("BENCHMARK CONTROLS"), strings.Join(lines, "\n"), colors.primary, colors)
}

func (m Model) benchmarkVisibleControlLines(width, height int) [][]benchmarkControlSegment {
	lines := m.benchmarkControlLines(width)
	capacity := max(height-2, 0)
	if capacity >= len(lines) {
		return lines
	}
	if capacity == 2 && len(lines) >= 3 {
		return [][]benchmarkControlSegment{lines[0], lines[2]}
	}
	return lines[:min(len(lines), capacity)]
}

func (m Model) renderBenchmarkSegments(segments []benchmarkControlSegment, width int, colors palette) string {
	parts := make([]string, 0, len(segments))
	used := 0
	for _, segment := range segments {
		style := colors.dimmed()
		if segment.button == footerButtonNone {
			style = lipgloss.NewStyle().Foreground(colors.primary)
		} else if segment.enabled {
			style = lipgloss.NewStyle().Foreground(colors.primary)
			if m.hoveredButton == segment.button {
				style = style.Bold(true).Foreground(colors.accent)
			}
			if m.flashedButton == segment.button {
				style = style.Bold(true).Foreground(colors.background).Background(colors.primary)
			}
		}
		if segment.active {
			style = lipgloss.NewStyle().Bold(true).Foreground(colors.background).Background(colors.primary)
		}
		parts = append(parts, style.Render(segment.text))
		used += lipgloss.Width(segment.text)
	}
	if len(parts) > 1 {
		used += len(parts) - 1
	}
	return strings.Join(parts, " ") + strings.Repeat(" ", max(width-used, 0))
}

func (m Model) benchmarkControlLines(width int) [][]benchmarkControlSegment {
	suites := m.benchmarkSuites()
	selected := m.benchmarkSelectedSuiteOption()
	running := m.benchmarkRunActive()
	selectorMiddleWidth := 0
	for _, suite := range suites {
		selectorMiddleWidth = max(selectorMiddleWidth, lipgloss.Width("SUITE // "+suite.name))
	}
	selectorMiddleWidth = min(selectorMiddleWidth, max(width-8, 1))
	selector := []benchmarkControlSegment{{text: ansi.Truncate(selected.name, width, ""), enabled: true}}
	if width >= 9 {
		selector = []benchmarkControlSegment{
			{text: "[◀]", button: footerButtonBenchmarkPrevious, enabled: !running && len(suites) > 1},
			{text: fitTableCell("SUITE // "+selected.name, selectorMiddleWidth), enabled: true},
			{text: "[▶]", button: footerButtonBenchmarkNext, enabled: !running && len(suites) > 1},
		}
	}

	scopeTurns := m.benchmarkScopeTurnCount()
	allTurns := m.benchmarkAllTurnCount()
	selectedLabel := i18n.Format("[ (B) RUN SCOPE // %d ]", scopeTurns)
	allLabel := i18n.Format("[ (A) RUN ALL // %d ]", allTurns)
	scopeLabel := i18n.Format("[ (S) SCOPE // %d ]", m.benchmarkCombinations)
	stopLabel := i18n.Text("[ (X) STOP ]")
	if m.benchmarkPlanning {
		allLabel = i18n.Text("[ DISCOVERING TURNS… ]")
	}
	unit := i18n.Text("TURNS")
	if selected.external {
		selectedLabel = i18n.Format("[ (B) RUN SCOPE // %d REMOTE ]", scopeTurns)
		unit = i18n.Text("REMOTE SESSIONS")
	}
	if m.benchmarkSelectedArmed {
		selectedLabel = i18n.Format("[ CONFIRM // %d %s ]", scopeTurns, unit)
	}
	if m.benchmarkAllArmed {
		allLabel = i18n.Format("[ CONFIRM // %d %s ]", allTurns, unit)
	}
	primaryLabelsWidth := lipgloss.Width(selectedLabel) + lipgloss.Width(allLabel) + 1
	if running {
		primaryLabelsWidth += lipgloss.Width(stopLabel) + 1
	}
	if primaryLabelsWidth > width {
		selectedLabel = i18n.Format("[B:SCOPE %d]", scopeTurns)
		if m.benchmarkSelectedArmed {
			selectedLabel = i18n.Format("[B:CONFIRM %d]", scopeTurns)
		}
		allLabel = fmt.Sprintf("[A:SUITE %d]", allTurns)
		if m.benchmarkPlanning {
			allLabel = "[A:WAIT]"
		}
		if m.benchmarkAllArmed {
			allLabel = i18n.Format("[A:CONFIRM %d]", allTurns)
		}
	}
	primaryLabelsWidth = lipgloss.Width(selectedLabel) + lipgloss.Width(allLabel) + 1
	if running {
		primaryLabelsWidth += lipgloss.Width(stopLabel) + 1
	}
	if primaryLabelsWidth > width {
		stopLabel = i18n.Text("[STOP]")
		selectedLabel = fmt.Sprintf("[S:%d]", scopeTurns)
		if m.benchmarkSelectedArmed {
			selectedLabel = fmt.Sprintf("[S:%d?]", scopeTurns)
		}
		allLabel = i18n.Format("[ALL:%d]", allTurns)
		if m.benchmarkPlanning {
			allLabel = "[A:…]"
		}
		if m.benchmarkAllArmed {
			allLabel = fmt.Sprintf("[A:%d?]", allTurns)
		}
	}
	if lipgloss.Width(scopeLabel) > width {
		scopeLabel = i18n.Format("[S:SCOPE %d]", m.benchmarkCombinations)
	}
	if lipgloss.Width(scopeLabel) > width {
		scopeLabel = i18n.Format("[SCOPE:%d]", m.benchmarkCombinations)
	}
	primary := make([]benchmarkControlSegment, 0, 3)
	if running {
		primary = append(primary, benchmarkControlSegment{text: stopLabel, button: footerButtonBenchmarkStop, enabled: m.benchmarkState == benchmarkRunning})
	}
	primary = append(primary,
		benchmarkControlSegment{text: selectedLabel, button: footerButtonBenchmarkSelected, enabled: m.benchmarkCanRunSelected() && len(suites) > 0},
		benchmarkControlSegment{text: allLabel, button: footerButtonBenchmarkAll, enabled: benchmarkRunAllAvailable(running, allTurns, len(m.benchmarkAllTasks()))},
	)
	secondary := []benchmarkControlSegment{
		{text: scopeLabel, button: footerButtonBenchmarkScope, enabled: !running && len(m.benchmarkPlan.Models) > 0},
	}
	for benchmarkSegmentsWidth(primary) > width && len(primary) > 1 {
		primary = primary[:len(primary)-1]
	}
	for benchmarkSegmentsWidth(secondary) > width && len(secondary) > 1 {
		secondary = secondary[:len(secondary)-1]
	}
	primary = benchmarkRightAlignSegments(primary, width)
	return [][]benchmarkControlSegment{selector, secondary, primary}
}

func benchmarkRightAlignSegments(segments []benchmarkControlSegment, width int) []benchmarkControlSegment {
	padding := width - benchmarkSegmentsWidth(segments)
	if len(segments) == 0 || padding <= 0 {
		return segments
	}
	aligned := make([]benchmarkControlSegment, 0, len(segments)+1)
	aligned = append(aligned, benchmarkControlSegment{text: strings.Repeat(" ", padding-1)})
	return append(aligned, segments...)
}

func benchmarkSegmentsWidth(segments []benchmarkControlSegment) int {
	width := max(len(segments)-1, 0)
	for _, segment := range segments {
		width += lipgloss.Width(segment.text)
	}
	return width
}

func (m Model) benchmarkFilterLine(width int) []benchmarkControlSegment {
	controls := []benchmarkControlSegment{
		{text: i18n.Text("SHOW //"), enabled: true},
		{text: i18n.Text("[ ALL ]"), button: footerButtonBenchmarkFilterAll, enabled: true, active: m.benchmarkFilter == benchmarkFilterAll},
		{text: i18n.Text("[ PASS ]"), button: footerButtonBenchmarkFilterPass, enabled: true, active: m.benchmarkFilter == benchmarkFilterPass},
		{text: i18n.Text("[ FAIL ]"), button: footerButtonBenchmarkFilterFail, enabled: true, active: m.benchmarkFilter == benchmarkFilterFail},
		{text: i18n.Text(" RANK //"), enabled: true},
		{text: i18n.Text("[ COST ]"), button: footerButtonBenchmarkRankCost, enabled: true, active: m.benchmarkRankMode == benchmarkRankCost},
		{text: "[ BAL ]", button: footerButtonBenchmarkRankBalanced, enabled: true, active: m.benchmarkRankMode == benchmarkRankBalanced},
		{text: i18n.Text("[ SPEED ]"), button: footerButtonBenchmarkRankSpeed, enabled: true, active: m.benchmarkRankMode == benchmarkRankSpeed},
	}
	if benchmarkSegmentsWidth(controls) > width {
		controls = []benchmarkControlSegment{
			{text: i18n.Text("SHOW"), enabled: true},
			{text: i18n.Text("[ALL]"), button: footerButtonBenchmarkFilterAll, enabled: true, active: m.benchmarkFilter == benchmarkFilterAll},
			{text: i18n.Text("[PASS]"), button: footerButtonBenchmarkFilterPass, enabled: true, active: m.benchmarkFilter == benchmarkFilterPass},
			{text: i18n.Text("[FAIL]"), button: footerButtonBenchmarkFilterFail, enabled: true, active: m.benchmarkFilter == benchmarkFilterFail},
			{text: i18n.Text("RANK"), enabled: true},
			{text: "[C]", button: footerButtonBenchmarkRankCost, enabled: true, active: m.benchmarkRankMode == benchmarkRankCost},
			{text: "[B]", button: footerButtonBenchmarkRankBalanced, enabled: true, active: m.benchmarkRankMode == benchmarkRankBalanced},
			{text: "[S]", button: footerButtonBenchmarkRankSpeed, enabled: true, active: m.benchmarkRankMode == benchmarkRankSpeed},
		}
	}
	if benchmarkSegmentsWidth(controls) > width {
		controls = []benchmarkControlSegment{
			{text: "[A]", button: footerButtonBenchmarkFilterAll, enabled: true, active: m.benchmarkFilter == benchmarkFilterAll},
			{text: "[P]", button: footerButtonBenchmarkFilterPass, enabled: true, active: m.benchmarkFilter == benchmarkFilterPass},
			{text: "[F]", button: footerButtonBenchmarkFilterFail, enabled: true, active: m.benchmarkFilter == benchmarkFilterFail},
			{text: "[C]", button: footerButtonBenchmarkRankCost, enabled: true, active: m.benchmarkRankMode == benchmarkRankCost},
			{text: "[B]", button: footerButtonBenchmarkRankBalanced, enabled: true, active: m.benchmarkRankMode == benchmarkRankBalanced},
			{text: "[S]", button: footerButtonBenchmarkRankSpeed, enabled: true, active: m.benchmarkRankMode == benchmarkRankSpeed},
		}
	}
	for benchmarkSegmentsWidth(controls) > width && len(controls) > 0 {
		controls = controls[:len(controls)-1]
	}
	return controls
}

func benchmarkRunAllAvailable(running bool, combinations, taskCount int) bool {
	return !running && combinations > 0 && taskCount > 0
}

func (m Model) renderBenchmarkStatus(width, height int, colors palette) string {
	state := i18n.Text("READY")
	detail := i18n.Format("USES QUOTA // %d SELECTED MODEL + EFFORT PAIRS", m.benchmarkCombinations)
	if m.benchmarkPlanning {
		detail = i18n.Text("DISCOVERING VISIBLE MODELS + EFFORTS")
	}
	color := colors.primary
	switch m.benchmarkState {
	case benchmarkRunning:
		state = i18n.Format("RUNNING %d/%d", m.benchmarkCompleted, m.benchmarkTotal)
		if m.benchmarkTotal == 0 {
			state = i18n.Text("DISCOVERING MODELS")
		}
		detail = strings.TrimSpace(m.benchmarkCurrentTask + " // " + m.benchmarkCurrentModel + " // " + strings.ToUpper(m.benchmarkCurrentEffort))
		if detail == "//" || detail == "" {
			detail = "QUERYING LOCAL CODEX APP-SERVER"
		}
		color = colors.accent
	case benchmarkStopping:
		state = i18n.Format("STOPPING // %d/%d COMPLETE", m.benchmarkCompleted, m.benchmarkTotal)
		detail = i18n.Text("INTERRUPTING CURRENT BENCHMARK TRIAL")
		color = colors.warning
	case benchmarkStopped:
		state = i18n.Format("STOPPED // %d/%d COMPLETE", m.benchmarkCompleted, m.benchmarkTotal)
		detail = i18n.Text("COMPLETED RESULTS RETAINED // PRESS B TO RUN AGAIN")
		if issue := latestBenchmarkStopIssue(m.currentBenchmarkRunResults()); issue != "" {
			detail = i18n.Text("STOP ISSUE // ") + issue
		}
		color = colors.warning
	case benchmarkFinished:
		runResults := m.currentBenchmarkRunResults()
		passed := benchmarkPassCount(runResults)
		state = i18n.Format("COMPLETE // %d/%d PASS", passed, len(runResults))
		detail = i18n.Text("PRESS B OR CLICK TO RUN AGAIN")
		if failure := latestBenchmarkFailure(runResults); failure != "" {
			detail = i18n.Text("LAST FAIL // ") + failure
		} else if issue := latestBenchmarkMeasurementIssue(runResults); issue != "" {
			detail = i18n.Text("LAST N/A // ") + issue
		}
		if m.benchmarkError != "" {
			state = i18n.Text("BENCHMARK FAULT")
			detail = m.benchmarkError
			color = colors.danger
		}
	}
	if m.benchmarkError != "" && !m.benchmarkRunActive() {
		state = i18n.Text("BENCHMARK FAULT")
		detail = m.benchmarkError
		color = colors.danger
	}
	lines := []string{
		lipgloss.NewStyle().Bold(true).Foreground(color).Render(ansi.Truncate(state, max(width-4, 1), "")),
		colors.dimmed().Render(ansi.Truncate(detail, max(width-4, 1), "")),
	}
	if height >= 5 {
		boundary := "HERMETIC STARLARK // BOUNDED STEPS PER CASE"
		if m.benchmarkSelectedSuiteExternal() || strings.HasPrefix(m.benchmarkCurrentTask, "DIGBENCH") {
			boundary = i18n.Text("EXTERNAL DIGBENCH // PERSISTED REMOTE SESSION // RANDOM SEED")
		}
		lines = append(lines, colors.dimmed().Render(ansi.Truncate(boundary, max(width-4, 1), "")))
	}
	lines = lines[:min(len(lines), max(height-2, 0))]
	return frameSized(width, max(height-2, 1), i18n.Text("ALGORITHM TRIAL"), strings.Join(lines, "\n"), color, colors)
}

func (m Model) currentBenchmarkRunResults() []codex.BenchmarkResult {
	if m.benchmarkRunResults != nil {
		return m.benchmarkRunResults
	}
	return m.benchmarkResults
}

func latestBenchmarkFailure(results []codex.BenchmarkResult) string {
	for index := len(results) - 1; index >= 0; index-- {
		if !results[index].Correct && results[index].Failure != "" {
			return results[index].Failure
		}
	}
	return ""
}

func latestBenchmarkStopIssue(results []codex.BenchmarkResult) string {
	for index := len(results) - 1; index >= 0; index-- {
		if results[index].Stopped && results[index].Failure != "" {
			return results[index].Failure
		}
	}
	return ""
}

func latestBenchmarkMeasurementIssue(results []codex.BenchmarkResult) string {
	for index := len(results) - 1; index >= 0; index-- {
		if results[index].UsageIssue != "" {
			return results[index].UsageIssue
		}
		if results[index].CostIssue != "" {
			return results[index].CostIssue
		}
	}
	return ""
}

func (m Model) renderBenchmarkTable(width, height int, colors palette) string {
	innerWidth := max(width-4, 1)
	bodyHeight := max(height-2, 1)
	visibleResults := filterBenchmarkResults(m.benchmarkResults, m.benchmarkFilter)
	allTableResults := m.benchmarkTableResults()
	columns := benchmarkTableColumns(innerWidth, allTableResults, m.activeBenchmarkKey())
	rows, _, clipped := m.benchmarkVisibleRows(width, height)
	lines := []string{m.renderBenchmarkSegments(m.benchmarkFilterLine(innerWidth), innerWidth, colors)}
	if bodyHeight > 1 {
		lines = append(lines, m.renderBenchmarkHeader(columns, colors))
	}
	if bodyHeight > 2 {
		lines = append(lines, colors.dimmed().Render(strings.Repeat("─", innerWidth)))
	}
	if clipped {
		ordered := m.orderedBenchmarkResults()
		start, end, _ := benchmarkVisibleResultRange(len(ordered), max(bodyHeight-len(lines), 0), m.benchmarkScroll)
		lines = append(lines, colors.dimmed().Render(fitTableCell(
			i18n.Format("ROWS %d-%d/%d // ↑ ↓ SELECT // ENTER OR CLICK DETAILS", start+1, end, len(ordered)), innerWidth,
		)))
	}
	for _, row := range rows {
		style := colors.dimmed()
		if row.active {
			style = lipgloss.NewStyle().Bold(true).Foreground(colors.accent)
		} else if row.stopped {
			style = lipgloss.NewStyle().Bold(true).Foreground(colors.warning)
		} else if row.pass {
			style = lipgloss.NewStyle().Foreground(colors.primary)
		} else {
			style = lipgloss.NewStyle().Foreground(colors.danger)
		}
		key := benchmarkRunKey(row.result)
		if m.benchmarkSelectedRun == key || (m.benchmarkRunHovered && m.benchmarkHoveredRun == key) {
			style = style.Bold(true).Foreground(colors.background).Background(colors.accent)
		}
		lines = append(lines, style.Render(row.text))
	}
	if len(visibleResults) == 0 && m.benchmarkActive == nil && len(lines) < bodyHeight {
		message := i18n.Text("RUN SCOPE OR RUN ALL TO BEGIN // THIS CONSUMES CODEX QUOTA")
		if m.benchmarkRunActive() {
			message = i18n.Text("WAITING FOR FIRST RESULT")
		} else if len(m.benchmarkResults) > 0 {
			message = i18n.Text("NO RESULTS MATCH THE ACTIVE FILTER")
		}
		lines = append(lines, colors.dimmed().Render(fitTableCell(message, innerWidth)))
	}
	for len(lines) < bodyHeight {
		lines = append(lines, strings.Repeat(" ", innerWidth))
	}
	if len(lines) > bodyHeight {
		lines = lines[:bodyHeight]
	}
	title := i18n.Text("RESULT MATRIX // STANDARD API-EQUIVALENT USD")
	clearControl := m.renderBenchmarkTableClearControl(colors)
	copyControl := m.renderBenchmarkTableCopyControl(colors)
	return frameSizedWithActions(
		width,
		max(height-2, 1),
		ansi.Truncate(title, max(innerWidth-4, 1), ""),
		clearControl,
		copyControl,
		strings.Join(lines, "\n"),
		colors.primary,
		colors,
	)
}

func (m Model) renderBenchmarkTableClearControl(colors palette) string {
	if m.benchmarkRunActive() || len(m.benchmarkResults) == 0 {
		return lipgloss.NewStyle().Foreground(colors.dim).Background(colors.background).Render(benchmarkClearAllLabel)
	}
	return m.renderBenchmarkDetailControl(benchmarkClearAllLabel, footerButtonBenchmarkClearAll, colors)
}

func (m Model) renderBenchmarkTableCopyControl(colors palette) string {
	if !m.benchmarkResultsCopyAvailable() {
		return lipgloss.NewStyle().Foreground(colors.dim).Background(colors.background).Render(benchmarkDetailCopyLabel)
	}
	return m.renderBenchmarkDetailControl(benchmarkDetailCopyLabel, footerButtonBenchmarkCopy, colors)
}

type benchmarkTableRow struct {
	text    string
	pass    bool
	active  bool
	stopped bool
	result  codex.BenchmarkResult
}

func (m Model) orderedBenchmarkResults() []codex.BenchmarkResult {
	visible := filterBenchmarkResults(m.benchmarkResults, m.benchmarkFilter)
	rankings := benchmarkRankings(m.benchmarkResults, m.benchmarkRankMode)
	ordered := sortedBenchmarkResults(visible, m.benchmarkSort, m.benchmarkSortDescending, rankings)
	if active := m.currentBenchmarkActive(); active != nil {
		ordered = append(ordered, *active)
	}
	return ordered
}

func (m Model) orderedBenchmarkClipboardResults() []codex.BenchmarkResult {
	rankings := benchmarkRankings(m.benchmarkResults, m.benchmarkRankMode)
	ordered := sortedBenchmarkResults(m.benchmarkResults, m.benchmarkSort, m.benchmarkSortDescending, rankings)
	if active := m.currentBenchmarkActive(); active != nil {
		ordered = append(ordered, *active)
	}
	return ordered
}

func (m Model) benchmarkResultsCopyAvailable() bool {
	return len(m.benchmarkResults) > 0 || m.benchmarkActive != nil
}

func (m Model) benchmarkResultsClipboardText() string {
	results := m.orderedBenchmarkClipboardResults()
	if len(results) == 0 {
		return ""
	}

	headings := []string{i18n.Text("RANK"), i18n.Text("MODEL"), i18n.Text("EFFORT"), i18n.Text("TASK"), i18n.Text("RESULT"), i18n.Text("TIME"), i18n.Text("TOKENS"), "API EQ"}
	var output strings.Builder
	writeMarkdownBenchmarkRow(&output, headings)
	writeMarkdownBenchmarkRow(&output, []string{"---", "---", "---", "---", "---", "---", "---", "---"})

	rankings := benchmarkRankings(m.benchmarkResults, m.benchmarkRankMode)
	activeKey := m.activeBenchmarkKey()
	for _, result := range results {
		active := activeKey != "" && benchmarkRunKey(result) == activeKey
		writeMarkdownBenchmarkRow(&output, benchmarkResultValues(result, rankings, active))
	}
	return output.String()
}

func writeMarkdownBenchmarkRow(output *strings.Builder, values []string) {
	output.WriteString("|")
	for _, value := range values {
		output.WriteString(" ")
		output.WriteString(markdownBenchmarkCell(value))
		output.WriteString(" |")
	}
	output.WriteString("\n")
}

func markdownBenchmarkCell(value string) string {
	value = ansi.Strip(value)
	value = strings.ReplaceAll(value, "\r\n", "\n")
	value = strings.ReplaceAll(value, "\r", "\n")
	value = strings.ReplaceAll(value, "\\", "\\\\")
	value = strings.ReplaceAll(value, "|", "\\|")
	value = strings.ReplaceAll(value, "\n", "<br>")
	return strings.TrimSpace(value)
}

func (m Model) benchmarkTableResults() []codex.BenchmarkResult {
	results := slices.Clone(m.benchmarkResults)
	if active := m.currentBenchmarkActive(); active != nil {
		results = append(results, *active)
	}
	return results
}

func (m Model) currentBenchmarkActive() *codex.BenchmarkResult {
	if m.benchmarkActive == nil {
		return nil
	}
	active := *m.benchmarkActive
	if !m.benchmarkActiveSince.IsZero() {
		active.Duration = max(time.Since(m.benchmarkActiveSince), 0)
	}
	return &active
}

func (m Model) activeBenchmarkKey() string {
	if m.benchmarkActive == nil {
		return ""
	}
	return benchmarkRunKey(*m.benchmarkActive)
}

func benchmarkVisibleResultRange(total, available, scroll int) (start, end int, banner bool) {
	available = max(available, 0)
	if total > available && available > 0 {
		banner = available > 1
		if banner {
			available--
		}
		scroll = min(max(scroll, 0), total-available)
		end = total - scroll
		return end - available, end, banner
	}
	end = total
	start = max(end-available, 0)
	return start, end, false
}

func benchmarkResultCapacity(tableHeight int) int { return max(tableHeight-5, 0) }

// benchmarkVisibleRows is shared by rendering and hit testing so only rows
// actually drawn on screen can open a detail view.
func (m Model) benchmarkVisibleRows(width, height int) (rows []benchmarkTableRow, firstBodyLine int, banner bool) {
	innerWidth := max(width-4, 1)
	bodyHeight := max(height-2, 1)
	firstBodyLine = 1
	if bodyHeight > 1 {
		firstBodyLine++
	}
	if bodyHeight > 2 {
		firstBodyLine++
	}
	ordered := m.orderedBenchmarkResults()
	start, end, banner := benchmarkVisibleResultRange(len(ordered), benchmarkResultCapacity(height), m.benchmarkScroll)
	if banner {
		firstBodyLine++
	}
	rankings := benchmarkRankings(m.benchmarkResults, m.benchmarkRankMode)
	activeKey := m.activeBenchmarkKey()
	columns := benchmarkTableColumns(innerWidth, m.benchmarkTableResults(), activeKey)
	return benchmarkTableRows(columns, ordered[start:end], rankings, activeKey), firstBodyLine, banner
}

func benchmarkRunKey(result codex.BenchmarkResult) string {
	model := result.Model
	if model == "" {
		model = result.DisplayName
	}
	return strings.ToLower(model) + "\x00" + strings.ToLower(result.Effort) + "\x00" +
		strings.ToLower(string(result.TaskID)) + "\x00" + strings.ToLower(result.TaskName)
}

func benchmarkTableColumns(width int, results []codex.BenchmarkResult, activeKeys ...string) []benchmarkColumn {
	titles := []string{i18n.Text("RANK"), i18n.Text("MODEL"), i18n.Text("EFFORT"), i18n.Text("TASK"), i18n.Text("RESULT"), i18n.Text("TIME"), i18n.Text("TOKENS"), "API EQ"}
	sorts := []benchmarkSortColumn{benchmarkSortRank, benchmarkSortModel, benchmarkSortEffort, benchmarkSortTask, benchmarkSortResult, benchmarkSortTime, benchmarkSortTokens, benchmarkSortCost}
	widths := make([]int, len(titles))
	idealWidths := make([]int, len(titles))
	for index, title := range titles {
		// Reserve brackets and a sort arrow even before this column is active.
		widths[index] = lipgloss.Width(title) + 3
		idealWidths[index] = widths[index]
	}
	combinations := make(map[string]struct{})
	for _, result := range results {
		combinations[benchmarkCombinationKey(result)] = struct{}{}
		active := len(activeKeys) > 0 && activeKeys[0] != "" && activeKeys[0] == benchmarkRunKey(result)
		for index, value := range benchmarkResultValues(result, nil, active) {
			idealWidths[index] = max(idealWidths[index], lipgloss.Width(value))
		}
	}
	if len(combinations) > 0 {
		idealWidths[0] = max(idealWidths[0], lipgloss.Width(fmt.Sprintf("#%d", len(combinations))))
	}

	separatorWidth := len(widths) - 1
	cellBudget := max(width-separatorWidth, len(widths))
	for sumInts(widths) > cellBudget {
		widest := -1
		for index, columnWidth := range widths {
			if columnWidth > 1 && (widest < 0 || columnWidth > widths[widest]) {
				widest = index
			}
		}
		if widest < 0 {
			break
		}
		widths[widest]--
	}
	for sumInts(widths) < cellBudget {
		grewTowardContent := false
		for index := range widths {
			if sumInts(widths) >= cellBudget {
				break
			}
			if widths[index] < idealWidths[index] {
				widths[index]++
				grewTowardContent = true
			}
		}
		if !grewTowardContent {
			break
		}
	}
	for index := 0; sumInts(widths) < cellBudget; index++ {
		widths[index%len(widths)]++
	}

	columns := make([]benchmarkColumn, 0, len(widths))
	x := 0
	for index := range widths {
		columns = append(columns, benchmarkColumn{sort: sorts[index], title: titles[index], x: x, width: widths[index]})
		x += widths[index] + 1
	}
	return columns
}

func sumInts(values []int) int {
	total := 0
	for _, value := range values {
		total += value
	}
	return total
}

func formatBenchmarkColumns(columns []benchmarkColumn, values ...string) string {
	parts := make([]string, 0, len(columns))
	for index, column := range columns {
		value := ""
		if index < len(values) {
			value = values[index]
		}
		parts = append(parts, fitTableCell(value, column.width))
	}
	return strings.Join(parts, " ")
}

func (m Model) renderBenchmarkHeader(columns []benchmarkColumn, colors palette) string {
	parts := make([]string, 0, len(columns))
	for _, column := range columns {
		label := column.title
		if m.benchmarkSort == column.sort {
			if m.benchmarkSortDescending {
				label += "▼"
			} else {
				label += "▲"
			}
		}
		label = "[" + label + "]"
		style := lipgloss.NewStyle().Foreground(colors.primary).Background(colors.background)
		if m.benchmarkSortHovered && m.benchmarkHoveredSort == column.sort {
			style = style.Bold(true).Foreground(colors.accent)
		}
		if m.benchmarkSort == column.sort {
			style = style.Bold(true).Foreground(colors.background).Background(colors.primary)
		}
		parts = append(parts, style.Render(fitTableCell(label, column.width)))
	}
	return strings.Join(parts, colors.dimmed().Render(" "))
}

func benchmarkTableRows(columns []benchmarkColumn, results []codex.BenchmarkResult, rankings map[string]int, activeKeys ...string) []benchmarkTableRow {
	rows := make([]benchmarkTableRow, 0, len(results))
	for _, result := range results {
		active := len(activeKeys) > 0 && activeKeys[0] != "" && activeKeys[0] == benchmarkRunKey(result)
		rows = append(rows, benchmarkTableRow{
			text:    formatBenchmarkColumns(columns, benchmarkResultValues(result, rankings, active)...),
			pass:    result.Correct,
			active:  active,
			stopped: result.Stopped,
			result:  result,
		})
	}
	return rows
}

func benchmarkResultValues(result codex.BenchmarkResult, rankings map[string]int, active ...bool) []string {
	inProgress := len(active) > 0 && active[0]
	outcome := i18n.Text("FAIL")
	if inProgress {
		outcome = i18n.Text("IN PROGRESS")
		if result.Provider == "digbench" {
			outcome = i18n.Format("IN PROGRESS (LVL %d)", result.CurrentLevel)
		}
	} else if result.Stopped {
		outcome = i18n.Text("STOPPED")
	} else if result.Correct {
		outcome = i18n.Text("PASS")
	}
	if result.Provider == "digbench" && !inProgress && !result.Stopped {
		if result.Correct {
			outcome = "WIN"
		} else if result.Failure != "" {
			outcome = i18n.Text("INCOMPLETE")
		} else {
			outcome = "LOSS"
		}
	}
	cost := "N/A"
	if result.CostKnown {
		cost = fmt.Sprintf("~$%.4f", result.CostUSD)
	}
	tokens := "N/A"
	if result.UsageKnown {
		tokens = formatCompactTokens(result.Usage.TotalTokens)
	}
	model := result.DisplayName
	if result.ActualModel != "" && result.ActualModel != result.Model {
		model += "→" + result.ActualModel
	}
	rank := "—"
	if value, ranked := benchmarkResultRank(result, rankings); ranked && !inProgress && !result.Stopped {
		rank = fmt.Sprintf("#%d", value)
	}
	return []string{
		rank,
		model,
		strings.ToUpper(result.Effort),
		result.TaskName,
		outcome,
		formatBenchmarkDuration(result.Duration),
		tokens,
		cost,
	}
}

func sortedBenchmarkResults(results []codex.BenchmarkResult, column benchmarkSortColumn, descending bool, suppliedRankings ...map[string]int) []codex.BenchmarkResult {
	ordered := slices.Clone(results)
	if column == benchmarkSortNone {
		return ordered
	}
	var rankings map[string]int
	if column == benchmarkSortRank {
		if len(suppliedRankings) > 0 {
			rankings = suppliedRankings[0]
		} else {
			rankings = benchmarkRankings(results)
		}
	}
	sort.SliceStable(ordered, func(left, right int) bool {
		if column == benchmarkSortRank {
			leftRank, leftRanked := benchmarkResultRank(ordered[left], rankings)
			rightRank, rightRanked := benchmarkResultRank(ordered[right], rankings)
			if leftRanked != rightRanked {
				// Keep unsupported external providers after ranked results regardless
				// of sort direction.
				return leftRanked
			}
			if !leftRanked {
				return false
			}
			comparison := compareInt(leftRank, rightRank)
			if descending {
				return comparison > 0
			}
			return comparison < 0
		}
		if column == benchmarkSortCost && ordered[left].CostKnown != ordered[right].CostKnown {
			return ordered[left].CostKnown
		}
		if column == benchmarkSortTokens && ordered[left].UsageKnown != ordered[right].UsageKnown {
			return ordered[left].UsageKnown
		}
		comparison := compareBenchmarkResults(ordered[left], ordered[right], column)
		if descending {
			return comparison > 0
		}
		return comparison < 0
	})
	return ordered
}

func benchmarkResultRank(result codex.BenchmarkResult, rankings map[string]int) (int, bool) {
	if result.Stopped || !benchmarkRankEligible(result) {
		return 0, false
	}
	value := rankings[benchmarkRankKey(result)]
	return value, value > 0
}

type benchmarkRankSummary struct {
	key           string
	passes        int
	failures      int
	costComplete  bool
	cost          float64
	duration      time.Duration
	costRank      int
	timeRank      int
	weightedScore int
}

func benchmarkCombinationKey(result codex.BenchmarkResult) string {
	model := result.Model
	if model == "" {
		model = result.DisplayName
	}
	return strings.ToLower(model) + "\x00" + strings.ToLower(result.Effort)
}

func benchmarkRankEligible(result codex.BenchmarkResult) bool {
	return result.Provider == "" || strings.EqualFold(strings.TrimSpace(result.Provider), "digbench")
}

func benchmarkRankProvider(result codex.BenchmarkResult) string {
	return strings.ToLower(strings.TrimSpace(result.Provider))
}

func benchmarkRankKey(result codex.BenchmarkResult) string {
	provider := benchmarkRankProvider(result)
	if provider == "" {
		return benchmarkCombinationKey(result)
	}
	return provider + "\x00" + benchmarkCombinationKey(result)
}

// benchmarkRankings compares model/effort combinations across all completed
// rows currently in each eligible provider's result set. Correctness dominates
// a weighted blend of the independent cost and elapsed-time ranks. Provider
// groups remain independent so observed DigBench ranks cannot mix with the
// deterministic suites.
func benchmarkRankings(results []codex.BenchmarkResult, modes ...benchmarkRankMode) map[string]int {
	mode := benchmarkRankBalanced
	if len(modes) > 0 {
		mode = modes[0]
	}
	byProvider := make(map[string][]codex.BenchmarkResult)
	for _, result := range results {
		if result.Stopped || !benchmarkRankEligible(result) {
			continue
		}
		provider := benchmarkRankProvider(result)
		byProvider[provider] = append(byProvider[provider], result)
	}
	rankings := make(map[string]int)
	for _, providerResults := range byProvider {
		for key, rank := range benchmarkProviderRankings(providerResults, mode) {
			rankings[key] = rank
		}
	}
	return rankings
}

func benchmarkProviderRankings(results []codex.BenchmarkResult, mode benchmarkRankMode) map[string]int {
	byKey := make(map[string]*benchmarkRankSummary)
	for _, result := range results {
		key := benchmarkRankKey(result)
		summary := byKey[key]
		if summary == nil {
			summary = &benchmarkRankSummary{key: key, costComplete: true}
			byKey[key] = summary
		}
		if result.Correct {
			summary.passes++
		} else {
			summary.failures++
		}
		duration := max(result.Duration, time.Duration(0))
		if duration > time.Duration(math.MaxInt64)-summary.duration {
			summary.duration = time.Duration(math.MaxInt64)
		} else {
			summary.duration += duration
		}
		if result.CostKnown && result.CostUSD >= 0 && !math.IsNaN(result.CostUSD) && !math.IsInf(result.CostUSD, 0) && !math.IsInf(summary.cost+result.CostUSD, 0) {
			summary.cost += result.CostUSD
		} else {
			summary.costComplete = false
		}
	}
	summaries := make([]benchmarkRankSummary, 0, len(byKey))
	for _, summary := range byKey {
		summaries = append(summaries, *summary)
	}
	costWeight, timeWeight := benchmarkRankWeights(mode)
	for _, tier := range benchmarkCorrectnessTiers(summaries) {
		costRanks := benchmarkCostRanks(tier)
		timeRanks := benchmarkTimeRanks(tier)
		for index := range summaries {
			if summaries[index].passes != tier[0].passes || summaries[index].failures != tier[0].failures {
				continue
			}
			summaries[index].costRank = costRanks[summaries[index].key]
			summaries[index].timeRank = timeRanks[summaries[index].key]
			summaries[index].weightedScore = summaries[index].costRank*costWeight + summaries[index].timeRank*timeWeight
		}
	}
	sort.Slice(summaries, func(left, right int) bool {
		if comparison := compareBenchmarkRankSummaries(summaries[left], summaries[right]); comparison != 0 {
			return comparison < 0
		}
		return summaries[left].key < summaries[right].key
	})
	rankings := make(map[string]int, len(summaries))
	rank := 0
	for index, summary := range summaries {
		if index == 0 || compareBenchmarkRankSummaries(summaries[index-1], summary) != 0 {
			rank = index + 1
		}
		rankings[summary.key] = rank
	}
	return rankings
}

type benchmarkCorrectnessTier struct {
	passes   int
	failures int
}

func benchmarkCorrectnessTiers(summaries []benchmarkRankSummary) [][]benchmarkRankSummary {
	byTier := make(map[benchmarkCorrectnessTier][]benchmarkRankSummary)
	for _, summary := range summaries {
		key := benchmarkCorrectnessTier{passes: summary.passes, failures: summary.failures}
		byTier[key] = append(byTier[key], summary)
	}
	tiers := make([][]benchmarkRankSummary, 0, len(byTier))
	for _, tier := range byTier {
		tiers = append(tiers, tier)
	}
	return tiers
}

func benchmarkRankWeights(mode benchmarkRankMode) (cost, elapsed int) {
	switch mode {
	case benchmarkRankCost:
		return 3, 1
	case benchmarkRankSpeed:
		return 1, 3
	default:
		return 1, 1
	}
}

func benchmarkCostRanks(summaries []benchmarkRankSummary) map[string]int {
	ordered := slices.Clone(summaries)
	sort.Slice(ordered, func(left, right int) bool {
		if comparison := compareBenchmarkCosts(ordered[left], ordered[right]); comparison != 0 {
			return comparison < 0
		}
		return ordered[left].key < ordered[right].key
	})
	return benchmarkAxisRanks(ordered, compareBenchmarkCosts)
}

func compareBenchmarkCosts(left, right benchmarkRankSummary) int {
	if left.costComplete != right.costComplete {
		return compareInt(boolInt(right.costComplete), boolInt(left.costComplete))
	}
	if !left.costComplete || left.cost == right.cost {
		return 0
	}
	if left.cost < right.cost {
		return -1
	}
	return 1
}

func benchmarkTimeRanks(summaries []benchmarkRankSummary) map[string]int {
	ordered := slices.Clone(summaries)
	sort.Slice(ordered, func(left, right int) bool {
		if comparison := compareInt64(int64(ordered[left].duration), int64(ordered[right].duration)); comparison != 0 {
			return comparison < 0
		}
		return ordered[left].key < ordered[right].key
	})
	return benchmarkAxisRanks(ordered, func(left, right benchmarkRankSummary) int {
		return compareInt64(int64(left.duration), int64(right.duration))
	})
}

func benchmarkAxisRanks(ordered []benchmarkRankSummary, compare func(benchmarkRankSummary, benchmarkRankSummary) int) map[string]int {
	ranks := make(map[string]int, len(ordered))
	rank := 0
	for index, summary := range ordered {
		if index == 0 || compare(ordered[index-1], summary) != 0 {
			rank = index + 1
		}
		ranks[summary.key] = rank
	}
	return ranks
}

func compareBenchmarkRankSummaries(left, right benchmarkRankSummary) int {
	if left.passes != right.passes {
		return compareInt(right.passes, left.passes)
	}
	if left.failures != right.failures {
		return compareInt(left.failures, right.failures)
	}
	return compareInt(left.weightedScore, right.weightedScore)
}

func compareBenchmarkResults(left, right codex.BenchmarkResult, column benchmarkSortColumn) int {
	switch column {
	case benchmarkSortModel:
		return strings.Compare(strings.ToLower(left.DisplayName), strings.ToLower(right.DisplayName))
	case benchmarkSortEffort:
		return compareInt(benchmarkEffortRank(left.Effort), benchmarkEffortRank(right.Effort))
	case benchmarkSortTask:
		return strings.Compare(strings.ToLower(left.TaskName), strings.ToLower(right.TaskName))
	case benchmarkSortResult:
		return compareInt(boolInt(left.Correct), boolInt(right.Correct))
	case benchmarkSortTime:
		return compareInt64(int64(left.Duration), int64(right.Duration))
	case benchmarkSortTokens:
		return compareInt64(left.Usage.TotalTokens, right.Usage.TotalTokens)
	case benchmarkSortCost:
		if left.CostUSD < right.CostUSD {
			return -1
		}
		if left.CostUSD > right.CostUSD {
			return 1
		}
	}
	return 0
}

func benchmarkEffortRank(effort string) int {
	for index, name := range []string{"none", "minimal", "low", "medium", "high", "xhigh", "max", "ultra"} {
		if strings.EqualFold(effort, name) {
			return index
		}
	}
	return 100
}

func compareInt(left, right int) int {
	if left < right {
		return -1
	}
	if left > right {
		return 1
	}
	return 0
}

func compareInt64(left, right int64) int {
	if left < right {
		return -1
	}
	if left > right {
		return 1
	}
	return 0
}

func boolInt(value bool) int {
	if value {
		return 1
	}
	return 0
}

func filterBenchmarkResults(results []codex.BenchmarkResult, filter benchmarkResultFilter) []codex.BenchmarkResult {
	if filter == benchmarkFilterAll {
		return slices.Clone(results)
	}
	filtered := make([]codex.BenchmarkResult, 0, len(results))
	for _, result := range results {
		if (filter == benchmarkFilterPass && result.Correct) || (filter == benchmarkFilterFail && !result.Correct && !result.Stopped) {
			filtered = append(filtered, result)
		}
	}
	return filtered
}

func fitTableCell(value string, width int) string {
	value = ansi.Truncate(value, max(width, 0), "")
	return value + strings.Repeat(" ", max(width-lipgloss.Width(value), 0))
}

func formatBenchmarkDuration(duration time.Duration) string {
	if duration < 0 {
		duration = 0
	}
	if duration < time.Minute {
		return fmt.Sprintf("%.1fs", duration.Seconds())
	}
	return fmt.Sprintf("%dm%02ds", int(duration/time.Minute), int(duration/time.Second)%60)
}

func benchmarkPassCount(results []codex.BenchmarkResult) int {
	passed := 0
	for _, result := range results {
		if result.Correct {
			passed++
		}
	}
	return passed
}

func (m Model) benchmarkButtonAt(x, y int) footerButtonID {
	if m.loading && len(m.snapshot.Meters()) == 0 {
		return footerButtonNone
	}
	if m.benchmarkScopeOpen {
		if m.benchmarkCloseButtonAt(x, y) {
			return footerButtonBenchmarkClose
		}
		if m.benchmarkScopeDoneButtonAt(x, y) {
			return footerButtonBenchmarkDone
		}
		return footerButtonNone
	}
	if m.benchmarkDetail != nil {
		return m.benchmarkDetailButtonAt(x, y)
	}
	dashboard := m.dashboardLayout()
	layout := layoutBenchmarkArea(dashboard.contentWidth, dashboard.meterHeight)
	localX, localY := x-2, y-dashboard.meterY
	if localX < 0 || localY < 0 || localY >= layout.height || layout.height < 3 {
		return footerButtonNone
	}
	if localX < layout.controlsWidth && localY < layout.controlsHeight {
		for line, segments := range m.benchmarkVisibleControlLines(max(layout.controlsWidth-4, 1), layout.controlsHeight) {
			if localY == line+1 {
				return benchmarkSegmentButtonAt(localX, segments)
			}
		}
	}
	if layout.tableHeight >= 3 && localX < layout.width && localY == layout.topHeight+1 {
		return benchmarkSegmentButtonAt(localX, m.benchmarkFilterLine(max(layout.width-4, 1)))
	}
	if layout.tableHeight >= 3 && !m.benchmarkRunActive() && len(m.benchmarkResults) > 0 && localY == layout.topHeight {
		clearWidth := lipgloss.Width(benchmarkClearAllLabel)
		clearStart := layout.width - clearWidth - 2
		if layout.width >= clearWidth+8 && localX >= clearStart && localX < clearStart+clearWidth {
			return footerButtonBenchmarkClearAll
		}
	}
	if layout.tableHeight >= 3 && m.benchmarkResultsCopyAvailable() && localY == layout.topHeight+layout.tableHeight-1 {
		copyWidth := lipgloss.Width(benchmarkDetailCopyLabel)
		copyStart := layout.width - copyWidth - 2
		if layout.width >= copyWidth+4 && localX >= copyStart && localX < copyStart+copyWidth {
			return footerButtonBenchmarkCopy
		}
	}
	return footerButtonNone
}

func (m Model) benchmarkDetailButtonAt(x, y int) footerButtonID {
	if m.meterView != viewBenchmark || m.benchmarkDetail == nil || x < 0 || y < 0 {
		return footerButtonNone
	}
	dashboard := m.dashboardLayout()
	if m.benchmarkCloseButtonAt(x, y) {
		return footerButtonBenchmarkClose
	}
	localX := x - 2
	copyWidth := lipgloss.Width(benchmarkDetailCopyLabel)
	copyStart := dashboard.contentWidth - copyWidth - 2
	if dashboard.contentWidth >= copyWidth+4 && y == dashboard.meterY+dashboard.meterHeight-1 && localX >= copyStart && localX < copyStart+copyWidth {
		return footerButtonBenchmarkCopy
	}
	return footerButtonNone
}

func (m Model) benchmarkCloseButtonAt(x, y int) bool {
	if m.meterView != viewBenchmark || (!m.benchmarkScopeOpen && m.benchmarkDetail == nil) || x < 0 || y < 0 {
		return false
	}
	dashboard := m.dashboardLayout()
	label := benchmarkDetailCloseLabel
	if m.benchmarkScopeOpen {
		label = benchmarkScopeCancelLabel
	}
	labelWidth := lipgloss.Width(label)
	localX := x - 2
	start := dashboard.contentWidth - labelWidth - 2
	return dashboard.contentWidth >= labelWidth+8 && y == dashboard.meterY && localX >= start && localX < start+labelWidth
}

func (m Model) benchmarkScopeDoneButtonAt(x, y int) bool {
	if m.meterView != viewBenchmark || !m.benchmarkScopeOpen || x < 0 || y < 0 {
		return false
	}
	dashboard := m.dashboardLayout()
	labelWidth := lipgloss.Width(benchmarkScopeDoneLabel)
	localX := x - 2
	start := dashboard.contentWidth - labelWidth - 2
	return dashboard.contentWidth >= labelWidth+4 && y == dashboard.meterY+dashboard.meterHeight-1 && localX >= start && localX < start+labelWidth
}

func benchmarkSegmentButtonAt(localX int, segments []benchmarkControlSegment) footerButtonID {
	segmentX := 2
	for _, segment := range segments {
		segmentWidth := lipgloss.Width(segment.text)
		if segment.button != footerButtonNone && segment.enabled && localX >= segmentX && localX < segmentX+segmentWidth {
			return segment.button
		}
		segmentX += segmentWidth + 1
	}
	return footerButtonNone
}

func (m Model) benchmarkHeaderAt(x, y int) (benchmarkSortColumn, bool) {
	if m.meterView != viewBenchmark || m.benchmarkDetail != nil || x < 0 || y < 0 {
		return benchmarkSortNone, false
	}
	dashboard := m.dashboardLayout()
	geometry := layoutBenchmarkArea(dashboard.contentWidth, dashboard.meterHeight)
	if geometry.tableHeight <= 3 {
		return benchmarkSortNone, false
	}
	tableY := dashboard.meterY + geometry.topHeight
	if y != tableY+2 {
		return benchmarkSortNone, false
	}
	localX := x - 4
	for _, column := range benchmarkTableColumns(max(dashboard.contentWidth-4, 1), m.benchmarkTableResults(), m.activeBenchmarkKey()) {
		if localX >= column.x && localX < column.x+column.width {
			return column.sort, true
		}
	}
	return benchmarkSortNone, false
}

func (m Model) benchmarkRunAt(x, y int) (benchmarkTableRow, bool) {
	if m.meterView != viewBenchmark || m.benchmarkDetail != nil || x < 0 || y < 0 {
		return benchmarkTableRow{}, false
	}
	dashboard := m.dashboardLayout()
	geometry := layoutBenchmarkArea(dashboard.contentWidth, dashboard.meterHeight)
	if geometry.tableHeight < 4 {
		return benchmarkTableRow{}, false
	}
	tableY := dashboard.meterY + geometry.topHeight
	if x < 4 || x >= 2+dashboard.contentWidth-2 {
		return benchmarkTableRow{}, false
	}
	rows, firstBodyLine, _ := m.benchmarkVisibleRows(dashboard.contentWidth, geometry.tableHeight)
	index := y - (tableY + 1 + firstBodyLine)
	if index < 0 || index >= len(rows) {
		return benchmarkTableRow{}, false
	}
	return rows[index], true
}

// Both launch controls bind their review to the current confirmation sequence.
func (m *Model) armBenchmarkLaunch(all bool) tea.Cmd {
	if all {
		m.benchmarkAllArmed = true
	} else {
		m.benchmarkSelectedArmed = true
	}
	m.benchmarkConfirmSequence++
	sequence := m.benchmarkConfirmSequence
	return tea.Tick(5*time.Second, func(time.Time) tea.Msg { return benchmarkConfirmExpiredMsg{sequence: sequence} })
}
