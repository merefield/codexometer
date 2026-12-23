package ui

import (
	"fmt"
	"slices"
	"strings"
	"sync"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
	"github.com/merefield/codexometer/internal/prose"
)

// Limit the 32 slots to 2 MiB of total source, formatted text and line headers.
const proseLayoutSlotBytes = 64 << 10

// Only formatted, sanitised assistant prose lives here. Layout, interaction
// state and permission checks are always derived from the current session.
type proseLayoutCache struct {
	mu      sync.Mutex
	entries [32]struct {
		text  string
		width int
		theme themeID
		lines []string
	}
	next int
}

func (m Model) proseLines(text string, width int) []string {
	width = max(1, width)
	c := m.proseLayouts
	if c == nil || m.threadLinkHitTest || len(text) > 32*1024 {
		return m.formatProseLines(text, width)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for i := range c.entries {
		e := &c.entries[i]
		if e.width == width && e.theme == m.theme && e.text == text {
			// Callers may truncate, style or append to the visible lines.
			return slices.Clone(e.lines)
		}
	}
	lines := m.formatProseLines(text, width)
	// Narrow tables can repeat a styled header hundreds of times. Render them
	// in full, but don't let a small input pin a huge layout in the cache.
	remaining := proseLayoutSlotBytes - len(text) - 16*len(lines) // two words per string on 64-bit
	for _, line := range lines {
		remaining -= len(line)
		if remaining < 0 {
			return lines
		}
	}
	e := &c.entries[c.next]
	e.text, e.width, e.theme, e.lines = text, width, m.theme, slices.Clone(lines)
	c.next = (c.next + 1) % len(c.entries)
	return lines
}

func (m Model) formatProseLines(text string, width int) []string {
	doc := m.proseCache.Get(text)
	if len(doc) == 0 {
		return sessionWebTextLines(text, width)
	}
	colors := paletteFor(m.theme)
	var lines []string
	for _, b := range doc {
		if len(b.Rows) > 0 {
			lines = append(lines, proseTableLines(b, width, colors, m.threadLinkHitTest)...)
		} else {
			lines = append(lines, wrapProse(styledRuns(b.Runs, width, colors, false, m.threadLinkHitTest), width)...)
		}
	}
	return lines
}

func styledRuns(runs []prose.ProseRun, width int, p palette, header, hitTest bool) string {
	var b strings.Builder
	for _, r := range runs {
		text := r.Text
		if r.ThreadID != "" {
			if hitTest {
				text = ansi.SetHyperlink(threadLinkMarker+r.ThreadID, threadLinkMarkerParam) + text + ansi.ResetHyperlink()
			}
		} else if width >= 12 {
			text = formatSessionWebLinks(text, !r.Code)
		}
		// SGR resets don't restore a parent style. Give even ordinary runs
		// their own ink so text after code or emphasis stays in theme.
		var style ansi.Style
		if r.ThreadID != "" {
			style = style.Underline(true)
		}
		ink := p.accent
		if r.Bold || header {
			style, ink = style.Bold(), p.primary
		}
		if r.Italic {
			style = style.Italic(true)
		}
		if r.Code {
			style = style.BackgroundColor(blendColors(p.background, p.dim))
		}
		b.WriteString(style.ForegroundColor(ink).Styled(text))
	}
	return b.String()
}

// Serialize each wrapped row independently. Styles and OSC links must survive
// scrolling into the middle of a span, without leaking onto the panel border.
func wrapProse(s string, width int) []string {
	wrapped := ansi.Hardwrap(s, width, true)
	if !strings.Contains(wrapped, "\x1b") {
		return strings.Split(wrapped, "\n")
	}
	lines := strings.Split(wrapped, "\n")
	var style uv.Style
	var link uv.Link
	for i, line := range lines {
		prefix := ""
		if !style.IsZero() {
			prefix = style.String()
		}
		if !link.IsZero() {
			prefix += ansi.SetHyperlink(link.URL, link.Params)
		}
		walkTerminalText(line, func(seq string, _ int, p *ansi.Parser) {
			switch {
			case ansi.HasCsiPrefix(seq) && p.Command() == 'm':
				uv.ReadStyle(p.Params(), &style)
			case ansi.HasOscPrefix(seq) && p.Command() == 8:
				uv.ReadLink(p.Data(), &link)
			}
		})
		lines[i] = prefix + line
		if !link.IsZero() {
			lines[i] += ansi.ResetHyperlink()
		}
		if !style.IsZero() {
			lines[i] += ansi.ResetStyle
		}
	}
	return lines
}

func proseTableLines(b prose.ProseBlock, width int, p palette, hitTest bool) []string {
	header := b.Rows[0]
	sizes := make([]int, len(header))
	rows := make([][]string, len(b.Rows))
	for i, cells := range b.Rows {
		for j, cell := range cells {
			value := styledRuns(cell, width, p, i == 0, hitTest)
			rows[i] = append(rows[i], value)
			sizes[j] = max(sizes[j], ansi.StringWidth(value))
		}
	}
	total := 2 * (len(sizes) - 1)
	for _, w := range sizes {
		total += w
	}
	var lines []string
	if total <= width {
		for i, cells := range rows {
			cols := make([]string, len(cells))
			for j, v := range cells {
				pad := sizes[j] - ansi.StringWidth(v)
				left := 0
				switch b.Align[j] {
				case "right":
					left = pad
				case "center":
					left = pad / 2
				}
				cols[j] = strings.Repeat(" ", left) + v + strings.Repeat(" ", pad-left)
			}
			lines = append(lines, strings.TrimRight(strings.Join(cols, "  "), " "))
			if i == 0 {
				lines = append(lines, p.dimmed().Render(strings.Repeat("─", total)))
			}
		}
	} else {
		for i, cells := range rows {
			if i == 0 && len(rows) > 1 {
				continue
			}
			if len(lines) > 0 {
				lines = append(lines, "")
			}
			for j, value := range cells {
				label := rows[0][j]
				if label == "" {
					label = fmt.Sprintf("#%d", j+1)
				}
				if i > 0 {
					value = label + ansi.Style{}.ForegroundColor(p.accent).Styled(": ") + value
				}
				lines = append(lines, wrapProse(value, width)...)
			}
		}
	}
	return lines
}
