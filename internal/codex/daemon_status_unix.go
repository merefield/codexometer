//go:build unix

package codex

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/merefield/codexometer/internal/diagnostics"
)

const (
	daemonStatusTimeout      = 2 * time.Second
	daemonStatusRefreshEvery = 5 * time.Second
)

var errDaemonWriteGuardRejected = errors.New("daemon write superseded before sending")

type daemonStatusProvider struct {
	savedScope         string
	savedExactIDs      bool
	savedLocalPolicy   bool
	savedCatalog       *savedMetadataIndex
	resumedThreads     map[string]resumedThread
	names              map[string]threadTitle
	autoReviews        map[string]*autoReviewState
	permissionSettings map[string]string
	readStates         map[string]readStateObservation
	readStateThreads   map[string]struct{}
	readStateVersion   uint64
	humanApprovals     bool
	commandGeneration  uint64
	commandTransitions map[string]uint64
	queueRevision      uint64
	queueCapabilities  map[string]queueCapability
	contexts           map[string]*daemonContextState
	goals              map[string]goalObservation
	goalVersions       map[string]uint64
	goalGeneration     uint64
	goalsUnsupported   bool
	socketPath         string

	mu                sync.Mutex
	connection        *websocket.Conn
	wire              *daemonWire
	nextRequestID     int64
	pending           map[int64]chan daemonEnvelope
	subscribed        map[string]struct{}
	reroutedTurns     map[daemonTurnKey]string
	observations      []resolvedModelObservation
	nextSequence      uint64
	lastStatusAt      time.Time
	statusThreads     map[string]struct{}
	statuses          map[string]sessionRuntimeStatus
	usageCoverage     map[string]string
	threadSettings    map[string]QuotaSession
	threadDirectories map[string]string
	threadAttachments map[string]string
	settingsVersions  map[string]uint64
	settingsVersion   uint64
	settingsSignal    chan struct{}
	settingsMu        sync.Mutex
	settingsClosed    bool
	writeMu           sync.Mutex
}

type daemonTurnKey struct {
	threadID string
	turnID   string
}

type daemonEnvelope struct {
	connectionClosed bool
	ID               json.RawMessage `json:"id"`
	Method           string          `json:"method"`
	Params           json.RawMessage `json:"params"`
	Result           json.RawMessage `json:"result"`
	Error            json.RawMessage `json:"error"`
}

func newSessionStatusProvider(codexHome string) sessionStatusProvider {
	return &daemonStatusProvider{socketPath: filepath.Join(codexHome, "app-server-control", "app-server-control.sock")}
}

func (p *daemonStatusProvider) subscribedConnection(thread string) *websocket.Conn {
	p.mu.Lock()
	defer p.mu.Unlock()
	if _, subscribed := p.subscribed[thread]; !subscribed {
		return nil
	}
	return p.connection
}

func (p *daemonStatusProvider) Fetch(ctx context.Context, threadIDs []string) (sessionDaemonSnapshot, bool) {
	if err := p.ensureConnected(ctx); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			diagnostics.Debug("daemon", "not available; using local fallback", diagnostics.Fields{Path: p.socketPath})
		} else {
			diagnostics.Error("daemon", "connect", err, diagnostics.Fields{Path: p.socketPath})
		}
		return sessionDaemonSnapshot{}, false
	}
	p.mu.Lock()
	if len(p.resumedThreads) != 0 {
		known := stringStructSet(threadIDs)
		threadIDs = append([]string(nil), threadIDs...)
		for id := range p.resumedThreads {
			if _, ok := known[id]; !ok {
				threadIDs = append(threadIDs, id)
			}
		}
	}
	p.mu.Unlock()
	if snapshot, ok := p.cachedStatusSnapshot(threadIDs, time.Now()); ok {
		return snapshot, true
	}

	wanted := stringStructSet(threadIDs)
	p.mu.Lock()
	p.readStateThreads = wanted
	retainThreadIDs(p.readStates, wanted)
	p.mu.Unlock()
	loaded, err := p.loadedThreads(ctx)
	if err == nil {
		p.unsubscribeMissing(ctx, threadIDs)
		for _, threadID := range threadIDs {
			if _, ok := loaded[threadID]; !ok || p.isSubscribed(threadID) {
				continue
			}
			var resumed struct{ Cwd, ApprovalsReviewer string }
			if err := p.request(ctx, "thread/resume", map[string]any{
				"threadId": threadID, "excludeTurns": true,
			}, &resumed); err != nil {
				continue
			}
			p.mu.Lock()
			p.recordThreadSubscriptionLocked(threadID, resumed.Cwd, resumed.ApprovalsReviewer)
			p.mu.Unlock()
		}
	}

	coverage := p.readUsageCoverage(ctx, threadIDs)
	statuses := make(map[string]sessionRuntimeStatus, len(threadIDs))
	for _, threadID := range threadIDs {
		p.mu.Lock()
		connection, generation := p.connection, p.commandGeneration
		readVersion, titleVersion := p.readStates[threadID].version, p.names[threadID].version
		p.mu.Unlock()
		var result struct {
			ReadState *wireReadState `json:"readState"`
			Thread    struct {
				Name               json.RawMessage
				ID                 string `json:"id"`
				AttachedToThreadID string `json:"attachedToThreadId"`
				Status             struct {
					Type        string   `json:"type"`
					ActiveFlags []string `json:"activeFlags"`
				} `json:"status"`
			} `json:"thread"`
		}
		if err := p.request(ctx, "thread/read", map[string]any{
			"threadId": threadID, "includeTurns": false,
		}, &result); err != nil {
			continue
		}
		p.mu.Lock()
		if p.connection == connection && result.Thread.ID == threadID {
			p.hydrateTitleLocked(threadID, result.Thread.Name, titleVersion)
		}
		if p.connection == connection && result.Thread.ID == threadID {
			p.threadAttachments[threadID] = result.Thread.AttachedToThreadID
			if p.commandGeneration == generation && p.readStates[threadID].version == readVersion {
				p.observeReadStateLocked(threadID, result.ReadState.snapshot())
			}
		}
		p.mu.Unlock()
		status := parseSessionRuntimeStatus(result.Thread.Status.Type, result.Thread.Status.ActiveFlags)
		if status != sessionRuntimeUnknown {
			statuses[threadID] = status
		}
	}

	p.mu.Lock()
	retainThreadIDs(p.names, wanted)
	retainThreadIDs(p.threadAttachments, wanted)
	retainThreadIDs(p.readStates, wanted)
	p.usageCoverage = coverage
	p.lastStatusAt = time.Now()
	p.statusThreads = wanted
	for id, status := range statuses {
		if p.statuses[id] != status {
			p.bumpCommandTransitionLocked(id)
		}
	}
	p.statuses = cloneRuntimeStatuses(statuses)
	p.mu.Unlock()

	p.refreshFileApprovals(ctx, threadIDs)
	p.refreshSessionGoals(ctx, threadIDs)
	p.mu.Lock()
	snapshot := p.statusSnapshotLocked(threadIDs)
	p.mu.Unlock()
	return snapshot, true
}

func (p *daemonStatusProvider) cachedStatusSnapshot(threadIDs []string, now time.Time) (sessionDaemonSnapshot, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.lastStatusAt.IsZero() || now.Sub(p.lastStatusAt) >= daemonStatusRefreshEvery || !sameStringSet(p.statusThreads, threadIDs) {
		return sessionDaemonSnapshot{}, false
	}
	return p.statusSnapshotLocked(threadIDs), true
}

func (p *daemonStatusProvider) recordThreadSubscriptionLocked(id, cwd, reviewer string) {
	p.subscribed[id] = struct{}{}
	p.permissionSettings[id] = reviewer
	p.recordThreadDirectoryLocked(id, cwd)
}

func (p *daemonStatusProvider) recordThreadDirectoryLocked(id, cwd string) bool {
	if !reportedSessionDirectory(cwd) {
		return false
	}
	if p.threadDirectories == nil {
		p.threadDirectories = map[string]string{}
	}
	p.threadDirectories[id] = cwd
	return true
}

func (p *daemonStatusProvider) statusSnapshotLocked(threadIDs []string) sessionDaemonSnapshot {
	attachments := make(map[string]string)
	names := make(map[string]string)
	for _, id := range threadIDs {
		if title, ok := p.names[id]; ok {
			names[id] = title.name
		}
		if parent := p.threadAttachments[id]; parent != "" {
			attachments[id] = parent
		}
	}
	statuses := make(map[string]sessionRuntimeStatus, len(threadIDs))
	directories := make(map[string]string, len(threadIDs))
	goals := make(map[string]*SessionGoal)
	readStates := make(map[string]SessionReadState)
	for _, threadID := range threadIDs {
		if _, subscribed := p.subscribed[threadID]; subscribed {
			if goal := p.goals[threadID].goal; goal != nil {
				goals[threadID] = goal.Clone()
			}
		}
		if status, ok := p.statuses[threadID]; ok {
			readStates[threadID] = p.readStates[threadID].state
			if state := p.contexts[threadID]; status == sessionRuntimeIdle && state != nil && state.completed {
				status = sessionRuntimeComplete
			}
			if state := p.contexts[threadID]; status == sessionRuntimeIdle && state != nil && state.latest.Kind == SessionContextFailure {
				status = sessionRuntimeFailed
			}
			statuses[threadID] = status
			if cwd := p.threadDirectories[threadID]; cwd != "" {
				directories[threadID] = cwd
			}
		}
	}
	subscribed := make(map[string]struct{}, len(p.subscribed))
	for threadID := range p.subscribed {
		subscribed[threadID] = struct{}{}
	}
	coverage := make(map[string]string, len(p.usageCoverage))
	for id, issue := range p.usageCoverage {
		coverage[id] = issue
	}
	contexts := daemonContextSnapshot(p.contexts, threadIDs, statuses)
	if contexts == nil {
		contexts = map[string]SessionContext{}
	}
	var guards map[string]answerGuards
	progress := make(map[string]SessionProgress)
	now := time.Now()
	for _, id := range threadIDs {
		c := contexts[id]
		if s := p.contexts[id]; s != nil && !s.ended && statuses[id] == sessionRuntimeWorking {
			if current := s.progress.snapshot(now); current.Kind != "" {
				progress[id] = current
			}
		}
		if !c.HasDisplayText() && !c.pending() && statuses[id] == sessionRuntimeIdle {
			if saved := p.resumedThreads[id].context; saved.HasDisplayText() {
				c = saved
			}
		}
		if s := p.contexts[id]; s != nil && len(s.answers) != 0 {
			if guards == nil {
				guards = make(map[string]answerGuards)
			}
			guards[id] = s.answers
		}
		c.Reviewer = p.permissionSettings[id]
		if review := p.autoReviews[id]; review != nil {
			c.AutoReview = review.display()
		}
		contexts[id] = c
	}
	var resumed map[string]struct{}
	if len(p.resumedThreads) != 0 {
		resumed = make(map[string]struct{}, len(p.resumedThreads))
		for id := range p.resumedThreads {
			if _, connected := subscribed[id]; connected && statuses[id] != sessionRuntimeUnknown {
				resumed[id] = struct{}{}
			}
		}
	}
	return sessionDaemonSnapshot{
		Names: names, SavedScope: p.savedScope, ResumedThreads: resumed,
		AttachedThreads:    attachments,
		ReadStates:         readStates,
		Goals:              goals,
		UsageCoverage:      coverage,
		Contexts:           contexts,
		Progress:           progress,
		AnswerGuards:       guards,
		WorkingDirectories: directories,
		Statuses:           statuses,
		ModelObservations:  append([]resolvedModelObservation(nil), p.observations...),
		SubscribedThreads:  subscribed,
	}
}

func retainThreadIDs[V any](values map[string]V, wanted map[string]struct{}) {
	for id := range values {
		if _, keep := wanted[id]; !keep {
			delete(values, id)
		}
	}
}

func stringStructSet(values []string) map[string]struct{} {
	set := make(map[string]struct{}, len(values))
	for _, value := range values {
		set[value] = struct{}{}
	}
	return set
}

func sameStringSet(set map[string]struct{}, values []string) bool {
	if len(set) != len(values) {
		return false
	}
	for _, value := range values {
		if _, ok := set[value]; !ok {
			return false
		}
	}
	return true
}

func cloneRuntimeStatuses(statuses map[string]sessionRuntimeStatus) map[string]sessionRuntimeStatus {
	cloned := make(map[string]sessionRuntimeStatus, len(statuses))
	for threadID, status := range statuses {
		cloned[threadID] = status
	}
	return cloned
}

func (p *daemonStatusProvider) unsubscribeMissing(ctx context.Context, threadIDs []string) {
	wanted := make(map[string]struct{}, len(threadIDs))
	for _, threadID := range threadIDs {
		wanted[threadID] = struct{}{}
	}
	p.mu.Lock()
	stale := make([]string, 0)
	for threadID := range p.subscribed {
		if _, ok := wanted[threadID]; !ok && p.resumedThreads[threadID].at.IsZero() {
			stale = append(stale, threadID)
		}
	}
	p.mu.Unlock()
	for _, threadID := range stale {
		var result json.RawMessage
		if p.request(ctx, "thread/unsubscribe", map[string]any{"threadId": threadID}, &result) != nil {
			continue
		}
		p.mu.Lock()
		delete(p.subscribed, threadID)
		delete(p.contexts, threadID)
		delete(p.goals, threadID)
		delete(p.goalVersions, threadID)
		p.goalGeneration++
		delete(p.threadDirectories, threadID)
		delete(p.threadAttachments, threadID)
		for key := range p.reroutedTurns {
			if key.threadID == threadID {
				delete(p.reroutedTurns, key)
			}
		}
		p.mu.Unlock()
	}
}

func (p *daemonStatusProvider) ensureConnected(ctx context.Context) error {
	p.mu.Lock()
	if p.connection != nil {
		p.mu.Unlock()
		return nil
	}
	p.mu.Unlock()

	dialer := websocket.Dialer{
		HandshakeTimeout: daemonStatusTimeout,
		NetDialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{Timeout: daemonStatusTimeout}).DialContext(ctx, "unix", p.socketPath)
		},
	}
	connection, response, err := dialer.DialContext(ctx, "ws://localhost/", http.Header{http.CanonicalHeaderKey(daemonCompressionHeader): []string{daemonCompressionProtocol}})
	if response != nil && response.Body != nil {
		_ = response.Body.Close()
	}
	if err != nil {
		return err
	}

	wire, err := newDaemonWire(connection, response.Header)
	if err != nil {
		_ = connection.Close()
		return err
	}
	p.mu.Lock()
	if p.connection != nil {
		p.mu.Unlock()
		wire.close()
		return nil
	}
	p.connection = connection
	humanApprovals := p.humanApprovals
	p.wire = wire
	p.commandGeneration++
	p.commandTransitions = make(map[string]uint64)
	p.pending = make(map[int64]chan daemonEnvelope)
	p.subscribed = make(map[string]struct{})
	p.readStates = make(map[string]readStateObservation)
	p.reroutedTurns = make(map[daemonTurnKey]string)
	p.threadSettings = make(map[string]QuotaSession)
	p.autoReviews = make(map[string]*autoReviewState)
	p.permissionSettings = make(map[string]string)
	p.threadDirectories = make(map[string]string)
	p.names = make(map[string]threadTitle)
	p.threadAttachments = make(map[string]string)
	p.settingsVersions = make(map[string]uint64)
	p.settingsSignal = make(chan struct{})
	p.mu.Unlock()
	go p.readLoop(connection, wire)

	var initialized struct {
		UserAgent string `json:"userAgent"`
	}
	if err := p.request(ctx, "initialize", map[string]any{
		"clientInfo":   codexometerClientInfo(),
		"capabilities": map[string]any{"experimentalApi": true, "requiredHumanApproval": humanApprovals},
	}, &initialized); err != nil {
		p.disconnect(connection)
		return err
	}
	if err := p.notify("initialized", map[string]any{}); err != nil {
		p.disconnect(connection)
		return err
	}
	p.mu.Lock()
	if p.connection == connection && supportsSavedScope(initialized.UserAgent) {
		p.savedScope = rand.Text()
		p.savedExactIDs = supportsSavedExactIDs(initialized.UserAgent)
		p.savedLocalPolicy = savedServerAtLeast(initialized.UserAgent, "go0.176.0")
	}
	p.mu.Unlock()
	return nil
}

func (p *daemonStatusProvider) loadedThreads(ctx context.Context) (map[string]struct{}, error) {
	conn, generation := p.currentTransport()
	return p.loadedThreadsOn(ctx, conn, generation)
}

func (p *daemonStatusProvider) loadedThreadsOn(ctx context.Context, conn *websocket.Conn, generation uint64) (map[string]struct{}, error) {
	loaded := make(map[string]struct{})
	var cursor any
	for {
		params := map[string]any{}
		if cursor != nil {
			params["cursor"] = cursor
		}
		var result struct {
			Data       []string `json:"data"`
			NextCursor any      `json:"nextCursor"`
		}
		if err := p.requestOnChecked(ctx, conn, "thread/loaded/list", params, &result, &generation); err != nil {
			return nil, err
		}
		for _, threadID := range result.Data {
			loaded[threadID] = struct{}{}
		}
		if result.NextCursor == nil {
			return loaded, nil
		}
		cursor = result.NextCursor
	}
}

func (p *daemonStatusProvider) isSubscribed(threadID string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	_, ok := p.subscribed[threadID]
	return ok
}

func (p *daemonStatusProvider) request(ctx context.Context, method string, params any, target any) error {
	connection, _ := p.currentTransport()
	return p.requestOn(ctx, connection, method, params, target)
}

func (p *daemonStatusProvider) currentTransport() (*websocket.Conn, uint64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.connection, p.commandGeneration
}

func (p *daemonStatusProvider) requestOn(ctx context.Context, connection *websocket.Conn, method string, params any, target any) error {
	return p.requestOnChecked(ctx, connection, method, params, target, nil)
}

func (p *daemonStatusProvider) requestOnChecked(ctx context.Context, connection *websocket.Conn, method string, params any, target any, generation *uint64, readyLocked ...func() bool) error {
	return p.requestOnWithin(ctx, connection, method, params, target, generation, daemonStatusTimeout, readyLocked...)
}

func (p *daemonStatusProvider) requestOnWithin(ctx context.Context, connection *websocket.Conn, method string, params any, target any, generation *uint64, timeout time.Duration, readyLocked ...func() bool) (resultErr error) {
	defer func() {
		if resultErr == nil {
			return
		}
		fields := diagnostics.Fields{}
		if values, ok := params.(map[string]any); ok {
			fields.Session, _ = values["threadId"].(string)
		}
		var rpc *daemonResponseError
		if errors.As(resultErr, &rpc) {
			var wire struct{ Code int }
			if json.Unmarshal([]byte(rpc.payload), &wire) == nil {
				fields.Code = wire.Code
			}
		}
		diagnostics.Error("daemon-rpc", method, resultErr, fields)
	}()
	if err := ctx.Err(); err != nil {
		return err
	}
	p.mu.Lock()
	if connection == nil || p.connection != connection {
		p.mu.Unlock()
		if generation != nil || len(readyLocked) != 0 {
			return errDaemonWriteGuardRejected
		}
		return errors.New("daemon connection is closed")
	}
	p.nextRequestID++
	id := p.nextRequestID
	response := make(chan daemonEnvelope, 1)
	p.pending[id] = response
	p.mu.Unlock()

	if err := p.writeChecked(connection, map[string]any{"id": id, "method": method, "params": params}, generation, readyLocked...); err != nil {
		p.dropPending(id)
		if !errors.Is(err, errDaemonWriteGuardRejected) {
			p.disconnect(connection)
		}
		return err
	}
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case envelope := <-response:
		if envelope.connectionClosed {
			return errors.New("daemon connection closed")
		}
		if len(envelope.Error) > 0 && string(envelope.Error) != "null" {
			return &daemonResponseError{payload: string(envelope.Error)}
		}
		if target == nil {
			return nil
		}
		return json.Unmarshal(envelope.Result, target)
	case <-ctx.Done():
		p.dropPending(id)
		return ctx.Err()
	case <-timer.C:
		p.dropPending(id)
		return fmt.Errorf("daemon %s request timed out", method)
	}
}

func (p *daemonStatusProvider) notify(method string, params any) error {
	p.mu.Lock()
	connection := p.connection
	p.mu.Unlock()
	if connection == nil {
		return errors.New("daemon connection is closed")
	}
	return p.write(connection, map[string]any{"method": method, "params": params})
}

func (p *daemonStatusProvider) write(connection *websocket.Conn, value any) error {
	return p.writeChecked(connection, value, nil)
}

func (p *daemonStatusProvider) writeChecked(connection *websocket.Conn, value any, generation *uint64, readyLocked ...func() bool) error {
	p.writeMu.Lock()
	defer p.writeMu.Unlock()
	p.mu.Lock()
	wire, current := p.wire, p.connection
	if generation != nil || len(readyLocked) != 0 {
		// Keep daemon observations and reconnects out between the checks and
		// socket write. The deadline bounds this critical section; never wait
		// for the RPC response under this lock.
		defer p.mu.Unlock()
		if current != connection || generation != nil && p.commandGeneration != *generation {
			return errDaemonWriteGuardRejected
		}
		for _, ready := range readyLocked {
			if !ready() {
				return errDaemonWriteGuardRejected
			}
		}
	} else {
		p.mu.Unlock()
	}
	_ = connection.SetWriteDeadline(time.Now().Add(daemonStatusTimeout))
	if wire != nil && current == connection {
		return wire.writeJSON(value)
	}
	return connection.WriteJSON(value)
}

func (p *daemonStatusProvider) dropPending(id int64) {
	p.mu.Lock()
	delete(p.pending, id)
	p.mu.Unlock()
}

func (p *daemonStatusProvider) readLoop(connection *websocket.Conn, wires ...*daemonWire) {
	wire := &daemonWire{conn: connection}
	if len(wires) > 0 {
		wire = wires[0]
	}
	for {
		var envelope daemonEnvelope
		if err := wire.readJSON(&envelope); err != nil {
			p.disconnect(connection)
			return
		}
		var responseID int64
		if envelope.Method == "" && len(envelope.ID) > 0 && json.Unmarshal(envelope.ID, &responseID) == nil {
			p.mu.Lock()
			if p.connection != connection {
				p.mu.Unlock()
				return
			}
			response := p.pending[responseID]
			delete(p.pending, responseID)
			p.mu.Unlock()
			if response != nil {
				select {
				case response <- envelope:
				default:
				}
			}
			continue
		}
		p.mu.Lock()
		if p.connection != connection {
			p.mu.Unlock()
			return
		}
		if envelope.Method == "account/updated" {
			p.accountNotificationLocked(envelope.Params)
			p.mu.Unlock()
			continue
		}
		if envelope.Method == "thread/queue/changed" {
			p.queueRevision++
		}
		p.goalNotificationLocked(envelope.Method, envelope.Params)
		p.autoReviewNotificationLocked(envelope.Method, envelope.Params)
		p.readStateNotificationLocked(envelope.Method, envelope.Params)
		p.finderNotificationLocked(envelope.Method, envelope.Params)
		if p.contexts == nil {
			p.contexts = map[string]*daemonContextState{}
		}
		daemonContextEvent(p.contexts, envelope.Method, envelope.ID, envelope.Params, time.Now())
		p.promptLifecycleLocked(envelope.Method, envelope.Params)
		p.mu.Unlock()
		p.handleNotification(envelope.Method, envelope.Params)
	}
}

func (p *daemonStatusProvider) handleNotification(method string, params json.RawMessage) {
	// Turn events catch complete cycles between status polls. The counter is
	// monotonic for this session and connection, so an old scope cannot revive.
	if method == "turn/started" || method == "turn/completed" || method == "turn/interrupted" {
		var event struct{ ThreadID string }
		if json.Unmarshal(params, &event) == nil && event.ThreadID != "" {
			p.mu.Lock()
			p.bumpCommandTransitionLocked(event.ThreadID)
			p.mu.Unlock()
		}
	}
	switch method {
	case "account/updated":
		p.mu.Lock()
		p.accountNotificationLocked(params)
		p.mu.Unlock()
	case "thread/settings/updated":
		var notification struct {
			ThreadID       string `json:"threadId"`
			ThreadSettings struct {
				ApprovalsReviewer string  `json:"approvalsReviewer"`
				Cwd               string  `json:"cwd"`
				Model             string  `json:"model"`
				ModelProvider     string  `json:"modelProvider"`
				Effort            string  `json:"effort"`
				ServiceTier       *string `json:"serviceTier"`
			} `json:"threadSettings"`
		}
		if json.Unmarshal(params, &notification) != nil || notification.ThreadID == "" {
			return
		}
		p.mu.Lock()
		if notification.ThreadSettings.ApprovalsReviewer != "" {
			if p.permissionSettings == nil {
				p.permissionSettings = map[string]string{}
			}
			p.permissionSettings[notification.ThreadID] = notification.ThreadSettings.ApprovalsReviewer
		}
		p.recordThreadDirectoryLocked(notification.ThreadID, notification.ThreadSettings.Cwd)
		if notification.ThreadSettings.Model == "" || notification.ThreadSettings.Effort == "" {
			p.mu.Unlock()
			return
		}
		if p.threadSettings == nil {
			p.threadSettings = make(map[string]QuotaSession)
		}
		p.threadSettings[notification.ThreadID] = QuotaSession{
			ID: notification.ThreadID, Model: notification.ThreadSettings.Model,
			ModelProvider: notification.ThreadSettings.ModelProvider,
			Effort:        notification.ThreadSettings.Effort, Tier: notification.ThreadSettings.ServiceTier,
		}
		if p.settingsVersions == nil {
			p.settingsVersions = make(map[string]uint64)
		}
		p.settingsVersion++
		p.settingsVersions[notification.ThreadID] = p.settingsVersion
		if p.settingsSignal != nil {
			close(p.settingsSignal)
		}
		p.settingsSignal = make(chan struct{})
		p.mu.Unlock()
	case "model/rerouted":
		var notification struct {
			ThreadID string `json:"threadId"`
			TurnID   string `json:"turnId"`
			ToModel  string `json:"toModel"`
		}
		if json.Unmarshal(params, &notification) != nil || notification.ThreadID == "" ||
			notification.TurnID == "" || notification.ToModel == "" {
			return
		}
		p.mu.Lock()
		p.reroutedTurns[daemonTurnKey{notification.ThreadID, notification.TurnID}] = notification.ToModel
		p.mu.Unlock()
	case "thread/tokenUsage/updated":
		var notification struct {
			ThreadID   string `json:"threadId"`
			TurnID     string `json:"turnId"`
			TokenUsage struct {
				Total BenchmarkUsage `json:"total"`
				Last  BenchmarkUsage `json:"last"`
			} `json:"tokenUsage"`
		}
		if json.Unmarshal(params, &notification) != nil {
			return
		}
		key := daemonTurnKey{notification.ThreadID, notification.TurnID}
		p.mu.Lock()
		model := p.reroutedTurns[key]
		if model != "" {
			p.nextSequence++
			p.observations = appendBounded(p.observations, resolvedModelObservation{
				Sequence: p.nextSequence, ThreadID: notification.ThreadID,
				TurnID: notification.TurnID, Model: model, Usage: notification.TokenUsage.Last,
				CumulativeTotal: notification.TokenUsage.Total.TotalTokens,
			}, telemetryHistoryMax)
		}
		p.mu.Unlock()
	case "turn/completed":
		var notification struct {
			ThreadID string `json:"threadId"`
			Turn     struct {
				ID string `json:"id"`
			} `json:"turn"`
		}
		if json.Unmarshal(params, &notification) == nil {
			p.mu.Lock()
			delete(p.reroutedTurns, daemonTurnKey{notification.ThreadID, notification.Turn.ID})
			p.mu.Unlock()
		}
	}
}

func (p *daemonStatusProvider) disconnect(connection *websocket.Conn) {
	p.mu.Lock()
	if connection != nil && p.connection != connection {
		p.mu.Unlock()
		return
	}
	current := p.connection
	wire := p.wire
	p.wire = nil
	p.connection = nil
	for id, response := range p.pending {
		delete(p.pending, id)
		select {
		case response <- daemonEnvelope{connectionClosed: true}:
		default:
		}
	}
	p.subscribed = nil
	p.contexts = nil
	p.goals = nil
	p.goalVersions = nil
	p.goalsUnsupported = false
	p.goalGeneration++
	p.reroutedTurns = nil
	p.lastStatusAt = time.Time{}
	p.statusThreads, p.readStateThreads = nil, nil
	p.statuses = nil
	p.commandTransitions = nil
	p.threadSettings = nil
	p.autoReviews = nil
	p.permissionSettings = nil
	p.usageCoverage = nil
	p.threadDirectories = nil
	p.names, p.savedScope = nil, ""
	p.savedExactIDs = false
	p.savedLocalPolicy = false
	p.clearSavedCatalogLocked()
	p.resumedThreads = nil
	p.threadAttachments = nil
	if p.settingsSignal != nil {
		close(p.settingsSignal)
		p.settingsSignal = nil
	}
	p.mu.Unlock()
	if wire != nil {
		wire.close()
	} else if current != nil {
		_ = current.Close()
	}
}

type daemonResponseError struct{ payload string }

func (e *daemonResponseError) Error() string { return e.payload }

func (p *daemonStatusProvider) setHumanApprovalSupport(enabled bool) {
	p.mu.Lock()
	changed := p.humanApprovals != enabled
	p.humanApprovals = enabled
	connection := p.connection
	p.mu.Unlock()
	if changed && connection != nil {
		p.disconnect(connection)
	}
}
