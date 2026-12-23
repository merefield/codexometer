package codex

import (
	"crypto/rand"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Pending requests are keyed by JSON-RPC request id, so resolving one request
// cannot clear a different outstanding question/approval for the same thread.
type daemonContextState struct {
	answers                                         answerGuards
	completedSteers                                 []string
	steerMessageID                                  string
	turnObserved                                    bool
	userItems                                       map[string]bool
	task, guidance                                  string
	guidanceID                                      string
	ended                                           bool
	streamItem, streamTurn, streamText, streamPhase string
	activeTurn                                      string
	finishedTurn                                    string
	turnToken                                       string
	activity                                        sessionActivityState
	progress                                        sessionProgressState
	approvalsLimited                                bool
	promptToken                                     string
	promptSpent                                     bool
	promptAttempt                                   string
	promptDispatched                                bool
	completed                                       bool
	latest                                          SessionContext
	requests                                        map[string]SessionContext
	commands                                        map[string]contextCommandItem
	patches                                         map[string]string
}

type contextCommandItem struct{ Command, CWD string }

func daemonContextEvent(states map[string]*daemonContextState, method string, id, raw json.RawMessage, now time.Time) {
	var p struct {
		approvalRequestScope
		Turn struct {
			Items  []answerItem
			ID     string          `json:"id"`
			Status string          `json:"status"`
			Error  json.RawMessage `json:"error"`
		} `json:"turn"`
		Error                json.RawMessage   `json:"error"`
		WillRetry            *bool             `json:"willRetry"`
		TurnID               string            `json:"turnId"`
		ItemID               string            `json:"itemId"`
		Delta                string            `json:"delta"`
		RequestedPermissions json.RawMessage   `json:"permissions"`
		ThreadID             string            `json:"threadId"`
		StartedAtMS          *int64            `json:"startedAtMs"`
		CompletedAtMS        *int64            `json:"completedAtMs"`
		GrantRoot            string            `json:"grantRoot"`
		Changes              json.RawMessage   `json:"changes"`
		RequestID            json.RawMessage   `json:"requestId"`
		Reason               string            `json:"reason"`
		Command              json.RawMessage   `json:"command"`
		Kind                 json.RawMessage   `json:"kind"`
		Questions            []contextQuestion `json:"questions"`
		IsBlocking           *bool             `json:"isBlocking"`
		Item                 struct {
			answerItem
			Content []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content"`
			ClientID      string
			CWD           string          `json:"cwd"`
			Command       string          `json:"command"`
			Status        string          `json:"status"`
			ExitCode      *int            `json:"exitCode"`
			Changes       json.RawMessage `json:"changes"`
			StartedAtMS   *int64          `json:"startedAtMs"`
			CompletedAtMS *int64          `json:"completedAtMs"`
		} `json:"item"`
	}
	if json.Unmarshal(raw, &p) != nil || p.ThreadID == "" {
		return
	}
	state := states[p.ThreadID]
	// Display-only notifications cannot establish a thread, turn or tool.
	if method == "item/mcpToolCall/progress" || method == "turn/plan/updated" {
		if state == nil || state.ended || p.TurnID == "" || !state.acceptTurn(p.TurnID) {
			return
		}
		if method == "item/mcpToolCall/progress" {
			state.progress.updateMCP(p.TurnID, p.ItemID, raw)
		} else if p.TurnID == state.activeTurn || p.TurnID == state.progress.turn {
			state.progress.updatePlan(raw)
			state.progress.retryUntil = time.Time{}
		}
		return
	}
	if state == nil {
		if len(states) >= 256 {
			return
		}
		state = &daemonContextState{requests: map[string]SessionContext{}, commands: map[string]contextCommandItem{}}
		states[p.ThreadID] = state
	}
	agentItem := p.Item.Type == "agentMessage" && (method == "item/completed" || method == "item/started")
	restricted := agentItem && restrictedAnswer(p.Item.Moderation)
	if restricted {
		state.answers.note(p.TurnID, p.Item.ID)
		state.answers.protect(&state.latest)
	}
	if (method == "item/started" || method == "item/completed" || method == "item/agentMessage/delta") &&
		(state.ended || state.activeTurn != "" && p.TurnID != state.activeTurn) {
		return
	}
	c := SessionContext{At: now, ThreadID: p.ThreadID, TurnID: p.TurnID, ItemID: p.ItemID, Source: "LIVE"}
	commandID := ""
	if p.Item.ID != "" {
		commandID = p.TurnID + "/" + p.Item.ID
	}
	switch method {
	case "turn/started":
		states[p.ThreadID] = &daemonContextState{answers: state.answers, activeTurn: p.Turn.ID, turnObserved: true, requests: map[string]SessionContext{}, commands: map[string]contextCommandItem{}}
		return
	case "thread/closed":
		delete(states, p.ThreadID)
		return
	case "turn/completed", "turn/interrupted":
		if !state.acceptTurn(p.Turn.ID) {
			return
		}
		// Native turn/completed may itself carry the final agent item. The
		// last delta/item notification isn't guaranteed to have the decision.
		for _, item := range p.Turn.Items {
			if item.Type == "agentMessage" && restrictedAnswer(item.Moderation) {
				state.answers.note(p.Turn.ID, item.ID)
				c.Kind, c.TurnID, c.ItemID = SessionContextReply, p.Turn.ID, item.ID
				c.withholdAnswer()
				state.latest = c
			}
		}
		state.finishedTurn = p.Turn.ID
		state.progress = sessionProgressState{}
		// Keep the observed task alongside its reply until the next turn.
		state.ended = true
		state.userItems = nil
		state.turnObserved = false
		state.streamItem, state.streamText = "", ""
		state.latest.Streaming = false
		state.promptToken, state.promptSpent, state.promptAttempt = "", false, ""
		state.promptDispatched = false
		state.completed = method == "turn/completed" && p.Turn.Status == "completed"
		clear(state.requests)
		state.approvalsLimited = false
		clear(state.commands)
		clear(state.patches)
		if state.latest.Kind == SessionContextActivity && state.latest.Activity.Command != "" {
			state.latest.Text = state.latest.Activity.Prose
		}
		state.activity = sessionActivityState{}
		state.latest.Activity = SessionActivity{}
		if method == "turn/completed" && p.Turn.Status == "failed" {
			c.TurnID = p.Turn.ID
			if len(p.Turn.Error) > 0 && string(p.Turn.Error) != "null" || state.latest.Kind != SessionContextFailure {
				state.latest = sessionFailureContext(c, p.Turn.Error)
			}
		}
		return
	case "error":
		if p.WillRetry == nil || state.ended || state.activeTurn != "" && p.TurnID != state.activeTurn {
			return
		}
		failure := sessionFailureContext(c, p.Error)
		if !failureAffectsTurn(failure) {
			return
		}
		if *p.WillRetry {
			// No retry-ended event exists. Yield to fresh work or expire the
			// transient notice; never forward arbitrary API diagnostics.
			if p.TurnID != "" && (p.TurnID == state.activeTurn || p.TurnID == state.progress.turn) {
				state.progress.retryUntil = now.Add(10 * time.Second)
				state.progress.overloaded = failure.FailureCode == "serverOverloaded"
			}
			return
		}
		state.progress = sessionProgressState{}
		state.latest = failure
		state.ended, state.completed = true, false
		state.streamItem, state.streamText = "", ""
		// A definitive non-retrying failure closes this attempt even when no
		// turn/completed follows. Do not carry its consumed editor into recovery.
		// Offers still require a separately observed quiescent runtime status.
		state.promptToken, state.promptSpent, state.promptAttempt, state.turnToken = "", false, "", ""
		state.promptDispatched = false
		clear(state.requests)
		return
	case "serverRequest/resolved":
		delete(state.requests, string(p.RequestID))
		return
	case "item/commandExecution/requestApproval":
		kind := "command" // legacy servers omit the discriminator
		kindValid := len(p.Kind) == 0 || json.Unmarshal(p.Kind, &kind) == nil && (kind == "command" || kind == "humanCommand" || kind == "writeStdin") && string(p.Kind) != "null"
		if kindValid && kind == "writeStdin" {
			configureStdinApproval(&c, raw)
			break
		}
		var command string
		commandValid := len(p.Command) == 0 || string(p.Command) == "null" || json.Unmarshal(p.Command, &command) == nil
		previous := state.commands[p.TurnID+"/"+p.ItemID]
		if command == "" && kind != "humanCommand" {
			command = previous.Command
		}
		if p.CWD == "" && kind != "humanCommand" {
			p.CWD = previous.CWD
		}
		c.Kind = SessionContextApproval
		c.RequiredHumanApproval = kindValid && kind == "humanCommand"
		c.Text = strings.TrimSpace(p.Reason + "\nCommand: " + command + "\nDirectory: " + p.CWD)
		special := func(raw json.RawMessage) bool { return len(raw) > 0 && string(raw) != "null" }
		if special(p.Network) && kindValid && kind == "command" && !special(p.Permissions) && p.TurnID != "" && p.ItemID != "" {
			configureNetworkApproval(&c, p.Network, p.Decisions, p.Reason)
			break
		}
		if special(p.Network) {
			c.Text += "\nNetwork request:\n" + observedScope(p.Network)
		}
		if special(p.Permissions) {
			c.Text += "\nPermissions:\n" + observedScope(p.Permissions)
		}
		c.ApprovalOptions, c.ApprovalDecisions = commandApprovalOptions(p.Decisions)
		if c.RequiredHumanApproval {
			c.Text = "HUMAN APPROVAL REQUIRED\nManaged policy requires approval each time.\n" + c.Text
			var once [8]ApprovalOption
			n := 0
			for _, option := range c.ApprovalOptions {
				if oneTimeApproval(option.Kind) {
					once[n] = option
					n++
				}
			}
			c.ApprovalOptions = once
		}
		for _, option := range c.ApprovalOptions {
			if option.Detail != "" {
				c.Text += "\nPersistent command-prefix rule: " + option.Detail
			}
		}
		allowed := c.ApprovalOptions[0].Kind != ""
		// Check completeness and supported action semantics independently of
		// normal display formatting. Preserve the original command and directory.
		switch {
		case !kindValid:
			c.ApprovalBlocked = "approval-kind"
		case special(p.Network):
			c.ApprovalBlocked = "network"
		case special(p.Permissions):
			c.ApprovalBlocked = "permissions"
		case !commandValid:
			c.ApprovalBlocked = "command-format"
		case command == "":
			c.ApprovalBlocked = "missing-command"
		case p.CWD == "":
			c.ApprovalBlocked = "missing-directory"
		case p.TurnID == "" || p.ItemID == "" || c.RequiredHumanApproval && (state.ended || state.activeTurn != "" && p.TurnID != state.activeTurn):
			c.ApprovalBlocked = "missing-identity"
		case !allowed:
			c.ApprovalBlocked = "decisions"
		case !approvalTextFits(c.Text) || !approvalTextFits(p.Reason) || !approvalTextFits(command) || !approvalTextFits(p.CWD):
			c.ApprovalBlocked = "truncated"
		case !approvalTextDisplayable(c.Text) || !approvalTextDisplayable(p.Reason) || !approvalTextDisplayable(command) || !approvalTextDisplayable(p.CWD):
			c.ApprovalBlocked = "sanitised"
		default:
			c.ApprovalToken = rand.Text()
			c.CommandDetails = ApprovalCommandDetails{Justification: SanitizeApprovalText(p.Reason), Command: command, Directory: p.CWD}
		}
	case "item/fileChange/requestApproval":
		c.Kind, c.Text = SessionContextApproval, p.Reason
		if c.Text == "" {
			c.Text = "File changes requested"
		}
		if p.GrantRoot != "" {
			c.Text += "\nRoot: " + p.GrantRoot
		}
		c.FileChanges = state.patches[p.TurnID+"/"+p.ItemID]
		configureFileApproval(&c, p.GrantRoot, state)
		_, observed := state.patches[p.TurnID+"/"+p.ItemID]
		c.fileApprovalRecoverable = !observed && c.ApprovalBlocked == "file-change" && c.FileChanges == ""
	case "item/fileChange/patchUpdated":
		state.capturePatch(p.TurnID, p.ItemID, p.Changes)
		return
	case "mcpServer/elicitation/request":
		configureMCPApproval(&c, raw)
	case "item/permissions/requestApproval":
		c.ApprovalBlocked = "permissions"
		c.Kind, c.Text = SessionContextApproval, p.Reason
		if c.Text == "" {
			c.Text = "Additional permissions requested"
		}
		scope := observedScope(p.RequestedPermissions)
		c.ActionDetails = ApprovalActionDetails{Kind: "permissions", Scope: scope, Justification: SanitizeApprovalText(p.Reason), Directory: SanitizeApprovalText(p.CWD), Environment: SanitizeApprovalText(p.EnvironmentID)}
		c.Text += "\nPermissions:\n" + scope
		if p.CWD != "" {
			c.Text += "\nDirectory: " + p.CWD
		}
	case "item/tool/requestUserInput", "tool/requestUserInput":
		if p.IsBlocking != nil && !*p.IsBlocking {
			return
		}
		c.Kind, c.Text = SessionContextQuestion, questionContext(p.Questions)
		if p.TurnID != "" && p.ItemID != "" && validPromptQuestions(p.Questions) && SanitizeSessionContext(c.Text) == c.Text {
			encoded, _ := json.Marshal(p.Questions)
			if len(encoded) <= 8192 {
				c.InputToken, c.InputQuestions = rand.Text(), string(encoded)
			}
		}
	case "item/completed":
		if p.TurnID != "" && p.TurnID == state.progress.turn {
			delete(state.progress.items, p.Item.ID)
		}
		state.progress.retryUntil = time.Time{}
		if p.Item.Type == "userMessage" {
			// Started items and the steer RPC acknowledgement are not proof
			// that input has been incorporated. Only this completion is.
			if p.Item.ID != "" && p.TurnID != "" && p.TurnID == state.activeTurn &&
				!slices.Contains(state.completedSteers, p.Item.ClientID) {
				if id, err := uuid.Parse(p.Item.ClientID); err == nil && id.Version() == 4 && id.Variant() == uuid.RFC4122 && id.String() == p.Item.ClientID {
					state.completedSteers = append(state.completedSteers, p.Item.ClientID)
					if len(state.completedSteers) > 64 {
						state.completedSteers = state.completedSteers[1:]
					}
				}
			}
			if state.observeUserMessage(p.Item.ID, p.TurnID, userMessageText(p.Item.Content)) && !state.latest.HasDisplayText() {
				c.Kind = SessionContextActivity
				state.latest = c
			}
			return
		}
		for key, request := range state.requests {
			if p.Item.ID != "" && request.ItemID == p.Item.ID && request.TurnID == p.TurnID {
				delete(state.requests, key)
			}
		}
		delete(state.commands, p.TurnID+"/"+p.Item.ID)
		delete(state.patches, p.TurnID+"/"+p.Item.ID)
		if p.Item.Type == "commandExecution" {
			status := p.Item.Status
			if p.Item.ExitCode != nil {
				if *p.Item.ExitCode != 0 {
					status = "failed"
				} else if status != "failed" && status != "declined" {
					status = "completed"
				}
			}
			state.activity.commandTimed(commandID, p.Item.Command, status, true,
				itemLifecycleTime(p.Item.StartedAtMS, p.StartedAtMS, now),
				itemLifecycleTime(p.Item.CompletedAtMS, p.CompletedAtMS, now))
			if state.latest.Kind != SessionContextReply {
				state.latest = state.activity.context(c)
			}
			return
		}
		if p.Item.Type != "agentMessage" {
			return
		}
		if state.activeTurn != "" && p.TurnID != state.activeTurn {
			return
		}
		if state.streamItem == p.Item.ID {
			state.streamItem, state.streamText = "", ""
		}
		c.ItemID = p.Item.ID
		if state.answers.covers(p.TurnID, p.Item.ID) {
			c.Kind = SessionContextReply
			c.withholdAnswer()
			state.activity = sessionActivityState{}
			break
		}
		c.Kind, c.Text = SessionContextActivity, p.Item.Text
		if p.Item.Phase == "final_answer" {
			c.Kind = SessionContextReply
			state.activity = sessionActivityState{}
		} else {
			prose := SanitizeSessionContext(p.Item.Text)
			if prose == "" {
				return
			}
			state.activity.prose = prose
			state.activity.proseTurnID = p.TurnID
			c = state.activity.context(c)
		}
	case "item/started":
		state.progress.retryUntil = time.Time{}
		state.progress.start(p.TurnID, p.Item.ID, p.Item.Type, raw)
		if p.Item.Type == "fileChange" {
			state.capturePatch(p.TurnID, p.Item.ID, p.Item.Changes)
			return
		}
		if p.Item.Type == "userMessage" {
			return
		}
		if p.Item.Type == "agentMessage" {
			if state.activeTurn != "" && p.TurnID != state.activeTurn {
				return
			}
			if state.answers.covers(p.TurnID, p.Item.ID) {
				state.streamItem, state.streamText = "", ""
				c.ItemID, c.Kind = p.Item.ID, SessionContextReply
				c.withholdAnswer()
				break
			}
			state.streamItem, state.streamTurn, state.streamPhase = p.Item.ID, p.TurnID, p.Item.Phase
			state.streamText = boundedStreamText(p.Item.Text)
			return
		}
		if p.Item.Type != "commandExecution" {
			return
		}
		c.Kind, c.Text = SessionContextActivity, p.Item.Command
		// The lifecycle event establishes this even on older payloads that
		// omit status. Pending approvals still take presentation precedence.
		state.activity.commandTimed(commandID, p.Item.Command, "inProgress", false,
			itemLifecycleTime(p.Item.StartedAtMS, p.StartedAtMS, now), time.Time{})
		c = state.activity.context(c)
		if state.commands == nil {
			state.commands = map[string]contextCommandItem{}
		}
		if len(state.commands) < 64 {
			// Keep one character beyond the display limit so oversized items
			// remain ineligible for approval, without retaining unbounded text.
			bounded := func(s string) string {
				r := []rune(s)
				if len(r) > approvalTextLimit+1 {
					return string(r[:approvalTextLimit+1])
				}
				return s
			}
			state.commands[p.TurnID+"/"+p.Item.ID] = contextCommandItem{bounded(p.Item.Command), bounded(p.Item.CWD)}
		}
	case "item/agentMessage/delta":
		if p.ItemID == "" || p.ItemID != state.streamItem || p.TurnID != state.streamTurn {
			return
		}
		state.progress.retryUntil = time.Time{}
		state.streamText = boundedStreamText(state.streamText + p.Delta)
		c.ItemID, c.Streaming = p.ItemID, true
		c.Kind, c.Text = SessionContextActivity, SanitizeSessionContext(state.streamText)
		if state.streamPhase == "final_answer" {
			c.Kind = SessionContextReply
		} else {
			state.activity.prose, state.activity.proseTurnID = c.Text, p.TurnID
			c = state.activity.context(c)
		}
	default:
		return
	}
	if c.Kind == SessionContextApproval {
		c.Text = SanitizeApprovalText(c.Text)
	} else {
		c.Text = SanitizeSessionContext(c.Text)
	}
	if !c.HasDisplayText() {
		return
	}
	if c.pending() {
		state.promptToken = ""
		if len(id) == 0 || string(id) == "null" {
			return
		}
		c.RequestID = string(id)
		old, exists := state.requests[c.RequestID]
		if c.Kind == SessionContextApproval {
			prose := ""
			if p.TurnID != "" && p.TurnID == state.activity.proseTurnID {
				prose = state.activity.prose
			}
			if exists && old.Kind == c.Kind && old.TurnID == c.TurnID && old.ItemID == c.ItemID {
				// Replays refresh capabilities, not historical context.
				prose = old.ApprovalContext
			}
			c.ApprovalContext = distinctApprovalContext(prose, p.Reason)
		}
		if exists {
			// A replay refreshes the capability, not its queue position.
			c.At = old.At
		}
		if exists || len(state.requests) < 16 {
			state.requests[string(id)] = c
		} else if c.Kind == SessionContextApproval {
			state.approvalsLimited = true
		}
	} else {
		state.latest = c
	}
}

// New servers embed these fields on the item; old lifecycle notifications put
// them on the envelope. A present invalid item value must not be hidden by a
// contradictory envelope. Never trust zero/negative or future wall-clock times.
func itemLifecycleTime(item, envelope *int64, now time.Time) time.Time {
	if item == nil {
		item = envelope
	}
	if item == nil || *item <= 0 {
		return time.Time{}
	}
	at := time.UnixMilli(*item)
	if at.After(now) {
		return time.Time{}
	}
	return at
}

func (s *daemonContextState) acceptTurn(id string) bool {
	current := s.activeTurn
	if current == "" {
		current = s.finishedTurn
	}
	return id == "" || current == "" || id == current
}

func distinctApprovalContext(prose, reason string) string {
	prose = SanitizeSessionContext(prose)
	if strings.EqualFold(strings.Join(strings.Fields(prose), " "), strings.Join(strings.Fields(SanitizeSessionContext(reason)), " ")) {
		return ""
	}
	return prose
}

func daemonContextSnapshot(states map[string]*daemonContextState, ids []string, statuses map[string]sessionRuntimeStatus) map[string]SessionContext {
	out := map[string]SessionContext{}
	for _, id := range ids {
		state := states[id]
		if state == nil {
			continue
		}
		c := state.latest
		count := 0
		for _, request := range state.requests {
			if request.Kind == SessionContextApproval && statuses[id] != sessionRuntimeApproval || request.Kind == SessionContextQuestion && statuses[id] != sessionRuntimeInput {
				continue
			}
			if request.Kind == SessionContextApproval {
				count++
			}
			c = preferSessionContext(c, request)
		}
		c.PendingApprovals = count
		c.CurrentTask, c.LatestGuidance = state.task, state.guidance
		c.LatestGuidanceID = state.guidanceID
		c.CompletedSteerIDs = strings.Join(state.completedSteers, "\n")
		if c.ThreadID == "" && (c.CurrentTask != "" || c.LatestGuidance != "" || c.CompletedSteerIDs != "") {
			c.ThreadID, c.TurnID, c.Source = id, state.activeTurn, "LIVE"
		}
		c.PendingApprovalsLimited = state.approvalsLimited && statuses[id] == sessionRuntimeApproval
		if c.HasDisplayText() || c.CurrentTask != "" || c.LatestGuidance != "" || c.CompletedSteerIDs != "" || c.PendingApprovalsLimited {
			out[id] = c
		}
	}
	return out
}

// Retain raw whitespace across deltas, sanitizing the assembled display only.
// The byte cap also bounds malicious escape-only streams before sanitization.
func boundedStreamText(text string) string {
	const limit = sessionContextLimit * 8
	if len(text) > limit {
		return text[:limit]
	}
	return text
}

func userMessageText(content []struct {
	Type string `json:"type"`
	Text string `json:"text"`
}) string {
	var parts []string
	for _, item := range content {
		if item.Type == "text" {
			parts = append(parts, item.Text)
		}
	}
	return SanitizeSessionContext(strings.Join(parts, "\n"))
}

func (s *daemonContextState) observeUserMessage(id, turn, text string) bool {
	if id == "" || s.userItems[id] || s.completed || s.activeTurn != "" && turn != s.activeTurn || len(s.userItems) >= 64 {
		return false
	}
	if s.userItems == nil {
		s.userItems = map[string]bool{}
	}
	first := len(s.userItems) == 0
	s.userItems[id] = true
	if first && s.turnObserved {
		s.task = text
	} else {
		s.guidance = text
		s.guidanceID = id
	}
	return true
}
