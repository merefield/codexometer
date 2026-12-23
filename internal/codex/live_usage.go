package codex

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/merefield/codexometer/internal/diagnostics"
)

const (
	activeRolloutHorizon   = 24 * time.Hour
	discoveryEvery         = 5 * time.Second
	fullDiscoveryEvery     = 5 * time.Minute
	telemetryHistoryMax    = 4_096
	fallbackAttentionAfter = 3 * time.Minute
)

// LiveUsageSnapshot is a process-local accounting view built from token-count
// events or exact response records appended to local Codex rollouts. Finalized API-equivalent
// totals increase monotonically; APIEqPendingCalls is an instantaneous count
// kept separate until daemon model resolution or requested-model fallback.
// APIEqUSD remains standard cost. Quota learning adds the signed requested-tier
// adjustment in APIEqTierPremiumUSD (negative for Flex);
// APIEqUnknownTierCalls identifies standard fallbacks with missing tier evidence.
// Missing/inconsistent response usage has separate monotonic counters from
// unavailable pricing. AccountingAdjustments counts recognised synthetic context
// fills; those are excluded from observed tokens, activity and response graphs.
type LiveUsageSnapshot struct {
	SavedScope                  string
	TotalTokens                 int64
	LastActivity                time.Time
	SessionCount                int
	Sessions                    []LiveUsageSession
	CodexStatusKnown            bool
	CodexUp                     bool
	CodexWorking                bool
	APIEqUSD                    float64
	APIEqPricedCalls            int64
	APIEqUnpricedCalls          int64
	APIEqMissingUsageCalls      int64
	APIEqInconsistentUsageCalls int64
	APIEqAccountingAdjustments  int64
	APIEqPendingCalls           int64
	APIEqTierPremiumUSD         float64
	APIEqUnknownTierCalls       int64
	APIEqDiagnostics            []APIEqDiagnostic
	APIEqCoverageIssue          string
}

// LiveUsageSession is one independently started local Codex session. Token
// usage from explicitly linked spawned descendants is folded into the root.
type LiveUsageSession struct {
	SteerProgress []SessionSteerProgress
	// Attached side chats are related, not spawned agents. Never use this as
	// parentThreadID when grouping tokens or approvals.
	AttachedToThreadID string
	ReadState          SessionReadState
	Goal               *SessionGoal
	ModelSettings      SessionModelSettings
	ID                 string
	Name               string
	WorkingDirectory   string
	StartedAt          time.Time
	TotalTokens        int64
	LastActivity       time.Time
	AgentCount         int
	Active             bool
	// Working requires a live turn signal, not merely recent file activity.
	Working      bool
	Attention    SessionAttention
	Context      SessionContext
	Progress     SessionProgress
	Unattributed bool
	ModelCalls   []LiveModelCall
	TurnTimings  []LiveTurnTiming
}

// SessionAttention describes why a local Codex session may need the user.
// Input and approval are definite signals; Check is deliberately cautious and
// means only that an open fallback-observed session has remained quiet.
// Complete is informational: an observed completed turn, not an input request.
// Error is a confirmed failed turn; it is never inferred from inactivity.
type SessionAttention int

const (
	SessionAttentionNone SessionAttention = iota
	SessionAttentionInput
	SessionAttentionApproval
	SessionAttentionCheck
	SessionAttentionComplete
	SessionAttentionError
)

// LiveModelCall is a small, content-free response-usage pulse. APIEqIssue retains
// the reason a response could not be priced. Synthetic context bookkeeping does
// not create pulses.
type LiveModelCall struct {
	Sequence             uint64
	At                   time.Time
	timestampEstimated   bool // Display fallback only; not evidence for dated prices.
	OutputTokens         int64
	OutputAvailable      bool
	Model                string
	APIEqUSD             float64
	APIEqKnown           bool
	APIEqIssue           string
	apiEqFinalized       bool
	planReviewEvidence   bool // A matching token_count reported a recognised ChatGPT plan.
	issueKind            APIEqIssueKind
	SessionID            string
	TurnID               string
	ResponseID           string
	Effort               string
	UsageSource          string
	ModelBasis           string
	RequestedServiceTier string
	APIEqTierPremiumUSD  float64
}

// LiveTurnTiming contains the persisted latency measurement for one completed
// Codex turn. Available is false for older rollouts that omit TTFT.
type LiveTurnTiming struct {
	Sequence         uint64
	At               time.Time
	TimeToFirstToken time.Duration
	Available        bool
}

// LiveUsageReader incrementally observes token telemetry written by local Codex
// sessions. It also extracts bounded display-only replies and request context;
// reasoning and arbitrary tool output are never retained.
type LiveUsageReader struct {
	now                    func() time.Time
	knownUsageCoverage     map[string]string
	localFeatureChecks     map[string]localFeatureCheck
	discoveryCoverageIssue string
	sessionNames           map[string]string
	nameIndexInfo          os.FileInfo
	daemonContexts         map[string]SessionContext
	daemonProgress         map[string]SessionProgress
	daemonDirectories      map[string]string
	daemonAttachments      map[string]string
	daemonReadStates       map[string]SessionReadState
	daemonGoals            map[string]*SessionGoal
	daemonResumed          map[string]struct{}
	daemonRuntime          map[string]sessionRuntimeStatus
	SessionsRoot           string
	WriterLocksRoot        string
	statusProvider         sessionStatusProvider
	commandMu              sync.Mutex
	commandMenus           *sessionCommandCache

	mu                          sync.Mutex
	initialized                 bool
	startedAt                   time.Time
	lastDiscovery               time.Time
	lastFullDiscovery           time.Time
	files                       map[string]*rolloutCursor
	totalTokens                 int64
	apiEqUSD                    float64
	apiEqTierPremiumUSD         float64
	apiEqUnknownTierCalls       int64
	apiEqPricedCalls            int64
	apiEqUnknownCalls           int64
	apiEqMissingUsageCalls      int64
	apiEqInconsistentUsageCalls int64
	apiEqAccountingAdjustments  int64
	apiEqDiagnostics            []APIEqDiagnostic
	lastActivity                time.Time
	nextEventSequence           uint64
	daemonObservationSequence   uint64
	resolvedObservations        []resolvedModelObservation
	pendingModelResolutions     []pendingModelResolution
	daemonSubscribedThreads     map[string]struct{}
}

type rolloutCursor struct {
	answers                     answerGuards
	partialAnswerHistory        bool
	activity                    sessionActivityState
	preview                     SessionContext
	offset                      int64
	totalTokens                 int64
	observedTokens              int64
	lastModified                time.Time
	lastSize                    int64
	lastEventAt                 time.Time
	lastGrowthAt                time.Time
	threadID                    string
	parentThreadID              string
	workingDirectory            string
	startedAt                   time.Time
	agentName                   string
	currentModel                string
	modelSettings               SessionModelSettings
	currentServiceTier          string
	nextServiceTier             string
	currentTurnID               string
	nonRoot                     bool
	guardianReviewer            bool
	openAIProvider              bool
	subagentHistoryStartOrdinal *uint64
	modelCalls                  []LiveModelCall
	turnTimings                 []LiveTurnTiming
	attention                   sessionAttentionState
	compressed                  bool
	compressedInfo              os.FileInfo
	compressedTail              []byte
	compressedDigest            [32]byte
	exactUsage                  bool
	exactUsageUncertain         bool
	exactResponses              map[string]BenchmarkUsage
	exactConflicts              map[string]bool
	exactResponseOrder          []string
}

type pendingModelResolution struct {
	callSequence    uint64
	threadID        string
	turnID          string
	usage           BenchmarkUsage
	cumulativeTotal int64
	exact           bool
	reviewOrdinal   *uint64 // Only this exact response's adjacent checkpoint can attest plan use.
	localReview     bool    // No daemon model attribution is pending.
}

type sessionAttentionState int

const (
	sessionAttentionUnknown sessionAttentionState = iota
	sessionAttentionWorking
	sessionAttentionIdle
	sessionAttentionInput
	sessionAttentionApproval
	sessionAttentionFailed
)

type rolloutEvent struct {
	Timestamp time.Time `json:"timestamp"`
	Ordinal   *uint64   `json:"ordinal"`
	Type      string    `json:"type"`
	Payload   struct {
		Type string `json:"type"`
		Info *struct {
			TotalTokenUsage    rolloutTokenUsage `json:"total_token_usage"`
			LastTokenUsage     rolloutTokenUsage `json:"last_token_usage"`
			ModelContextWindow *int64            `json:"model_context_window"`
		} `json:"info"`
	} `json:"payload"`
}

type rolloutTokenUsage struct {
	schemaIssue           string
	InputTokens           *int64 `json:"input_tokens"`
	CachedInputTokens     *int64 `json:"cached_input_tokens"`
	CacheWriteInputTokens int64  `json:"cache_write_input_tokens"`
	OutputTokens          *int64 `json:"output_tokens"`
	ReasoningOutputTokens *int64 `json:"reasoning_output_tokens"`
	TotalTokens           *int64 `json:"total_tokens"`
}

func optionalRolloutTokens(value *int64) int64 {
	if value == nil {
		return 0
	}
	return *value
}

func (u rolloutTokenUsage) benchmarkUsage() BenchmarkUsage {
	return BenchmarkUsage{
		InputTokens:           optionalRolloutTokens(u.InputTokens),
		CachedInputTokens:     optionalRolloutTokens(u.CachedInputTokens),
		CacheWriteInputTokens: u.CacheWriteInputTokens,
		OutputTokens:          optionalRolloutTokens(u.OutputTokens),
		ReasoningOutputTokens: optionalRolloutTokens(u.ReasoningOutputTokens),
		TotalTokens:           optionalRolloutTokens(u.TotalTokens),
		schemaIssue:           u.schemaIssue,
	}
}

func (u *rolloutTokenUsage) complete() bool {
	return u != nil && u.InputTokens != nil && u.CachedInputTokens != nil &&
		u.OutputTokens != nil && u.ReasoningOutputTokens != nil && u.TotalTokens != nil
}

type rolloutModelEvent struct {
	Timestamp time.Time `json:"timestamp"`
	Ordinal   *uint64   `json:"ordinal"`
	Type      string    `json:"type"`
	Payload   struct {
		Model string `json:"model"`
	} `json:"payload"`
}

type rolloutTurnIdentityEvent struct {
	Timestamp time.Time `json:"timestamp"`
	Ordinal   *uint64   `json:"ordinal"`
	Type      string    `json:"type"`
	Payload   struct {
		Type   string `json:"type"`
		TurnID string `json:"turn_id"`
	} `json:"payload"`
}

type rolloutTurnEvent struct {
	Timestamp time.Time `json:"timestamp"`
	Ordinal   *uint64   `json:"ordinal"`
	Type      string    `json:"type"`
	Payload   struct {
		Type               string `json:"type"`
		CompletedAt        *int64 `json:"completed_at"`
		TimeToFirstTokenMS *int64 `json:"time_to_first_token_ms"`
	} `json:"payload"`
}

type rolloutAttentionEvent struct {
	Timestamp time.Time `json:"timestamp"`
	Ordinal   *uint64   `json:"ordinal"`
	Type      string    `json:"type"`
	Payload   struct {
		Type       string          `json:"type"`
		IsBlocking *bool           `json:"isBlocking"`
		Error      json.RawMessage `json:"error"`
		WillRetry  *bool           `json:"will_retry"`
		TurnID     string          `json:"turn_id"`
	} `json:"payload"`
}

type rolloutMetadata struct {
	ID                          string
	ParentThreadID              string
	WorkingDirectory            string
	StartedAt                   time.Time
	AgentName                   string
	NonRoot                     bool
	GuardianReviewer            bool
	OpenAIProvider              bool
	SubagentHistoryStartOrdinal *uint64
}

type rolloutMetadataEvent struct {
	Timestamp time.Time       `json:"timestamp"`
	Type      string          `json:"type"`
	Payload   json.RawMessage `json:"payload"`
}

func (c *rolloutCursor) setMetadata(m rolloutMetadata) {
	c.threadID, c.parentThreadID, c.workingDirectory = m.ID, m.ParentThreadID, m.WorkingDirectory
	c.startedAt, c.nonRoot, c.guardianReviewer = m.StartedAt, m.NonRoot, m.GuardianReviewer
	c.agentName = m.AgentName
	c.openAIProvider = m.OpenAIProvider
	c.subagentHistoryStartOrdinal = m.SubagentHistoryStartOrdinal
}

type rolloutMetadataPayload struct {
	ID                          string          `json:"id"`
	Timestamp                   time.Time       `json:"timestamp"`
	ParentThreadID              string          `json:"parent_thread_id"`
	WorkingDirectory            string          `json:"cwd"`
	Source                      json.RawMessage `json:"source"`
	ThreadSource                string          `json:"thread_source"`
	AgentNickname               string          `json:"agent_nickname"`
	AgentRole                   string          `json:"agent_role"`
	ModelProvider               json.RawMessage `json:"model_provider"`
	SubagentHistoryStartOrdinal *uint64         `json:"subagent_history_start_ordinal"`
}

// DefaultCodexHome follows the same CODEX_HOME convention as the Codex CLI.
func DefaultCodexHome() (string, error) {
	if configured := strings.TrimSpace(os.Getenv("CODEX_HOME")); configured != "" {
		return filepath.Clean(configured), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("find user home: %w", err)
	}
	return filepath.Join(home, ".codex"), nil
}

// NewLiveUsageReader creates a reader for a Codex home. An empty path resolves
// CODEX_HOME and then falls back to the current user's .codex directory.
func NewLiveUsageReader(codexHome string) (*LiveUsageReader, error) {
	if strings.TrimSpace(codexHome) == "" {
		var err error
		codexHome, err = DefaultCodexHome()
		if err != nil {
			return nil, err
		}
	}
	return &LiveUsageReader{
		SessionsRoot:    filepath.Join(codexHome, "sessions"),
		WriterLocksRoot: filepath.Join(codexHome, "thread-writer-locks"),
		statusProvider:  newSessionStatusProvider(codexHome),
	}, nil
}

// FetchTokenUsage discovers active rollout files and consumes only complete,
// newly appended JSONL records. The first call establishes baselines and never
// reports historical tokens as new activity.
func (r *LiveUsageReader) FetchTokenUsage(ctx context.Context) (LiveUsageSnapshot, error) {
	return r.fetchTokenUsage(ctx, false)
}

// FetchTokenUsageFresh forces a complete session discovery before consuming
// telemetry so a recently resumed rollout in an older date directory cannot
// be missed.
func (r *LiveUsageReader) FetchTokenUsageFresh(ctx context.Context) (LiveUsageSnapshot, error) {
	return r.fetchTokenUsage(ctx, true)
}

func (r *LiveUsageReader) fetchTokenUsage(ctx context.Context, forceFullDiscovery bool) (_ LiveUsageSnapshot, resultErr error) {
	defer func() {
		if resultErr != nil {
			diagnostics.Error("local-rollouts", "session telemetry refresh", resultErr, diagnostics.Fields{})
		}
	}()
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := contextErr(ctx); err != nil {
		return LiveUsageSnapshot{}, err
	}

	now := r.activityNow()
	if !r.initialized {
		if err := r.initialize(ctx, now); err != nil {
			return LiveUsageSnapshot{}, err
		}
	} else if forceFullDiscovery || now.Sub(r.lastDiscovery) >= discoveryEvery {
		full := forceFullDiscovery || now.Sub(r.lastFullDiscovery) >= fullDiscoveryEvery
		if err := r.discover(ctx, now, full); err != nil {
			return LiveUsageSnapshot{}, err
		}
	}

	exactStatuses := map[string]sessionRuntimeStatus(nil)
	var daemonCoverage map[string]string
	var names map[string]string
	var savedScope string
	r.daemonContexts = nil
	r.daemonProgress = nil
	r.daemonDirectories = nil
	r.daemonAttachments = nil
	r.daemonGoals = nil
	r.daemonReadStates = nil
	r.daemonResumed = nil
	r.daemonRuntime = nil
	appServerUp := false
	r.daemonSubscribedThreads = nil
	if r.statusProvider != nil {
		if daemonSnapshot, exact := r.statusProvider.Fetch(ctx, r.observedThreadIDs(now)); exact {
			appServerUp = true
			names, savedScope = daemonSnapshot.Names, daemonSnapshot.SavedScope
			exactStatuses = daemonSnapshot.Statuses
			r.daemonRuntime = exactStatuses
			r.daemonContexts = daemonSnapshot.Contexts
			r.daemonProgress = daemonSnapshot.Progress
			if len(daemonSnapshot.AnswerGuards) != 0 {
				for _, cursor := range r.files {
					cursor.inheritAnswerGuards(daemonSnapshot.AnswerGuards[cursor.threadID])
				}
			}
			daemonCoverage = daemonSnapshot.UsageCoverage
			r.daemonDirectories = daemonSnapshot.WorkingDirectories
			r.daemonAttachments = daemonSnapshot.AttachedThreads
			r.daemonGoals = daemonSnapshot.Goals
			r.daemonReadStates = daemonSnapshot.ReadStates
			r.daemonResumed = daemonSnapshot.ResumedThreads
			r.ingestResolvedModelObservations(daemonSnapshot.ModelObservations)
			r.daemonSubscribedThreads = daemonSnapshot.SubscribedThreads
		}
	}
	previousSequence := r.nextEventSequence
	r.reconcilePendingModelResolutions(func(p pendingModelResolution) bool {
		// Read newly appended checkpoints before finalising an unpaired review.
		return p.reviewOrdinal == nil || p.cumulativeTotal >= 0
	})

	var firstReadErr error
	readableFiles := 0
	for path, cursor := range r.files {
		if err := contextErr(ctx); err != nil {
			return LiveUsageSnapshot{}, err
		}
		if cursor.compressed {
			info, err := os.Stat(path)
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			if err == nil {
				err = r.restoreCompressedCursor(ctx, path, info, cursor)
			}
			if err != nil {
				diagnostics.Error("local-rollouts", "restore compressed rollout", err, diagnostics.Fields{Path: path, Session: cursor.threadID})
				if firstReadErr == nil {
					firstReadErr = err
				}
				continue
			}
			cursor = r.files[path]
		}
		_, resumed := r.daemonResumed[cursor.threadID]
		if !resumed && now.Sub(cursor.activityTime()) > activeRolloutHorizon {
			continue
		}
		if err := r.consume(path, cursor); err != nil {
			if errors.Is(err, os.ErrNotExist) {
				if info, compressedErr := os.Stat(path + ".zst"); compressedErr == nil {
					if compressedErr = r.addCompressedFile(ctx, path+".zst", info); compressedErr != nil {
						diagnostics.Error("local-rollouts", "read compressed rollout", compressedErr, diagnostics.Fields{Path: path + ".zst", Session: cursor.threadID})
						r.discoveryCoverageIssue = "compressed rollout history could not be verified"
						if firstReadErr == nil {
							firstReadErr = compressedErr
						}
					}
					continue
				}
				delete(r.files, path)
				continue
			}
			if firstReadErr == nil {
				firstReadErr = err
			}
			diagnostics.Error("local-rollouts", "read rollout", err, diagnostics.Fields{Path: path, Session: cursor.threadID})
			continue
		}
		readableFiles++
	}
	if firstReadErr != nil && readableFiles == 0 {
		return LiveUsageSnapshot{}, fmt.Errorf("read local Codex token telemetry: %w", firstReadErr)
	}
	r.reconcilePendingModelResolutions(func(p pendingModelResolution) bool {
		// A local review and its checkpoint usually arrive in one read. If
		// split across polls, allow one more read, then fail closed as usual.
		return p.reviewOrdinal != nil && (p.callSequence <= previousSequence || p.localReview && p.cumulativeTotal >= 0)
	})

	liveWriters, writerLocksSupported := r.liveWriterThreads()
	sessions, activeSessions, sessionWorking := r.sessionSnapshots(now, liveWriters, writerLocksSupported, exactStatuses)
	r.refreshSessionNames()
	for i := range sessions {
		sessions[i].Name = r.sessionNames[sessions[i].ID]
		if name, ok := names[sessions[i].ID]; ok {
			sessions[i].Name = name
		}
	}
	coverageIssue := r.usageCoverage(ctx, sessions, daemonCoverage)
	if firstReadErr != nil {
		coverageIssue = "local response telemetry could not be completely read"
	}
	codexStatusKnown, codexUp, codexWorking := codexRuntimeHealth(
		appServerUp, len(liveWriters) > 0, sessionWorking, writerLocksSupported,
	)
	return LiveUsageSnapshot{
		TotalTokens: r.totalTokens, LastActivity: r.lastActivity,
		SavedScope:   savedScope,
		SessionCount: activeSessions, Sessions: sessions,
		CodexStatusKnown: codexStatusKnown,
		CodexUp:          codexUp,
		CodexWorking:     codexWorking,
		APIEqUSD:         r.apiEqUSD, APIEqPricedCalls: r.apiEqPricedCalls,
		APIEqUnpricedCalls:          r.apiEqUnknownCalls,
		APIEqMissingUsageCalls:      r.apiEqMissingUsageCalls,
		APIEqInconsistentUsageCalls: r.apiEqInconsistentUsageCalls,
		APIEqAccountingAdjustments:  r.apiEqAccountingAdjustments,
		APIEqPendingCalls:           int64(len(r.pendingModelResolutions)),
		APIEqTierPremiumUSD:         r.apiEqTierPremiumUSD,
		APIEqUnknownTierCalls:       r.apiEqUnknownTierCalls,
		APIEqDiagnostics:            append([]APIEqDiagnostic(nil), r.apiEqDiagnostics...),
		APIEqCoverageIssue:          coverageIssue,
	}, nil
}

// codexRuntimeHealth combines the optional shared app-server heartbeat with
// locally held writer locks and reconciled session state. A held lock
// establishes that Codex is healthy without implying that its session is
// working. An unavailable optional socket alone is not evidence that Codex is
// down.
func codexRuntimeHealth(appServerUp, liveWriter, sessionWorking, writerLocksSupported bool) (known, up, working bool) {
	working = sessionWorking
	up = appServerUp || liveWriter || working
	known = up || writerLocksSupported
	return known, up, working
}

func (r *LiveUsageReader) observedThreadIDs(now time.Time) []string {
	seen := make(map[string]struct{}, len(r.files))
	threadIDs := make([]string, 0, len(r.files))
	for _, cursor := range r.files {
		if cursor.threadID == "" || now.Sub(cursor.activityTime()) > activeRolloutHorizon {
			continue
		}
		if _, ok := seen[cursor.threadID]; ok {
			continue
		}
		seen[cursor.threadID] = struct{}{}
		threadIDs = append(threadIDs, cursor.threadID)
	}
	return threadIDs
}

func (r *LiveUsageReader) initialize(ctx context.Context, now time.Time) error {
	r.startedAt = now
	r.files = make(map[string]*rolloutCursor)
	if err := r.discover(ctx, now, true); err != nil {
		return err
	}
	r.initialized = true
	return nil
}

func (r *LiveUsageReader) discover(ctx context.Context, now time.Time, full bool) error {
	if full {
		r.discoveryCoverageIssue = ""
	}
	roots := []string{r.SessionsRoot}
	if !full {
		roots = roots[:0]
		for _, day := range []time.Time{now, now.Add(-24 * time.Hour)} {
			root := filepath.Join(r.SessionsRoot, day.Format("2006"), day.Format("01"), day.Format("02"))
			roots = append(roots, root)
		}
	}
	var firstFileErr error
	for _, root := range roots {
		err := filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
			if walkErr != nil {
				if errors.Is(walkErr, os.ErrNotExist) {
					return nil
				}
				if path == root {
					return walkErr
				}
				if firstFileErr == nil {
					firstFileErr = walkErr
				}
				return nil
			}
			if err := contextErr(ctx); err != nil {
				return err
			}
			if entry.IsDir() || entry.Type()&os.ModeSymlink != 0 || (!isRolloutFile(entry.Name()) && !isCompressedRolloutFile(entry.Name())) {
				return nil
			}
			info, err := entry.Info()
			if err != nil {
				if firstFileErr == nil {
					firstFileErr = err
				}
				return nil
			}
			if isCompressedRolloutFile(entry.Name()) {
				if err := r.addCompressedFile(ctx, path, info); err != nil {
					r.discoveryCoverageIssue = "compressed rollout history could not be verified"
					if firstFileErr == nil {
						firstFileErr = err
					}
				}
				return nil
			}
			if cursor, exists := r.files[path]; exists {
				if cursor.compressed {
					return r.restoreCompressedCursor(ctx, path, info, cursor)
				}
				cursor.observeFile(info, r.activityNow())
				return nil
			}
			if err := r.addFile(ctx, path, info); err != nil {
				if firstFileErr == nil {
					firstFileErr = err
				}
			}
			return nil
		})
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("discover local Codex sessions: %w", err)
		}
	}
	if firstFileErr != nil && len(r.files) == 0 {
		return fmt.Errorf("read local Codex session telemetry: %w", firstFileErr)
	}
	r.lastDiscovery = now
	if full {
		r.lastFullDiscovery = now
	}
	return nil
}

func (r *LiveUsageReader) addFile(ctx context.Context, path string, info os.FileInfo) error {
	metadata, err := readRolloutMetadata(path)
	if err != nil {
		return err
	}
	cursor := &rolloutCursor{lastModified: info.ModTime(), lastSize: info.Size()}
	cursor.setMetadata(metadata)
	if err := cursor.bootstrapActivity(ctx, path, info.Size(), r.activityNow()); err != nil {
		return err
	}
	// Both bootstrap scans reject late failures from older turns. Establish
	// their turn scope first, including when discovery finds a new rollout.
	turnID, err := latestRolloutTurnID(path, cursor)
	if err != nil {
		return err
	}
	cursor.currentTurnID = turnID
	if r.activityNow().Sub(cursor.activityTime()) <= activeRolloutHorizon {
		attention, err := latestSessionAttention(path, cursor)
		if err != nil {
			return err
		}
		cursor.attention = attention
		cursor.preview = latestSessionContext(path, cursor)
	}
	// A new rollout filename can be a reverted/replaced history of an existing
	// thread, not a new thread. Its copied responses are a baseline, not spend.
	existingThread := false
	if r.initialized && cursor.threadID != "" {
		for _, known := range r.files {
			if known.threadID == cursor.threadID {
				existingThread = true
				break
			}
		}
	}
	if !r.initialized || existingThread || !rolloutCreatedAfter(path, r.startedAt) {
		model, modelErr := latestRolloutModel(path, cursor)
		if modelErr != nil {
			return modelErr
		}
		cursor.currentModel = model
		total, err := latestTokenTotal(path)
		if err != nil {
			return err
		}
		cursor.totalTokens = total
		baseline, err := restoreExactUsageBaseline(path, cursor, info.Size())
		if err != nil {
			return err
		}
		cursor.offset = baseline
		if existingThread {
			r.apiEqAccountingAdjustments++
		}
	}
	// Replacing this path changes the historical baseline, not the activity
	// already observed by this process. Keep it only for the same thread.
	if previous := r.files[path]; previous != nil && cursor.threadID != "" && previous.threadID == cursor.threadID {
		cursor.inheritAnswerGuards(previous.answers)
		cursor.observedTokens, cursor.modelCalls, cursor.turnTimings = previous.observedTokens, previous.modelCalls, previous.turnTimings
		cursor.lastGrowthAt = previous.lastGrowthAt
	}
	r.files[path] = cursor
	return nil
}

func (r *LiveUsageReader) consume(path string, cursor *rolloutCursor) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return err
	}
	cursor.observeFile(info, r.activityNow())
	if info.Size() < cursor.offset {
		total, latestErr := latestTokenTotal(path)
		if latestErr != nil {
			return latestErr
		}
		// Rebuild settings without letting old model/tier values seed the
		// backwards scan. Commit only after a successful read, so IO failures
		// can be retried without advancing the cursor past the replacement.
		restored := *cursor
		restored.modelSettings = SessionModelSettings{}
		restored.currentModel, restored.currentServiceTier, restored.nextServiceTier = "", "", ""
		model, modelErr := latestRolloutModel(path, &restored)
		if modelErr != nil {
			return modelErr
		}
		cursor.modelSettings = restored.modelSettings
		cursor.currentModel = model
		cursor.currentServiceTier, cursor.nextServiceTier = restored.currentServiceTier, restored.nextServiceTier
		cursor.offset = info.Size()
		cursor.totalTokens = total
		turnID, turnErr := latestRolloutTurnID(path, cursor)
		if turnErr != nil {
			return turnErr
		}
		cursor.currentTurnID = turnID
		attention, attentionErr := latestSessionAttention(path, cursor)
		if attentionErr != nil {
			return attentionErr
		}
		cursor.attention = attention
		cursor.preview = latestSessionContext(path, cursor)
		baseline, err := restoreExactUsageBaseline(path, cursor, info.Size())
		if err != nil {
			return err
		}
		cursor.offset = baseline
		return nil
	}
	if info.Size() == cursor.offset {
		return nil
	}
	if _, err := file.Seek(cursor.offset, io.SeekStart); err != nil {
		return err
	}
	reader := bufio.NewReader(file)
	for {
		line, readErr := reader.ReadBytes('\n')
		if len(line) > 0 && line[len(line)-1] == '\n' {
			cursor.offset += int64(len(line))
			cursor.observeEvent(line, r.activityNow())
			if settings, ordinal, at, ok := rolloutSessionSettingsRecord(line, cursor.modelSettings); ok &&
				tokenRecordIsOwned(ordinal, cursor.subagentHistoryStartOrdinal, at, cursor.nonRoot, cursor.startedAt) {
				cursor.modelSettings = settings
			}
			if preview, ok := rolloutContextRecord(line, cursor); ok {
				cursor.preview = preview
			}
			if turnID, ordinal, at, ok := rolloutTurnIDRecord(line); ok &&
				tokenRecordIsOwned(ordinal, cursor.subagentHistoryStartOrdinal, at, cursor.nonRoot, cursor.startedAt) {
				cursor.currentTurnID = turnID
			}
			if tier, ordinal, at, ok := rolloutTierRecord(line); ok &&
				tokenRecordIsOwned(ordinal, cursor.subagentHistoryStartOrdinal, at, cursor.nonRoot, cursor.startedAt) {
				cursor.nextServiceTier = tier
			}
			if model, ordinal, at, ok := rolloutModelRecord(line); ok &&
				tokenRecordIsOwned(ordinal, cursor.subagentHistoryStartOrdinal, at, cursor.nonRoot, cursor.startedAt) {
				cursor.currentModel = model
				cursor.currentServiceTier = cursor.nextServiceTier
			}
			if attention, ordinal, at, ok := sessionAttentionRecord(line, cursor.currentTurnID); ok &&
				tokenRecordIsOwned(ordinal, cursor.subagentHistoryStartOrdinal, at, cursor.nonRoot, cursor.startedAt) {
				cursor.attention = attention
			}
			if record, ok := exactUsageRecord(line); ok {
				r.consumeExactUsage(cursor, record)
			}
			if record, ok := tokenUsageRecord(line); ok {
				if cursor.planReviewCandidate() && record.completeUsage && !record.contextWindowFill && validateBenchmarkUsage(record.usage) == "" {
					record.planCheckpoint = reportsChatGPTQuota(line)
				}
				if cursor.exactUsage || cursor.exactUsageUncertain {
					if tokenRecordIsOwned(record.ordinal, cursor.subagentHistoryStartOrdinal, record.at, cursor.nonRoot, cursor.startedAt) {
						r.attachExactCheckpoint(cursor, record)
						if cursor.exactUsageUncertain && record.total != cursor.totalTokens {
							r.apiEqMissingUsageCalls++
							r.rememberCallIssue(LiveModelCall{At: record.at, SessionID: cursor.threadID, Model: cursor.currentModel, RequestedServiceTier: cursor.currentServiceTier, Effort: cursor.modelSettings.ReasoningEffort, UsageSource: "rollout mode discovery", issueKind: UsageIssueMissing, APIEqIssue: "historical scan exceeded 4 MiB without establishing response usage mode; context snapshots cannot be billed until an exact response record arrives"})
						}
					}
					cursor.totalTokens = record.total
					continue
				}
				if !tokenRecordIsOwned(record.ordinal, cursor.subagentHistoryStartOrdinal, record.at, cursor.nonRoot, cursor.startedAt) {
					// Legacy child rollouts copy the parent's cumulative token
					// events. Preserve the latest inherited value as the child's
					// counter baseline without reporting it as new usage.
					cursor.totalTokens = record.total
					continue
				}
				// Codex fills its context counter after ContextWindowExceeded. This
				// exact, complete zero-breakdown shape is bookkeeping, not a
				// response. Rebase the cursor without adding tokens or a graph
				// pulse; the separate counter makes quota learning restart safely.
				if record.contextWindowFill && record.usage.TotalTokens == max(record.total-cursor.totalTokens, 0) {
					if record.total != cursor.totalTokens {
						r.apiEqAccountingAdjustments++
					}
					cursor.totalTokens = record.total
					continue
				}
				if record.total >= cursor.totalTokens {
					delta := record.total - cursor.totalTokens
					r.totalTokens += delta
					cursor.observedTokens += delta
					if delta > 0 {
						timestampEstimated := record.at.IsZero()
						if record.at.IsZero() {
							record.at = time.Now()
						}
						if record.at.After(r.lastActivity) {
							r.lastActivity = record.at
						}
						r.nextEventSequence++
						model := cursor.currentModel
						pricingUsage := record.usage
						usageMatchesDelta := record.usageAvailable && record.usage.TotalTokens == delta && validateBenchmarkUsage(record.usage) == ""
						_, daemonSubscribed := r.daemonSubscribedThreads[cursor.threadID]
						resolutionPending := daemonSubscribed && cursor.threadID != "" && cursor.currentTurnID != ""
						resolved := false
						if usageMatchesDelta {
							if observation, ok := r.takeResolvedModelObservation(cursor.threadID, cursor.currentTurnID, record.usage, record.total); ok {
								model, pricingUsage, resolved = observation.Model, observation.Usage, true
							}
						}
						resolutionDeferred := usageMatchesDelta && resolutionPending && !resolved
						call := LiveModelCall{
							Sequence: r.nextEventSequence, At: record.at, OutputTokens: record.outputTokens,
							timestampEstimated: timestampEstimated,
							OutputAvailable:    record.outputKnown, Model: model,
							planReviewEvidence:   record.planCheckpoint,
							RequestedServiceTier: cursor.currentServiceTier,
							SessionID:            cursor.threadID, TurnID: cursor.currentTurnID, Effort: cursor.modelSettings.ReasoningEffort, UsageSource: "legacy token snapshot", ModelBasis: "requested",
						}
						if resolved {
							call.ModelBasis = "live reroute"
						}
						if usageMatchesDelta && (!resolutionPending || resolved) {
							r.finalizeCallPricing(&call, pricingUsage)
						} else if !resolutionDeferred {
							call.apiEqFinalized = true
							if !record.usageAvailable {
								call.APIEqIssue = "missing response input/output usage"
								call.issueKind = UsageIssueMissing
								r.apiEqMissingUsageCalls++
							} else {
								call.issueKind = UsageIssueInconsistent
								call.APIEqIssue = validateBenchmarkUsage(record.usage)
								if call.APIEqIssue == "" {
									call.APIEqIssue = "cumulative token increase does not match last response usage"
								}
								r.apiEqInconsistentUsageCalls++
							}
						}
						if call.apiEqFinalized && call.APIEqIssue != "" {
							r.rememberCallIssue(call)
						}
						cursor.modelCalls = appendBounded(cursor.modelCalls, call, telemetryHistoryMax)
						if resolutionDeferred {
							r.pendingModelResolutions = append(r.pendingModelResolutions, pendingModelResolution{
								callSequence: call.Sequence, threadID: cursor.threadID,
								turnID: cursor.currentTurnID, usage: record.usage, cumulativeTotal: record.total,
							})
						}
					}
				}
				cursor.totalTokens = record.total
			}
			if timing, available, ordinal, at, ok := turnTimingRecord(line); ok &&
				tokenRecordIsOwned(ordinal, cursor.subagentHistoryStartOrdinal, at, cursor.nonRoot, cursor.startedAt) {
				r.nextEventSequence++
				cursor.turnTimings = appendBounded(cursor.turnTimings, LiveTurnTiming{
					Sequence: r.nextEventSequence, At: at, TimeToFirstToken: timing, Available: available,
				}, telemetryHistoryMax)
			}
		}
		if readErr != nil {
			if errors.Is(readErr, io.EOF) {
				return nil
			}
			return readErr
		}
	}
}

func rolloutTurnIDRecord(line []byte) (string, *uint64, time.Time, bool) {
	if !bytes.Contains(line, []byte(`"turn_id"`)) {
		return "", nil, time.Time{}, false
	}
	var event rolloutTurnIdentityEvent
	if json.Unmarshal(line, &event) != nil {
		return "", nil, time.Time{}, false
	}
	if (event.Type != "event_msg" || (event.Payload.Type != "task_started" && event.Payload.Type != "turn_started")) &&
		event.Type != "turn_context" {
		return "", nil, time.Time{}, false
	}
	turnID := strings.TrimSpace(event.Payload.TurnID)
	return turnID, event.Ordinal, event.Timestamp, turnID != ""
}

func (r *LiveUsageReader) ingestResolvedModelObservations(observations []resolvedModelObservation) {
	for _, observation := range observations {
		if observation.Sequence <= r.daemonObservationSequence {
			continue
		}
		r.daemonObservationSequence = observation.Sequence
		r.resolvedObservations = appendBounded(r.resolvedObservations, observation, telemetryHistoryMax)
	}
}

func (r *LiveUsageReader) reconcilePendingModelResolutions(ready func(pendingModelResolution) bool) {
	remaining := r.pendingModelResolutions[:0]
	for _, pending := range r.pendingModelResolutions {
		if ready != nil && !ready(pending) {
			remaining = append(remaining, pending)
			continue
		}
		call := r.modelCall(pending.callSequence)
		if call == nil {
			// The response aged out before model resolution; the loss is a
			// usage-coverage issue, not evidence of an unsupported model.
			r.apiEqMissingUsageCalls++
			source := "legacy token snapshot"
			if pending.exact {
				source = "exact response"
			}
			r.rememberCallIssue(LiveModelCall{SessionID: pending.threadID, TurnID: pending.turnID, UsageSource: source, issueKind: UsageIssueMissing, APIEqIssue: "response aged out before model resolution"})
			continue
		}
		if call.apiEqFinalized {
			continue
		}
		observation, ok := r.takeResolvedModelObservation(pending.threadID, pending.turnID, pending.usage, pending.cumulativeTotal)
		if !ok && pending.exact && pending.cumulativeTotal < 0 {
			observation, ok = r.takeUniqueExactModelObservation(pending.threadID, pending.turnID, pending.usage)
		}
		pricingUsage := pending.usage
		if ok {
			call.Model = observation.Model
			call.ModelBasis = "live reroute"
			pricingUsage = observation.Usage
		}
		r.finalizeCallPricing(call, pricingUsage)
		if call.APIEqIssue != "" {
			r.rememberCallIssue(*call)
		}
	}
	if len(remaining) == 0 {
		r.pendingModelResolutions = nil
		return
	}
	clear(r.pendingModelResolutions[len(remaining):])
	r.pendingModelResolutions = remaining
}

func (r *LiveUsageReader) takeResolvedModelObservation(threadID, turnID string, usage BenchmarkUsage, cumulativeTotal int64) (resolvedModelObservation, bool) {
	for index, observation := range r.resolvedObservations {
		if observation.ThreadID != threadID || observation.TurnID != turnID ||
			observation.CumulativeTotal != cumulativeTotal || !sameBenchmarkUsage(observation.Usage, usage) {
			continue
		}
		r.resolvedObservations = append(r.resolvedObservations[:index], r.resolvedObservations[index+1:]...)
		return observation, true
	}
	return resolvedModelObservation{}, false
}

func (r *LiveUsageReader) modelCall(sequence uint64) *LiveModelCall {
	for _, cursor := range r.files {
		for index := range cursor.modelCalls {
			if cursor.modelCalls[index].Sequence == sequence {
				return &cursor.modelCalls[index]
			}
		}
	}
	return nil
}

func sameBenchmarkUsage(left, right BenchmarkUsage) bool {
	return left.TotalTokens == right.TotalTokens &&
		left.InputTokens == right.InputTokens &&
		left.CachedInputTokens == right.CachedInputTokens &&
		left.CacheWriteInputTokens == right.CacheWriteInputTokens &&
		left.OutputTokens == right.OutputTokens &&
		left.ReasoningOutputTokens == right.ReasoningOutputTokens
}

func latestSessionAttention(path string, cursor *rolloutCursor) (sessionAttentionState, error) {
	file, err := os.Open(path)
	if err != nil {
		return sessionAttentionUnknown, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return sessionAttentionUnknown, err
	}
	const chunkSize = int64(64 * 1024)
	position := info.Size()
	var carry []byte
	for position > 0 {
		readSize := min(chunkSize, position)
		position -= readSize
		chunk := make([]byte, int(readSize))
		if _, err := file.ReadAt(chunk, position); err != nil && !errors.Is(err, io.EOF) {
			return sessionAttentionUnknown, err
		}
		data := make([]byte, 0, len(chunk)+len(carry))
		data = append(data, chunk...)
		data = append(data, carry...)
		lines := bytes.Split(data, []byte{'\n'})
		firstComplete := 1
		if position == 0 {
			firstComplete = 0
		}
		for index := len(lines) - 1; index >= firstComplete; index-- {
			attention, ordinal, at, ok := sessionAttentionRecord(lines[index], cursor.currentTurnID)
			if ok && tokenRecordIsOwned(ordinal, cursor.subagentHistoryStartOrdinal, at, cursor.nonRoot, cursor.startedAt) {
				return attention, nil
			}
		}
		carry = append(carry[:0], lines[0]...)
	}
	return sessionAttentionUnknown, nil
}

func sessionAttentionRecord(line []byte, currentTurnID string) (sessionAttentionState, *uint64, time.Time, bool) {
	if !bytes.Contains(line, []byte(`"event_msg"`)) && !bytes.Contains(line, []byte(`"response_item"`)) {
		return sessionAttentionUnknown, nil, time.Time{}, false
	}
	var event rolloutAttentionEvent
	if json.Unmarshal(line, &event) != nil {
		return sessionAttentionUnknown, nil, time.Time{}, false
	}
	if event.Type == "response_item" && event.Payload.Type == "function_call_output" {
		return sessionAttentionWorking, event.Ordinal, event.Timestamp, true
	}
	if event.Type != "event_msg" {
		return sessionAttentionUnknown, nil, time.Time{}, false
	}
	if (event.Payload.Type == "error" || event.Payload.Type == "task_complete" || event.Payload.Type == "turn_complete") && currentTurnID != "" && event.Payload.TurnID != "" && currentTurnID != event.Payload.TurnID {
		return sessionAttentionUnknown, nil, time.Time{}, false
	}
	switch event.Payload.Type {
	case "request_user_input":
		if event.Payload.IsBlocking == nil || *event.Payload.IsBlocking {
			return sessionAttentionInput, event.Ordinal, event.Timestamp, true
		}
	case "exec_approval_request", "apply_patch_approval_request", "request_permissions", "elicitation_request":
		return sessionAttentionApproval, event.Ordinal, event.Timestamp, true
	case "task_complete", "turn_complete":
		if len(event.Payload.Error) > 0 && string(event.Payload.Error) != "null" {
			return sessionAttentionFailed, event.Ordinal, event.Timestamp, true
		}
		return sessionAttentionIdle, event.Ordinal, event.Timestamp, true
	case "error":
		if event.Payload.WillRetry != nil && *event.Payload.WillRetry {
			break
		}
		var raw struct {
			Payload json.RawMessage `json:"payload"`
		}
		if json.Unmarshal(line, &raw) == nil && failureAffectsTurn(sessionFailureContext(SessionContext{}, raw.Payload)) {
			return sessionAttentionFailed, event.Ordinal, event.Timestamp, true
		}
	case "task_started", "turn_started", "user_message", "exec_command_begin", "dynamic_tool_call_response":
		return sessionAttentionWorking, event.Ordinal, event.Timestamp, true
	}
	return sessionAttentionUnknown, nil, time.Time{}, false
}

// appendBounded keeps insertion order while discarding the oldest values. The
// reslice reuses the existing backing array until its remaining capacity is
// exhausted, avoiding a full allocation and copy for every value after limit.
func appendBounded[T any](history []T, value T, limit int) []T {
	history = append(history, value)
	if limit > 0 && len(history) > limit {
		history = history[len(history)-limit:]
	}
	return history
}

func latestTokenTotal(path string) (int64, error) {
	file, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return 0, err
	}
	const chunkSize = int64(64 * 1024)
	position := info.Size()
	var carry []byte
	for position > 0 {
		readSize := min(chunkSize, position)
		position -= readSize
		chunk := make([]byte, int(readSize))
		if _, err := file.ReadAt(chunk, position); err != nil && !errors.Is(err, io.EOF) {
			return 0, err
		}
		data := make([]byte, 0, len(chunk)+len(carry))
		data = append(data, chunk...)
		data = append(data, carry...)
		lines := bytes.Split(data, []byte{'\n'})
		firstComplete := 1
		if position == 0 {
			firstComplete = 0
		}
		for index := len(lines) - 1; index >= firstComplete; index-- {
			if total, _, _, ok := tokenTotalRecord(lines[index]); ok {
				return total, nil
			}
		}
		carry = append(carry[:0], lines[0]...)
	}
	return 0, nil
}

func tokenTotal(line []byte) (int64, time.Time, bool) {
	total, at, _, ok := tokenTotalRecord(line)
	return total, at, ok
}

func tokenTotalRecord(line []byte) (int64, time.Time, *uint64, bool) {
	record, ok := tokenUsageRecord(line)
	return record.total, record.at, record.ordinal, ok
}

type rolloutTokenRecord struct {
	planCheckpoint    bool
	completeUsage     bool
	usageAvailable    bool
	contextWindowFill bool
	total             int64
	outputTokens      int64
	outputKnown       bool
	usage             BenchmarkUsage
	at                time.Time
	ordinal           *uint64
}

func tokenUsageRecord(line []byte) (rolloutTokenRecord, bool) {
	if !bytes.Contains(line, []byte("token_count")) {
		return rolloutTokenRecord{}, false
	}
	var event rolloutEvent
	if json.Unmarshal(line, &event) != nil || event.Type != "event_msg" ||
		event.Payload.Type != "token_count" || event.Payload.Info == nil {
		return rolloutTokenRecord{}, false
	}
	info := event.Payload.Info
	// An absent cumulative counter is unknown, not a reset to zero. Reject it
	// before either live consumption or historical/inherited baseline scans.
	if info.TotalTokenUsage.TotalTokens == nil {
		return rolloutTokenRecord{}, false
	}
	lastUsage := info.LastTokenUsage.benchmarkUsage()
	outputKnown := info.LastTokenUsage.OutputTokens != nil
	// Require every core token field in both breakdowns. Missing legacy
	// telemetry must never be mistaken for Codex's synthetic full-context event.
	zeroClasses := func(u rolloutTokenUsage) bool {
		return u.schemaIssue == "" && u.InputTokens != nil && *u.InputTokens == 0 &&
			u.OutputTokens != nil && *u.OutputTokens == 0 &&
			u.CachedInputTokens != nil && *u.CachedInputTokens == 0 &&
			u.ReasoningOutputTokens != nil && *u.ReasoningOutputTokens == 0 &&
			u.TotalTokens != nil && u.CacheWriteInputTokens == 0
	}
	contextFill := info.ModelContextWindow != nil && *info.ModelContextWindow > 0 &&
		*info.TotalTokenUsage.TotalTokens == *info.ModelContextWindow &&
		zeroClasses(info.TotalTokenUsage) && zeroClasses(info.LastTokenUsage)
	return rolloutTokenRecord{
		completeUsage:     info.LastTokenUsage.complete(),
		usageAvailable:    info.LastTokenUsage.InputTokens != nil && outputKnown,
		contextWindowFill: contextFill,
		total:             *info.TotalTokenUsage.TotalTokens,
		outputTokens:      lastUsage.OutputTokens, outputKnown: outputKnown,
		usage: lastUsage,
		at:    event.Timestamp, ordinal: event.Ordinal,
	}, true
}

func rolloutModelRecord(line []byte) (string, *uint64, time.Time, bool) {
	if !bytes.Contains(line, []byte(`"turn_context"`)) {
		return "", nil, time.Time{}, false
	}
	var event rolloutModelEvent
	if json.Unmarshal(line, &event) != nil {
		return "", nil, time.Time{}, false
	}
	if event.Type == "turn_context" && strings.TrimSpace(event.Payload.Model) != "" {
		return strings.TrimSpace(event.Payload.Model), event.Ordinal, event.Timestamp, true
	}
	return "", nil, time.Time{}, false
}

// latestRolloutModel also restores the settings before the latest turn context
// and any later settings queued for the next turn. It scans backward in chunks
// because a long-running session can retain the same tier across many turns.
// Once the model is known, search up to 4 MiB of older chunks for tier evidence.
// Otherwise leave it unknown rather than rescanning gigabytes of old sessions.
func latestRolloutModel(path string, cursor *rolloutCursor) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return "", err
	}
	const chunkSize = int64(64 * 1024)
	position := info.Size()
	var carry []byte
	modelFound := ""
	var tierSearchStart int64
	for position > 0 {
		readSize := min(chunkSize, position)
		position -= readSize
		chunk := make([]byte, int(readSize))
		if _, err := file.ReadAt(chunk, position); err != nil && !errors.Is(err, io.EOF) {
			return "", err
		}
		data := make([]byte, 0, len(chunk)+len(carry))
		data = append(data, chunk...)
		data = append(data, carry...)
		lines := bytes.Split(data, []byte{'\n'})
		firstComplete := 1
		if position == 0 {
			firstComplete = 0
		}
		for index := len(lines) - 1; index >= firstComplete; index-- {
			if settings, ordinal, at, ok := rolloutSessionSettingsRecord(lines[index], SessionModelSettings{}); ok &&
				tokenRecordIsOwned(ordinal, cursor.subagentHistoryStartOrdinal, at, cursor.nonRoot, cursor.startedAt) {
				if cursor.modelSettings.Model == "" {
					cursor.modelSettings = settings
				} else if cursor.modelSettings.ServiceTier == "" && settings.ServiceTier != "" {
					cursor.modelSettings.ServiceTier = settings.ServiceTier
				}
			}
			if tier, ordinal, at, ok := rolloutTierRecord(lines[index]); ok &&
				tokenRecordIsOwned(ordinal, cursor.subagentHistoryStartOrdinal, at, cursor.nonRoot, cursor.startedAt) {
				if cursor.nextServiceTier == "" {
					cursor.nextServiceTier = tier
				}
				if modelFound != "" {
					cursor.currentServiceTier = tier
					return modelFound, nil
				}
			}
			if model, ordinal, at, ok := rolloutModelRecord(lines[index]); ok &&
				tokenRecordIsOwned(ordinal, cursor.subagentHistoryStartOrdinal, at, cursor.nonRoot, cursor.startedAt) {
				if modelFound == "" {
					modelFound = model
					// Records after this context must not consume its tier budget.
					tierSearchStart = position
				}
			}
		}
		carry = append(carry[:0], lines[0]...)
		if modelFound != "" && tierSearchStart-position >= 4*1024*1024 {
			break
		}
	}
	return modelFound, nil
}

func latestRolloutTurnID(path string, cursor *rolloutCursor) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return "", err
	}
	const chunkSize = int64(64 * 1024)
	position := info.Size()
	var carry []byte
	for position > 0 {
		readSize := min(chunkSize, position)
		position -= readSize
		chunk := make([]byte, int(readSize))
		if _, err := file.ReadAt(chunk, position); err != nil && !errors.Is(err, io.EOF) {
			return "", err
		}
		data := make([]byte, 0, len(chunk)+len(carry))
		data = append(data, chunk...)
		data = append(data, carry...)
		lines := bytes.Split(data, []byte{'\n'})
		firstComplete := 1
		if position == 0 {
			firstComplete = 0
		}
		for index := len(lines) - 1; index >= firstComplete; index-- {
			if turnID, ordinal, at, ok := rolloutTurnIDRecord(lines[index]); ok &&
				tokenRecordIsOwned(ordinal, cursor.subagentHistoryStartOrdinal, at, cursor.nonRoot, cursor.startedAt) {
				return turnID, nil
			}
		}
		carry = append(carry[:0], lines[0]...)
	}
	return "", nil
}

func turnTimingRecord(line []byte) (time.Duration, bool, *uint64, time.Time, bool) {
	if !bytes.Contains(line, []byte("task_complete")) && !bytes.Contains(line, []byte("turn_complete")) {
		return 0, false, nil, time.Time{}, false
	}
	var event rolloutTurnEvent
	if json.Unmarshal(line, &event) != nil || event.Type != "event_msg" ||
		(event.Payload.Type != "task_complete" && event.Payload.Type != "turn_complete") {
		return 0, false, nil, time.Time{}, false
	}
	at := event.Timestamp
	if at.IsZero() && event.Payload.CompletedAt != nil {
		at = time.Unix(*event.Payload.CompletedAt, 0)
	}
	if event.Payload.TimeToFirstTokenMS == nil || *event.Payload.TimeToFirstTokenMS < 0 {
		return 0, false, event.Ordinal, at, true
	}
	return time.Duration(*event.Payload.TimeToFirstTokenMS) * time.Millisecond, true, event.Ordinal, at, true
}

func tokenRecordIsOwned(ordinal, boundary *uint64, at time.Time, nonRoot bool, startedAt time.Time) bool {
	if boundary == nil {
		return !nonRoot || startedAt.IsZero() || at.IsZero() || !at.Before(startedAt)
	}
	return ordinal != nil && *ordinal >= *boundary
}

func readRolloutMetadata(path string) (rolloutMetadata, error) {
	file, err := os.Open(path)
	if err != nil {
		return rolloutMetadata{}, err
	}
	defer file.Close()

	reader := bufio.NewReader(file)
	for record := 0; record < 64; record++ {
		line, readErr := reader.ReadBytes('\n')
		if metadata, ok := rolloutMetadataRecord(line); ok {
			return metadata, nil
		}
		if readErr != nil {
			if errors.Is(readErr, io.EOF) {
				break
			}
			return rolloutMetadata{}, readErr
		}
	}
	return rolloutMetadata{}, nil
}

func rolloutMetadataRecord(line []byte) (rolloutMetadata, bool) {
	if bytes.Contains(line, []byte(`"session_meta"`)) {
		var event rolloutMetadataEvent
		if json.Unmarshal(bytes.TrimSpace(line), &event) == nil && event.Type == "session_meta" {
			var payload rolloutMetadataPayload
			if json.Unmarshal(event.Payload, &payload) == nil {
				parent, nonRoot := sessionSourceParent(payload.Source)
				if payload.ParentThreadID != "" {
					parent = payload.ParentThreadID
					nonRoot = true
				}
				guardian := payload.ThreadSource == "guardian_review" || guardianSessionSource(payload.Source)
				if guardian || payload.ThreadSource == "subagent" {
					nonRoot = true
				}
				name := payload.AgentNickname
				if name == "" {
					name = payload.AgentRole
				}
				return rolloutMetadata{
					ID: payload.ID, ParentThreadID: parent,
					WorkingDirectory: payload.WorkingDirectory, NonRoot: nonRoot,
					AgentName:                   singleLine(name),
					GuardianReviewer:            guardian,
					OpenAIProvider:              bytes.Equal(payload.ModelProvider, []byte(`"openai"`)),
					StartedAt:                   firstNonZeroTime(payload.Timestamp, event.Timestamp),
					SubagentHistoryStartOrdinal: payload.SubagentHistoryStartOrdinal,
				}, true
			}
		}
	}
	return rolloutMetadata{}, false
}

// Native provenance, not a heuristic on JSON prose: normal users and coding
// agents may legitimately return a document with exactly the same keys.
func guardianSessionSource(raw json.RawMessage) bool {
	var source struct {
		Internal string
		Subagent struct{ Other string }
	}
	return json.Unmarshal(raw, &source) == nil && (source.Internal == "guardian" || source.Subagent.Other == "guardian")
}

func sessionSourceParent(raw json.RawMessage) (string, bool) {
	if len(raw) == 0 || bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return "", false
	}
	var sourceName string
	if json.Unmarshal(raw, &sourceName) == nil {
		return "", strings.HasPrefix(sourceName, "subagent") || strings.HasPrefix(sourceName, "internal")
	}
	var source struct {
		Subagent json.RawMessage `json:"subagent"`
		Internal json.RawMessage `json:"internal"`
	}
	if json.Unmarshal(raw, &source) != nil {
		return "", false
	}
	if len(source.Subagent) > 0 {
		var subagent struct {
			ThreadSpawn *struct {
				ParentThreadID string `json:"parent_thread_id"`
			} `json:"thread_spawn"`
		}
		if json.Unmarshal(source.Subagent, &subagent) == nil && subagent.ThreadSpawn != nil {
			return subagent.ThreadSpawn.ParentThreadID, true
		}
		return "", true
	}
	return "", len(source.Internal) > 0
}

const unattributedSessionID = "unattributed"

func (r *LiveUsageReader) liveWriterThreads() (map[string]struct{}, bool) {
	if !fileLockSupported {
		return nil, false
	}
	entries, err := os.ReadDir(r.WriterLocksRoot)
	if err != nil {
		return nil, false
	}
	live := make(map[string]struct{})
	for _, entry := range entries {
		if entry.IsDir() || entry.Name() == ".coordination.lock" {
			continue
		}
		threadID, ok := strings.CutSuffix(entry.Name(), ".lock")
		if !ok || threadID == "" {
			continue
		}
		held, err := fileLockHeld(filepath.Join(r.WriterLocksRoot, entry.Name()))
		if err == nil && held {
			live[threadID] = struct{}{}
		}
	}
	return live, true
}

func (r *LiveUsageReader) sessionSnapshots(now time.Time, liveWriters map[string]struct{}, writerLocksSupported bool, exactStatuses map[string]sessionRuntimeStatus) ([]LiveUsageSession, int, bool) {
	byID := make(map[string]*rolloutCursor, len(r.files))
	for _, cursor := range r.files {
		if cursor.threadID != "" {
			previous := byID[cursor.threadID]
			if previous == nil || cursor.activityTime().After(previous.activityTime()) {
				byID[cursor.threadID] = cursor
			}
		}
	}

	groups := make(map[string]*LiveUsageSession)
	groupHasFreshActivity := make(map[string]bool)
	groupWorking := make(map[string]bool)
	for _, cursor := range r.files {
		quietFor := now.Sub(cursor.activityTime())
		_, writerActive := liveWriters[cursor.threadID]
		exactStatus, exact := exactStatuses[cursor.threadID]
		// A currently loaded, ready daemon thread is still active even without
		// recent rollout writes. Do not confuse that with processing a turn.
		active := quietFor <= 5*time.Minute || exact && exactStatus == sessionRuntimeIdle
		exactWorking := exact && exactStatus == sessionRuntimeWorking
		localWorking := !exact && writerActive && cursor.attention == sessionAttentionWorking
		attention := sessionAttention(cursor.attention, writerActive, writerLocksSupported, quietFor, exactStatus, exact)
		if !active && !exactWorking && attention == SessionAttentionNone && cursor.observedTokens == 0 && len(cursor.modelCalls) == 0 && len(cursor.turnTimings) == 0 {
			continue
		}
		rootID, unattributed := rolloutRoot(cursor, byID)
		// A child finishing is not proof that its root conversation finished.
		if attention == SessionAttentionComplete && cursor.threadID != rootID {
			attention = SessionAttentionNone
		}
		group := groups[rootID]
		if group == nil {
			group = &LiveUsageSession{ID: rootID, Unattributed: unattributed}
			groups[rootID] = group
		}
		group.TotalTokens += cursor.observedTokens
		group.ModelCalls = append(group.ModelCalls, cursor.modelCalls...)
		group.TurnTimings = append(group.TurnTimings, cursor.turnTimings...)
		group.Active = group.Active || active || exactWorking || attention != SessionAttentionNone
		group.Attention = mergeSessionAttention(group.Attention, attention)
		preview := cursor.preview
		if exact && (exactStatus == sessionRuntimeWorking || exactStatus == sessionRuntimeComplete) && preview.Kind == SessionContextFailure {
			preview = SessionContext{}
		}
		if exact && preview.pending() {
			preview = SessionContext{}
		}
		if live, ok := r.daemonContexts[cursor.threadID]; ok {
			if !unattributed && live.ThreadID == cursor.threadID && live.TurnID != "" {
				group.SteerProgress = append(group.SteerProgress, live.SteerProgress())
			}
			if live.At.After(preview.At) || live.pending() || live.PendingApprovalsLimited || !preview.HasDisplayText() && live.HasDisplayText() {
				preview = live
			} else if (preview.Kind == SessionContextReply || preview.Kind == SessionContextFailure) && live.ThreadID == cursor.threadID && live.TurnID != "" && live.TurnID == cursor.currentTurnID {
				// The local task_complete record can be newer than the live
				// final message. Keep its reply/error, but retain observed prompt
				// context only for the same positively identified turn.
				preview.CurrentTask, preview.LatestGuidance = live.CurrentTask, live.LatestGuidance
				preview.LatestGuidanceID = live.LatestGuidanceID
				preview.CompletedSteerIDs = live.CompletedSteerIDs
				preview.TurnID = live.TurnID
			}
			// Completion identities are independent of whichever display text
			// won the timestamp comparison. Preserve them only for this turn.
			if live.ThreadID == cursor.threadID && live.TurnID != "" && live.TurnID == cursor.currentTurnID &&
				preview.ThreadID == cursor.threadID && (preview.TurnID == "" || preview.TurnID == live.TurnID) {
				preview.CompletedSteerIDs, preview.TurnID = live.CompletedSteerIDs, live.TurnID
			}
		}
		cursor.answers.protect(&preview)
		if cursor.guardianReviewer && !preview.pending() {
			// A private reviewer's reply (streaming or final) is not the
			// conversation. Its tokens above still belong to this group; the
			// parent's official review notification supplies the verdict.
			preview = SessionContext{}
		}
		if preview.Kind == SessionContextFailure && (!writerLocksSupported || writerActive || exact) && (!exact || exactStatus != sessionRuntimeWorking && exactStatus != sessionRuntimeComplete) {
			attention = mergeSessionAttention(attention, SessionAttentionError)
			group.Attention = mergeSessionAttention(group.Attention, attention)
			localWorking = false
		}
		// A persisted request is not proof that it is still outstanding. Match
		// it to current attention before displaying it as actionable context.
		if preview.Kind == SessionContextApproval && attention != SessionAttentionApproval ||
			preview.Kind == SessionContextQuestion && attention != SessionAttentionInput {
			preview = SessionContext{}
		}
		if !unattributed {
			if live, ok := r.daemonContexts[cursor.threadID]; ok {
				preview.Reviewer, preview.AutoReview = live.Reviewer, live.AutoReview
			}
			pending := group.Context.PendingApprovals + preview.PendingApprovals
			limited := group.Context.PendingApprovalsLimited || preview.PendingApprovalsLimited
			group.Context = preferSessionContext(group.Context, preview)
			group.Context.PendingApprovals = pending
			group.Context.PendingApprovalsLimited = limited
		}
		groupWorking[rootID] = groupWorking[rootID] || exactWorking || localWorking
		// CHECK SESSION is only an inactivity inference. A freshly writing
		// member—or an authoritatively working daemon thread—means the grouped
		// root is demonstrably active, even if a linked child was left quiet
		// overnight. Definite input and approval signals still propagate.
		groupHasFreshActivity[rootID] = groupHasFreshActivity[rootID] || quietFor < fallbackAttentionAfter || exactWorking
		if cursor.activityTime().After(group.LastActivity) {
			group.LastActivity = cursor.activityTime()
		}
		if group.WorkingDirectory == "" {
			group.WorkingDirectory = cursor.workingDirectory
		}
		if group.StartedAt.IsZero() || !cursor.startedAt.IsZero() && cursor.startedAt.Before(group.StartedAt) {
			group.StartedAt = cursor.startedAt
		}
		if cursor.threadID == rootID {
			group.WorkingDirectory = cursor.workingDirectory
			group.StartedAt = cursor.startedAt
		} else if active || attention != SessionAttentionNone || cursor.observedTokens > 0 || len(cursor.modelCalls) > 0 || len(cursor.turnTimings) > 0 {
			group.AgentCount++
		}
	}

	// A cold thread may not have a recent rollout yet. A verified explicit
	// resume is enough to show its live row, never to invent token usage.
	for id := range r.daemonResumed {
		if groups[id] == nil {
			status := exactStatuses[id]
			groupWorking[id] = status == sessionRuntimeWorking
			groups[id] = &LiveUsageSession{ID: id, Active: true, Context: r.daemonContexts[id],
				Attention: sessionAttention(0, false, false, 0, status, true)}
		}
	}
	sessions := make([]LiveUsageSession, 0, len(groups))
	activeCount := 0
	anyWorking := false
	for _, session := range groups {
		session.Context.Reviewer = r.daemonContexts[session.ID].Reviewer
		// /approve routes to this root thread. Do not project another thread's
		// assessment here until command routing can preserve its ownership too.
		session.Context.AutoReview = r.daemonContexts[session.ID].AutoReview
		session.AttachedToThreadID = r.daemonAttachments[session.ID]
		session.Goal = r.daemonGoals[session.ID].Clone()
		session.ReadState = r.daemonReadStates[session.ID]
		if root := byID[session.ID]; root != nil && !session.Unattributed {
			session.ModelSettings = root.modelSettings
		}
		if cwd := r.daemonDirectories[session.ID]; cwd != "" {
			session.WorkingDirectory = cwd
		}
		session.Working = groupWorking[session.ID]
		if session.Attention == SessionAttentionComplete && groupWorking[session.ID] {
			session.Attention = SessionAttentionNone
		}
		if session.Attention == SessionAttentionCheck && groupHasFreshActivity[session.ID] {
			session.Attention = SessionAttentionNone
		}
		// A linked agent can supply the group's prose, but its independent
		// tools and plan must never masquerade as the parent turn's work.
		if session.Working && session.Attention == SessionAttentionNone && !session.Unattributed {
			session.Progress = r.daemonProgress[session.ID]
		}
		sort.Slice(session.ModelCalls, func(i, j int) bool { return session.ModelCalls[i].Sequence < session.ModelCalls[j].Sequence })
		sort.Slice(session.TurnTimings, func(i, j int) bool { return session.TurnTimings[i].Sequence < session.TurnTimings[j].Sequence })
		if session.Active {
			activeCount++
		}
		anyWorking = anyWorking || groupWorking[session.ID]
		sessions = append(sessions, *session)
	}
	sort.Slice(sessions, func(i, j int) bool {
		if sessions[i].Active != sessions[j].Active {
			return sessions[i].Active
		}
		if !sessions[i].LastActivity.Equal(sessions[j].LastActivity) {
			return sessions[i].LastActivity.After(sessions[j].LastActivity)
		}
		return sessions[i].ID < sessions[j].ID
	})
	return sessions, activeCount, anyWorking
}

func sessionAttention(state sessionAttentionState, writerActive, writerLocksSupported bool, quietFor time.Duration, exactStatus sessionRuntimeStatus, exact bool) SessionAttention {
	if exact {
		switch exactStatus {
		case sessionRuntimeComplete:
			return SessionAttentionComplete
		case sessionRuntimeApproval:
			return SessionAttentionApproval
		case sessionRuntimeInput:
			return SessionAttentionInput
		case sessionRuntimeFailed:
			return SessionAttentionError
		}
		// A status supplied by the shared daemon is authoritative. In
		// particular, an active thread without a waiting flag must not age into
		// the fallback inactivity warning while a local tool is still running.
		return SessionAttentionNone
	}
	if writerLocksSupported && !writerActive {
		return SessionAttentionNone
	}
	switch state {
	case sessionAttentionIdle:
		if writerActive {
			return SessionAttentionComplete
		}
	case sessionAttentionInput:
		return SessionAttentionInput
	case sessionAttentionFailed:
		return SessionAttentionError
	case sessionAttentionApproval:
		return SessionAttentionApproval
	}
	if writerLocksSupported && writerActive && quietFor >= fallbackAttentionAfter {
		return SessionAttentionCheck
	}
	return SessionAttentionNone
}

func mergeSessionAttention(current, next SessionAttention) SessionAttention {
	if sessionAttentionPriority(next) > sessionAttentionPriority(current) {
		return next
	}
	return current
}

func sessionAttentionPriority(attention SessionAttention) int {
	switch attention {
	case SessionAttentionApproval:
		return 5
	case SessionAttentionInput:
		return 4
	case SessionAttentionError:
		return 3
	case SessionAttentionCheck:
		return 2
	case SessionAttentionComplete:
		return 1
	default:
		return 0
	}
}

func firstNonZeroTime(times ...time.Time) time.Time {
	for _, candidate := range times {
		if !candidate.IsZero() {
			return candidate
		}
	}
	return time.Time{}
}

func rolloutRoot(cursor *rolloutCursor, byID map[string]*rolloutCursor) (string, bool) {
	if cursor.threadID == "" || cursor.nonRoot && cursor.parentThreadID == "" {
		return unattributedSessionID, true
	}
	current := cursor
	seen := make(map[string]bool)
	for current.parentThreadID != "" {
		if seen[current.threadID] {
			return unattributedSessionID, true
		}
		seen[current.threadID] = true
		parent := byID[current.parentThreadID]
		if parent == nil {
			return unattributedSessionID, true
		}
		current = parent
	}
	if current.nonRoot || current.threadID == "" {
		return unattributedSessionID, true
	}
	return current.threadID, false
}

func rolloutCreatedAfter(path string, start time.Time) bool {
	name := filepath.Base(path)
	const prefix = "rollout-"
	const layout = "2006-01-02T15-04-05"
	if !strings.HasPrefix(name, prefix) || len(name) < len(prefix)+len(layout) {
		return false
	}
	created, err := time.ParseInLocation(layout, name[len(prefix):len(prefix)+len(layout)], time.Local)
	return err == nil && !created.Before(start.Truncate(time.Second))
}

func isRolloutFile(name string) bool {
	return strings.HasPrefix(name, "rollout-") && strings.HasSuffix(name, ".jsonl")
}

func contextErr(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
		return nil
	}
}

func (u *rolloutTokenUsage) UnmarshalJSON(data []byte) error {
	type wire rolloutTokenUsage
	var value wire
	if err := json.Unmarshal(data, &value); err != nil {
		return err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	*u = rolloutTokenUsage(value)
	var unknown []string
	for key := range fields {
		switch key {
		case "input_tokens", "cached_input_tokens", "cache_write_input_tokens", "output_tokens", "reasoning_output_tokens", "total_tokens", "codex_rollout_budget_units":
		default:
			unknown = append(unknown, key)
		}
	}
	sort.Strings(unknown)
	if len(unknown) > 0 {
		u.schemaIssue = "unknown usage fields: " + strings.Join(unknown, ", ")
	}
	return nil
}
