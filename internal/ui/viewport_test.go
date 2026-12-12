package ui

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/merefield/codexometer/internal/codex"
)

func TestDigBenchScopeWheelAndResize(t *testing.T) {
	plan := codex.BenchmarkPlan{Efforts: []string{"high"}}
	for n := range 7 {
		name := fmt.Sprintf("Model %d", n+1)
		plan.Models = append(plan.Models, codex.BenchmarkModelOption{Model: name, DisplayName: name, Efforts: plan.Efforts})
	}
	for n := range 16 {
		plan.Games = append(plan.Games, fmt.Sprintf("P-%d", n+1))
	}
	runner := benchmarkDigBenchCaptureFetcher{benchmarkScopedCaptureFetcher: benchmarkScopedCaptureFetcher{plan: plan}}
	m := Model{benchmarkRunner: runner, benchmarkScopedRunner: runner, benchmarkPlan: plan,
		benchmarkScope: plan.AllScope(), benchmarkCombinations: 7, benchmarkSelectedSuite: 2,
		meterView: viewBenchmark, snapshot: codex.DemoSnapshot(), width: 140, height: 22}
	m.openBenchmarkScope()
	g := m.dashboardLayout()
	scope := func() string {
		g := m.dashboardLayout()
		return ansi.Strip(m.renderBenchmarkScope(g.contentWidth, g.meterHeight, paletteFor(m.theme)))
	}
	if strings.Contains(scope(), "[x] P-8") {
		t.Fatal("fixture must start with P-8 below the fold")
	}
	wheel := tea.MouseWheelMsg{X: 1, Y: g.meterY + 1, Button: tea.MouseWheelDown}
	next, _ := m.Update(wheel)
	m = next.(Model)
	if m.benchmarkScopeScroll != 0 {
		t.Fatal("outside wheel scrolled Scope")
	}
	wheel.X = 8
	sawP8 := false
	for range 12 {
		next, _ := m.Update(wheel)
		m = next.(Model)
		sawP8 = sawP8 || strings.Contains(scope(), "[x] P-8")
	}
	if !sawP8 || !strings.Contains(scope(), "[x] P-16") {
		t.Fatal("wheel could not reach all games")
	}
	next, _ = m.Update(tea.WindowSizeMsg{Width: 140, Height: 34})
	m = next.(Model)
	g = m.dashboardLayout()
	items := m.benchmarkScopeItems()
	first := max(len(items)-m.benchmarkScopePageSize(), 0)
	if !strings.Contains(strings.Split(scope(), "\n")[1], items[first].label) {
		t.Fatal("fixture did not resize to the intended first visible row")
	}
	next, _ = m.Update(tea.MouseClickMsg{X: wheel.X, Y: g.meterY + 1, Button: tea.MouseLeft})
	m = next.(Model)
	if m.benchmarkScopeItems()[first].selected {
		t.Fatal("click after resize did not toggle the visible checkbox")
	}
	m.benchmarkScope = plan.AllScope()
	m.benchmarkScope.Games = []string{"P-1", "P-8"}
	m.benchmarkCombinations = plan.CombinationCount(m.benchmarkScope)
	next, _ = m.Update(key('d'))
	m = next.(Model)
	if !slices.Equal(m.benchmarkScope.Games, []string{"P-1", "P-8"}) {
		t.Fatal("Done did not keep the selected games")
	}
	controls := ansi.Strip(m.renderBenchmarkControls(100, 5, paletteFor(m.theme)))
	if !strings.Contains(controls, "RUN SCOPE // 14 REMOTE") || !strings.Contains(controls, "RUN ALL // 112") {
		t.Fatalf("wrong remote run counts:\n%s", controls)
	}
}

func TestMonitorPartialWheelScrollsOnlyThePointedSession(t *testing.T) {
	for _, mode := range []string{"split", "wide"} {
		t.Run(mode, func(t *testing.T) {
			m := contextTestModel()
			m.height, m.monitorContextView, m.monitorSelectedID = 48, mode, "root-two"
			for i := range m.monitorSessionData {
				row := &m.monitorSessionData[i]
				row.preview.TurnID = "current-turn"
				row.preview.Text = strings.Repeat(row.id+" line\n\n", 16) + row.id + " last-line"
			}
			first, second := m.monitorSessionData[0], m.monitorSessionData[1]
			goal := first.id + " last-line"
			if strings.Contains(ansi.Strip(m.render()), goal) {
				t.Fatal("fixture must start with the last line offscreen")
			}
			rect, ok := m.monitorResultRect(first.id)
			if !ok {
				t.Fatal("missing first detail pane")
			}
			point := tea.MouseWheelMsg{X: rect.x, Y: rect.y, Button: tea.MouseWheelDown}
			old := m
			for range 50 {
				next, _ := m.Update(point)
				m = next.(Model)
			}
			if offset, _ := old.partialContextScroll(first); offset != 0 {
				t.Fatal("scroll mutated the previous model")
			}
			if offset, _ := m.partialContextScroll(second); offset != 0 || m.monitorSelectedID != second.id || m.monitorScroll != 0 || m.monitorContextDetail != "" {
				t.Fatal("scroll changed another pane, the list, or the selection")
			}
			if rendered := ansi.Strip(m.render()); !strings.Contains(rendered, goal) || strings.Contains(rendered, second.id+" last-line") {
				t.Fatalf("wheel did not reach just the intended reply's final line:\n%s", rendered)
			}
			point.Button = tea.MouseWheelUp
			next, _ := m.Update(point)
			n := next.(Model)
			prev, _ := m.partialContextScroll(first)
			current, _ := n.partialContextScroll(first)
			if current >= prev {
				t.Fatal("first wheel up did not move away from the bottom")
			}
			newTurn := first
			newTurn.preview.TurnID = "next-turn"
			if offset, used := m.partialContextScroll(newTurn); offset != 0 || used {
				t.Fatal("a new turn inherited the previous reply's scroll position")
			}
		})
	}
}

func TestMonitorWorkingPaneWheelReachesLongCommand(t *testing.T) {
	m := contextTestModel()
	s := &m.monitorSessionData[0]
	s.preview.Kind = codex.SessionContextActivity
	s.preview.Activity = codex.SessionActivity{CommandStatus: "running",
		Prose: "Checking the build", Command: strings.Repeat("echo step\n", 24) + "echo final-command-line"}
	m.setRowContext(s.id, contextWide)
	r, ok := m.monitorResultRect(s.id)
	if !ok {
		t.Fatal("working detail pane is missing")
	}
	for range 30 {
		next, _ := m.Update(tea.MouseWheelMsg{X: r.x, Y: r.y, Button: tea.MouseWheelDown})
		m = next.(Model)
	}
	if !strings.Contains(ansi.Strip(m.render()), "echo final-command-line") {
		t.Fatal("last command line is still clipped")
	}
}
