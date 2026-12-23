// Package web provides the opt-in browser presentation, read-only by default.
// It does not import the terminal UI.
package web

import (
	"context"
	"encoding/json"
	"sync"
	"time"

	"github.com/merefield/codexometer/internal/codex"
	"github.com/merefield/codexometer/internal/confirmation"
	"github.com/merefield/codexometer/internal/i18n"
	"github.com/merefield/codexometer/internal/prose"
	"github.com/merefield/codexometer/internal/quotagraph"
	"github.com/merefield/codexometer/internal/statusline"
	"github.com/merefield/codexometer/internal/version"
)

type Source interface {
	Fetch(context.Context) (codex.Snapshot, error)
	FetchTokenUsage(context.Context) (codex.LiveUsageSnapshot, error)
	FetchAccountUsage(context.Context) (codex.AccountUsage, error)
}

// Deliberately project source types: never serialize approval/input capabilities,
// account fingerprints, arbitrary errors, or authentication objects to browsers.
type session struct {
	Progress              *statusline.ActivityLine      `json:"progress,omitempty"`
	Reviewer              string                        `json:"reviewer,omitempty"`
	AutoReview            *codex.ReviewAssessment       `json:"autoReview,omitempty"`
	ApprovalReview        *codex.ApprovalReview         `json:"approvalReview,omitempty"`
	MCPTool               *codex.MCPToolApprovalDetails `json:"mcpTool,omitempty"`
	ReadStateKnown        bool                          `json:"readStateKnown,omitempty"`
	Unread                bool                          `json:"unread,omitempty"`
	ReadRevision          string                        `json:"readRevision,omitempty"`
	ReplyTurn             string                        `json:"replyTurn,omitempty"`
	RequiredHumanApproval bool                          `json:"requiredHumanApproval,omitempty"`
	Goal                  *goal                         `json:"goal,omitempty"`
	StatusLine            map[string]string             `json:"statusLine"`
	FileChanges           []codex.FileDiffLine          `json:"fileChanges,omitempty"`
	CurrentTask           string                        `json:"currentTask,omitempty"`
	LatestGuidance        string                        `json:"latestGuidance,omitempty"`
	Streaming             bool                          `json:"streaming,omitempty"`
	Name                  string                        `json:"name,omitempty"`
	ID                    string                        `json:"id"`
	Directory             string                        `json:"directory"`
	Tokens                int64                         `json:"tokens"`
	Agents                int                           `json:"agents"`
	Status                string                        `json:"status"`
	Failed                bool                          `json:"failed,omitempty"`
	ContextKind           string                        `json:"contextKind"`
	Text                  string                        `json:"text"`
	Prose                 []prose.ProseBlock            `json:"prose,omitempty"`
	Command               string                        `json:"command"`
	WorkingCommand        string                        `json:"workingCommand,omitempty"`
	ApprovalContext       string                        `json:"approvalContext,omitempty"`
	CommandStatus         string                        `json:"commandStatus,omitempty"`
	CommandTiming         string                        `json:"commandTiming,omitempty"`
	RunningCommands       int                           `json:"runningCommands,omitempty"`
	RunningLimited        bool                          `json:"runningLimited,omitempty"`
	Source                string                        `json:"source"`
	Activity              time.Time                     `json:"activity"`
	Samples               []sample                      `json:"samples"`
}

type goal struct {
	Status          string `json:"status"`
	Label           string `json:"label"`
	Objective       string `json:"objective"`
	TokenBudget     *int64 `json:"tokenBudget"`
	TokensUsed      int64  `json:"tokensUsed"`
	TimeUsedSeconds int64  `json:"timeUsedSeconds"`
	Stale           bool   `json:"stale"`
}

func projectGoal(observed *codex.SessionGoal) *goal {
	if observed == nil {
		return nil
	}
	copy := observed.Clone()
	return &goal{Status: codex.SanitizeSessionContext(copy.Status), Label: copy.Label(), Objective: codex.SanitizeSessionContext(copy.Objective),
		TokenBudget: copy.TokenBudget, TokensUsed: copy.TokensUsed, TimeUsedSeconds: copy.TimeUsedSeconds, Stale: copy.Stale}
}

type sample = codex.UsageSample

type meter struct {
	identity meterIdentity
	Name     string          `json:"name"`
	Used     int             `json:"used"`
	Duration *int64          `json:"duration"`
	Reset    *int64          `json:"reset"`
	Details  string          `json:"details"`
	Spend    *meterSpend     `json:"spend,omitempty"`
	Trail    []zonePoint     `json:"trail"`
	Plot     quotagraph.Plot `json:"plot"`
}

type meterSpend struct {
	Capped bool   `json:"capped"`
	Status string `json:"status"`
}

// Never use presentation labels as identity or expose the source limit IDs.
// Slot is the source window (0 primary, 1 secondary), even when names coincide.
type meterIdentity = codex.MeterKey

type zonePoint = quotagraph.Point

// Bound memory and snapshot size while retaining the original observation.
// At the default one-minute quota cadence this also preserves a full day for
// the optional Consumption Zone trend.
const maxZonePoints = quotagraph.MaxPoints

func observeZone(m meter, previous []meter, now time.Time, gap bool) []zonePoint {
	window := codex.Window{UsedPercent: m.Used, WindowDurationMins: m.Duration, ResetsAt: m.Reset}
	for _, old := range previous {
		if old.identity == m.identity {
			before := codex.Window{UsedPercent: old.Used, WindowDurationMins: old.Duration, ResetsAt: old.Reset}
			return quotagraph.Record(window, before, old.Trail, now, gap)
		}
	}
	return quotagraph.Record(window, codex.Window{}, nil, now, gap)
}

type credit struct {
	Title       string `json:"title"`
	Status      string `json:"status"`
	Expires     *int64 `json:"expires"`
	ExpiryKnown bool   `json:"expiryKnown"`
}

type quotaThreshold struct {
	Threshold int    `json:"threshold"`
	Model     string `json:"model"`
	Effort    string `json:"effort"`
	Speed     string `json:"speed"`
	Mode      string `json:"mode"`
	State     string `json:"state"`
	Remaining int    `json:"remaining,omitempty"`
}

type state struct {
	SavedScope       string              `json:"savedScope,omitempty"`
	UsageDiagnostic  string              `json:"usageDiagnostic,omitempty"`
	StatusLineFields []statusline.Field  `json:"statusLineFields"`
	Triggers         []triggerSummary    `json:"triggers,omitempty"`
	Profiles         []profileReview     `json:"profiles,omitempty"`
	Thresholds       []quotaThreshold    `json:"thresholds,omitempty"`
	ProfileError     bool                `json:"profileError,omitempty"`
	Control          bool                `json:"control"`
	ConfirmationMode confirmation.Mode   `json:"confirmationMode"`
	Version          string              `json:"version"`
	Meters           []meter             `json:"meters" ts:"nonnull"`
	Credits          []credit            `json:"credits" ts:"nonnull"`
	CreditCount      int                 `json:"creditCount"`
	Sessions         []session           `json:"sessions" ts:"nonnull"`
	Usage            *codex.AccountUsage `json:"usage"`
	QuotaAt          time.Time           `json:"quotaAt"`
	SessionsAt       time.Time           `json:"sessionsAt"`
	UsageAt          time.Time           `json:"usageAt"`
	QuotaError       bool                `json:"quotaError"`
	SessionsError    bool                `json:"sessionsError"`
	UsageError       bool                `json:"usageError"`
}

type store struct {
	proseCache      prose.Cache
	profileWindow   string
	profileRevision uint64
	quotaSnapshot   codex.Snapshot
	scheduleQuota   codex.Snapshot
	contexts        map[string]codex.SessionContext // Private: never published in state/SSE.
	directories     map[string]string
	mu              sync.Mutex
	state           state
	account         string
	history         codex.AccountUsage
	thresholdPolicy []codex.QuotaStep
	previous        map[string]int64
	samples         map[string][]sample
	nextSample      time.Time
	data            []byte
	changed         chan struct{}
}

func newStore() *store {
	s := &store{state: state{ConfirmationMode: confirmation.Balanced, StatusLineFields: statusline.Fields(), Version: version.Current(), Meters: []meter{}, Credits: []credit{}, Sessions: []session{}}, previous: map[string]int64{}, samples: map[string][]sample{}, changed: make(chan struct{})}
	s.publish()
	return s
}

func (s *store) configureThresholds(steps []codex.QuotaStep) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.thresholdPolicy = append([]codex.QuotaStep(nil), steps...)
	s.refreshThresholds(codex.Snapshot{})
	s.publish()
}

// refreshThresholds projects the configured policy without exposing session
// control internals. Call with the store lock held.
func (s *store) refreshThresholds(snapshot codex.Snapshot) {
	s.state.Thresholds = nil
	statuses, _ := codex.QuotaStepStatuses(snapshot, s.thresholdPolicy)
	for _, status := range statuses {
		step := status.Step
		speed, mode := step.ServiceTier, "ASK"
		if speed == "" {
			speed = "UNCHANGED"
		} else if speed == "default" {
			speed = "standard"
		}
		if step.Mode == "auto" {
			mode = "AUTO"
		}
		s.state.Thresholds = append(s.state.Thresholds, quotaThreshold{
			Threshold: step.Threshold, Model: codex.SanitizeSessionContext(step.Model),
			Effort: codex.SanitizeSessionContext(step.Effort), Speed: codex.SanitizeSessionContext(speed),
			Mode: mode, State: string(status.Stage), Remaining: status.Remaining,
		})
	}
}

// Called with mu held (except initialization); published byte slices are immutable.
func (s *store) publish() {
	s.data, _ = json.Marshal(s.state)
	close(s.changed)
	s.changed = make(chan struct{})
}

func (s *store) snapshot() ([]byte, <-chan struct{}) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.data, s.changed
}

func (s *store) quota(q codex.Snapshot, err error, now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	gap := s.state.QuotaError
	s.state.QuotaError = err != nil
	if err == nil {
		s.scheduleQuota = q
		s.quotaSnapshot = codex.CaptureQuotaProfile(q)
		previous := s.state.Meters
		if s.account != q.AccountFingerprint {
			previous = nil
		}
		s.account = q.AccountFingerprint
		s.state.QuotaAt = now
		s.state.Meters = []meter{}
		for _, m := range q.Meters() {
			item := meter{Name: m.Bucket + " // " + m.Name, Used: max(0, min(100, m.Window.UsedPercent)), Duration: m.Window.WindowDurationMins, Reset: m.Window.ResetsAt, Details: m.Details}
			item.identity = m.Key()
			if m.Spend == nil {
				item.Trail = observeZone(item, previous, now, gap)
				item.Plot = quotagraph.ProjectPlot(m.Window, item.Trail, now)
			} else {
				item.Spend = &meterSpend{Capped: m.Spend.Capped, Status: m.Spend.Status()}
			}
			s.state.Meters = append(s.state.Meters, item)
		}
		s.state.CreditCount = 0
		s.state.Credits = []credit{}
		s.refreshThresholds(q)
		if q.RateLimitResetCredits != nil {
			s.state.CreditCount = q.RateLimitResetCredits.AvailableCount
			for _, c := range q.RateLimitResetCredits.Credits {
				s.state.Credits = append(s.state.Credits, credit{Title: c.Title, Status: c.Status, Expires: c.ExpiresAt, ExpiryKnown: c.HasKnownExpiry()})
			}
		}
	}
	s.reconcileUsage()
	s.publish()
}

func (s *store) usage(h codex.AccountUsage, err error, now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.state.UsageError = err != nil
	if err == nil {
		s.history = h
		s.history.Reports = codex.ProjectUsageReports(h.Reports)
		s.history.FetchedAt = now
	}
	s.reconcileUsage()
	s.publish()
}

func (s *store) reconcileUsage() {
	s.state.Usage = nil
	s.state.UsageAt = time.Time{}
	// Do not show one account's cached history alongside another's quota.
	if !s.state.QuotaError && s.account != "" && s.history.AccountFingerprint == s.account {
		h := s.history
		s.state.Usage = &h
		s.state.UsageAt = h.FetchedAt
	}
}

func (s *store) live(l codex.LiveUsageSnapshot, err error, now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.state.SessionsError = err != nil
	s.state.SavedScope = ""
	if err == nil {
		s.state.SavedScope = l.SavedScope
		s.state.SessionsAt = now
		s.state.UsageDiagnostic = ""
		if len(l.APIEqDiagnostics) > 0 {
			latest := l.APIEqDiagnostics[0]
			for _, issue := range l.APIEqDiagnostics[1:] {
				if !issue.ObservedAt.Before(latest.ObservedAt) {
					latest = issue
				}
			}
			s.state.UsageDiagnostic = codex.DiagnosticText(latest)
		}
		if l.APIEqCoverageIssue != "" {
			s.state.UsageDiagnostic = codex.DiagnosticText(codex.APIEqDiagnostic{Kind: codex.UsageIssueCoverage, Source: "usage coverage", Reason: l.APIEqCoverageIssue})
		}
		if s.state.Control {
			s.contexts = make(map[string]codex.SessionContext, len(l.Sessions))
			s.directories = make(map[string]string, len(l.Sessions))
		}
		s.state.Sessions = []session{}
		tick := !now.Before(s.nextSample)
		seen := map[string]bool{}
		for _, row := range l.Sessions {
			if s.state.Control {
				s.contexts[row.ID] = row.Context
				s.directories[row.ID] = row.WorkingDirectory
			}
			seen[row.ID] = true
			before, known := s.previous[row.ID]
			if !known || row.TotalTokens < before {
				s.previous[row.ID] = row.TotalTokens
				before = row.TotalTokens
			}
			if tick {
				s.samples[row.ID] = codex.CaptureUsageSample(s.samples[row.ID], row.TotalTokens, before, now, now, 120)
				s.previous[row.ID] = row.TotalTokens
			}
			row.Context.Text = i18n.SessionText(row.Context.Text, row.Context.ReplyRestricted)
			text := row.Context.Text
			approvalContext := ""
			if row.Context.Kind == codex.SessionContextApproval {
				approvalContext = codex.SanitizeSessionContext(row.Context.ApprovalContext)
			}
			var mcpTool *codex.MCPToolApprovalDetails
			if row.Context.MCPTool.Server != "" {
				details := row.Context.MCPTool
				mcpTool = &details
				text = details.Message
			}
			var activity codex.SessionActivity
			if row.Context.Kind == codex.SessionContextActivity {
				activity = row.Context.Activity
				if activity.Command != "" {
					text = activity.Prose
				}
			}
			if row.Context.Kind == codex.SessionContextApproval && row.Context.CommandDetails.Command != "" && row.Context.CommandDetails.Justification != "" {
				text = row.Context.CommandDetails.Justification
				if row.Context.RequiredHumanApproval {
					text = "HUMAN APPROVAL REQUIRED\nManaged policy requires approval each time.\n" + text
				}
			}
			var doc []prose.ProseBlock
			if message := row.Context.AssistantProse(); message != "" && message == text {
				doc = s.proseCache.Get(codex.SanitizeSessionContext(message))
			}
			var progress *statusline.ActivityLine
			source := row.Context.Source
			if row.Active && sessionStatus(row) == "WORKING" {
				progress = statusline.Activity(row.Progress)
				if progress != nil && source == "" {
					source = "LIVE"
				}
			}
			s.state.Sessions = append(s.state.Sessions, session{
				Progress: progress,
				Prose:    doc,
				Reviewer: codex.SanitizeSessionContext(row.Context.Reviewer), AutoReview: row.Context.ReviewAssessment(),
				ReadStateKnown: row.ReadState.Known(), Unread: row.ReadState.Unread, ReadRevision: row.ReadState.Revision, ReplyTurn: sessionReplyTurn(row),
				ApprovalReview: row.Context.ActionReview(),
				MCPTool:        mcpTool,
				Goal:           projectGoal(row.Goal),
				ID:             row.ID, Name: codex.SanitizeSessionContext(row.Name), Directory: codex.SessionDirectoryDisplay(row.WorkingDirectory), Tokens: row.TotalTokens, Agents: row.AgentCount,
				StatusLine: statusline.Values(statusline.Data{Model: row.ModelSettings.Model, Effort: row.ModelSettings.ReasoningEffort, Speed: row.ModelSettings.ServiceTier, Directory: row.WorkingDirectory, Name: row.Name, ID: row.ID, State: sessionStatus(row), Source: source, Tokens: row.TotalTokens, Agents: row.AgentCount}),
				Status:     sessionStatus(row), ContextKind: contextKind(row.Context.Kind), Text: text,
				Failed:                row.Attention == codex.SessionAttentionError,
				RequiredHumanApproval: row.Context.RequiredHumanApproval,
				Command:               row.Context.CommandDetails.Command, Source: source, Activity: row.LastActivity,
				WorkingCommand: activity.Command, CommandStatus: activity.CommandStatus,
				CommandTiming:   activity.CommandTiming(now),
				ApprovalContext: approvalContext,
				FileChanges:     codex.FileDiffLines(row.Context.FileChanges),
				CurrentTask:     codex.SanitizeSessionContext(row.Context.CurrentTask), LatestGuidance: codex.SanitizeSessionContext(row.Context.LatestGuidance), Streaming: row.Context.Streaming,
				RunningCommands: activity.RunningCommands, RunningLimited: activity.RunningLimited,
				Samples: s.samples[row.ID],
			})
		}
		for id := range s.previous {
			if !seen[id] {
				delete(s.previous, id)
				delete(s.samples, id)
			}
		}
		if tick {
			s.nextSample = now.Add(30 * time.Second)
		}
	} else {
		// Never keep an apparently authoritative approval/working status on failure.
		for i := range s.state.Sessions {
			s.state.Sessions[i].Status = "STALE"
			s.state.Sessions[i].Progress = nil
			s.state.Sessions[i].Failed = false
		}
	}
	s.publish()
}

func sessionStatus(s codex.LiveUsageSession) string {
	return codex.SessionStatus(s.Active, s.Working, s.Attention, s.Context)
}

func contextKind(k codex.SessionContextKind) string {
	switch k {
	case codex.SessionContextFailure:
		return "TURN ERROR"
	case codex.SessionContextReply:
		return "LAST REPLY"
	case codex.SessionContextApproval:
		return "APPROVAL REQUEST"
	case codex.SessionContextQuestion:
		return "QUESTION"
	default:
		return "LAST ACTIVITY"
	}
}

// Pollers run once per process, never once per browser tab. Each source has an
// independent schedule so slow account requests cannot stall session updates.
func (s *store) collect(ctx context.Context, source Source, refresh time.Duration) func() {
	var wg sync.WaitGroup
	poll := func(interval time.Duration, read func(context.Context)) {
		wg.Go(func() {
			for {
				if ctx.Err() != nil {
					return
				}
				request, cancel := context.WithTimeout(ctx, 20*time.Second)
				read(request)
				cancel()
				timer := time.NewTimer(interval)
				select {
				case <-ctx.Done():
					timer.Stop()
					return
				case <-timer.C:
				}
			}
		})
	}
	poll(max(10*time.Second, refresh), func(ctx context.Context) { q, e := source.Fetch(ctx); s.quota(q, e, time.Now()) })
	poll(2*time.Second, func(ctx context.Context) { l, e := source.FetchTokenUsage(ctx); s.live(l, e, time.Now()) })
	poll(5*time.Minute, func(ctx context.Context) { h, e := source.FetchAccountUsage(ctx); s.usage(h, e, time.Now()) })
	return wg.Wait
}

func sessionReplyTurn(row codex.LiveUsageSession) string {
	c := row.Context
	if c.Kind == codex.SessionContextReply && !c.Streaming && c.ThreadID == row.ID && c.Text != "" {
		return c.TurnID
	}
	return ""
}
