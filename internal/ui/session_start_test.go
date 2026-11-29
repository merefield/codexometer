package ui

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/merefield/codexometer/internal/codex"
	"github.com/merefield/codexometer/internal/confirmation"
	"github.com/merefield/codexometer/internal/i18n"
)

type newSessionProbe struct {
	resumeFinderProbe
	prompts      []string
	startErr     error
	trustedSends int
}

func (p *newSessionProbe) StartSession(_ context.Context, _, _, prompt string) (string, error) {
	p.prompts = append(p.prompts, prompt)
	if p.startErr != nil {
		return "", p.startErr
	}
	return "created", nil
}

func (p *newSessionProbe) TrustAndStartSession(_ context.Context, _, _, prompt string, _ codex.SessionTrustRequired) (string, error) {
	p.trustedSends++
	p.prompts = append(p.prompts, prompt)
	return "created", nil
}

func TestNewSessionClickAndCancelResumePreservesDraft(t *testing.T) {
	m := contextTestModel()
	probe := &newSessionProbe{}
	m.fetcher = probe
	m.finder.setScope("account")
	g := m.dashboardLayout()
	area := m.monitorArea(g.contentWidth, g.meterHeight)
	if area.newRect.x <= area.closeAllRect.x || area.newRect.x+area.newRect.width != g.contentWidth {
		t.Fatal("New session should fit next to Close all", area.newRect)
	}
	click := func(x, y int) tea.MouseClickMsg {
		return tea.MouseClickMsg{Button: tea.MouseLeft, X: x + 2, Y: y + g.meterY}
	}
	next, _ := m.Update(click(area.newRect.x, 1))
	m = next.(Model)
	if !m.newSession.open() || len(probe.prompts) != 0 {
		t.Fatal("expected a local draft without creating a thread")
	}
	m.newSession.prompt.SetValue("Unsent draft")
	saved := layoutNewSession(g.contentWidth, g.meterHeight, false, false).buttons[1].rect
	next, _ = m.Update(click(saved.x, saved.y))
	m = next.(Model)
	if !m.finder.include {
		t.Fatal("saved sessions button did not open the picker")
	}
	next, _ = m.Update(specialKey(tea.KeyEscape))
	m = next.(Model)
	if m.finder.include || m.newSession.prompt.Value() != "Unsent draft" || len(probe.prompts) != 0 {
		t.Fatal("closing the picker should restore the unsent draft")
	}
	next, _ = m.Update(specialKey(tea.KeyEscape))
	if next.(Model).newSession.open() || len(probe.prompts) != 0 {
		t.Fatal("closing the draft should discard it without creating a thread")
	}
}

func TestNewSessionDirectoryUsesComposerBackground(t *testing.T) {
	const width, height = 80, 16
	m := contextTestModel()
	m.fetcher = &newSessionProbe{}
	m.finder.setScope("account")
	m.openNewSession()
	m.newSession.directory.SetValue("/tmp/project")
	for _, focused := range []bool{false, true} {
		m.focusNewSessionFolder(focused)
		g := layoutNewSession(width, height, focused, false)
		for theme := themeHacker; theme < themeCount; theme++ {
			colors := paletteFor(theme)
			lines := backgroundTestLines(m.renderNewSession(width, height, colors))
			folder := lines[g.folder]
			want := monitorComposerBackground(colors)
			for _, x := range []int{2, 5, width - 3} {
				assertBackground(t, folder[x].Style.Bg, want)
			}
			assertBackground(t, folder[1].Style.Bg, colors.background)
			assertBackground(t, lines[g.folder-1][2].Style.Bg, colors.background)
			assertBackground(t, lines[g.prompt][5].Style.Bg, want)
		}
	}
}

func TestNewSessionDirectoryClickFocusesAndEdits(t *testing.T) {
	for _, clickLabel := range []bool{false, true} {
		m := contextTestModel()
		m.width, m.height = 96, 28
		m.fetcher = &newSessionProbe{}
		m.finder.setScope("account")
		m.openNewSession()
		const path, prompt = "/tmp/project", "unsent text"
		m.newSession.directory.SetValue(path)
		m.newSession.prompt.SetValue(prompt)
		d := m.dashboardLayout()
		g := layoutNewSession(d.contentWidth, d.meterHeight, false, false)
		x, y := d.contentWidth-3, d.meterY+g.folder
		if clickLabel {
			x, y = 2, y-1
		}
		next, _ := m.Update(tea.MouseClickMsg{Button: tea.MouseLeft, X: x + 2, Y: y})
		m = next.(Model)
		if !m.newSession.directory.Focused() || m.newSession.prompt.Focused() {
			t.Fatal("clicking the directory did not transfer focus from the composer")
		}
		next, _ = m.Update(tea.PasteMsg{Content: "-test"})
		m = next.(Model)
		if m.newSession.directory.Value() != path+"-test" || m.newSession.prompt.Value() != prompt {
			t.Fatal("click did not direct editing to the directory", m.newSession.directory.Value(), m.newSession.prompt.Value())
		}
	}
}

func TestNewSessionFirstSendUsesStrictReview(t *testing.T) {
	m := contextTestModel()
	probe := &newSessionProbe{}
	m.fetcher = probe
	m.confirmations.Mode = confirmation.Require
	m.finder.setScope("account")
	m.openNewSession()
	m.newSession.prompt.SetValue("/resume")
	next, _ := m.Update(specialKey(tea.KeyEnter))
	m = next.(Model)
	if !m.finder.include || len(probe.prompts) != 0 {
		t.Fatal("/resume should just open the picker")
	}
	m.finder.clearHistory()
	m.newSession.prompt.SetValue("First message")
	next, cmd := m.Update(specialKey(tea.KeyEnter))
	m = next.(Model)
	if m.actionReview == nil || cmd != nil {
		t.Fatal("strict mode must review the exact first message before sending")
	}
	next, cmd = m.Update(key('c'))
	m = next.(Model)
	if !m.newSession.sending || cmd == nil {
		t.Fatal("confirmation did not send")
	}
	result := cmd().(newSessionResult)
	if result.id != "created" || len(probe.prompts) != 1 || probe.prompts[0] != "First message" {
		t.Fatal(result, probe.prompts)
	}
}

func TestNewSessionLateObservationKeepsAcknowledgedID(t *testing.T) {
	m := contextTestModel()
	m.fetcher = &newSessionProbe{}
	m.finder.setScope("account")
	m.openNewSession()
	m.newSession.prompt.SetValue("hello")
	generation := m.newSession.generation
	m, _, _ = m.updateNewSession(newSessionResult{generation: generation, id: "created"})
	m, _, _ = m.updateNewSession(newSessionDeadline(generation))
	if m.newSession.pendingID != "created" || !strings.Contains(m.newSession.notice, "still waiting") || m.startDraftSession() != nil {
		t.Fatal("waiting for telemetry must not discard the acknowledged ID or allow a resend")
	}
	next, _, _ := m.applyMonitorFetch(monitorFetchedMsg{kind: monitorFetchSample, at: time.Now(), usage: codex.LiveUsageSnapshot{
		SavedScope: "account", Sessions: []codex.LiveUsageSession{{ID: "created", Active: true, Working: true}},
	}})
	m = next.(Model)
	if m.newSession.open() || m.monitorContextDetail != "created" {
		t.Fatal("late observation did not open acknowledged session")
	}
}

func TestNewSessionTrustReviewPreservesDraftAndRequiresExplicitConsent(t *testing.T) {
	const prompt, dir = "Unsent first message", "/some/long/folder.abs"
	for _, useMouse := range []bool{false, true} {
		m := contextTestModel()
		m.width, m.height = 120, 30
		m.confirmations.Mode = confirmation.None
		probe := &newSessionProbe{startErr: codex.SessionTrustRequired{Directory: dir}}
		m.fetcher = probe
		m.finder.setScope("account")
		m.openNewSession()
		m.newSession.directory.SetValue(dir)
		m.newSession.prompt.SetValue(prompt)

		for attempt := 0; attempt < 2; attempt++ {
			next, cmd := m.Update(specialKey(tea.KeyEnter))
			m = next.(Model)
			if cmd == nil {
				t.Fatal("first send should check trust")
			}
			next, _ = m.Update(cmd())
			m = next.(Model)
			if m.newSession.trust == nil || probe.trustedSends != 0 {
				t.Fatal("must wait for explicit consent, even with confirmations disabled")
			}
			g := m.dashboardLayout()
			view := ansi.Strip(m.renderNewSession(g.contentWidth, g.meterHeight, paletteFor(m.theme)))
			for _, text := range []string{dir, i18n.Text("TRUST THIS FOLDER?"), i18n.Text("[ (T) Trust & send ]")} {
				if !strings.Contains(view, text) {
					t.Fatalf("trust review missing %q: %s", text, view)
				}
			}
			for _, input := range []tea.Msg{specialKey(tea.KeyEnter), key('c'), tea.PasteMsg{Content: "replacement prompt"}} {
				next, noAction := m.Update(input)
				m = next.(Model)
				if noAction != nil || m.newSession.trust == nil || m.newSession.prompt.Value() != prompt {
					t.Fatal("ordinary input changed or authorised the pending review")
				}
			}
			if attempt == 0 {
				next, _ = m.Update(specialKey(tea.KeyEscape))
				m = next.(Model)
				if m.newSession.trust != nil || !m.newSession.open() || m.newSession.prompt.Value() != prompt || m.newSession.directory.Value() != dir {
					t.Fatal("back should restore the original draft")
				}
			}
		}
		var input tea.Msg = key('t')
		if useMouse {
			g := m.dashboardLayout()
			trust := m.layoutNewSessionTrust(g.contentWidth, g.meterHeight).buttons[0]
			input = tea.MouseClickMsg{Button: tea.MouseLeft, X: trust.rect.x + 2, Y: g.meterY + trust.rect.y}
		}
		next, cmd := m.Update(input)
		if cmd == nil || !next.(Model).newSession.sending {
			t.Fatal("explicit trust confirmation did not send")
		}
		if result := cmd().(newSessionResult); result.id != "created" || result.err != nil || probe.trustedSends != 1 || probe.prompts[2] != prompt {
			t.Fatal(result, probe)
		}
	}
}

func TestNewSessionCannotConfirmTrustWhenPathIsClipped(t *testing.T) {
	m := contextTestModel()
	m.fetcher = &newSessionProbe{}
	m.finder.setScope("account")
	m.openNewSession()
	m.newSession.trust = &codex.SessionTrustRequired{Directory: "/" + strings.Repeat("long/", 300)}
	m.width, m.height = 80, 15
	next, cmd := m.Update(key('t'))
	if cmd != nil || next.(Model).newSession.trust == nil {
		t.Fatal("cannot authorise trust if the user cannot read the full path")
	}
}

func TestNewSessionFitsShortTerminalsAndSharesHitTargets(t *testing.T) {
	m := contextTestModel()
	m.fetcher = &newSessionProbe{}
	m.finder.setScope("account")
	m.openNewSession()
	m.newSession.prompt.SetValue(strings.Repeat("line\n", 20))
	for _, width := range []int{29, 42, 58, 120} {
		m.width = width
		for h := 10; h <= 24; h++ {
			m.height = h
			d := m.dashboardLayout()
			g := layoutNewSession(d.contentWidth, d.meterHeight, false, false)
			rows := strings.Split(m.renderNewSession(d.contentWidth, d.meterHeight, paletteFor(m.theme)), "\n")
			if len(rows) != d.meterHeight {
				t.Fatalf("%dx%d: rendered %d rows, expected %d", width, h, len(rows), d.meterHeight)
			}
			if g.prompt < 0 || g.prompt >= len(rows) || !strings.Contains(ansi.Strip(rows[g.prompt]), ">") {
				t.Fatalf("%dx%d: composer is not visible", width, h)
			}
			for _, button := range g.buttons {
				row := ansi.Strip(rows[button.rect.y])
				if i := strings.Index(row, button.label); i < 0 || ansi.StringWidth(row[:i]) != button.rect.x {
					t.Fatalf("%dx%d: button %q doesn't match its hit target: %q", width, h, button.label, row)
				}
			}
		}
	}
}

func TestNewSessionLocalisedLabelsAndErrors(t *testing.T) {
	for _, cause := range newSessionKnownErrors {
		key := cause.Error()
		if got := newSessionErrorText(cause); got == "" || got != i18n.Text(key) || i18n.Code() != "en-GB" && got == key {
			t.Errorf("%s: missing translation for %q: %q", i18n.Code(), key, got)
		}
	}
	m := contextTestModel()
	m.fetcher = &newSessionProbe{}
	m.finder.setScope("account")
	m.openNewSession()
	m.startDraftSession() // No first message yet.
	view := ansi.Strip(m.renderNewSession(160, 20, paletteFor(m.theme)))
	for _, key := range []string{"NEW SESSION", "WORKING DIRECTORY", "FIRST MESSAGE", "[ Send ]", "[ RESUME ]", "[ Esc Close ]", "Type a first message, or use /resume to open a saved session."} {
		if translated := i18n.Text(key); !strings.Contains(view, translated) {
			t.Errorf("draft missing %q: %s", translated, view)
		}
	}
	m.confirmations.Mode = confirmation.Require
	const prompt = "Literal /goal text from the user"
	m.newSession.prompt.SetValue(prompt)
	m.startDraftSession()
	if m.actionReview == nil || m.actionReview.title != i18n.Text("START NEW SESSION") || m.actionReview.text != prompt {
		t.Fatal("confirmation should localise its title without changing the prompt", m.actionReview)
	}
	const key = "Codex has not verified this folder as trusted; choose an already-trusted folder or open it in Codex to review folder trust"
	want := i18n.Text(key)
	m, _, _ = m.updateNewSession(newSessionResult{generation: m.newSession.generation, err: fmt.Errorf("private diagnostics: %w", codex.ErrSessionStartTrust)})
	if m.newSession.notice != want || i18n.Code() != "en-GB" && want == key {
		t.Fatal("backend error did not map to a translated notice", m.newSession.notice)
	}
	m, _, _ = m.updateNewSession(newSessionResult{generation: m.newSession.generation, id: "created", err: codex.ErrSessionFirstPrompt})
	m.openLiveSessionDetail("created")
	if want := i18n.Text("session created, but Codex rejected the first message; open the session to try again"); m.monitorPrompt.notice != want {
		t.Fatal("handed-off rejection lost its localisation", m.monitorPrompt.notice)
	}
}
