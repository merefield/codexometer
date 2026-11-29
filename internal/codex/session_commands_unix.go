//go:build unix

package codex

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"
)

type commandModel struct {
	ID, Model, DisplayName, Description, DefaultReasoningEffort string
	Hidden                                                      bool
	SupportedReasoningEfforts                                   []struct{ ReasoningEffort, Description string }
	ServiceTiers                                                []struct{ ID, Name, Description string }
}

type commandThread struct {
	ID, Cwd, Name string
	Status        struct {
		Type        string
		ActiveFlags []string
	}
	Environments []struct {
		EnvironmentID string `json:"environmentId"`
	}
}

func threadAcceptsModelSettings(kind string) bool {
	// This changes the defaults for subsequent turns, so an active turn is
	// not a blocker. Unknown or unloaded threads cannot be targeted.
	return kind == "active" || threadAcceptsFollowup(kind)
}

func (p *daemonStatusProvider) bumpCommandTransitionLocked(id string) {
	if p.commandTransitions == nil {
		p.commandTransitions = make(map[string]uint64)
	}
	p.commandTransitions[id]++
}

func (p *daemonStatusProvider) sessionCommandScope(id, path string) string {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.connection == nil {
		return ""
	}
	status := p.statuses[id]
	transition := p.commandTransitions[id]
	goalScope := ""
	if path == "goal" || strings.HasPrefix(path, "goal/") || strings.HasPrefix(path, "goal ") {
		goalScope = goalIdentity(p.goals[id].goal)
		if path == "goal" {
			goalScope = commandDigest(p.goals[id].goal)
		}
		status, transition = sessionRuntimeUnknown, 0
	}
	if path == "" || path == "help" {
		status = sessionRuntimeUnknown // Root names/help survive ordinary turn transitions.
		transition = 0
	}
	// Resuming a thread can repeat its settings notification. Invalidate on
	// effective values, not notification counters, so warming can settle.
	return commandDigest([]any{p.commandGeneration, status, transition, p.threadDirectories[id], p.threadSettings[id], p.permissionSettings[id], goalScope})
}

func commandText(value string) string  { return SanitizeSessionContext(value) }
func commandSafe(value string) bool    { return value != "" && commandText(value) == value }
func commandLabel(value string) string { return strings.Join(strings.Fields(commandText(value)), " ") }

func (p *daemonStatusProvider) commandThread(ctx context.Context, id string) (commandThread, error) {
	if id == "" || len(id) > 512 {
		return commandThread{}, ErrSessionCommand
	}
	if err := p.ensureConnected(ctx); err != nil {
		return commandThread{}, err
	}
	loaded, err := p.loadedThreads(ctx)
	if err != nil {
		return commandThread{}, err
	}
	if _, ok := loaded[id]; !ok {
		return commandThread{}, ErrSessionCommand
	}
	var response struct{ Thread commandThread }
	err = p.request(ctx, "thread/read", map[string]any{"threadId": id, "includeTurns": false}, &response)
	if err != nil {
		return response.Thread, err
	}
	if response.Thread.ID != id || response.Thread.Cwd == "" {
		return commandThread{}, ErrSessionCommand
	}
	return response.Thread, nil
}

// Pagination and total inventory are bounded. Repeated cursors fail rather
// than returning a partial set which might look authoritative.
func (p *daemonStatusProvider) commandRows(ctx context.Context, method string, params map[string]any) ([]json.RawMessage, error) {
	var rows []json.RawMessage
	seen := map[string]bool{}
	for page := 0; page < 32; page++ {
		var response struct {
			Data       []json.RawMessage
			NextCursor *string
		}
		if err := p.request(ctx, method, params, &response); err != nil {
			return nil, err
		}
		rows = append(rows, response.Data...)
		if len(rows) > 2048 {
			return nil, ErrSessionCommand
		}
		if response.NextCursor == nil || *response.NextCursor == "" {
			return rows, nil
		}
		if seen[*response.NextCursor] {
			return nil, ErrSessionCommand
		}
		seen[*response.NextCursor] = true
		params["cursor"] = *response.NextCursor
	}
	return nil, ErrSessionCommand
}

func (p *daemonStatusProvider) commandModels(ctx context.Context, provider string) ([]commandModel, error) {
	params := map[string]any{}
	if provider != "" {
		params["modelProvider"] = provider
	}
	rows, err := p.commandRows(ctx, "model/list", params)
	if err != nil {
		return nil, err
	}
	var models []commandModel
	for _, raw := range rows {
		var model commandModel
		if json.Unmarshal(raw, &model) == nil && !model.Hidden && commandSafe(model.Model) {
			models = append(models, model)
		}
	}
	return models, nil
}

func (p *daemonStatusProvider) sessionCommandModels(ctx context.Context, current QuotaSession) ([]commandModel, error) {
	models, err := p.commandModels(ctx, current.ModelProvider)
	if err == nil {
		_, err = p.checkQuotaSettings(ctx, current)
	}
	return models, err
}

func (p *daemonStatusProvider) SessionCommands(ctx context.Context, id, path string) (SessionCommandMenu, error) {
	return p.sessionCommands(ctx, id, path, nil)
}

func (p *daemonStatusProvider) sessionCommandTree(ctx context.Context, id, path string) (SessionCommandMenu, map[string]commandMenuBranch, error) {
	branches := make(map[string]commandMenuBranch)
	menu, err := p.sessionCommands(ctx, id, path, func(path string, branch commandMenuBranch) { branches[path] = branch })
	return menu, branches, err
}

func (p *daemonStatusProvider) sessionCommands(ctx context.Context, id, path string, collect func(string, commandMenuBranch)) (SessionCommandMenu, error) {
	if !ValidSessionCommandPath(path) {
		return SessionCommandMenu{}, ErrSessionCommand
	}
	path = strings.TrimPrefix(strings.TrimSpace(path), "/")
	if name, ok := strings.CutPrefix(path, "rename "); ok {
		path = "rename/" + url.PathEscape(strings.TrimSpace(name))
	}
	path = goalCommandPath(path)
	var parseErr error
	path, parseErr = permissionCommandPath(path)
	if parseErr != nil {
		return SessionCommandMenu{}, parseErr
	}
	if directory, ok := strings.CutPrefix(path, "cd "); ok {
		path = "cd/" + url.PathEscape(strings.TrimSpace(directory))
	}
	if !ValidSessionCommandPath(path) {
		return SessionCommandMenu{}, ErrSessionCommand
	}
	thread, err := p.commandThread(ctx, id)
	if err != nil {
		return SessionCommandMenu{}, err
	}
	menu, err := p.commandMenu(ctx, thread, path, collect)
	if err != nil {
		return menu, err
	}
	return p.finalizeCommandMenu(thread, path, menu), nil
}

func (p *daemonStatusProvider) finalizeCommandMenu(thread commandThread, path string, menu SessionCommandMenu) SessionCommandMenu {
	state := parseSessionRuntimeStatus(thread.Status.Type, thread.Status.ActiveFlags)
	menu.humanWait = state == sessionRuntimeApproval || state == sessionRuntimeInput
	menu.Path = path
	p.mu.Lock()
	connection := fmt.Sprintf("%p", p.connection)
	p.mu.Unlock()
	status := thread.Status.Type
	if menu.Picker || strings.HasPrefix(path, "model/") || path == "goal" || strings.HasPrefix(path, "goal/") {
		// Model and speed settings target future turns. A turn transition is
		// not a settings conflict; changes to effective settings still are.
		status = ""
	}
	menu.Revision = commandDigest([]any{connection, thread.ID, thread.Cwd, status, thread.Name, menu.Revision})
	return normalizeCommandMenu(menu)
}

func normalizeCommandMenu(menu SessionCommandMenu) SessionCommandMenu {
	helpText := commandText
	if menu.Path == "goal" || strings.HasPrefix(menu.Path, "goal/") || menu.Path == "approve" || strings.HasPrefix(menu.Path, "approve/") {
		// A complete objective plus review instructions can exceed the ordinary
		// telemetry excerpt budget. Never silently clip an actionable review.
		helpText = func(s string) string { return strings.TrimSpace(SanitizeApprovalText(s)) }
	}
	safeHelp := helpText(menu.Help) == strings.TrimSpace(menu.Help)
	menu.Title, menu.Help = commandLabel(menu.Title), helpText(menu.Help)
	unique := make([]SessionCommandChoice, 0, len(menu.Choices))
	seen := map[string]bool{}
	for i := range menu.Choices {
		o := &menu.Choices[i]
		if o.method != "" && (!safeHelp || commandLabel(o.Label) != o.Label || helpText(o.Help) != strings.TrimSpace(o.Help)) {
			o.method = ""
			o.params = nil
			o.Help = "Complete safe help unavailable. Use Codex for this option."
			o.Unavailable = o.Help
		}
		o.Label, o.Help = commandLabel(o.Label), helpText(o.Help)
		o.Unavailable = commandText(o.Unavailable)
		o.ID = commandDigest([]any{o.Label, o.Help, o.Next, o.Unavailable, o.method, o.params})
		o.Action = o.method != ""
		o.Reversible = reversibleSessionCommand(*o)
		o.AlwaysConfirm = o.Action && o.params["permissions"] == ":danger-full-access"
		if !seen[o.ID] {
			unique = append(unique, *o)
			seen[o.ID] = true
		}
	}
	menu.Choices = unique
	return menu
}

func reversibleSessionCommand(o SessionCommandChoice) bool {
	if !o.Action {
		return false
	}
	switch o.method {
	case "thread/name/set":
		return len(o.params) == 2 && o.params["name"] != nil && o.params["threadId"] != nil
	case "thread/settings/update":
		changed := false
		for key := range o.params {
			switch key {
			case "threadId":
			case "model", "effort", "serviceTier", "collaborationMode":
				changed = true
			default:
				return false
			}
		}
		return changed && o.params["threadId"] != nil
	}
	return false
}

func (p *daemonStatusProvider) commandMenu(ctx context.Context, t commandThread, path string, collect func(string, commandMenuBranch)) (SessionCommandMenu, error) {
	m := SessionCommandMenu{Title: "/" + path, Help: "Live options from the shared Codex app-server.", Choices: []SessionCommandChoice{}}
	parts := strings.Split(path, "/")
	// Directory-scoped inventories must follow running settings after /cd,
	// even while the captured thread metadata still contains the old cwd.
	if parts[0] == "permissions" || parts[0] == "skills" || parts[0] == "hooks" {
		p.mu.Lock()
		conn := p.connection
		p.mu.Unlock()
		cwd, err := p.commandDirectory(ctx, conn, t.ID)
		if err != nil {
			return m, err
		}
		t.Cwd = cwd
		m.Revision = commandDigest(cwd)
	}

	if path == "" || path == "help" {
		families := []string{"rename", "cd", "cwd", "pwd", "model", "plan", "permissions", "approve", "skills", "apps", "mcp", "hooks", "experimental", "goal"}
		menus := make([]SessionCommandMenu, len(families))
		scopes := make([]string, len(families))
		errs := make([]error, len(families))
		var wg sync.WaitGroup
		for i, family := range families {
			scopes[i] = p.sessionCommandScope(t.ID, family)
			wg.Add(1)
			go func() { defer wg.Done(); menus[i], errs[i] = p.commandMenu(ctx, t, family, nil) }()
		}
		wg.Wait()
		for i, family := range families {
			if errs[i] == nil && (len(menus[i].Choices) > 0 || menus[i].Input) {
				help := menus[i].Help
				if family == "goal" {
					help = "View or change this session's goal and token budget."
				}
				m.Choices = append(m.Choices, SessionCommandChoice{Label: "/" + family, Help: help, Next: family})
				if collect != nil {
					collect(family, commandMenuBranch{p.finalizeCommandMenu(t, family, menus[i]), scopes[i]})
				}
			}
		}
		if current, err := p.readQuotaSession(ctx, t.ID); err == nil {
			if models, err := p.sessionCommandModels(ctx, current); err == nil {
				for _, model := range models {
					if model.Model == current.Model {
						for _, tier := range model.ServiceTiers {
							name := strings.ToLower(tier.Name)
							if commandSafe(tier.ID) && commandSafe(name) && !strings.ContainsAny(name, " /\t\n") && !commandReserved(name) {
								m.Choices = append(m.Choices, SessionCommandChoice{Label: "/" + name, Help: tier.Description, Next: "tier/" + url.PathEscape(tier.ID)})
							}
						}
					}
				}
			}
		}
		m.Title = "/ COMMANDS"
		m.Help = "Choose a command. Options/help are discovered live. Reversible session settings apply on explicit selection; permission and directory changes require confirmation by default. Model, reasoning, speed and permission settings target subsequent turns and can be sent during work; Plan changes require idle. Browse-only catalogues do not execute tools or change global configuration."
		return m, nil
	}
	switch parts[0] {
	case "cd", "cwd", "pwd":
		return p.commandDirectoryMenu(ctx, t, path)
	case "goal":
		return p.commandGoalMenu(ctx, t, path)
	case "permissions":
		return p.permissionMenu(ctx, t, path)
	case "approve":
		return p.autoReviewMenu(t, path)
	}
	if parts[0] == "rename" {
		m.Title = "/rename"
		m.Help = "Rename this session in Codex. Enter a single-line name and apply it. It does not send a prompt or change model settings."
		if path == "rename" {
			m.Input = true
			m.ReversibleInput = true
			m.InputLabel, m.InputLimit = "Session name", SessionRenameInputLimit
			m.Value = commandLabel(t.Name)
			return m, nil
		}
		if len(parts) != 2 {
			return m, ErrSessionCommand
		}
		name, err := url.PathUnescape(parts[1])
		if err != nil || name == "" || len([]rune(name)) > SessionRenameInputLimit || commandLabel(name) != name {
			return m, ErrSessionCommand
		}
		m.Choices = append(m.Choices, SessionCommandChoice{
			Label:  "Rename to " + name,
			Help:   "Current name: " + commandLabel(t.Name) + "\nNew name: " + name + "\nOnly this session's saved name changes.",
			method: "thread/name/set", params: map[string]any{"threadId": t.ID, "name": name},
		})
		return m, nil
	}
	if parts[0] == "model" || parts[0] == "tier" || parts[0] == "plan" {
		current, err := p.readQuotaSession(ctx, t.ID)
		if err != nil {
			return m, err
		}
		m.Revision = commandDigest([]any{current, t.Cwd})
		m.settings = &current
		setting := func(label, help string, params map[string]any) {
			params["threadId"] = t.ID
			if parts[0] == "model" && !threadAcceptsModelSettings(t.Status.Type) {
				m.Choices = append(m.Choices, SessionCommandChoice{Label: label, Help: help, Unavailable: "Session state unavailable; refresh before changing model."})
				return
			}
			if !threadAcceptsFollowup(t.Status.Type) && parts[0] == "plan" {
				m.Choices = append(m.Choices, SessionCommandChoice{Label: label, Help: help, Unavailable: "Waiting for idle. Refresh options when this turn finishes."})
				return
			}
			m.Choices = append(m.Choices, SessionCommandChoice{Label: label, Help: help, method: "thread/settings/update", params: params})
		}
		switch parts[0] {
		case "model", "tier":
			models, err := p.sessionCommandModels(ctx, current)
			if err != nil {
				return m, err
			}
			if path == "model" {
				m.Help = "Select a model, then one of its advertised reasoning levels. Changes apply to subsequent turns in this session; automatic quota thresholds may later replace them."
				for _, model := range models {
					m.Choices = append(m.Choices, SessionCommandChoice{Label: model.Model, Help: model.Description, Next: "model/" + url.PathEscape(model.Model)})
				}
				return m, nil
			}
			if len(parts) != 2 {
				return m, ErrSessionCommand
			}
			target, err := url.PathUnescape(parts[1])
			if err != nil {
				return m, err
			}
			for _, model := range models {
				if parts[0] == "model" && model.Model == target {
					m.Help = model.Description + "\nSelect reasoning effort. Codex applies this setting to subsequent turns without changing the running turn. Existing speed will be reset to the server default to avoid carrying an unsupported tier to another model."
					for _, effort := range model.SupportedReasoningEfforts {
						if commandSafe(effort.ReasoningEffort) {
							setting(effort.ReasoningEffort, effort.Description, map[string]any{"model": model.Model, "effort": effort.ReasoningEffort, "serviceTier": nil})
						}
					}
					if len(model.SupportedReasoningEfforts) == 0 && commandSafe(model.DefaultReasoningEffort) {
						setting(model.DefaultReasoningEffort, "Server-advertised default reasoning effort.", map[string]any{"model": model.Model, "effort": model.DefaultReasoningEffort, "serviceTier": nil})
					}
					return m, nil
				}
				if parts[0] == "tier" && model.Model == current.Model {
					advertised := false
					for _, tier := range model.ServiceTiers {
						if tier.ID == target && commandSafe(tier.ID) && commandSafe(tier.Name) {
							m.Title = "/" + strings.ToLower(tier.Name)
							advertised = true
							break
						}
					}
					if !advertised {
						return m, ErrSessionCommand
					}
					m.Picker = true
					m.Help = "Choose a speed for this session. Changes apply to subsequent turns; automatic quota thresholds may later replace them."
					setting("Standard (default)", "Clear this session's explicit speed override and use the server default.", map[string]any{"serviceTier": nil})
					m.Choices[len(m.Choices)-1].Selected = canonicalQuotaSessionTier(current.Tier) == "default"
					seen := map[string]bool{"default": true}
					for _, tier := range model.ServiceTiers {
						if !commandSafe(tier.ID) || !commandSafe(tier.Name) || seen[tier.ID] {
							continue
						}
						seen[tier.ID] = true
						setting(tier.Name, tier.Description, map[string]any{"serviceTier": tier.ID})
						m.Choices[len(m.Choices)-1].Selected = canonicalQuotaSessionTier(current.Tier) == canonicalQuotaTier(tier.ID)
					}
					return m, nil
				}
			}
		case "plan":
			m.Help = "Choose an advertised collaboration mode for subsequent turns. Uses Codex's built-in mode instructions, not a generated prompt."
			rows, err := p.commandRows(ctx, "collaborationMode/list", map[string]any{})
			if err != nil {
				return m, err
			}
			for _, raw := range rows {
				var v struct {
					Name, Mode string
					Model      *string
					Effort     *string `json:"reasoning_effort"`
				}
				if json.Unmarshal(raw, &v) != nil || !commandSafe(v.Mode) {
					continue
				}
				model, effort := current.Model, current.Effort
				if v.Model != nil {
					model = *v.Model
				}
				if v.Effort != nil {
					effort = *v.Effort
				}
				setting(v.Name, v.Mode+" // "+model+" // "+effort, map[string]any{"collaborationMode": map[string]any{"mode": v.Mode, "settings": map[string]any{"model": model, "reasoning_effort": effort, "developer_instructions": nil}}})
			}
			return m, nil
		}
		return m, ErrSessionCommand
	}
	if len(parts) == 1 {
		return p.commandCatalogue(ctx, t, path)
	}
	return m, ErrSessionCommand
}

func commandReserved(s string) bool {
	if IsLocalSessionCommand(s) {
		return true
	}
	for _, name := range []string{"help", "rename", "cd", "cwd", "pwd", "model", "tier", "plan", "permissions", "approve", "skills", "apps", "mcp", "hooks", "experimental", "goal"} {
		if s == name {
			return true
		}
	}
	return false
}

func (p *daemonStatusProvider) ExecuteSessionCommand(ctx context.Context, id, path, revision, choice string) error {
	p.settingsMu.Lock()
	defer p.settingsMu.Unlock()
	p.mu.Lock()
	conn := p.connection
	p.mu.Unlock()
	if conn == nil || p.settingsClosed {
		return ErrSessionCommand
	}
	m, err := p.SessionCommands(ctx, id, path)
	if err != nil {
		return err
	}
	if m.Revision != revision {
		return ErrSessionCommand
	}
	if m.Path == ScheduleGoalResumePath {
		return ErrSessionCommand // The opted-in local scheduler owns this action.
	}
	for _, o := range m.Choices {
		if o.ID == choice && o.Action {
			if m.humanWait && (m.permissions != nil || o.method == "thread/approveGuardianDeniedAction") {
				return ErrSessionCommand
			}
			if strings.HasPrefix(o.method, "thread/goal/") {
				return p.executeGoalCommand(ctx, conn, id, o, GoalResumeTarget{}, nil)
			}
			if o.method == "thread/approveGuardianDeniedAction" {
				return p.approveAutoReview(ctx, conn, id, o)
			}
			_, hasTier := o.params["serviceTier"]
			_, changingModel := o.params["model"]
			speedOnly := m.Picker && o.method == "thread/settings/update" && hasTier && len(o.params) == 2
			p.mu.Lock()
			valid := p.connection == conn && (changingModel || speedOnly || o.method == "thread/name/set" || !p.commandHumanWaitLocked(id))
			p.mu.Unlock()
			if !valid {
				return ErrSessionCommand
			}
			if cwd, changingDirectory := o.params["cwd"].(string); changingDirectory {
				var queue struct {
					Data       *[]json.RawMessage
					NextCursor *string
				}
				if err := p.requestOn(ctx, conn, "thread/queue/list", map[string]any{"threadId": id, "limit": 1}, &queue); err != nil {
					return err
				}
				if queue.Data == nil || len(*queue.Data) != 0 || (queue.NextCursor != nil && *queue.NextCursor != "") {
					return ErrSessionCommand
				}
				if err := p.requestOn(ctx, conn, o.method, o.params, nil); err != nil {
					return err
				}
				// An empty settings response acknowledges queuing only. Read the
				// running configuration before reporting success; old servers may
				// silently ignore a field they do not recognise. Never retry writes.
				verifyCtx, cancel := context.WithTimeout(ctx, daemonStatusRefreshEvery)
				defer cancel()
				ticker := time.NewTicker(100 * time.Millisecond)
				defer ticker.Stop()
				for {
					active, err := p.commandDirectory(verifyCtx, conn, id)
					if err != nil {
						return err
					}
					if active == cwd {
						return nil
					}
					select {
					case <-verifyCtx.Done():
						return fmt.Errorf("directory update unconfirmed: %w", verifyCtx.Err())
					case <-ticker.C:
					}
				}
			}
			if m.permissions != nil {
				before, err := p.readPermissions(ctx, conn, id)
				if err != nil {
					return err
				}
				if commandDigest(before) != commandDigest(m.permissions) {
					return ErrSessionCommand
				}
				permission := ""
				if before.Profile != nil {
					permission = before.Profile.ID
				}
				if v, ok := o.params["permissions"].(string); ok {
					permission = v
				}
				return p.writeVerifiedPermissions(ctx, conn, id, permission, o.params)
			}
			if m.Picker || changingModel {
				if m.settings == nil {
					return ErrSessionCommand
				}
				current, err := p.checkQuotaSettings(ctx, *m.settings)
				if err != nil {
					return err
				}
				if model, ok := o.params["model"].(string); ok {
					current.Model = model
				}
				if effort, ok := o.params["effort"].(string); ok {
					current.Effort = effort
				}
				current.Tier = nil
				if tier, ok := o.params["serviceTier"].(string); ok {
					current.Tier = &tier
				}
				if changingModel {
					// Discovery can outlive the original thread state. Active is
					// valid: the native RPC sets defaults for subsequent turns.
					thread, err := p.commandThread(ctx, id)
					if err != nil {
						return err
					}
					if !threadAcceptsModelSettings(thread.Status.Type) {
						return ErrSessionCommand
					}
				}
				return p.writeQuotaSettingsOn(ctx, conn, current, o.params)
			}
			return p.requestOn(ctx, conn, o.method, o.params, nil)
		}
	}
	return ErrSessionCommand
}

// Read-only inventory deliberately does not infer toggle, installation, OAuth
// or arbitrary tool-execution semantics from a discovered name.
func (p *daemonStatusProvider) commandCatalogue(ctx context.Context, t commandThread, path string) (SessionCommandMenu, error) {
	m := SessionCommandMenu{Title: "/" + path, Help: "Browse-only catalogue from Codex. Select an entry to read its supplied help; use Codex to invoke or configure it.", Choices: []SessionCommandChoice{}}
	method := map[string]string{"skills": "skills/list", "apps": "app/list", "mcp": "mcpServerStatus/list", "hooks": "hooks/list", "experimental": "experimentalFeature/list"}[path]
	if method == "" { // Catalog tier aliases such as /fast, never assumed IDs.
		root, err := p.commandMenu(ctx, t, "", nil)
		if err != nil {
			return m, err
		}
		for _, o := range root.Choices {
			if o.Label == "/"+path {
				return p.commandMenu(ctx, t, o.Next, nil)
			}
		}
		return m, ErrSessionCommand
	}
	params := map[string]any{}
	switch path {
	case "skills":
		params["cwds"] = []string{t.Cwd}
	case "apps", "mcp", "experimental":
		params["threadId"] = t.ID
	}
	var rows []json.RawMessage
	var err error
	if path == "hooks" {
		rows, err = p.commandHookRows(ctx, t)
	} else {
		rows, err = p.commandRows(ctx, method, params)
	}
	if err != nil {
		return m, err
	}
	overflow := false
	add := func(label, help string) {
		if len(m.Choices) < 2048 {
			m.Choices = append(m.Choices, SessionCommandChoice{Label: label, Help: help})
		} else {
			overflow = true
		}
	}
	for _, raw := range rows {
		switch path {
		case "skills":
			var entry struct {
				Cwd    string
				Skills []struct {
					Name, Description, Path string
					Enabled                 bool
				}
			}
			if json.Unmarshal(raw, &entry) == nil && entry.Cwd == t.Cwd {
				for _, s := range entry.Skills {
					if s.Enabled {
						add(s.Name, s.Description+"\n"+s.Path)
					}
				}
			}
		case "hooks":
			var entry struct {
				Cwd   string
				Hooks []struct {
					Key, EventName, StatusMessage, Command, Server, Tool, HandlerType string
					EnvironmentID                                                     string
					Enabled                                                           bool
				}
			}
			if json.Unmarshal(raw, &entry) == nil && entry.Cwd == t.Cwd {
				for _, h := range entry.Hooks {
					help := fmt.Sprintf("%s // %s // enabled=%t\n%s\n%s %s %s", h.EventName, h.HandlerType, h.Enabled, h.StatusMessage, h.Command, h.Server, h.Tool)
					if h.EnvironmentID != "" {
						help += "\nEnvironment: " + h.EnvironmentID
					}
					add(h.Key, help)
				}
			}
		case "apps":
			var a struct {
				Name, Description       string
				IsAccessible, IsEnabled bool
			}
			if json.Unmarshal(raw, &a) == nil && a.IsAccessible && a.IsEnabled {
				add(a.Name, a.Description)
			}
		case "experimental":
			var f struct {
				Name, DisplayName, Description, Announcement, Stage string
				Enabled                                             bool
			}
			if json.Unmarshal(raw, &f) == nil {
				add(f.Name, fmt.Sprintf("%s // %s // enabled=%t\n%s\n%s", f.DisplayName, f.Stage, f.Enabled, f.Description, f.Announcement))
			}
		case "mcp":
			var s struct {
				Name, AuthStatus, ToolsError string
				Tools                        map[string]struct {
					Name        string
					Description string
				}
			}
			if json.Unmarshal(raw, &s) == nil {
				add(s.Name, "Authentication: "+s.AuthStatus+"\n"+s.ToolsError)
				names := make([]string, 0, len(s.Tools))
				for name := range s.Tools {
					names = append(names, name)
				}
				sort.Strings(names)
				for _, name := range names {
					add(s.Name+" / "+name, s.Tools[name].Description)
				}
			}
		}
	}
	if overflow {
		return SessionCommandMenu{}, ErrSessionCommand
	}
	return m, nil
}
