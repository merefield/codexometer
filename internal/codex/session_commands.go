package codex

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	SessionRenameInputLimit    = 512
	SessionDirectoryInputLimit = 1024
	// One UTF-8 rune can take four bytes, each percent-encoded as three bytes.
	SessionCommandPathLimit = len("goal/edit/") + SessionGoalInputLimit*utf8.UTFMax*3
)

// ValidSessionCommandPath shares the encoded transport bound and decoded editor
// limits between the daemon adapter and browser control. Other command families
// keep their existing 2 KiB transport limit.
func ValidSessionCommandPath(path string) bool {
	if len(path) > SessionCommandPathLimit || !utf8.ValidString(path) {
		return false
	}
	command := strings.TrimPrefix(strings.TrimSpace(path), "/")
	if objective, direct := strings.CutPrefix(command, "goal "); direct {
		return utf8.RuneCountInString(objective) <= SessionGoalInputLimit
	}
	if prompt, direct := strings.CutPrefix(command, "plan "); direct {
		return utf8.RuneCountInString(prompt) <= sessionContextLimit
	}
	for _, family := range []struct {
		name  string
		limit int
	}{
		{"rename", SessionRenameInputLimit},
		{"cd", SessionDirectoryInputLimit},
		{"goal/set", SessionGoalInputLimit},
		{"goal/edit", SessionGoalInputLimit},
		{"plan/send", sessionContextLimit},
		{"goal/budget", 32},
	} {
		value, encoded := strings.CutPrefix(command, family.name+"/")
		if !encoded {
			var direct bool
			value, direct = strings.CutPrefix(command, family.name+" ")
			if !direct {
				continue
			}
		} else {
			var err error
			value, err = url.PathUnescape(value)
			if err != nil {
				return false
			}
		}
		return utf8.ValidString(value) && utf8.RuneCountInString(value) <= family.limit
	}
	return len(path) <= 2048
}

// Command catalogues are interface-neutral, live and memory-only. Front ends
// render metadata; they never manufacture RPC methods or permission profiles.
type SessionCommandChoice struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Help  string `json:"help"`
	Next  string `json:"next,omitempty"`
	// Unavailable explains a blocked action; empty with no Action can be browse-only help.
	Unavailable string `json:"unavailable,omitempty"`

	method string
	params map[string]any

	Action   bool `json:"action,omitempty"`
	Selected bool `json:"selected,omitempty"`
	// Reversible is set only for an explicit allowlist of session-local settings.
	// Unknown actions and permission changes retain confirmation by default.
	Reversible bool `json:"reversible,omitempty"`
	// DirectInBalanced covers reviewed low-impact operations that aren't reversible.
	DirectInBalanced bool `json:"directInBalanced,omitempty"`
	// AlwaysConfirm protects sensitive choices even in confirmation mode none.
	AlwaysConfirm bool `json:"alwaysConfirm,omitempty"`
	NoOp          bool `json:"noOp,omitempty"` // Already active; selecting it requires no RPC.
}

// ParameterNames uses advertised navigation, never inferred RPC methods. The
// path token can differ from the human label ("resume" vs "Resume goal").
func (c SessionCommandChoice) ParameterNames() []string {
	names := []string{strings.TrimPrefix(c.Label, "/")}
	if c.Next != "" {
		if token, err := url.PathUnescape(c.Next[strings.LastIndex(c.Next, "/")+1:]); err == nil {
			names = append(names, token)
		}
	}
	return names
}

func (c SessionCommandChoice) MatchesParameter(query string) bool {
	for _, name := range c.ParameterNames() {
		if strings.HasPrefix(strings.ToLower(name), strings.ToLower(query)) {
			return true
		}
	}
	return false
}

// SplitSessionCommand keeps the argument verbatim and distinguishes a trailing
// space from no argument separator, so UIs can open a child list immediately.
func SplitSessionCommand(text string) (name, argument string, separated bool) {
	text = strings.TrimPrefix(strings.TrimLeftFunc(text, unicode.IsSpace), "/")
	if index := strings.IndexFunc(text, unicode.IsSpace); index >= 0 {
		return text[:index], strings.TrimLeftFunc(text[index:], unicode.IsSpace), true
	}
	return text, "", false
}

type sessionPermissionSnapshot struct {
	Cwd      string               `json:"cwd"`
	Thread   struct{ ID string }  `json:"thread"`
	Profile  *struct{ ID string } `json:"activePermissionProfile"`
	Policy   json.RawMessage      `json:"approvalPolicy"`
	Reviewer string               `json:"approvalsReviewer"`
}

type SessionCommandMenu struct {
	goalResume      GoalResumeTarget
	humanWait       bool
	permissions     *sessionPermissionSnapshot
	settings        *QuotaSession // Fresh execution snapshot; never part of the wire menu.
	ReversibleInput bool          `json:"reversibleInput,omitempty"`
	Title           string        `json:"title"`
	Help            string        `json:"help"`
	Path            string        `json:"path"`
	Revision        string        `json:"revision"`
	Multiple        bool          `json:"multiple,omitempty"`
	// Picker keeps choices visible; the highlighted option is applied explicitly.
	Picker     bool                   `json:"picker,omitempty"`
	Input      bool                   `json:"input,omitempty"`
	InputLabel string                 `json:"inputLabel,omitempty"`
	InputLimit int                    `json:"inputLimit,omitempty"`
	Value      string                 `json:"value,omitempty"`
	Choices    []SessionCommandChoice `json:"choices"`
}

var localSessionCommandHelp = map[string]string{
	"resume":     "Search saved Codex sessions, preview, or explicitly resume one in Sessions.",
	"subagents":  "Inspect the selected session’s linked agents and their read-only transcripts.",
	"ps":         "List the selected session’s background terminals without stopping anything.",
	"statusline": "Choose fields for Codexometer’s detail footer. Saved display preferences only.",
	"usage":      "View account usage or resets. Specify daily, weekly or cumulative to open a chart.",
	"copy":       "Copy the selected session’s observed reply or activity using Codexometer’s copy control.",
	"theme":      "Choose a Codexometer display theme. Saved local display preferences only.",
	"exit":       "Leave this Codexometer interface. Codex sessions continue running.",
	"quit":       "Alias for /exit. Codex sessions continue running.",
}

// Retain the usual commands at the top on cramped terminal popups. Less
// common commands can still be reached by typing their names or scrolling.
var localSessionCommandPaths = [...]string{"statusline", "usage", "copy", "theme", "exit", "quit", "resume", "subagents", "ps"}

// LocalSessionCommands are owned by the interface and never become app-server RPCs.
func LocalSessionCommands() []SessionCommandChoice {
	choices := make([]SessionCommandChoice, len(localSessionCommandPaths))
	for i, path := range localSessionCommandPaths {
		choices[i] = SessionCommandChoice{ID: "local-" + path, Label: "/" + path, Help: localSessionCommandHelp[path], Next: path}
	}
	return choices
}

func IsLocalSessionCommand(path string) bool {
	path = strings.TrimPrefix(strings.TrimSpace(path), "/")
	_, ok := localSessionCommandHelp[path]
	return ok
}

type SessionCommandsClient interface {
	SessionCommands(context.Context, string, string) (SessionCommandMenu, error)
	ExecuteSessionCommand(context.Context, string, string, string, string) error
}

// Optional browsing fast path. Fresh reads and writes keep their existing
// server-side revision checks; cached menus contain display metadata only.
type CachedSessionCommandsClient interface {
	CachedSessionCommands(string, string) (SessionCommandMenu, bool)
	SessionCommandsFresh(context.Context, string, string) (SessionCommandMenu, error)
}

var ErrSessionCommand = errors.New("command unavailable or session/options changed; reopen the command menu")

// Shared acknowledgements describe the native operation, not inferred execution
// of an approved action. Keep terminal and browser wording aligned.
func SessionCommandSuccess(path string, speed, disarmed bool) string {
	if path == ScheduleGoalResumePath {
		return "GOAL RESUME SCHEDULED"
	}
	if isGoalPause(path) {
		if disarmed {
			return "Goal paused. Scheduled resume cancelled."
		}
		return "Goal paused."
	}
	family, _, _ := strings.Cut(path, "/")
	switch family {
	case "model":
		return "MODEL SET // NEXT TURN"
	case "rename":
		return "Session renamed."
	case "cd":
		return "Working directory changed."
	case "goal":
		return "Goal updated."
	case "approve":
		return "Approval recorded for one retry. The retry still goes through Auto-review."
	case "plan":
		if strings.HasPrefix(path, "plan/send/") {
			return "Plan-mode prompt sent."
		}
		return "Plan mode set for this session."
	}
	if speed {
		return "Session speed changed. Applies to subsequent turns."
	}
	return "Change requested. Codex will apply it to subsequent turns."
}

func commandDigest(value any) string {
	data, _ := json.Marshal(value)
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

func IsSessionCommand(text string) bool {
	text = strings.TrimSpace(text)
	return strings.HasPrefix(text, "/") && !strings.HasPrefix(text, "//")
}

func literalSessionText(text string) string {
	if strings.HasPrefix(strings.TrimSpace(text), "//") {
		return strings.Replace(text, "//", "/", 1)
	}
	return text
}

func (c Client) commandClient() SessionCommandsClient {
	if c.LiveUsage != nil {
		p, _ := c.LiveUsage.statusProvider.(SessionCommandsClient)
		return p
	}
	return nil
}
func (c Client) SessionCommands(ctx context.Context, id, path string) (SessionCommandMenu, error) {
	if cache := c.sessionCommandMenus(); cache != nil {
		return cache.load(ctx, id, path, false)
	}
	return SessionCommandMenu{}, ErrSessionCommand
}

func (c Client) sessionCommandMenus() *sessionCommandCache {
	source := c.commandClient()
	if source == nil {
		return nil
	}
	r := c.LiveUsage
	r.commandMu.Lock()
	defer r.commandMu.Unlock()
	if r.commandMenus == nil {
		r.commandMenus = newSessionCommandCache(source)
	}
	return r.commandMenus
}

func (c Client) CachedSessionCommands(id, path string) (SessionCommandMenu, bool) {
	if cache := c.sessionCommandMenus(); cache != nil {
		return cache.peek(id, path)
	}
	return SessionCommandMenu{}, false
}

func (c Client) SessionCommandsFresh(ctx context.Context, id, path string) (SessionCommandMenu, error) {
	if cache := c.sessionCommandMenus(); cache != nil {
		return cache.load(ctx, id, path, true)
	}
	return SessionCommandMenu{}, ErrSessionCommand
}

func (c Client) warmSessionCommands(usage LiveUsageSnapshot) {
	if cache := c.sessionCommandMenus(); cache != nil {
		cache.observe(usage)
	}
}

func (c Client) ExecuteSessionCommand(ctx context.Context, id, path, revision, choice string) error {
	if p := c.commandClient(); p != nil {
		if cache := c.sessionCommandMenus(); cache != nil {
			cache.invalidate(id)
			defer cache.invalidate(id)
		}
		return p.ExecuteSessionCommand(ctx, id, path, revision, choice)
	}
	return ErrSessionCommand
}
