package ui

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/merefield/codexometer/internal/codex"
	"github.com/merefield/codexometer/internal/i18n"
)

type benchmarkStubFetcher struct {
	stubFetcher
	results []codex.BenchmarkResult
}

type benchmarkCaptureFetcher struct {
	stubFetcher
	tasks chan []codex.BenchmarkTaskID
}

type benchmarkScopedCaptureFetcher struct {
	stubFetcher
	plan   codex.BenchmarkPlan
	scopes chan codex.BenchmarkScope
	tasks  chan []codex.BenchmarkTaskID
}

type benchmarkDigBenchCaptureFetcher struct {
	benchmarkScopedCaptureFetcher
}

func (benchmarkDigBenchCaptureFetcher) BenchmarkTasks() []codex.BenchmarkTask {
	return append(codex.BenchmarkTasks(), codex.DigBenchTask())
}

func (f benchmarkScopedCaptureFetcher) BenchmarkCombinationCount(context.Context) (int, error) {
	return f.plan.CombinationCount(f.plan.AllScope()), nil
}

func (f benchmarkScopedCaptureFetcher) BenchmarkPlan(context.Context) (codex.BenchmarkPlan, error) {
	return f.plan, nil
}

func (f benchmarkScopedCaptureFetcher) RunBenchmarkSuite(ctx context.Context, tasks []codex.BenchmarkTaskID, emit func(codex.BenchmarkEvent)) {
	f.RunBenchmarkSuiteScoped(ctx, tasks, f.plan.AllScope(), emit)
}

func (f benchmarkScopedCaptureFetcher) RunBenchmarkSuiteScoped(_ context.Context, tasks []codex.BenchmarkTaskID, scope codex.BenchmarkScope, emit func(codex.BenchmarkEvent)) {
	if f.tasks != nil {
		f.tasks <- append([]codex.BenchmarkTaskID(nil), tasks...)
	}
	f.scopes <- scope
	emit(codex.BenchmarkEvent{Done: true, Combinations: f.plan.CombinationCount(scope)})
}

func (f benchmarkCaptureFetcher) BenchmarkCombinationCount(context.Context) (int, error) {
	return 1, nil
}

func (f benchmarkCaptureFetcher) RunBenchmarkSuite(_ context.Context, tasks []codex.BenchmarkTaskID, emit func(codex.BenchmarkEvent)) {
	f.tasks <- append([]codex.BenchmarkTaskID(nil), tasks...)
	emit(codex.BenchmarkEvent{Total: len(tasks), Completed: len(tasks), Done: true, Combinations: 1})
}

func (f benchmarkStubFetcher) BenchmarkCombinationCount(context.Context) (int, error) { return 2, nil }

func (f benchmarkStubFetcher) RunBenchmarkSuite(ctx context.Context, tasks []codex.BenchmarkTaskID, emit func(codex.BenchmarkEvent)) {
	emit(codex.BenchmarkEvent{Total: len(f.results), Combinations: 2})
	for index := range f.results {
		select {
		case <-ctx.Done():
			emit(codex.BenchmarkEvent{Done: true, Err: ctx.Err()})
			return
		default:
		}
		result := f.results[index]
		if len(tasks) > 0 && result.TaskID == "" {
			result.TaskID, result.TaskName = tasks[0], "MERGE RANGES"
		}
		emit(codex.BenchmarkEvent{
			Total: len(f.results), Completed: index + 1, Combinations: 2,
			CurrentTaskID: result.TaskID, CurrentTask: result.TaskName,
			CurrentModel: result.DisplayName, CurrentEffort: result.Effort, Result: &result,
		})
	}
	emit(codex.BenchmarkEvent{Total: len(f.results), Completed: len(f.results), Done: true})
}

func benchmarkTaskIDsForSuite(suite codex.BenchmarkSuiteID) []codex.BenchmarkTaskID {
	var ids []codex.BenchmarkTaskID
	for _, task := range codex.BenchmarkTasks() {
		if task.Suite == suite {
			ids = append(ids, task.ID)
		}
	}
	return ids
}

func TestBenchmarkViewRendersResponsiveResultsTable(t *testing.T) {
	model := Model{
		width: 100, height: 30, meterView: viewBenchmark,
		benchmarkState: benchmarkFinished,
		benchmarkResults: []codex.BenchmarkResult{
			{TaskName: "MERGE RANGES", Model: "gpt-5.6-sol", DisplayName: "GPT-5.6 Sol", Effort: "high", Correct: true, Duration: 12500 * time.Millisecond, Usage: codex.BenchmarkUsage{TotalTokens: 4321}, UsageKnown: true, CostKnown: true, CostUSD: 0.0412},
			{TaskName: "LRU CACHE", Model: "future", DisplayName: "Future Model", Effort: "low", Correct: false, Duration: 2 * time.Minute, Usage: codex.BenchmarkUsage{TotalTokens: 999}, UsageKnown: true, Failure: "wrong result"},
		},
	}
	output := ansi.Strip(model.renderBenchmarkArea(96, 19, paletteFor(themeHacker)))
	for _, want := range []string{"(B) RUN SCOPE", "CODEXOMETER CORE", "MERGE RANGES", "SHOW //", "HERMETIC STARLARK", "1/2 PASS", "PASS", "FAIL", "4.3K", "~$0.0412", "N/A"} {
		if !strings.Contains(output, want) {
			t.Fatalf("benchmark view missing %q:\n%s", want, output)
		}
	}
	if got := lipgloss.Width(output); got != 96 {
		t.Fatalf("benchmark width = %d, want 96", got)
	}
	if got := lipgloss.Height(output); got != 19 {
		t.Fatalf("benchmark height = %d, want 19", got)
	}
	controls := ansi.Strip(model.renderBenchmarkControls(58, 5, paletteFor(themeHacker)))
	lines := strings.Split(controls, "\n")
	selectorLine, runLine := -1, -1
	for index, line := range lines {
		if strings.Contains(line, "SUITE //") {
			selectorLine = index
		}
		if strings.Contains(line, "(B) RUN SCOPE") {
			runLine = index
		}
	}
	if selectorLine < 0 || !strings.Contains(lines[selectorLine+1], "(S) SCOPE") || strings.Contains(lines[selectorLine+1], "STOP") || runLine != selectorLine+2 {
		t.Fatalf("controls do not contain stable Scope, Stop, and Run rows:\n%s", controls)
	}
	if runStart := strings.Index(lines[runLine], "["); runStart <= strings.Index(lines[selectorLine+1], "[") {
		t.Fatalf("run controls are not right aligned beneath the scope row:\n%s", controls)
	}
}

func TestBenchmarkResultsCopyControlExportsMarkdownTable(t *testing.T) {
	results := []codex.BenchmarkResult{
		{
			TaskName: "PIPE | TASK", Model: "alpha", DisplayName: "Alpha", Effort: "high", Correct: true,
			Duration: time.Second, Usage: codex.BenchmarkUsage{TotalTokens: 1234}, UsageKnown: true, CostKnown: true, CostUSD: 0.0123,
		},
		{
			TaskName: "FAILED TASK", Model: "zulu", DisplayName: "Zulu", Effort: "low",
			Duration: 2 * time.Second, Usage: codex.BenchmarkUsage{TotalTokens: 99}, UsageKnown: true, Failure: "wrong result",
		},
	}
	active := codex.BenchmarkResult{
		Provider: "digbench", TaskName: "DIGBENCH P-1", Model: "live", DisplayName: "Live", Effort: "medium",
		CurrentLevel: 4, Duration: 3 * time.Second,
	}
	model := Model{
		snapshot: codex.DemoSnapshot(), width: 100, height: 30, meterView: viewBenchmark,
		benchmarkState: benchmarkRunning, benchmarkResults: results, benchmarkActive: &active,
		benchmarkFilter: benchmarkFilterPass, benchmarkSort: benchmarkSortModel,
	}

	clipboard := model.benchmarkResultsClipboardText()
	lines := strings.Split(strings.TrimSuffix(clipboard, "\n"), "\n")
	if len(lines) != 5 {
		t.Fatalf("Markdown export lines = %d, want headings, separator, and 3 data rows:\n%s", len(lines), clipboard)
	}
	if lines[0] != "| RANK | MODEL | EFFORT | TASK | RESULT | TIME | TOKENS | API EQ |" {
		t.Fatalf("Markdown headings = %q", lines[0])
	}
	if lines[1] != "| --- | --- | --- | --- | --- | --- | --- | --- |" {
		t.Fatalf("Markdown separator = %q", lines[1])
	}
	for _, want := range []string{"PIPE \\| TASK", "FAILED TASK", "IN PROGRESS (LVL 4)", "~$0.0123"} {
		if !strings.Contains(clipboard, want) {
			t.Fatalf("Markdown export missing %q:\n%s", want, clipboard)
		}
	}
	for _, unwanted := range []string{"SHOW //", "[ COST ]", "[ BAL ]", "[ SPEED ]"} {
		if strings.Contains(clipboard, unwanted) {
			t.Fatalf("Markdown export contains control text %q:\n%s", unwanted, clipboard)
		}
	}
	if strings.Index(clipboard, "Alpha") > strings.Index(clipboard, "Zulu") {
		t.Fatalf("Markdown export did not retain the active model sort:\n%s", clipboard)
	}
	if !strings.Contains(clipboard, "Zulu") {
		t.Fatalf("Markdown export obeyed the PASS display filter instead of including all data:\n%s", clipboard)
	}
	if got := markdownBenchmarkCell("first\nsecond"); got != "first<br>second" {
		t.Fatalf("multiline Markdown cell = %q", got)
	}

	copyX, copyY := renderedTextStart(t, model, benchmarkDetailCopyLabel)
	dashboard := model.dashboardLayout()
	geometry := layoutBenchmarkArea(dashboard.contentWidth, dashboard.meterHeight)
	if wantY := dashboard.meterY + geometry.topHeight + geometry.tableHeight - 1; copyY != wantY {
		t.Fatalf("matrix Copy control y = %d, want bottom frame y = %d (meter y=%d height=%d, top=%d table=%d)", copyY, wantY, dashboard.meterY, dashboard.meterHeight, geometry.topHeight, geometry.tableHeight)
	}
	updated, command := model.Update(tea.MouseMotionMsg{X: copyX, Y: copyY})
	model = updated.(Model)
	if command != nil || model.hoveredButton != footerButtonBenchmarkCopy {
		t.Fatal("result matrix Copy hover was not recorded")
	}
	updated, command = model.Update(tea.MouseClickMsg{X: copyX, Y: copyY, Button: tea.MouseLeft})
	model = updated.(Model)
	if command == nil || model.flashedButton != footerButtonBenchmarkCopy {
		t.Fatal("result matrix Copy click did not issue a clipboard command")
	}
	updated, command = model.Update(tea.KeyPressMsg{Code: 'c', Text: "c"})
	model = updated.(Model)
	if command == nil || model.flashedButton != footerButtonBenchmarkCopy {
		t.Fatal("c did not activate result matrix Copy")
	}
}

func TestBenchmarkResultsCopyControlIsDisabledWithoutRows(t *testing.T) {
	model := Model{snapshot: codex.DemoSnapshot(), width: 100, height: 30, meterView: viewBenchmark}
	copyX, copyY := renderedTextStart(t, model, benchmarkDetailCopyLabel)
	if got := model.benchmarkButtonAt(copyX, copyY); got != footerButtonNone {
		t.Fatalf("empty result matrix Copy hit target = %d, want none", got)
	}
	updated, command := model.Update(tea.KeyPressMsg{Code: 'c', Text: "c"})
	model = updated.(Model)
	if command != nil || model.flashedButton == footerButtonBenchmarkCopy {
		t.Fatal("empty result matrix accepted the Copy shortcut")
	}
}

func TestBenchmarkClearAllControlClearsAccumulatedResultsOnlyWhileIdle(t *testing.T) {
	result := codex.BenchmarkResult{
		TaskID: codex.BenchmarkMergeRanges, TaskName: "MERGE RANGES", Model: "model", DisplayName: "Model", Effort: "high", Correct: true,
	}
	model := Model{
		snapshot: codex.DemoSnapshot(), width: 100, height: 30, meterView: viewBenchmark,
		benchmarkState: benchmarkFinished, benchmarkResults: []codex.BenchmarkResult{result},
	}
	clearX, clearY := renderedTextStart(t, model, benchmarkClearAllLabel)
	if got := model.benchmarkButtonAt(clearX, clearY); got != footerButtonBenchmarkClearAll {
		t.Fatalf("Clear All hit target = %d, want %d", got, footerButtonBenchmarkClearAll)
	}
	updated, command := model.Update(tea.MouseClickMsg{X: clearX, Y: clearY, Button: tea.MouseLeft})
	model = updated.(Model)
	if command == nil || len(model.benchmarkResults) != 0 || model.benchmarkState != benchmarkIdle {
		t.Fatalf("Clear All did not reset idle results: command=%v state=%d results=%#v", command != nil, model.benchmarkState, model.benchmarkResults)
	}

	model.benchmarkState = benchmarkFinished
	model.benchmarkResults = []codex.BenchmarkResult{result}
	updated, command = model.Update(key('l'))
	model = updated.(Model)
	if command == nil || model.flashedButton != footerButtonBenchmarkClearAll || len(model.benchmarkResults) != 0 || model.benchmarkState != benchmarkIdle {
		t.Fatalf("L did not clear idle results: command=%v button=%d state=%d results=%#v", command != nil, model.flashedButton, model.benchmarkState, model.benchmarkResults)
	}

	model.benchmarkState = benchmarkRunning
	model.benchmarkResults = []codex.BenchmarkResult{result}
	clearX, clearY = renderedTextStart(t, model, benchmarkClearAllLabel)
	if got := model.benchmarkButtonAt(clearX, clearY); got != footerButtonNone {
		t.Fatalf("running Clear All hit target = %d, want none", got)
	}
	updated, command = model.Update(key('l'))
	model = updated.(Model)
	if command != nil || len(model.benchmarkResults) != 1 {
		t.Fatalf("running benchmark accepted L: command=%v results=%#v", command != nil, model.benchmarkResults)
	}
}

func TestBenchmarkRowClickOpensScrollableBenchmarkOnlyDetail(t *testing.T) {
	result := codex.BenchmarkResult{
		TaskID: "merge-ranges", TaskName: "MERGE RANGES", Model: "detail-model", DisplayName: "Detail Model", Effort: "high",
		Correct: true, Duration: 12500 * time.Millisecond,
		Usage:      codex.BenchmarkUsage{TotalTokens: 4321, InputTokens: 3000, CachedInputTokens: 1000, OutputTokens: 1321, ReasoningOutputTokens: 500},
		UsageKnown: true, UsageSource: codex.BenchmarkUsageRawResponses, CostKnown: true, CostUSD: 0.0412,
		Interactions: []codex.BenchmarkInteraction{
			{Kind: codex.BenchmarkInteractionPrompt, Content: "Solve the benchmark-only prompt."},
			{Elapsed: time.Second, Kind: codex.BenchmarkInteractionResponse, Content: strings.Repeat("{\"code\":\"safe benchmark response\"}\n", 40)},
			{Elapsed: 2 * time.Second, Kind: codex.BenchmarkInteractionVerifier, Content: "Submission passed the deterministic verifier."},
		},
	}
	model := Model{
		snapshot: codex.DemoSnapshot(), width: 100, height: 30, meterView: viewBenchmark,
		benchmarkState: benchmarkFinished, benchmarkResults: []codex.BenchmarkResult{result},
	}
	x, y := benchmarkRunCoordinates(t, model, benchmarkRunKey(result))
	updated, command := model.Update(tea.MouseMotionMsg{X: x, Y: y})
	model = updated.(Model)
	if command != nil || !model.benchmarkRunHovered || model.benchmarkHoveredRun != benchmarkRunKey(result) {
		t.Fatal("benchmark row hover was not recorded")
	}
	updated, command = model.Update(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
	model = updated.(Model)
	if command != nil || model.benchmarkDetail == nil {
		t.Fatal("benchmark row click did not open its detail")
	}
	output := ansi.Strip(model.render())
	for _, want := range []string{"RUN DETAIL", benchmarkDetailCloseLabel, benchmarkDetailCopyLabel, "RESULT // PASS", "Detail Model", "TOTAL 4321", "PROMPT //", "Solve the benchmark-only prompt", "RESPONSE //", "safe benchmark response"} {
		if !strings.Contains(output, want) {
			t.Fatalf("benchmark detail missing %q:\n%s", want, output)
		}
	}
	if got := lipgloss.Width(output); got != model.width {
		t.Fatalf("benchmark detail width = %d, want %d", got, model.width)
	}
	if got := lipgloss.Height(output); got != model.height {
		t.Fatalf("benchmark detail height = %d, want %d", got, model.height)
	}
	copyX, copyY := renderedTextStart(t, model, benchmarkDetailCopyLabel)
	closeX, closeY := renderedTextStart(t, model, benchmarkDetailCloseLabel)
	if closeY != model.dashboardLayout().meterY {
		t.Fatalf("Close control y = %d, want top frame y = %d", closeY, model.dashboardLayout().meterY)
	}
	if copyY != model.dashboardLayout().meterY+model.dashboardLayout().meterHeight-1 {
		t.Fatalf("Copy control y = %d, want bottom frame y = %d", copyY, model.dashboardLayout().meterY+model.dashboardLayout().meterHeight-1)
	}
	updated, command = model.Update(tea.MouseMotionMsg{X: copyX, Y: copyY})
	model = updated.(Model)
	if command != nil || model.hoveredButton != footerButtonBenchmarkCopy {
		t.Fatal("benchmark detail Copy hover was not recorded")
	}
	updated, command = model.Update(tea.MouseClickMsg{X: copyX, Y: copyY, Button: tea.MouseLeft})
	model = updated.(Model)
	if command == nil || model.flashedButton != footerButtonBenchmarkCopy {
		t.Fatal("benchmark detail Copy click did not issue a clipboard command")
	}
	clipboard := model.benchmarkDetailClipboardText()
	for _, want := range []string{"CODEXOMETER BENCHMARK RUN DETAIL", "RESULT: PASS", "MODEL: Detail Model", "[PROMPT +0.0s]", "Solve the benchmark-only prompt.", "[VERIFIER +2.0s]", "Submission passed the deterministic verifier."} {
		if !strings.Contains(clipboard, want) {
			t.Fatalf("full clipboard export missing %q:\n%s", want, clipboard)
		}
	}
	if ansi.Strip(clipboard) != clipboard || strings.Contains(clipboard, "╭") {
		t.Fatalf("clipboard export contains terminal styling or frame decoration:\n%q", clipboard)
	}
	updated, _ = model.Update(specialKey(tea.KeyPgDown))
	model = updated.(Model)
	if model.benchmarkDetailScroll == 0 {
		t.Fatal("Page Down did not scroll a long benchmark detail")
	}
	updated, _ = model.Update(specialKey(tea.KeyPgUp))
	model = updated.(Model)
	if model.benchmarkDetailScroll != 0 {
		t.Fatalf("Page Up did not return to the first detail page: scroll=%d", model.benchmarkDetailScroll)
	}
	updated, _ = model.Update(specialKey(tea.KeyEnd))
	model = updated.(Model)
	if want := model.benchmarkDetailMaximumScroll(); want == 0 || model.benchmarkDetailScroll != want {
		t.Fatalf("End detail scroll = %d, want %d", model.benchmarkDetailScroll, want)
	}
	updated, _ = model.Update(specialKey(tea.KeyHome))
	model = updated.(Model)
	if model.benchmarkDetailScroll != 0 {
		t.Fatalf("Home did not return to the first detail line: scroll=%d", model.benchmarkDetailScroll)
	}
	updated, command = model.Update(tea.MouseClickMsg{X: closeX, Y: closeY, Button: tea.MouseLeft})
	model = updated.(Model)
	if command == nil || model.benchmarkDetail != nil || model.benchmarkSelectedRun != benchmarkRunKey(result) {
		t.Fatal("Close control did not return to the selected matrix row")
	}
	model.openBenchmarkDetail(result)
	updated, command = model.Update(tea.KeyPressMsg{Code: 'x', Text: "x"})
	model = updated.(Model)
	if command == nil || model.benchmarkDetail != nil {
		t.Fatal("X did not close the benchmark detail")
	}
	model.openBenchmarkDetail(result)
	updated, command = model.Update(specialKey(tea.KeyEscape))
	model = updated.(Model)
	if command != nil || model.benchmarkDetail != nil || model.benchmarkSelectedRun != benchmarkRunKey(result) {
		t.Fatal("Escape did not return to the selected matrix row")
	}
}

func TestBenchmarkDetailCopyShortcutExportsContentOutsideViewport(t *testing.T) {
	result := codex.BenchmarkResult{
		TaskName: "LONG DETAIL", Model: "model", DisplayName: "Model", Effort: "medium", Correct: true,
		Interactions: []codex.BenchmarkInteraction{
			{Kind: codex.BenchmarkInteractionPrompt, Content: strings.Repeat("prompt line\n", 50)},
			{Elapsed: time.Second, Kind: codex.BenchmarkInteractionVerifier, Content: "final offscreen verifier"},
		},
	}
	model := Model{snapshot: codex.DemoSnapshot(), width: 80, height: 20, meterView: viewBenchmark, benchmarkDetail: &result}
	if strings.Contains(ansi.Strip(model.render()), "final offscreen verifier") {
		t.Fatal("test fixture verifier unexpectedly fits in the visible viewport")
	}
	updated, command := model.Update(tea.KeyPressMsg{Code: 'c', Text: "c"})
	model = updated.(Model)
	if command == nil || model.flashedButton != footerButtonBenchmarkCopy {
		t.Fatal("c did not activate benchmark detail Copy")
	}
	if clipboard := model.benchmarkDetailClipboardText(); !strings.Contains(clipboard, "final offscreen verifier") {
		t.Fatalf("clipboard omitted content outside viewport:\n%s", clipboard)
	}
}

func TestBenchmarkDetailTranscriptCacheScrollsAppendsAndInvalidates(t *testing.T) {
	interactions := make([]codex.BenchmarkInteraction, 0, 128)
	for index := range 128 {
		interactions = append(interactions, codex.BenchmarkInteraction{
			Elapsed: time.Duration(index) * time.Second,
			Kind:    codex.BenchmarkInteractionState,
			Content: fmt.Sprintf(`{"step":%d,"observation":%q}`, index, strings.Repeat("terrain ", 12)),
		})
	}
	active := codex.BenchmarkResult{
		TaskID: "digbench", TaskName: "DIGBENCH P-9", Model: "model", DisplayName: "Model", Effort: "high",
		Provider: "digbench", Interactions: interactions,
	}
	model := Model{
		snapshot: codex.DemoSnapshot(), width: 100, height: 30, meterView: viewBenchmark,
		benchmarkActive: &active,
	}
	model.openBenchmarkDetail(active, true)
	cache := model.benchmarkDetailCache
	if !cache.valid || cache.interactionCount != len(interactions) || len(cache.lines) == 0 {
		t.Fatalf("initial transcript cache = %#v", cache)
	}

	model.scrollBenchmarkDetail(3)
	_ = model.renderBenchmarkDetail(model.dashboardLayout().contentWidth, model.dashboardLayout().meterHeight, paletteFor(model.theme))
	if !slices.Equal(model.benchmarkDetailCache.lines, cache.lines) {
		t.Fatal("scroll rebuilt or changed the prepared transcript")
	}

	progress := active
	progress.Interactions = append(append([]codex.BenchmarkInteraction(nil), active.Interactions...), codex.BenchmarkInteraction{
		Elapsed: 129 * time.Second,
		Kind:    codex.BenchmarkInteractionMove,
		Content: "move_north",
	})
	updated, _ := model.Update(benchmarkEventMsg{ok: true, event: codex.BenchmarkEvent{Active: &progress, Total: 1}})
	model = updated.(Model)
	if model.benchmarkDetailCache.interactionCount != len(progress.Interactions) {
		t.Fatalf("incremental cache interactions = %d, want %d", model.benchmarkDetailCache.interactionCount, len(progress.Interactions))
	}
	if len(model.benchmarkDetailCache.lines) <= len(cache.lines) || !slices.Equal(model.benchmarkDetailCache.lines[:len(cache.lines)], cache.lines) {
		t.Fatal("live update did not append to the prepared transcript")
	}
	assertBenchmarkDetailCacheMatchesFullFormat(t, model)

	oldWidth := model.benchmarkDetailCache.width
	updated, _ = model.Update(tea.WindowSizeMsg{Width: model.width + 20, Height: model.height})
	model = updated.(Model)
	if !model.benchmarkDetailCache.valid || model.benchmarkDetailCache.width == oldWidth {
		t.Fatal("terminal resize did not rebuild the transcript cache for the new width")
	}
	assertBenchmarkDetailCacheMatchesFullFormat(t, model)

	oldTheme := model.theme
	model, _ = model.activateFooterButton(footerButtonTheme)
	if model.theme == oldTheme || model.benchmarkDetailCache.theme != model.theme {
		t.Fatal("theme change did not rebuild the transcript cache")
	}
	assertBenchmarkDetailCacheMatchesFullFormat(t, model)

	finished := progress
	finished.Correct = true
	finished.Interactions = append(append([]codex.BenchmarkInteraction(nil), progress.Interactions...), codex.BenchmarkInteraction{
		Elapsed: 130 * time.Second,
		Kind:    codex.BenchmarkInteractionVerifier,
		Content: "Game won.",
	})
	updated, _ = model.Update(benchmarkEventMsg{ok: true, event: codex.BenchmarkEvent{Result: &finished, Total: 1, Completed: 1}})
	model = updated.(Model)
	if model.benchmarkDetailActive || !model.benchmarkDetailCache.correct || model.benchmarkDetailCache.interactionCount != len(finished.Interactions) {
		t.Fatal("final result did not refresh pass-sensitive transcript styling")
	}
	assertBenchmarkDetailCacheMatchesFullFormat(t, model)
}

func TestBenchmarkDetailLineRangeMatchesCombinedSections(t *testing.T) {
	header := []string{"h0", "h1", "h2"}
	transcript := []string{"t0", "t1", "t2", "t3"}
	combined := append(append([]string(nil), header...), transcript...)
	for start := 0; start <= len(combined); start++ {
		for end := start; end <= len(combined); end++ {
			if got, want := benchmarkDetailLineRange(header, transcript, start, end), combined[start:end]; !slices.Equal(got, want) {
				t.Fatalf("range %d:%d = %#v, want %#v", start, end, got, want)
			}
		}
	}
}

func assertBenchmarkDetailCacheMatchesFullFormat(t *testing.T, model Model) {
	t.Helper()
	layout := model.dashboardLayout()
	width := max(layout.contentWidth-4, 1)
	colors := paletteFor(model.theme)
	got := model.benchmarkDetailLines(width, colors)
	uncached := model
	uncached.benchmarkDetailCache = benchmarkDetailTranscriptCache{}
	want := uncached.benchmarkDetailLines(width, colors)
	if !slices.Equal(got, want) {
		t.Fatal("cached transcript differs from a complete format")
	}
}

func BenchmarkBenchmarkDetailLongTranscript(b *testing.B) {
	interactions := make([]codex.BenchmarkInteraction, 0, 512)
	for index := range 512 {
		interactions = append(interactions, codex.BenchmarkInteraction{
			Elapsed: time.Duration(index) * time.Second,
			Kind:    codex.BenchmarkInteractionState,
			Content: fmt.Sprintf(`{"step":%d,"observation":%q}`, index, strings.Repeat("unknown terrain ", 24)),
		})
	}
	result := codex.BenchmarkResult{
		TaskID: "digbench", TaskName: "DIGBENCH P-9", Model: "model", DisplayName: "Model", Effort: "high",
		Provider: "digbench", Interactions: interactions,
	}
	model := Model{snapshot: codex.DemoSnapshot(), width: 120, height: 36, meterView: viewBenchmark}
	model.openBenchmarkDetail(result)
	layout := model.dashboardLayout()
	colors := paletteFor(model.theme)

	b.Run("cached_viewport", func(b *testing.B) {
		b.ReportAllocs()
		for index := 0; index < b.N; index++ {
			model.benchmarkDetailScroll = index % max(model.benchmarkDetailMaximumScroll(), 1)
			if output := model.renderBenchmarkDetail(layout.contentWidth, layout.meterHeight, colors); output == "" {
				b.Fatal("empty detail")
			}
		}
	})
	b.Run("complete_format_baseline", func(b *testing.B) {
		uncached := model
		uncached.benchmarkDetailCache = benchmarkDetailTranscriptCache{}
		width := max(layout.contentWidth-4, 1)
		b.ReportAllocs()
		for range b.N {
			if lines := uncached.benchmarkDetailLines(width, colors); len(lines) == 0 {
				b.Fatal("empty detail")
			}
		}
	})
}

func TestBenchmarkDetailOmitsEmptyUsageSource(t *testing.T) {
	result := codex.BenchmarkResult{
		TaskName: "DEMO", Model: "model", DisplayName: "Model", Effort: "low", Correct: true,
		UsageKnown: true, Usage: codex.BenchmarkUsage{TotalTokens: 100, InputTokens: 70, OutputTokens: 30},
	}
	model := Model{benchmarkDetail: &result}
	screen := ansi.Strip(strings.Join(model.benchmarkDetailLines(200, paletteFor(themeHacker)), "\n"))
	clipboard := model.benchmarkDetailClipboardText()
	if strings.Contains(screen, "SOURCE") || strings.Contains(clipboard, "SOURCE") {
		t.Fatalf("empty usage source left a dangling label:\nscreen: %s\nclipboard: %s", screen, clipboard)
	}

	result.UsageSource = codex.BenchmarkUsageCumulative
	screen = ansi.Strip(strings.Join(model.benchmarkDetailLines(200, paletteFor(themeHacker)), "\n"))
	clipboard = model.benchmarkDetailClipboardText()
	if !strings.Contains(screen, "SOURCE cumulative") || !strings.Contains(clipboard, "SOURCE cumulative") {
		t.Fatalf("known usage source was omitted:\nscreen: %s\nclipboard: %s", screen, clipboard)
	}
}

func TestInProgressBenchmarkRowOpensAndUpdatesLiveDetail(t *testing.T) {
	active := codex.BenchmarkResult{
		TaskID: "merge-ranges", TaskName: "MERGE RANGES", Model: "live-model", DisplayName: "Live Model", Effort: "medium",
		Interactions: []codex.BenchmarkInteraction{{Kind: codex.BenchmarkInteractionPrompt, Content: "Live benchmark prompt"}},
	}
	model := Model{
		snapshot: codex.DemoSnapshot(), width: 100, height: 30, meterView: viewBenchmark,
		benchmarkState: benchmarkRunning, benchmarkActive: &active, benchmarkActiveSince: time.Now().Add(-2 * time.Second),
	}
	table := ansi.Strip(model.renderBenchmarkArea(96, 19, paletteFor(themeHacker)))
	if !strings.Contains(table, "IN PROGRESS") || !strings.Contains(table, "Live Model") {
		t.Fatalf("active benchmark row is missing:\n%s", table)
	}
	x, y := benchmarkRunCoordinates(t, model, benchmarkRunKey(active))
	updated, command := model.Update(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
	model = updated.(Model)
	if command != nil || model.benchmarkDetail == nil || !model.benchmarkDetailActive {
		t.Fatal("active benchmark row did not open a live detail")
	}
	detail := ansi.Strip(model.render())
	if !strings.Contains(detail, "LIVE RUN DETAIL") || !strings.Contains(detail, "RESULT // IN PROGRESS") || !strings.Contains(detail, "Live benchmark prompt") {
		t.Fatalf("live detail is incomplete:\n%s", detail)
	}

	progress := active
	progress.Duration = 3 * time.Second
	progress.Interactions = append(progress.Interactions, codex.BenchmarkInteraction{
		Elapsed: 3 * time.Second, Kind: codex.BenchmarkInteractionResponse, Content: "{\"code\":\"live response\"}",
	})
	updated, _ = model.Update(benchmarkEventMsg{ok: true, event: codex.BenchmarkEvent{Active: &progress, Total: 1}})
	model = updated.(Model)
	if model.benchmarkDetail == nil || !strings.Contains(model.benchmarkDetail.Interactions[1].Content, "live response") {
		t.Fatal("active event did not update the open detail")
	}

	result := progress
	result.Correct = true
	result.Interactions = append(result.Interactions, codex.BenchmarkInteraction{
		Elapsed: 4 * time.Second, Kind: codex.BenchmarkInteractionVerifier, Content: "Submission passed the deterministic verifier.",
	})
	updated, _ = model.Update(benchmarkEventMsg{ok: true, event: codex.BenchmarkEvent{Result: &result, Total: 1, Completed: 1}})
	model = updated.(Model)
	if model.benchmarkActive != nil || model.benchmarkDetailActive || model.benchmarkDetail == nil || !model.benchmarkDetail.Correct {
		t.Fatal("completed result did not replace the live row and finalize its open detail")
	}
	if output := ansi.Strip(model.render()); !strings.Contains(output, "RESULT // PASS") || !strings.Contains(output, "VERIFIER //") {
		t.Fatalf("finalized live detail is incomplete:\n%s", output)
	}
}

func TestBenchmarkKeyboardSelectsAndOpensResultRow(t *testing.T) {
	results := []codex.BenchmarkResult{
		{TaskName: "FIRST", Model: "first", DisplayName: "First", Effort: "low"},
		{TaskName: "SECOND", Model: "second", DisplayName: "Second", Effort: "high", Correct: true},
	}
	model := Model{width: 100, height: 30, meterView: viewBenchmark, benchmarkState: benchmarkFinished, benchmarkResults: results}
	updated, _ := model.Update(specialKey(tea.KeyUp))
	model = updated.(Model)
	if model.benchmarkSelectedRun != benchmarkRunKey(results[1]) {
		t.Fatalf("Up selected %q, want newest visible row", model.benchmarkSelectedRun)
	}
	updated, command := model.Update(specialKey(tea.KeyEnter))
	model = updated.(Model)
	if command != nil || model.benchmarkDetail == nil || model.benchmarkDetail.DisplayName != "Second" {
		t.Fatal("Enter did not open the keyboard-selected benchmark detail")
	}
}

func TestBenchmarkAreaHonorsEveryAllocatedHeight(t *testing.T) {
	model := Model{benchmarkState: benchmarkFinished}
	for height := 1; height <= 12; height++ {
		t.Run(fmt.Sprintf("height-%d", height), func(t *testing.T) {
			const width = 76
			output := ansi.Strip(model.renderBenchmarkArea(width, height, paletteFor(themeHacker)))
			if got := lipgloss.Height(output); got != height {
				t.Fatalf("benchmark height = %d, want %d:\n%s", got, height, output)
			}
			if got := lipgloss.Width(output); got != width {
				t.Fatalf("benchmark width = %d, want %d:\n%s", got, width, output)
			}
			geometry := layoutBenchmarkArea(width, height)
			if geometry.tableHeight < 3 && strings.Contains(output, "RESULT MATRIX") {
				t.Fatalf("table rendered in an allocation too short for its frame:\n%s", output)
			}
			if height == 4 && !strings.Contains(output, "RUN SCOPE") && !strings.Contains(output, "B:SCOPE") {
				t.Fatalf("compact controls dropped an action before their spacer:\n%s", output)
			}
		})
	}
}

func TestBenchmarkControlsStayWithinNarrowAllocations(t *testing.T) {
	model := Model{benchmarkCombinations: 12}
	for width := 5; width <= 44; width++ {
		output := ansi.Strip(model.renderBenchmarkControls(width, 5, paletteFor(themeHacker)))
		if got := lipgloss.Width(output); got != width {
			t.Fatalf("width %d rendered as %d:\n%s", width, got, output)
		}
	}
}

func TestVeryShortBenchmarkAreaExposesNoHiddenMouseTargets(t *testing.T) {
	for _, height := range []int{8, 9, 10} {
		model := Model{
			snapshot: codex.DemoSnapshot(), width: 40, height: height,
			meterView: viewBenchmark,
		}
		dashboard := model.dashboardLayout()
		if dashboard.meterHeight >= 3 {
			t.Fatalf("test height %d produced meter height %d", height, dashboard.meterHeight)
		}
		for y := dashboard.meterY; y < dashboard.footerY; y++ {
			for x := 0; x < model.width; x++ {
				if button := model.benchmarkButtonAt(x, y); button != footerButtonNone {
					t.Fatalf("height %d exposed hidden button %d at %d,%d", height, button, x, y)
				}
				if column, ok := model.benchmarkHeaderAt(x, y); ok || column != benchmarkSortNone {
					t.Fatalf("height %d exposed hidden heading %d at %d,%d", height, column, x, y)
				}
			}
		}
	}
}

func TestBenchmarkStatusExplainsUnavailableMeasurements(t *testing.T) {
	model := Model{
		benchmarkState: benchmarkFinished,
		benchmarkResults: []codex.BenchmarkResult{{
			Correct: true, UsageIssue: "matching usage event was not observed",
		}},
	}
	output := ansi.Strip(model.renderBenchmarkStatus(60, 5, paletteFor(themeHacker)))
	if !strings.Contains(output, "LAST N/A // matching usage event was not observed") {
		t.Fatalf("benchmark status did not explain unavailable telemetry:\n%s", output)
	}
}

func TestBenchmarkHotkeyRunsSuiteAndCollectsEvents(t *testing.T) {
	result := codex.BenchmarkResult{Model: "model", DisplayName: "Model", Effort: "medium", Correct: true}
	fetcher := benchmarkStubFetcher{
		stubFetcher: stubFetcher{snapshot: codex.DemoSnapshot()},
		results:     []codex.BenchmarkResult{result},
	}
	model := New(fetcher, time.Minute)
	model.snapshot = codex.DemoSnapshot()
	model.loading = false
	model.meterView = viewBenchmark
	model.benchmarkCombinations = 2

	updated, command := model.Update(key('b'))
	model = updated.(Model)
	if model.benchmarkState != benchmarkRunning || command == nil || model.flashedButton != footerButtonBenchmarkSelected {
		t.Fatalf("benchmark did not start: state=%d command=%v", model.benchmarkState, command != nil)
	}

	rawCommandMessage := command()
	batch, ok := rawCommandMessage.(tea.BatchMsg)
	if !ok {
		t.Fatalf("hotkey command returned %T, want tea.BatchMsg", rawCommandMessage)
	}
	var message benchmarkEventMsg
	found := false
	for _, child := range batch {
		if candidate, ok := child().(benchmarkEventMsg); ok {
			message, found = candidate, true
			break
		}
	}
	if !found {
		t.Fatal("hotkey batch did not contain benchmark launch command")
	}
	for model.benchmarkState == benchmarkRunning {
		updated, command = model.Update(message)
		model = updated.(Model)
		if model.benchmarkState == benchmarkRunning {
			message = command().(benchmarkEventMsg)
		}
	}
	if len(model.benchmarkResults) != 1 || !model.benchmarkResults[0].Correct || model.benchmarkCompleted != 1 {
		t.Fatalf("benchmark results not collected: %#v", model.benchmarkResults)
	}
}

func TestBenchmarkResultEventsReplaceIdenticalMetadata(t *testing.T) {
	old := codex.BenchmarkResult{
		TaskID: codex.BenchmarkMergeRanges, TaskName: "MERGE RANGES", Model: "model", Effort: "high", Failure: "old failure",
	}
	replacement := old
	replacement.Correct = true
	replacement.Failure = ""
	model := Model{
		benchmarkState:      benchmarkRunning,
		benchmarkResults:    []codex.BenchmarkResult{old},
		benchmarkRunResults: make([]codex.BenchmarkResult, 0),
	}
	updated, _ := model.Update(benchmarkEventMsg{ok: true, event: codex.BenchmarkEvent{Total: 1, Completed: 1, Result: &replacement}})
	model = updated.(Model)
	if len(model.benchmarkResults) != 1 || !model.benchmarkResults[0].Correct {
		t.Fatalf("identical result was appended instead of replaced: %#v", model.benchmarkResults)
	}
	if len(model.benchmarkRunResults) != 1 || !model.benchmarkRunResults[0].Correct {
		t.Fatalf("current run result was not recorded: %#v", model.benchmarkRunResults)
	}
	key := benchmarkRunKey(replacement)
	if model.benchmarkResultIndexes[key] != 0 || model.benchmarkRunIndexes[key] != 0 {
		t.Fatalf("result indexes were not maintained: accumulated=%#v run=%#v", model.benchmarkResultIndexes, model.benchmarkRunIndexes)
	}
}

func TestBenchmarkResultUpsertMaintainsConstantTimeIndex(t *testing.T) {
	var results []codex.BenchmarkResult
	var indexes map[string]int
	for index := range 100 {
		result := codex.BenchmarkResult{
			TaskID: codex.BenchmarkMergeRanges, TaskName: fmt.Sprintf("TASK %d", index), Model: "model", Effort: "high",
		}
		results, indexes = upsertBenchmarkResult(results, indexes, result)
	}
	replacement := results[3]
	replacement.Correct = true
	results, indexes = upsertBenchmarkResult(results, indexes, replacement)
	if len(results) != 100 || len(indexes) != 100 || !results[3].Correct || indexes[benchmarkRunKey(replacement)] != 3 {
		t.Fatalf("indexed upsert = %d results, %d indexes, replacement=%#v", len(results), len(indexes), results[3])
	}
}

func TestBenchmarkScopeRunRemovesOnlyMatchingResults(t *testing.T) {
	runner := benchmarkCaptureFetcher{stubFetcher: stubFetcher{snapshot: codex.DemoSnapshot()}, tasks: make(chan []codex.BenchmarkTaskID, 1)}
	results := []codex.BenchmarkResult{
		{TaskID: codex.BenchmarkMergeRanges, TaskName: "MERGE RANGES", Model: "model-a", Effort: "high"},
		{TaskID: codex.BenchmarkMergeRanges, TaskName: "MERGE RANGES", Model: "model-b", Effort: "high"},
		{TaskID: codex.BenchmarkMergeRanges, TaskName: "MERGE RANGES", Model: "model-a", Effort: "low"},
		{TaskID: codex.BenchmarkLRUCache, TaskName: "LRU CACHE", Model: "model-a", Effort: "high"},
	}
	model := Model{benchmarkRunner: runner, benchmarkCombinations: 1, benchmarkResults: results}
	model, _ = model.startBenchmark(
		[]codex.BenchmarkTaskID{codex.BenchmarkMergeRanges},
		codex.BenchmarkScope{Models: []string{"model-a"}, Efforts: []string{"high"}},
		false,
	)
	if len(model.benchmarkResults) != 3 {
		t.Fatalf("scope run retained %d results, want 3: %#v", len(model.benchmarkResults), model.benchmarkResults)
	}
	for _, result := range model.benchmarkResults {
		if result.TaskID == codex.BenchmarkMergeRanges && result.Model == "model-a" && result.Effort == "high" {
			t.Fatalf("scope run retained matching result: %#v", result)
		}
	}
}

func TestBenchmarkDigBenchScopeRunRemovesOnlySelectedGames(t *testing.T) {
	runner := benchmarkCaptureFetcher{stubFetcher: stubFetcher{snapshot: codex.DemoSnapshot()}, tasks: make(chan []codex.BenchmarkTaskID, 1)}
	base := codex.BenchmarkResult{TaskID: codex.BenchmarkDigBench, Model: "model", Effort: "high"}
	p1, p2 := base, base
	p1.TaskName, p2.TaskName = "DIGBENCH P-1", "DIGBENCH P-2"
	model := Model{benchmarkRunner: runner, benchmarkCombinations: 1, benchmarkResults: []codex.BenchmarkResult{p1, p2}}
	model, _ = model.startBenchmark(
		[]codex.BenchmarkTaskID{codex.BenchmarkDigBench},
		codex.BenchmarkScope{Models: []string{"model"}, Efforts: []string{"high"}, Games: []string{"P-2"}},
		false,
	)
	if len(model.benchmarkResults) != 1 || model.benchmarkResults[0].TaskName != "DIGBENCH P-1" {
		t.Fatalf("DigBench scope did not preserve the unselected game: %#v", model.benchmarkResults)
	}
}

func TestBenchmarkFinishedStatusUsesCurrentRunResults(t *testing.T) {
	model := Model{
		benchmarkState: benchmarkFinished,
		benchmarkResults: []codex.BenchmarkResult{
			{TaskName: "HISTORICAL", Correct: false, Failure: "historical failure"},
			{TaskName: "CURRENT", Correct: true},
		},
		benchmarkRunResults: []codex.BenchmarkResult{{TaskName: "CURRENT", Correct: true}},
	}
	output := ansi.Strip(model.renderBenchmarkStatus(60, 5, paletteFor(themeHacker)))
	if !strings.Contains(output, "COMPLETE // 1/1 PASS") || strings.Contains(output, "historical failure") {
		t.Fatalf("finished status included accumulated results:\n%s", output)
	}
}

func TestBenchmarkButtonSupportsHoverAndClick(t *testing.T) {
	model := New(benchmarkStubFetcher{stubFetcher: stubFetcher{snapshot: codex.DemoSnapshot()}}, time.Minute)
	model.snapshot = codex.DemoSnapshot()
	model.loading = false
	model.width, model.height = 100, 30
	model.meterView = viewBenchmark
	model.benchmarkCombinations = 2
	x, y := benchmarkControlCoordinates(t, model, footerButtonBenchmarkSelected)
	mouse := tea.MouseMotionMsg{X: x, Y: y}
	updated, command := model.Update(mouse)
	model = updated.(Model)
	if command != nil || model.hoveredButton != footerButtonBenchmarkSelected {
		t.Fatal("benchmark button hover was not recorded")
	}
	mouse.Button = tea.MouseLeft
	updated, command = model.Update(tea.MouseClickMsg(mouse))
	model = updated.(Model)
	if command == nil || model.benchmarkState != benchmarkRunning {
		t.Fatal("benchmark button click did not start suite")
	}
}

func TestBenchmarkStopCancelsAndRetainsStoppedCurrentRow(t *testing.T) {
	cancelled := false
	active := codex.BenchmarkResult{
		TaskID: codex.BenchmarkMergeRanges, TaskName: "MERGE RANGES", Model: "model", DisplayName: "Model", Effort: "high",
		Interactions: []codex.BenchmarkInteraction{{Kind: codex.BenchmarkInteractionPrompt, Content: "prompt"}},
	}
	model := Model{
		snapshot: codex.DemoSnapshot(), width: 100, height: 30, meterView: viewBenchmark,
		benchmarkState: benchmarkRunning, benchmarkTotal: 3, benchmarkCompleted: 1,
		benchmarkCombinations: 1, benchmarkActive: &active, benchmarkCancel: func() { cancelled = true },
	}
	controls := ansi.Strip(model.renderBenchmarkControls(58, 5, paletteFor(themeHacker)))
	if !strings.Contains(controls, "(X) STOP") {
		t.Fatalf("running controls omitted Stop:\n%s", controls)
	}
	for _, line := range strings.Split(controls, "\n") {
		if strings.Contains(line, "(X) STOP") && (!strings.Contains(line, "B:SCOPE") || strings.Index(line, "(X) STOP") > strings.Index(line, "B:SCOPE")) {
			t.Fatalf("Stop is not the first action in the right-aligned run row:\n%s", controls)
		}
	}
	x, y := benchmarkControlCoordinates(t, model, footerButtonBenchmarkStop)
	updated, command := model.Update(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
	model = updated.(Model)
	if command == nil || !cancelled || model.benchmarkState != benchmarkStopping {
		t.Fatalf("Stop did not request cancellation: state=%d cancelled=%v", model.benchmarkState, cancelled)
	}

	stopped := active
	stopped.Stopped = true
	stopped.Interactions = append(stopped.Interactions, codex.BenchmarkInteraction{Kind: codex.BenchmarkInteractionVerifier, Content: "Benchmark stopped before completion."})
	updated, _ = model.Update(benchmarkEventMsg{ok: true, event: codex.BenchmarkEvent{Total: 3, Completed: 1, Result: &stopped, Stopped: true}})
	model = updated.(Model)
	updated, _ = model.Update(benchmarkEventMsg{ok: true, event: codex.BenchmarkEvent{Total: 3, Completed: 1, Stopped: true, Done: true}})
	model = updated.(Model)
	if model.benchmarkState != benchmarkStopped || len(model.benchmarkResults) != 1 || !model.benchmarkResults[0].Stopped {
		t.Fatalf("stopped result was not retained: state=%d results=%#v", model.benchmarkState, model.benchmarkResults)
	}
	output := ansi.Strip(model.renderBenchmarkArea(96, 19, paletteFor(themeHacker)))
	if !strings.Contains(output, "STOPPED // 1/3 COMPLETE") || !strings.Contains(output, "STOPPED") {
		t.Fatalf("stopped state is not visible:\n%s", output)
	}
	model.openBenchmarkDetail(stopped)
	detail := ansi.Strip(model.renderBenchmarkArea(96, 19, paletteFor(themeHacker)))
	if !strings.Contains(detail, "RESULT // STOPPED") || !strings.Contains(model.benchmarkDetailClipboardText(), "RESULT: STOPPED") {
		t.Fatalf("stopped detail/export is not explicit:\n%s", detail)
	}
}

func TestBenchmarkScopeScreenSelectsModelsAndEffortsForRun(t *testing.T) {
	plan := codex.BenchmarkPlan{
		Models: []codex.BenchmarkModelOption{
			{Model: "model-a", DisplayName: "Model A", Efforts: []string{"low", "high"}},
			{Model: "model-b", DisplayName: "Model B", Efforts: []string{"low"}},
		},
		Efforts: []string{"low", "high"},
	}
	scopes := make(chan codex.BenchmarkScope, 1)
	taskRuns := make(chan []codex.BenchmarkTaskID, 1)
	fetcher := benchmarkScopedCaptureFetcher{stubFetcher: stubFetcher{snapshot: codex.DemoSnapshot()}, plan: plan, scopes: scopes, tasks: taskRuns}
	model := New(fetcher, time.Minute)
	model.snapshot = codex.DemoSnapshot()
	model.loading = false
	model.width, model.height = 100, 30
	model.meterView = viewBenchmark
	updated, _ := model.Update(benchmarkPlanMsg{plan: plan, combinations: 3})
	model = updated.(Model)

	updated, command := model.Update(key('s'))
	model = updated.(Model)
	if command == nil || !model.benchmarkScopeOpen || model.benchmarkCombinations != 3 {
		t.Fatal("Scope hotkey did not open the all-selected scope screen")
	}
	if !model.benchmarkScopeKeyboard {
		t.Fatal("keyboard-opened Scope did not enable its cursor highlight")
	}
	screen := ansi.Strip(model.renderBenchmarkArea(96, 19, paletteFor(themeHacker)))
	for _, want := range []string{"BENCHMARK SCOPE", benchmarkScopeCancelLabel, benchmarkScopeDoneLabel, "[x] MODELS // CLEAR ALL", "Model A", "Model B", "[x] REASONING LEVELS // CLEAR ALL", "LOW", "HIGH", "[x] CORE BENCHMARKS // CLEAR ALL", "MERGE RANGES", "LRU CACHE"} {
		if !strings.Contains(screen, want) {
			t.Fatalf("scope screen missing %q:\n%s", want, screen)
		}
	}
	if strings.Contains(screen, "RETURN TO BENCHMARK") {
		t.Fatalf("scope screen retained the old return label:\n%s", screen)
	}
	cancelX, cancelY := renderedTextStart(t, model, benchmarkScopeCancelLabel)
	doneX, doneY := renderedTextStart(t, model, benchmarkScopeDoneLabel)
	dashboard := model.dashboardLayout()
	if cancelY != dashboard.meterY || doneY != dashboard.meterY+dashboard.meterHeight-1 {
		t.Fatalf("Scope actions at cancel=%d done=%d, want top=%d bottom=%d", cancelY, doneY, dashboard.meterY, dashboard.meterY+dashboard.meterHeight-1)
	}
	modelBX, modelBY := benchmarkScopeCoordinates(t, model, 2)
	cursorBeforeClick := model.benchmarkScopeCursor
	updated, _ = model.Update(tea.MouseClickMsg{X: modelBX, Y: modelBY, Button: tea.MouseLeft})
	model = updated.(Model)
	if model.benchmarkScopeKeyboard || model.benchmarkScopeCursor != cursorBeforeClick {
		t.Fatalf("mouse selection retained keyboard highlight or moved its cursor: keyboard=%v cursor=%d, want %d", model.benchmarkScopeKeyboard, model.benchmarkScopeCursor, cursorBeforeClick)
	}
	mergeX, mergeY := benchmarkScopeCoordinates(t, model, 7)
	updated, _ = model.Update(tea.MouseClickMsg{X: mergeX, Y: mergeY, Button: tea.MouseLeft})
	model = updated.(Model)
	if len(model.benchmarkScope.Models) != 1 {
		t.Fatalf("scope edit did not update draft: %#v", model.benchmarkScope)
	}
	updated, command = model.Update(tea.MouseClickMsg{X: cancelX, Y: cancelY, Button: tea.MouseLeft})
	model = updated.(Model)
	if command == nil || model.benchmarkScopeOpen || len(model.benchmarkScope.Models) != 2 || model.benchmarkCombinations != 3 || model.benchmarkScopeTasks != nil {
		t.Fatalf("Scope Cancel did not discard the draft: open=%v scope=%#v tasks=%#v pairs=%d", model.benchmarkScopeOpen, model.benchmarkScope, model.benchmarkScopeTasks, model.benchmarkCombinations)
	}
	updated, _ = model.Update(key('s'))
	model = updated.(Model)
	model.benchmarkScopeCursor = 5
	updated, _ = model.Update(specialKey(tea.KeySpace))
	model = updated.(Model)
	updated, command = model.Update(key('x'))
	model = updated.(Model)
	if command == nil || model.benchmarkScopeOpen || len(model.benchmarkScope.Efforts) != 2 {
		t.Fatal("X did not cancel Scope changes")
	}
	updated, _ = model.Update(key('s'))
	model = updated.(Model)

	clickScopeItem := func(index int) {
		t.Helper()
		x, y := benchmarkScopeCoordinates(t, model, index)
		updated, _ = model.Update(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
		model = updated.(Model)
	}
	clickScopeItem(0) // Clear All models.
	if model.benchmarkCombinations != 0 || len(model.benchmarkScope.Models) != 0 || model.benchmarkPlanNeeded() {
		t.Fatalf("model Clear All did not clear scope: %#v", model.benchmarkScope)
	}
	if model.benchmarkCanRunSelected() {
		t.Fatal("Run Scope remained enabled without a compatible model/effort pair")
	}
	clickScopeItem(0) // Check All models.
	if model.benchmarkCombinations != 3 || len(model.benchmarkScope.Models) != 2 {
		t.Fatalf("model Check All did not restore scope: %#v", model.benchmarkScope)
	}
	clickScopeItem(2) // Model B off: Model A low/high remain.
	if model.benchmarkCombinations != 2 || len(model.benchmarkScope.Models) != 1 || model.benchmarkScope.Models[0] != "model-a" {
		t.Fatalf("model checkbox did not narrow scope: %#v", model.benchmarkScope)
	}
	colors := paletteFor(themeHacker)
	modelARow := model.renderBenchmarkScopeItem(model.benchmarkScopeItems()[1], 1, 90, colors, stringSetUI(model.benchmarkScope.Efforts))
	if !strings.Contains(modelARow, lipgloss.NewStyle().Foreground(colors.primary).Render("HIGH")) {
		t.Fatalf("selected reasoning level was not active in model row: %q", modelARow)
	}
	clickScopeItem(5) // High off: Model A/low remains.
	if model.benchmarkCombinations != 1 || slices.Contains(model.benchmarkScope.Efforts, "high") {
		t.Fatalf("effort checkbox did not narrow scope: %#v", model.benchmarkScope)
	}
	modelARow = model.renderBenchmarkScopeItem(model.benchmarkScopeItems()[1], 1, 90, colors, stringSetUI(model.benchmarkScope.Efforts))
	if !strings.Contains(modelARow, colors.dimmed().Render("HIGH")) || strings.Contains(modelARow, lipgloss.NewStyle().Foreground(colors.primary).Render("HIGH")) {
		t.Fatalf("out-of-scope reasoning level was not dimmed in model row: %q", modelARow)
	}
	model.benchmarkScopeCursor = 3
	updated, _ = model.Update(specialKey(tea.KeySpace)) // Check All reasoning levels.
	model = updated.(Model)
	if !model.benchmarkScopeKeyboard {
		t.Fatal("keyboard toggle did not restore Scope cursor highlighting")
	}
	if model.benchmarkCombinations != 2 || len(model.benchmarkScope.Efforts) != 2 {
		t.Fatalf("reasoning Check All did not restore efforts: %#v", model.benchmarkScope)
	}
	clickScopeItem(5) // Keep the final launched scope to low only.
	findScopeItem := func(kind benchmarkScopeItemKind, value string) int {
		t.Helper()
		for index, item := range model.benchmarkScopeItems() {
			if item.kind == kind && item.value == value {
				return index
			}
		}
		t.Fatalf("scope item kind=%d value=%q not found", kind, value)
		return -1
	}
	clickScopeItem(findScopeItem(benchmarkScopeAllTasks, "")) // Clear all core benchmarks.
	if model.benchmarkCanRunSelected() {
		t.Fatal("Run Scope remained enabled without a selected core benchmark")
	}
	clickScopeItem(findScopeItem(benchmarkScopeTask, string(codex.BenchmarkMergeRanges)))
	clickScopeItem(findScopeItem(benchmarkScopeTask, string(codex.BenchmarkLRUCache)))
	if got := model.benchmarkScopeTurnCount(); got != 2 {
		t.Fatalf("selected core scope turns = %d, want 2", got)
	}

	doneX, doneY = renderedTextStart(t, model, benchmarkScopeDoneLabel)
	updated, command = model.Update(tea.MouseClickMsg{X: doneX, Y: doneY, Button: tea.MouseLeft})
	model = updated.(Model)
	if model.benchmarkScopeOpen {
		t.Fatal("Done did not close Scope")
	}
	updated, command = model.Update(key('b'))
	model = updated.(Model)
	if command == nil || model.benchmarkState != benchmarkRunning {
		t.Fatal("scoped benchmark did not start")
	}
	rawCommand := command()
	batch, ok := rawCommand.(tea.BatchMsg)
	if !ok {
		t.Fatalf("scoped run command returned %T, want tea.BatchMsg", rawCommand)
	}
	for _, child := range batch {
		if _, ok := child().(benchmarkEventMsg); ok {
			break
		}
	}
	got := <-scopes
	if len(got.Models) != 1 || got.Models[0] != "model-a" || len(got.Efforts) != 1 || got.Efforts[0] != "low" {
		t.Fatalf("runner received scope %#v", got)
	}
	if gotTasks := <-taskRuns; !slices.Equal(gotTasks, []codex.BenchmarkTaskID{codex.BenchmarkMergeRanges, codex.BenchmarkLRUCache}) {
		t.Fatalf("runner received core tasks %#v", gotTasks)
	}
}

func TestBenchmarkScopeMouseMotionSwitchesInputModality(t *testing.T) {
	plan := codex.BenchmarkPlan{
		Models:  []codex.BenchmarkModelOption{{Model: "model-a", DisplayName: "Model A", Efforts: []string{"high"}}},
		Efforts: []string{"high"},
	}
	model := Model{
		snapshot: codex.DemoSnapshot(), width: 100, height: 30, meterView: viewBenchmark,
		benchmarkPlan: plan, benchmarkScope: plan.AllScope(), benchmarkCombinations: 1,
		benchmarkScopeOpen: true, benchmarkScopeKeyboard: true,
	}
	model.benchmarkScopeCursor = 0
	x, y := benchmarkScopeCoordinates(t, model, 1)

	updated, _ := model.Update(tea.MouseMotionMsg{X: x, Y: y})
	model = updated.(Model)
	if model.benchmarkScopeKeyboard || model.benchmarkScopeCursor != 0 {
		t.Fatalf("mouse motion did not hide the saved keyboard cursor: keyboard=%v cursor=%d", model.benchmarkScopeKeyboard, model.benchmarkScopeCursor)
	}

	colors := paletteFor(themeHacker)
	mouseLine := model.renderBenchmarkScopeItem(model.benchmarkScopeItems()[1], 1, 60, colors, stringSetUI(model.benchmarkScope.Efforts))
	updated, _ = model.Update(specialKey(tea.KeyDown))
	model = updated.(Model)
	if !model.benchmarkScopeKeyboard || model.benchmarkScopeCursor != 1 {
		t.Fatalf("keyboard navigation did not restore and move its cursor: keyboard=%v cursor=%d", model.benchmarkScopeKeyboard, model.benchmarkScopeCursor)
	}
	keyboardLine := model.renderBenchmarkScopeItem(model.benchmarkScopeItems()[1], 1, 60, colors, stringSetUI(model.benchmarkScope.Efforts))
	if mouseLine == keyboardLine {
		t.Fatal("Scope cursor rendering did not change with input modality")
	}
}

func TestBenchmarkScopeKeyboardModeRequiresSuccessfulKeyboardOpen(t *testing.T) {
	plan := codex.BenchmarkPlan{
		Models:  []codex.BenchmarkModelOption{{Model: "model-a", DisplayName: "Model A", Efforts: []string{"high"}}},
		Efforts: []string{"high"},
	}
	model := Model{
		snapshot: codex.DemoSnapshot(), width: 100, height: 30, meterView: viewBenchmark,
		benchmarkState: benchmarkRunning, benchmarkPlan: plan, benchmarkScope: plan.AllScope(), benchmarkCombinations: 1,
	}

	updated, _ := model.Update(key('s'))
	model = updated.(Model)
	if model.benchmarkScopeOpen || model.benchmarkScopeKeyboard {
		t.Fatalf("blocked keyboard open leaked Scope modality: open=%v keyboard=%v", model.benchmarkScopeOpen, model.benchmarkScopeKeyboard)
	}

	model.benchmarkState = benchmarkFinished
	x, y := benchmarkControlCoordinates(t, model, footerButtonBenchmarkScope)
	updated, _ = model.Update(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
	model = updated.(Model)
	if !model.benchmarkScopeOpen || model.benchmarkScopeKeyboard {
		t.Fatalf("mouse-opened Scope inherited keyboard modality: open=%v keyboard=%v", model.benchmarkScopeOpen, model.benchmarkScopeKeyboard)
	}
}

func TestBenchmarkScopeAreaHonorsAllocatedSize(t *testing.T) {
	plan := codex.BenchmarkPlan{
		Models:  []codex.BenchmarkModelOption{{Model: "model", DisplayName: "Model", Efforts: []string{"low", "high"}}},
		Efforts: []string{"low", "high"},
	}
	for _, size := range []struct{ width, height int }{{20, 3}, {40, 8}, {76, 12}, {120, 24}} {
		model := Model{benchmarkPlan: plan, benchmarkScope: plan.AllScope(), benchmarkScopeOpen: true}
		output := ansi.Strip(model.renderBenchmarkArea(size.width, size.height, paletteFor(themeHacker)))
		if got := lipgloss.Width(output); got != size.width {
			t.Errorf("scope width at %dx%d = %d", size.width, size.height, got)
		}
		if got := lipgloss.Height(output); got != size.height {
			t.Errorf("scope height at %dx%d = %d", size.width, size.height, got)
		}
	}
}

func TestDigBenchSuiteSupportsScopedAndAllCombinations(t *testing.T) {
	client := codex.Client{DigBenchToken: "secret", DigBenchGames: []string{"P-1", "P-2"}}
	model := Model{
		benchmarkRunner: client, benchmarkScopedRunner: client, benchmarkCombinations: 2,
		benchmarkPlan: codex.BenchmarkPlan{
			Models:  []codex.BenchmarkModelOption{{Model: "model", Efforts: []string{"low", "high"}}},
			Efforts: []string{"low", "high"}, Games: []string{"P-1", "P-2"},
		},
		benchmarkScope: codex.BenchmarkScope{Models: []string{"model"}, Efforts: []string{"low", "high"}, Games: []string{"P-1", "P-2"}},
	}
	model.benchmarkSelectedSuite = 2
	if !model.benchmarkSelectedSuiteExternal() || !model.benchmarkCanRunSelected() {
		t.Fatalf("DigBench suite should support two scoped pairs: %#v", model.benchmarkSuites())
	}
	if model.benchmarkScopeTurnCount() != 4 || model.benchmarkAllTurnCount() != 4 {
		t.Fatalf("DigBench turn counts scope/all = %d/%d", model.benchmarkScopeTurnCount(), model.benchmarkAllTurnCount())
	}
	if tasks := model.benchmarkAllTasks(); len(tasks) != 1 || tasks[0] != codex.BenchmarkDigBench {
		t.Fatalf("DigBench Run All tasks = %#v", tasks)
	}
}

func TestDigBenchScopeLabelsPublishedAndEnhancedEfforts(t *testing.T) {
	client := codex.Client{DigBenchToken: "secret", DigBenchGames: []string{"P-1"}}
	plan := codex.BenchmarkPlan{
		Models: []codex.BenchmarkModelOption{
			{Model: "gpt-5.6-sol", DisplayName: "GPT-5.6 Sol", Efforts: []string{"high", "xhigh"}},
			{Model: "gpt-5.6-terra", DisplayName: "GPT-5.6 Terra", Efforts: []string{"high", "xhigh"}},
		},
		Efforts: []string{"high", "xhigh"}, Games: []string{"P-1"},
	}
	model := Model{benchmarkRunner: client, benchmarkPlan: plan, benchmarkScope: plan.AllScope(), benchmarkSelectedSuite: 2}
	modelLabels := map[string]string{}
	labels := map[string]string{}
	for _, item := range model.benchmarkScopeItems() {
		switch item.kind {
		case benchmarkScopeModel:
			modelLabels[item.value] = item.label
		case benchmarkScopeEffort:
			labels[item.value] = item.label
		}
	}
	if !strings.Contains(modelLabels["gpt-5.6-sol"], "PUBLISHED CONDITION WITH HIGH") {
		t.Fatalf("Sol model label = %q", modelLabels["gpt-5.6-sol"])
	}
	if strings.Contains(modelLabels["gpt-5.6-terra"], "PUBLISHED") {
		t.Fatalf("Terra model label = %q", modelLabels["gpt-5.6-terra"])
	}
	if !strings.Contains(labels["high"], "PUBLISHED CONDITION WITH GPT-5.6 SOL") {
		t.Fatalf("high effort label = %q", labels["high"])
	}
	if !strings.Contains(labels["xhigh"], "ENHANCED") || !strings.Contains(labels["xhigh"], "NOT PAPER CONDITION") {
		t.Fatalf("xhigh effort label = %q", labels["xhigh"])
	}
}

func TestBenchmarkSuitesSplitBuiltInCatalogAndConditionallyAddDigBench(t *testing.T) {
	plain := Model{benchmarkRunner: codex.Client{}}
	suites := plain.benchmarkSuites()
	if len(suites) != 2 || suites[0].id != codex.BenchmarkSuiteCore || suites[1].id != codex.BenchmarkSuiteExtended {
		t.Fatalf("built-in suites = %#v", suites)
	}
	if got := benchmarkTaskIDsForSuite(codex.BenchmarkSuiteCore); !slices.Equal(got, []codex.BenchmarkTaskID{
		codex.BenchmarkMergeRanges, codex.BenchmarkLRUCache, codex.BenchmarkExpressionParser, codex.BenchmarkShortestPath,
	}) {
		t.Fatalf("Core catalog = %#v", got)
	}
	if got := benchmarkTaskIDsForSuite(codex.BenchmarkSuiteExtended); !slices.Equal(got, []codex.BenchmarkTaskID{
		codex.BenchmarkDependencyScheduler, codex.BenchmarkVersionResolver, codex.BenchmarkEventProcessor,
	}) {
		t.Fatalf("Extended catalog = %#v", got)
	}
	selector := plain.benchmarkControlLines(80)[0]
	if !selector[0].enabled || !selector[len(selector)-1].enabled {
		t.Fatalf("built-in suite selector arrows were not enabled: %#v", selector)
	}

	enabled := Model{benchmarkRunner: codex.Client{DigBenchToken: "secret", DigBenchGames: []string{"P-1"}}}
	suites = enabled.benchmarkSuites()
	if len(suites) != 3 || suites[2].id != codex.BenchmarkSuiteDigBench || !suites[2].external {
		t.Fatalf("credentialed suites = %#v", suites)
	}
}

func TestBuiltInSuitesRetainIndependentBenchmarkScopes(t *testing.T) {
	model := Model{benchmarkSelectedSuite: 1}
	findItem := func(kind benchmarkScopeItemKind, value string) int {
		t.Helper()
		for index, item := range model.benchmarkScopeItems() {
			if item.kind == kind && item.value == value {
				return index
			}
		}
		t.Fatalf("scope item kind=%d value=%q not found", kind, value)
		return -1
	}

	items := model.benchmarkScopeItems()
	if items[findItem(benchmarkScopeAllTasks, "")].label != "[x] EXTENDED BENCHMARKS // CLEAR ALL" {
		t.Fatalf("Extended scope heading = %q", items[findItem(benchmarkScopeAllTasks, "")].label)
	}
	model.benchmarkScopeCursor = findItem(benchmarkScopeAllTasks, "")
	model.toggleBenchmarkScopeCursor()
	model.benchmarkScopeCursor = findItem(benchmarkScopeTask, string(codex.BenchmarkDependencyScheduler))
	model.toggleBenchmarkScopeCursor()

	model.selectBenchmarkSuite(-1)
	model.benchmarkScopeCursor = findItem(benchmarkScopeAllTasks, "")
	model.toggleBenchmarkScopeCursor()
	model.benchmarkScopeCursor = findItem(benchmarkScopeTask, string(codex.BenchmarkMergeRanges))
	model.toggleBenchmarkScopeCursor()
	if got := model.benchmarkSelectedTaskIDs(); !slices.Equal(got, []codex.BenchmarkTaskID{codex.BenchmarkMergeRanges}) {
		t.Fatalf("Core scope = %#v", got)
	}

	model.selectBenchmarkSuite(1)
	if got := model.benchmarkSelectedTaskIDs(); !slices.Equal(got, []codex.BenchmarkTaskID{codex.BenchmarkDependencyScheduler}) {
		t.Fatalf("Extended scope was not retained: %#v", got)
	}
}

func TestDigBenchScopeFiltersDiscoveredGamesAndConfirmsRemoteSessions(t *testing.T) {
	plan := codex.BenchmarkPlan{
		Models:  []codex.BenchmarkModelOption{{Model: "model", DisplayName: "Model", Efforts: []string{"high"}}},
		Efforts: []string{"high"}, Games: []string{"P-1", "P-2", "P-3"},
	}
	client := codex.Client{DigBenchToken: "secret", DigBenchGames: plan.Games}
	model := Model{
		benchmarkRunner: client, benchmarkScopedRunner: client, benchmarkPlan: plan, benchmarkScope: plan.AllScope(),
		benchmarkCombinations: 1, benchmarkSelectedSuite: 2, meterView: viewBenchmark,
	}
	items := model.benchmarkScopeItems()
	var p2 int
	for index, item := range items {
		if item.kind == benchmarkScopeGame && item.value == "P-2" {
			p2 = index
		}
	}
	if p2 == 0 {
		t.Fatalf("discovered games missing from Scope: %#v", items)
	}
	model.benchmarkScopeCursor = p2
	model.toggleBenchmarkScopeCursor()
	if len(model.benchmarkScope.Games) != 2 || slices.Contains(model.benchmarkScope.Games, "P-2") {
		t.Fatalf("game checkbox did not narrow scope: %#v", model.benchmarkScope.Games)
	}
	updated, command := model.Update(key('b'))
	model = updated.(Model)
	if !model.benchmarkSelectedArmed || model.benchmarkState == benchmarkRunning || command == nil {
		t.Fatal("DigBench did not require confirmation before creating remote sessions")
	}
	updated, command = model.Update(key('b'))
	model = updated.(Model)
	if model.benchmarkSelectedArmed || model.benchmarkState != benchmarkRunning || model.benchmarkTotal != 2 || command == nil {
		t.Fatalf("confirmed DigBench run did not start selected games: state=%d total=%d", model.benchmarkState, model.benchmarkTotal)
	}
}

func TestDigBenchDetailShowsProgressAndTranscript(t *testing.T) {
	result := codex.BenchmarkResult{
		TaskID: codex.BenchmarkDigBench, TaskName: "DIGBENCH P-1", Provider: "digbench",
		Model: "gpt-5.6-sol", DisplayName: "GPT-5.6 Sol", Effort: "high", Correct: true,
		CurrentLevel: 14, LevelsBeaten: 14, MaxLevel: 14, Steps: 553, GameStatus: "completed",
		Interactions: []codex.BenchmarkInteraction{
			{Kind: codex.BenchmarkInteractionPolicy, Content: "Play only the assigned DigBench session."},
			{Kind: codex.BenchmarkInteractionPrompt, Content: `session_id="[REDACTED]"; infer the rules`},
			{Kind: codex.BenchmarkInteractionTools, Content: `[{"name":"step"}]`},
			{Kind: codex.BenchmarkInteractionTool, Content: `STEP // SESSION_ID [REDACTED] // STEP_INDEX 553 // ACTION "move_right"`},
			{Kind: codex.BenchmarkInteractionToolResponse, Content: "ACCEPTED\n{\"session_id\":\"[REDACTED]\"}"},
			{Kind: codex.BenchmarkInteractionMove, Content: "move_right"},
			{Kind: codex.BenchmarkInteractionState, Content: `{"observation":"WIN"}`},
		},
	}
	model := Model{benchmarkDetail: &result}
	output := ansi.Strip(strings.Join(model.benchmarkDetailLines(100, paletteFor(themeHacker)), "\n"))
	for _, want := range []string{"RESULT // WIN", "LEVEL 14/14", "BEATEN 14", "STEPS 553", "WORKFLOW //", "POLICY //", "PROMPT //", "TOOLS //", "TOOL REQUEST //", "TOOL RESPONSE //", "[REDACTED]", "MOVE //", "move_right", `"observation":"WIN"`} {
		if !strings.Contains(output, want) {
			t.Fatalf("DigBench detail missing %q:\n%s", want, output)
		}
	}
	if copied := model.benchmarkDetailClipboardText(); !strings.Contains(copied, "RESULT: WIN") || !strings.Contains(copied, "DIGBENCH: LEVEL 14/14") || !strings.Contains(copied, "WORKFLOW: POLICY -> PROMPT") || !strings.Contains(copied, "[PROMPT +0.0s]") || !strings.Contains(copied, "[TOOLS +0.0s]") {
		t.Fatalf("DigBench clipboard text missing progress:\n%s", copied)
	}
}

func TestBenchmarkTableClipsOlderRows(t *testing.T) {
	model := Model{benchmarkState: benchmarkFinished}
	for index := 0; index < 20; index++ {
		model.benchmarkResults = append(model.benchmarkResults, codex.BenchmarkResult{
			Model: "model", DisplayName: "Model", Effort: "low", Correct: index%2 == 0,
		})
	}
	output := ansi.Strip(model.renderBenchmarkTable(70, 8, paletteFor(themeBlueSteel)))
	if !strings.Contains(output, "ROWS 19-20/20") || lipgloss.Height(output) != 8 {
		t.Fatalf("clipped table is invalid:\n%s", output)
	}
	model.benchmarkScroll = 4
	output = ansi.Strip(model.renderBenchmarkTable(70, 8, paletteFor(themeBlueSteel)))
	if !strings.Contains(output, "ROWS 15-16/20") {
		t.Fatalf("scrolled table did not expose older rows:\n%s", output)
	}
}

func TestBenchmarkPageKeysAndMouseWheelScrollResults(t *testing.T) {
	model := Model{width: 90, height: 28, meterView: viewBenchmark, benchmarkState: benchmarkFinished}
	for index := 0; index < 30; index++ {
		model.benchmarkResults = append(model.benchmarkResults, codex.BenchmarkResult{DisplayName: "Model", Effort: "low"})
	}
	updated, command := model.Update(specialKey(tea.KeyPgUp))
	model = updated.(Model)
	if command != nil || model.benchmarkScroll == 0 {
		t.Fatalf("Page Up did not scroll: offset=%d command=%v", model.benchmarkScroll, command != nil)
	}
	updated, _ = model.Update(specialKey(tea.KeyPgDown))
	model = updated.(Model)
	if model.benchmarkScroll != 0 {
		t.Fatalf("Page Down offset = %d, want 0", model.benchmarkScroll)
	}
	g := model.dashboardLayout()
	top := layoutBenchmarkArea(g.contentWidth, g.meterHeight).topHeight
	updated, _ = model.Update(tea.MouseWheelMsg{X: 5, Y: g.meterY + 1, Button: tea.MouseWheelUp})
	model = updated.(Model)
	if model.benchmarkScroll != 0 {
		t.Fatal("wheel over controls scrolled the results table")
	}
	updated, _ = model.Update(tea.MouseWheelMsg{X: 5, Y: g.meterY + top + 1, Button: tea.MouseWheelUp})
	model = updated.(Model)
	if model.benchmarkScroll != 3 {
		t.Fatalf("mouse-wheel offset = %d, want 3", model.benchmarkScroll)
	}
	model.benchmarkResults = model.benchmarkResults[:model.benchmarkResultCapacity()]
	updated, _ = model.Update(tea.MouseWheelMsg{X: 5, Y: g.meterY + top + 1, Button: tea.MouseWheelUp})
	if updated.(Model).benchmarkScroll != 0 {
		t.Fatal("wheel moved a results table that no longer overflows")
	}
}

func TestBenchmarkResultsWheelAtSingleVisibleRow(t *testing.T) {
	start, end, banner := benchmarkVisibleResultRange(3, 1, 1)
	if start != 1 || end != 2 || banner {
		t.Fatalf("one-row result scroll = %d:%d banner=%v", start, end, banner)
	}
}

func TestBenchmarkHeadingButtonsSortAndReverse(t *testing.T) {
	model := Model{
		width: 100, height: 30, meterView: viewBenchmark, benchmarkState: benchmarkFinished,
		benchmarkResults: []codex.BenchmarkResult{
			{DisplayName: "Zulu", Effort: "low", Duration: 2 * time.Second, Usage: codex.BenchmarkUsage{TotalTokens: 200}},
			{DisplayName: "Alpha", Effort: "high", Correct: true, Duration: time.Second, Usage: codex.BenchmarkUsage{TotalTokens: 100}},
		},
	}
	dashboard := model.dashboardLayout()
	geometry := layoutBenchmarkArea(dashboard.contentWidth, dashboard.meterHeight)
	headerX, headerY := renderedTextCoordinates(t, model, "[MODEL]")
	mouse := tea.MouseMotionMsg{
		X: headerX,
		Y: headerY,
	}
	updated, command := model.Update(mouse)
	model = updated.(Model)
	if command != nil || !model.benchmarkSortHovered || model.benchmarkHoveredSort != benchmarkSortModel {
		t.Fatal("model heading did not highlight on hover")
	}
	mouse.Button = tea.MouseLeft
	click := tea.MouseClickMsg(mouse)
	updated, command = model.Update(click)
	model = updated.(Model)
	if command != nil || model.benchmarkSort != benchmarkSortModel || model.benchmarkSortDescending {
		t.Fatalf("first heading click did not select ascending model sort: %#v", model)
	}
	ordered := sortedBenchmarkResults(model.benchmarkResults, model.benchmarkSort, model.benchmarkSortDescending)
	if ordered[0].DisplayName != "Alpha" {
		t.Fatalf("ascending model order = %q first, want Alpha", ordered[0].DisplayName)
	}
	updated, _ = model.Update(click)
	model = updated.(Model)
	ordered = sortedBenchmarkResults(model.benchmarkResults, model.benchmarkSort, model.benchmarkSortDescending)
	if !model.benchmarkSortDescending || ordered[0].DisplayName != "Zulu" {
		t.Fatalf("second heading click did not reverse model sort: descending=%v first=%q", model.benchmarkSortDescending, ordered[0].DisplayName)
	}
	view := ansi.Strip(model.renderBenchmarkTable(dashboard.contentWidth, geometry.tableHeight, paletteFor(themeHacker)))
	if !strings.Contains(view, "[MODEL▼]") || !strings.Contains(view, "[EFFORT]") {
		t.Fatalf("heading buttons or sort direction missing:\n%s", view)
	}
}

func TestBenchmarkRenderedClickSurfacesMatchHitTestingAcrossSizes(t *testing.T) {
	for _, size := range []struct{ width, height int }{
		{40, 16}, {40, 24}, {45, 24}, {60, 24}, {80, 24}, {100, 30}, {160, 45},
	} {
		t.Run(fmt.Sprintf("%dx%d", size.width, size.height), func(t *testing.T) {
			model := Model{
				snapshot: codex.DemoSnapshot(), width: size.width, height: size.height,
				meterView: viewBenchmark, benchmarkCombinations: 3,
			}
			dashboard := model.dashboardLayout()
			geometry := layoutBenchmarkArea(dashboard.contentWidth, dashboard.meterHeight)
			for _, segments := range model.benchmarkVisibleControlLines(max(geometry.controlsWidth-4, 1), geometry.controlsHeight) {
				for _, segment := range segments {
					if segment.button == footerButtonNone || !segment.enabled {
						continue
					}
					x, y := renderedTextStart(t, model, segment.text)
					for offset := 0; offset < lipgloss.Width(segment.text); offset++ {
						if got := model.benchmarkButtonAt(x+offset, y); got != segment.button {
							t.Errorf("rendered %q cell %d hit button %d, want %d", segment.text, offset, got, segment.button)
						}
					}
				}
			}
			if geometry.tableHeight >= 3 {
				for _, segment := range model.benchmarkFilterLine(max(dashboard.contentWidth-4, 1)) {
					if segment.button == footerButtonNone || !segment.enabled {
						continue
					}
					x, y := renderedTextStart(t, model, segment.text)
					for offset := 0; offset < lipgloss.Width(segment.text); offset++ {
						if got := model.benchmarkButtonAt(x+offset, y); got != segment.button {
							t.Errorf("rendered matrix filter %q cell %d hit button %d, want %d", segment.text, offset, got, segment.button)
						}
					}
				}
			}

			if geometry.tableHeight < 3 {
				if got, ok := model.benchmarkHeaderAt(4, dashboard.meterY+geometry.topHeight+2); ok || got != benchmarkSortNone {
					t.Errorf("hidden compact table exposed a heading click surface: (%d,%v)", got, ok)
				}
				return
			}
			// The title yields space to the clear action on narrow terminals.
			titleWidth := max(dashboard.contentWidth-lipgloss.Width(benchmarkClearAllLabel)-6, 0)
			tableTitleX, tableTitleY := renderedTextStart(t, model, strings.TrimSpace(ansi.Truncate(i18n.Text("RESULT MATRIX"), titleWidth, "")))
			_ = tableTitleX
			headerY := tableTitleY + 2
			if geometry.tableHeight == 3 {
				if got, ok := model.benchmarkHeaderAt(4, headerY); ok || got != benchmarkSortNone {
					t.Errorf("non-rendered compact heading exposed a click surface: (%d,%v)", got, ok)
				}
				return
			}
			columns := benchmarkTableColumns(max(dashboard.contentWidth-4, 1), model.benchmarkResults)
			for _, column := range columns {
				for offset := 0; offset < column.width; offset++ {
					x := 4 + column.x + offset
					if got, ok := model.benchmarkHeaderAt(x, headerY); !ok || got != column.sort {
						t.Errorf("rendered heading %q cell %d at %d,%d hit (%d,%v)", column.title, offset, x, headerY, got, ok)
					}
				}
			}
		})
	}
}

func TestBenchmarkSortUsesReasoningOrderAndMetrics(t *testing.T) {
	results := []codex.BenchmarkResult{
		{DisplayName: "B", Effort: "xhigh", TaskName: "SHORTEST PATH", Duration: 3 * time.Second, Usage: codex.BenchmarkUsage{TotalTokens: 300}, UsageKnown: true, CostKnown: true, CostUSD: 0.3},
		{DisplayName: "A", Effort: "low", TaskName: "LRU CACHE", Correct: true, Duration: time.Second, Usage: codex.BenchmarkUsage{TotalTokens: 100}, UsageKnown: true, CostKnown: true, CostUSD: 0.1},
		{DisplayName: "C", Effort: "medium", TaskName: "MERGE RANGES", Duration: 2 * time.Second, Usage: codex.BenchmarkUsage{TotalTokens: 200}},
	}
	checks := []struct {
		column benchmarkSortColumn
		want   string
	}{
		{benchmarkSortEffort, "A"},
		{benchmarkSortTask, "A"},
		{benchmarkSortResult, "B"},
		{benchmarkSortTime, "A"},
		{benchmarkSortTokens, "A"},
		{benchmarkSortCost, "A"},
	}
	for _, check := range checks {
		ordered := sortedBenchmarkResults(results, check.column, false)
		if ordered[0].DisplayName != check.want {
			t.Errorf("column %d sorted %q first, want %q", check.column, ordered[0].DisplayName, check.want)
		}
	}
	ordered := sortedBenchmarkResults(results, benchmarkSortCost, true)
	if !ordered[0].CostKnown || ordered[len(ordered)-1].CostKnown {
		t.Fatal("descending cost sort did not leave N/A values last")
	}
	ordered = sortedBenchmarkResults(results, benchmarkSortTokens, true)
	if !ordered[0].UsageKnown || ordered[len(ordered)-1].UsageKnown {
		t.Fatal("descending token sort did not leave N/A values last")
	}
}

func TestBenchmarkRankingPrioritizesCorrectnessThenMeasuredEfficiency(t *testing.T) {
	results := []codex.BenchmarkResult{
		{Model: "sol", DisplayName: "Sol", Effort: "medium", TaskName: "A", Correct: true, Duration: 4 * time.Second, Usage: codex.BenchmarkUsage{TotalTokens: 400}, UsageKnown: true, CostUSD: 0.04, CostKnown: true},
		{Model: "sol", DisplayName: "Sol", Effort: "medium", TaskName: "B", Correct: true, Duration: 6 * time.Second, Usage: codex.BenchmarkUsage{TotalTokens: 600}, UsageKnown: true, CostUSD: 0.06, CostKnown: true},
		{Model: "terra", DisplayName: "Terra", Effort: "low", TaskName: "A", Correct: true, Duration: 3 * time.Second, Usage: codex.BenchmarkUsage{TotalTokens: 350}, UsageKnown: true, CostUSD: 0.03, CostKnown: true},
		{Model: "terra", DisplayName: "Terra", Effort: "low", TaskName: "B", Correct: true, Duration: 5 * time.Second, Usage: codex.BenchmarkUsage{TotalTokens: 550}, UsageKnown: true, CostUSD: 0.05, CostKnown: true},
		{Model: "future", DisplayName: "Future", Effort: "high", TaskName: "A", Correct: true, Duration: 2 * time.Second, Usage: codex.BenchmarkUsage{TotalTokens: 200}, UsageKnown: true},
		{Model: "future", DisplayName: "Future", Effort: "high", TaskName: "B", Correct: true, Duration: 2 * time.Second, Usage: codex.BenchmarkUsage{TotalTokens: 200}, UsageKnown: true},
		{Model: "luna", DisplayName: "Luna", Effort: "low", TaskName: "A", Correct: true, Duration: time.Second, Usage: codex.BenchmarkUsage{TotalTokens: 100}, UsageKnown: true, CostUSD: 0.01, CostKnown: true},
		{Model: "luna", DisplayName: "Luna", Effort: "low", TaskName: "B", Duration: time.Second, Usage: codex.BenchmarkUsage{TotalTokens: 100}, UsageKnown: true, CostUSD: 0.01, CostKnown: true},
	}
	rankings := benchmarkRankings(results)
	for key, want := range map[string]int{
		"terra\x00low":   1,
		"future\x00high": 2,
		"sol\x00medium":  3,
		"luna\x00low":    4,
	} {
		if got := rankings[key]; got != want {
			t.Errorf("rank %q = %d, want %d; all=%v", key, got, want, rankings)
		}
	}
	values := benchmarkResultValues(results[0], rankings)
	if values[0] != "#3" {
		t.Fatalf("rank display = %q, want #3", values[0])
	}
	ordered := sortedBenchmarkResults(results, benchmarkSortRank, false, rankings)
	if ordered[0].DisplayName != "Terra" || ordered[len(ordered)-1].DisplayName != "Luna" {
		t.Fatalf("rank sort order starts/ends %q/%q", ordered[0].DisplayName, ordered[len(ordered)-1].DisplayName)
	}
	overridden := map[string]int{
		"terra\x00low":   4,
		"luna\x00low":    1,
		"future\x00high": 2,
		"sol\x00medium":  3,
	}
	ordered = sortedBenchmarkResults(results, benchmarkSortRank, false, overridden)
	if ordered[0].DisplayName != "Luna" || ordered[len(ordered)-1].DisplayName != "Terra" {
		t.Fatalf("supplied rank sort order starts/ends %q/%q; supplied rankings were not reused", ordered[0].DisplayName, ordered[len(ordered)-1].DisplayName)
	}
	tied := benchmarkRankings([]codex.BenchmarkResult{
		{Model: "a", Effort: "low", Correct: true, Duration: time.Second, Usage: codex.BenchmarkUsage{TotalTokens: 1}, UsageKnown: true, CostKnown: true},
		{Model: "b", Effort: "low", Correct: true, Duration: time.Second, Usage: codex.BenchmarkUsage{TotalTokens: 999_999}, UsageKnown: true, CostKnown: true},
	})
	if tied["a\x00low"] != 1 || tied["b\x00low"] != 1 {
		t.Fatalf("cost/time tie ranks = %v, want both #1 despite different token totals", tied)
	}
}

func TestBenchmarkRankRanksDigBenchObservedRunsSeparately(t *testing.T) {
	external := []codex.BenchmarkResult{
		{Provider: "digbench", Model: "slow", DisplayName: "Slow", Effort: "high", TaskName: "DIGBENCH P-1", Correct: true, Duration: time.Minute, CostKnown: true, CostUSD: 1},
		{Provider: "digbench", Model: "fast", DisplayName: "Fast", Effort: "high", TaskName: "DIGBENCH P-2", Correct: true, Duration: time.Second, CostKnown: true, CostUSD: 0.01},
	}
	rankings := benchmarkRankings(external)
	if rank, ranked := benchmarkResultRank(external[0], rankings); !ranked || rank != 2 {
		t.Fatalf("slow DigBench rank = %d, %v; want #2", rank, ranked)
	}
	if rank, ranked := benchmarkResultRank(external[1], rankings); !ranked || rank != 1 {
		t.Fatalf("fast DigBench rank = %d, %v; want #1", rank, ranked)
	}
	if got := benchmarkResultValues(external[1], rankings)[0]; got != "#1" {
		t.Fatalf("DigBench rank column = %q, want #1", got)
	}
	ordered := sortedBenchmarkResults(external, benchmarkSortRank, false, rankings)
	if ordered[0].DisplayName != "Fast" || ordered[1].DisplayName != "Slow" {
		t.Fatalf("DigBench rank sort order = %#v", ordered)
	}

	deterministic := codex.BenchmarkResult{Model: "slow", DisplayName: "Slow", Effort: "high", Correct: true, Duration: time.Hour, CostKnown: true, CostUSD: 10}
	mixed := append(append([]codex.BenchmarkResult{}, external...), deterministic)
	rankings = benchmarkRankings(mixed)
	if rank, ranked := benchmarkResultRank(deterministic, rankings); !ranked || rank != 1 {
		t.Fatalf("single deterministic combination rank = %d, %v; want independent #1", rank, ranked)
	}
	if rank, _ := benchmarkResultRank(external[0], rankings); rank != 2 {
		t.Fatalf("DigBench rank changed after mixing providers: %v", rankings)
	}

	unsupported := codex.BenchmarkResult{Provider: "other", Model: "fast", Effort: "high", Correct: true}
	if _, ranked := benchmarkResultRank(unsupported, benchmarkRankings(append(mixed, unsupported))); ranked {
		t.Fatalf("unsupported external provider received a rank")
	}
}

func TestBenchmarkRankWeightingSwitchesBetweenCostAndSpeed(t *testing.T) {
	results := []codex.BenchmarkResult{
		{Model: "cheap", Effort: "low", Correct: true, Duration: 30 * time.Second, CostKnown: true, CostUSD: 0.01},
		{Model: "middle", Effort: "low", Correct: true, Duration: 20 * time.Second, CostKnown: true, CostUSD: 0.02},
		{Model: "fast", Effort: "low", Correct: true, Duration: 10 * time.Second, CostKnown: true, CostUSD: 0.03},
	}
	cost := benchmarkRankings(results, benchmarkRankCost)
	balanced := benchmarkRankings(results, benchmarkRankBalanced)
	speed := benchmarkRankings(results, benchmarkRankSpeed)
	if cost["cheap\x00low"] != 1 || cost["fast\x00low"] != 3 {
		t.Fatalf("cost-weighted ranks = %v", cost)
	}
	if balanced["cheap\x00low"] != 1 || balanced["middle\x00low"] != 1 || balanced["fast\x00low"] != 1 {
		t.Fatalf("balanced symmetric ranks = %v; want a three-way tie", balanced)
	}
	if speed["fast\x00low"] != 1 || speed["cheap\x00low"] != 3 {
		t.Fatalf("speed-weighted ranks = %v", speed)
	}
}

func TestBenchmarkEfficiencyRanksAreIsolatedByCorrectnessTier(t *testing.T) {
	peers := []codex.BenchmarkResult{
		{Model: "cheap", Effort: "low", Correct: true, Duration: 30 * time.Second, CostKnown: true, CostUSD: 0.01},
		{Model: "fast", Effort: "low", Correct: true, Duration: 10 * time.Second, CostKnown: true, CostUSD: 0.03},
	}
	baseline := benchmarkRankings(peers, benchmarkRankBalanced)
	withFailures := append(slices.Clone(peers),
		codex.BenchmarkResult{Model: "failed-cost", Effort: "low", Duration: 40 * time.Second, CostKnown: true, CostUSD: 0.02},
		codex.BenchmarkResult{Model: "failed-time", Effort: "low", Duration: 20 * time.Second, CostKnown: true, CostUSD: 0.04},
	)
	got := benchmarkRankings(withFailures, benchmarkRankBalanced)
	for _, key := range []string{"cheap\x00low", "fast\x00low"} {
		if got[key] != baseline[key] {
			t.Errorf("lower-correctness combinations changed peer rank %q from %d to %d", key, baseline[key], got[key])
		}
	}
}

func TestBenchmarkResultValuesDistinguishUnknownFromObservedZero(t *testing.T) {
	unknown := benchmarkResultValues(codex.BenchmarkResult{}, nil)
	if unknown[6] != "N/A" || unknown[7] != "N/A" {
		t.Fatalf("unknown measurements = tokens %q, cost %q; want N/A", unknown[6], unknown[7])
	}
	observedZero := benchmarkResultValues(codex.BenchmarkResult{UsageKnown: true, CostKnown: true}, nil)
	if observedZero[6] != "0" || observedZero[7] != "~$0.0000" {
		t.Fatalf("observed zero measurements = tokens %q, cost %q", observedZero[6], observedZero[7])
	}
}

func TestBenchmarkResultValuesShowLiveDigBenchGameAndLevel(t *testing.T) {
	result := codex.BenchmarkResult{
		Provider: "digbench", TaskName: "DIGBENCH P-1", CurrentLevel: 4,
	}
	if got := benchmarkResultValues(result, nil, true)[4]; got != "IN PROGRESS (LVL 4)" {
		t.Fatalf("live DigBench result = %q", got)
	}
	if got := benchmarkResultValues(result, nil)[4]; got != "LOSS" {
		t.Fatalf("completed DigBench result changed to %q", got)
	}
}

func TestBenchmarkColumnsRespondToHeadingsValuesAndAvailableWidth(t *testing.T) {
	results := []codex.BenchmarkResult{{
		Model: "gpt-5.6-luna", DisplayName: "GPT-5.6 Luna", Effort: "ultra", TaskName: "SHORTEST PATH",
		Correct: true, Duration: 12*time.Minute + 34*time.Second,
		Usage: codex.BenchmarkUsage{TotalTokens: 12_345_678}, UsageKnown: true, CostKnown: true, CostUSD: 12345.6789,
	}}
	columns := benchmarkTableColumns(96, results)
	if len(columns) != 8 {
		t.Fatalf("column count = %d, want 8", len(columns))
	}
	used := len(columns) - 1
	for _, column := range columns {
		used += column.width
		minimumHeadingWidth := lipgloss.Width(column.title) + 3
		if column.width < minimumHeadingWidth {
			t.Errorf("%s width = %d, want at least %d for brackets and sort arrow", column.title, column.width, minimumHeadingWidth)
		}
	}
	if used != 96 {
		t.Fatalf("responsive columns use %d cells, want 96", used)
	}
	if columns[1].width > 24 {
		t.Fatalf("model column consumed %d cells despite short model values", columns[1].width)
	}
	values := benchmarkResultValues(results[0], benchmarkRankings(results))
	for index, value := range values {
		if lipgloss.Width(value) > columns[index].width {
			t.Errorf("column %s width %d truncates value %q despite ample space", columns[index].title, columns[index].width, value)
		}
	}

	model := Model{benchmarkResults: results, benchmarkSort: benchmarkSortResult}
	header := ansi.Strip(model.renderBenchmarkHeader(columns, paletteFor(themeHacker)))
	if !strings.Contains(header, "[RESULT▲]") || !strings.Contains(header, "[RANK]") || !strings.Contains(header, "[MODEL]") {
		t.Fatalf("full headings were truncated despite ample space: %q", header)
	}

	narrow := benchmarkTableColumns(42, results)
	used = len(narrow) - 1
	for _, column := range narrow {
		used += column.width
	}
	if used != 42 {
		t.Fatalf("narrow columns use %d cells, want 42", used)
	}
}

func TestBenchmarkSuiteSelectorRunAllGuardAndExactTurnCount(t *testing.T) {
	client := codex.Client{DigBenchToken: "secret", DigBenchGames: []string{"P-1", "P-2"}}
	model := New(client, time.Minute)
	model.snapshot = codex.DemoSnapshot()
	model.loading = false
	model.width, model.height = 100, 30
	model.meterView = viewBenchmark
	model.benchmarkPlan = codex.BenchmarkPlan{
		Models:  []codex.BenchmarkModelOption{{Model: "model", Efforts: []string{"low", "high"}}},
		Efforts: []string{"low", "high"}, Games: []string{"P-1", "P-2"},
	}
	model.benchmarkScope = model.benchmarkPlan.AllScope()
	model.benchmarkCombinations = 2

	updated, _ := model.Update(specialKey(tea.KeyRight))
	model = updated.(Model)
	if model.benchmarkSelectedSuite != 1 {
		t.Fatalf("right arrow selected suite %d, want 1", model.benchmarkSelectedSuite)
	}
	controls := ansi.Strip(model.renderBenchmarkControls(60, 8, paletteFor(themeHacker)))
	if !strings.Contains(controls, "CODEXOMETER EXTENDED") || !strings.Contains(controls, "6") {
		t.Fatalf("extended selector or exact all-turn count missing:\n%s", controls)
	}
	updated, _ = model.Update(specialKey(tea.KeyRight))
	model = updated.(Model)
	if model.benchmarkSelectedSuite != 2 {
		t.Fatalf("second right arrow selected suite %d, want 2", model.benchmarkSelectedSuite)
	}
	controls = ansi.Strip(model.renderBenchmarkControls(60, 8, paletteFor(themeHacker)))
	if !strings.Contains(controls, "DIGBENCH") || !strings.Contains(controls, "4") {
		t.Fatalf("selector or exact all-turn count missing:\n%s", controls)
	}

	updated, command := model.Update(key('a'))
	model = updated.(Model)
	if !model.benchmarkAllArmed || model.benchmarkState == benchmarkRunning || command == nil {
		t.Fatal("first Run All press did not arm confirmation without running")
	}
	controls = ansi.Strip(model.renderBenchmarkControls(60, 8, paletteFor(themeHacker)))
	if !strings.Contains(controls, "CONFIRM") || !strings.Contains(controls, "4") {
		t.Fatalf("confirmation label missing exact turn count:\n%s", controls)
	}
	updated, command = model.Update(key('a'))
	model = updated.(Model)
	if model.benchmarkAllArmed || model.benchmarkState != benchmarkRunning || command == nil {
		t.Fatal("second Run All press did not launch all tasks")
	}
}

func TestBenchmarkSelectorAnchorsButtonsToLongestSuiteName(t *testing.T) {
	client := codex.Client{DigBenchToken: "secret", DigBenchGames: []string{"P-1"}}
	model := Model{benchmarkRunner: client}
	buttonX := func(segments []benchmarkControlSegment, target footerButtonID) int {
		x := 0
		for _, segment := range segments {
			if segment.button == target {
				return x
			}
			x += lipgloss.Width(segment.text) + 1
		}
		return -1
	}
	first := model.benchmarkControlLines(60)[0]
	previousX, nextX := buttonX(first, footerButtonBenchmarkPrevious), buttonX(first, footerButtonBenchmarkNext)
	for range model.benchmarkSuites() {
		model.selectBenchmarkSuite(1)
		selector := model.benchmarkControlLines(60)[0]
		if got := buttonX(selector, footerButtonBenchmarkPrevious); got != previousX {
			t.Fatalf("previous button moved from %d to %d", previousX, got)
		}
		if got := buttonX(selector, footerButtonBenchmarkNext); got != nextX {
			t.Fatalf("next button moved from %d to %d", nextX, got)
		}
	}

	clickable := Model{snapshot: codex.DemoSnapshot(), width: 100, height: 30, meterView: viewBenchmark, benchmarkRunner: client}
	nextX, nextY := benchmarkControlCoordinates(t, clickable, footerButtonBenchmarkNext)
	for range clickable.benchmarkSuites() {
		clickable.selectBenchmarkSuite(1)
		if got := clickable.footerButtonAt(nextX, nextY); got != footerButtonBenchmarkNext {
			t.Fatalf("anchored next-button coordinate hit %d after selecting suite %d", got, clickable.benchmarkSelectedSuite)
		}
	}
}

func TestBenchmarkRunAllLaunchesCoreCatalog(t *testing.T) {
	captured := make(chan []codex.BenchmarkTaskID, 1)
	fetcher := benchmarkCaptureFetcher{stubFetcher: stubFetcher{snapshot: codex.DemoSnapshot()}, tasks: captured}
	model := New(fetcher, time.Minute)
	model.snapshot = codex.DemoSnapshot()
	model.loading = false
	model.meterView = viewBenchmark
	model.benchmarkCombinations = 1
	model.benchmarkResults = []codex.BenchmarkResult{{TaskName: "OLD RESULT", Model: "old", Effort: "low"}}

	model, _ = model.activateFooterButton(footerButtonBenchmarkAll)
	model, command := model.activateFooterButton(footerButtonBenchmarkAll)
	if command == nil || model.benchmarkState != benchmarkRunning {
		t.Fatal("confirmed Run All did not launch")
	}
	if len(model.benchmarkResults) != 0 {
		t.Fatalf("Run All retained old results: %#v", model.benchmarkResults)
	}
	_ = command()
	got := <-captured
	want := benchmarkTaskIDsForSuite(codex.BenchmarkSuiteCore)
	if len(got) != len(want) {
		t.Fatalf("launched tasks = %v, want %v", got, want)
	}
	for index := range want {
		if got[index] != want[index] {
			t.Fatalf("launched tasks = %v, want %v", got, want)
		}
	}
}

func TestBenchmarkRunAllIgnoresCoreScope(t *testing.T) {
	plan := codex.BenchmarkPlan{
		Models: []codex.BenchmarkModelOption{
			{Model: "model-a", Efforts: []string{"low", "high"}},
			{Model: "model-b", Efforts: []string{"high"}},
		},
		Efforts: []string{"low", "high"},
	}
	scopes := make(chan codex.BenchmarkScope, 1)
	tasks := make(chan []codex.BenchmarkTaskID, 1)
	runner := benchmarkScopedCaptureFetcher{plan: plan, scopes: scopes, tasks: tasks}
	model := Model{
		benchmarkRunner: runner, benchmarkScopedRunner: runner, meterView: viewBenchmark,
		benchmarkPlan: plan, benchmarkScope: codex.BenchmarkScope{
			Models: []string{"model-a"}, Efforts: []string{"low"},
		},
		benchmarkCombinations: 1, benchmarkScopeTasks: map[codex.BenchmarkSuiteID][]codex.BenchmarkTaskID{
			codex.BenchmarkSuiteCore: {codex.BenchmarkLRUCache},
		},
	}

	model, _ = model.activateFooterButton(footerButtonBenchmarkAll)
	model, command := model.activateFooterButton(footerButtonBenchmarkAll)
	coreTasks := benchmarkTaskIDsForSuite(codex.BenchmarkSuiteCore)
	if command == nil || model.benchmarkTotal != plan.CombinationCount(plan.AllScope())*len(coreTasks) {
		t.Fatalf("Run All total = %d", model.benchmarkTotal)
	}
	_ = command()
	if got := <-scopes; !slices.Equal(got.Models, plan.AllScope().Models) || !slices.Equal(got.Efforts, plan.AllScope().Efforts) {
		t.Fatalf("Run All scope = %#v, want %#v", got, plan.AllScope())
	}
	if got := <-tasks; !slices.Equal(got, coreTasks) {
		t.Fatalf("Run All tasks = %#v, want %#v", got, coreTasks)
	}
}

func TestDigBenchRunAllUsesEveryGameAndPair(t *testing.T) {
	plan := codex.BenchmarkPlan{
		Models:  []codex.BenchmarkModelOption{{Model: "model", Efforts: []string{"low", "high"}}},
		Efforts: []string{"low", "high"}, Games: []string{"P-1", "P-2", "P-3"},
	}
	scopes := make(chan codex.BenchmarkScope, 1)
	tasks := make(chan []codex.BenchmarkTaskID, 1)
	base := benchmarkScopedCaptureFetcher{plan: plan, scopes: scopes, tasks: tasks}
	runner := benchmarkDigBenchCaptureFetcher{benchmarkScopedCaptureFetcher: base}
	model := Model{
		benchmarkRunner: runner, benchmarkScopedRunner: runner, meterView: viewBenchmark,
		benchmarkPlan: plan, benchmarkScope: codex.BenchmarkScope{
			Models: []string{"model"}, Efforts: []string{"low"}, Games: []string{"P-2"},
		},
		benchmarkCombinations: 1, benchmarkSelectedSuite: 2,
	}

	model, _ = model.activateFooterButton(footerButtonBenchmarkAll)
	model, command := model.activateFooterButton(footerButtonBenchmarkAll)
	if command == nil || model.benchmarkTotal != 6 {
		t.Fatalf("DigBench Run All total = %d, want 6", model.benchmarkTotal)
	}
	_ = command()
	if got := <-scopes; !slices.Equal(got.Models, plan.AllScope().Models) || !slices.Equal(got.Efforts, plan.AllScope().Efforts) || !slices.Equal(got.Games, plan.Games) {
		t.Fatalf("DigBench Run All scope = %#v, want %#v", got, plan.AllScope())
	}
	if got := <-tasks; !slices.Equal(got, []codex.BenchmarkTaskID{codex.BenchmarkDigBench}) {
		t.Fatalf("DigBench Run All tasks = %#v", got)
	}
}

func TestBenchmarkRunKeySeparatesDigBenchGames(t *testing.T) {
	base := codex.BenchmarkResult{TaskID: codex.BenchmarkDigBench, Model: "model", Effort: "high"}
	p1, p2 := base, base
	p1.TaskName, p2.TaskName = "DIGBENCH P-1", "DIGBENCH P-2"
	if benchmarkRunKey(p1) == benchmarkRunKey(p2) {
		t.Fatal("DigBench games share a result-table run key")
	}
}

func TestBenchmarkRunAllAvailabilityRequiresTasksAndCombinations(t *testing.T) {
	for _, test := range []struct {
		name         string
		running      bool
		combinations int
		tasks        int
		want         bool
	}{
		{name: "available", combinations: 2, tasks: 4, want: true},
		{name: "no tasks", combinations: 2},
		{name: "no combinations", tasks: 4},
		{name: "already running", running: true, combinations: 2, tasks: 4},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := benchmarkRunAllAvailable(test.running, test.combinations, test.tasks); got != test.want {
				t.Fatalf("benchmarkRunAllAvailable(%v, %d, %d) = %v, want %v", test.running, test.combinations, test.tasks, got, test.want)
			}
		})
	}
}

func TestBenchmarkPassFailFilterButtonsAndHotkey(t *testing.T) {
	model := Model{
		width: 100, height: 30, meterView: viewBenchmark, benchmarkState: benchmarkFinished,
		benchmarkResults: []codex.BenchmarkResult{
			{DisplayName: "Passing", TaskName: "LRU CACHE", Correct: true},
			{DisplayName: "Failing", TaskName: "SHORTEST PATH", Correct: false},
		},
	}
	x, y := benchmarkControlCoordinates(t, model, footerButtonBenchmarkFilterFail)
	updated, command := model.Update(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
	model = updated.(Model)
	if command == nil || model.benchmarkFilter != benchmarkFilterFail {
		t.Fatal("FAIL filter button did not activate")
	}
	visible := filterBenchmarkResults(model.benchmarkResults, model.benchmarkFilter)
	if len(visible) != 1 || visible[0].DisplayName != "Failing" {
		t.Fatalf("FAIL filter results = %#v", visible)
	}
	updated, _ = model.Update(key('f'))
	model = updated.(Model)
	if model.benchmarkFilter != benchmarkFilterAll {
		t.Fatalf("filter hotkey cycled to %d, want ALL", model.benchmarkFilter)
	}
}

func TestBenchmarkRankWeightButtonsAndHotkeyRecomputeImmediately(t *testing.T) {
	model := Model{
		width: 100, height: 30, snapshot: codex.DemoSnapshot(), meterView: viewBenchmark,
		benchmarkRankMode: benchmarkRankBalanced,
		benchmarkResults: []codex.BenchmarkResult{
			{Model: "cheap", DisplayName: "Cheap", Effort: "low", Correct: true, Duration: 30 * time.Second, CostKnown: true, CostUSD: 0.01},
			{Model: "fast", DisplayName: "Fast", Effort: "low", Correct: true, Duration: 10 * time.Second, CostKnown: true, CostUSD: 0.03},
		},
	}
	x, y := benchmarkControlCoordinates(t, model, footerButtonBenchmarkRankCost)
	updated, command := model.Update(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
	model = updated.(Model)
	if command == nil || model.benchmarkRankMode != benchmarkRankCost || model.flashedButton != footerButtonBenchmarkRankCost {
		t.Fatalf("Cost rank button did not activate and flash: mode=%d flash=%d", model.benchmarkRankMode, model.flashedButton)
	}
	if ranks := benchmarkRankings(model.benchmarkResults, model.benchmarkRankMode); ranks["cheap\x00low"] != 1 {
		t.Fatalf("Cost selection did not immediately rank Cheap first: %v", ranks)
	}

	updated, command = model.Update(key('w'))
	model = updated.(Model)
	if command == nil || model.benchmarkRankMode != benchmarkRankBalanced || model.flashedButton != footerButtonBenchmarkRankBalanced {
		t.Fatalf("weight hotkey did not cycle from Cost to Balanced: mode=%d flash=%d", model.benchmarkRankMode, model.flashedButton)
	}
	updated, command = model.Update(key('w'))
	model = updated.(Model)
	if command == nil || model.benchmarkRankMode != benchmarkRankSpeed || model.flashedButton != footerButtonBenchmarkRankSpeed {
		t.Fatalf("weight hotkey did not cycle from Balanced to Speed: mode=%d flash=%d", model.benchmarkRankMode, model.flashedButton)
	}
	if ranks := benchmarkRankings(model.benchmarkResults, model.benchmarkRankMode); ranks["fast\x00low"] != 1 {
		t.Fatalf("Speed selection did not immediately rank Fast first: %v", ranks)
	}

	x, y = benchmarkControlCoordinates(t, model, footerButtonBenchmarkRankBalanced)
	updated, _ = model.Update(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
	model = updated.(Model)
	if model.benchmarkRankMode != benchmarkRankBalanced {
		t.Fatalf("Balanced rank button selected mode %d", model.benchmarkRankMode)
	}
}

func benchmarkControlCoordinates(t *testing.T, model Model, target footerButtonID) (int, int) {
	t.Helper()
	dashboard := model.dashboardLayout()
	geometry := layoutBenchmarkArea(dashboard.contentWidth, dashboard.meterHeight)
	for _, segments := range model.benchmarkControlLines(max(geometry.controlsWidth-4, 1)) {
		for _, segment := range segments {
			if segment.button == target {
				return renderedTextCoordinates(t, model, segment.text)
			}
		}
	}
	for _, segment := range model.benchmarkFilterLine(max(dashboard.contentWidth-4, 1)) {
		if segment.button == target {
			return renderedTextCoordinates(t, model, segment.text)
		}
	}
	t.Fatalf("benchmark control %d not found", target)
	return 0, 0
}

func benchmarkRunCoordinates(t *testing.T, model Model, key string) (int, int) {
	t.Helper()
	for y := 0; y < model.height; y++ {
		for x := 0; x < model.width; x++ {
			if row, ok := model.benchmarkRunAt(x, y); ok && benchmarkRunKey(row.result) == key {
				return x, y
			}
		}
	}
	t.Fatalf("benchmark run %q was not clickable", key)
	return 0, 0
}

func benchmarkScopeCoordinates(t *testing.T, model Model, index int) (int, int) {
	t.Helper()
	for y := 0; y < model.height; y++ {
		for x := 0; x < model.width; x++ {
			if got, ok := model.benchmarkScopeItemAt(x, y); ok && got == index {
				return x, y
			}
		}
	}
	t.Fatalf("benchmark scope item %d has no click coordinates", index)
	return 0, 0
}

func renderedTextCoordinates(t *testing.T, model Model, text string) (int, int) {
	t.Helper()
	x, y := renderedTextStart(t, model, text)
	return x + max(lipgloss.Width(text)/2, 0), y
}

func renderedTextStart(t *testing.T, model Model, text string) (int, int) {
	t.Helper()
	for y, line := range strings.Split(ansi.Strip(model.render()), "\n") {
		if byteX := strings.Index(line, text); byteX >= 0 {
			return lipgloss.Width(line[:byteX]), y
		}
	}
	t.Fatalf("rendered text %q not found", text)
	return 0, 0
}
