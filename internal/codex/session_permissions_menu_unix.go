//go:build unix

package codex

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"reflect"
	"strings"

	"github.com/google/shlex"
	"github.com/gorilla/websocket"
)

// Keep permission provenance distinct from model/threshold settings. Missing
// reviewer metadata means an older server, not an implicit human reviewer.
type sessionPermissions = sessionPermissionSnapshot

func (p *daemonStatusProvider) readPermissions(ctx context.Context, conn *websocket.Conn, id string) (sessionPermissions, error) {
	var s sessionPermissions
	err := p.requestOn(ctx, conn, "thread/resume", map[string]any{"threadId": id, "excludeTurns": true}, &s)
	if err == nil && s.Thread.ID != id {
		err = ErrSessionCommand
	}
	return s, err
}

func equalPermissionPolicy(a, b any) bool {
	decode := func(v any) any {
		data, err := json.Marshal(v)
		if err != nil {
			return nil
		}
		var out any
		if json.Unmarshal(data, &out) != nil {
			return nil
		}
		return out
	}
	return reflect.DeepEqual(decode(a), decode(b))
}

func permissionCommandPath(path string) (string, error) {
	args, inline := strings.CutPrefix(path, "permissions ")
	if !inline {
		return path, nil
	}
	if _, err := parsePermissionArgs(args); err != nil {
		return "", err
	}
	return "permissions/apply/" + url.PathEscape(args), nil
}

func parsePermissionArgs(args string) (map[string]any, error) {
	words, err := shlex.Split(args)
	if err != nil || len(words) == 0 {
		return nil, ErrSessionCommand
	}
	params := map[string]any{}
	for i := 0; i < len(words); i++ {
		word := words[i]
		if strings.HasPrefix(word, "--") {
			key, value, equals := strings.Cut(word, "=")
			if !equals {
				i++
				if i == len(words) {
					return nil, ErrSessionCommand
				}
				value = words[i]
			}
			field := map[string]string{"--approval-policy": "approvalPolicy", "--reviewer": "approvalsReviewer"}[key]
			if field == "" || params[field] != nil {
				return nil, ErrSessionCommand
			}
			if field == "approvalPolicy" {
				policy, err := permissionPolicy(value)
				if err != nil {
					return nil, err
				}
				params[field] = policy
			} else {
				if value != "user" && value != "auto_review" {
					return nil, ErrSessionCommand
				}
				params[field] = value
			}
		} else {
			if params["permissions"] != nil || word == "" {
				return nil, ErrSessionCommand
			}
			params["permissions"] = word
		}
	}
	if params["permissions"] == nil {
		return nil, ErrSessionCommand
	}
	return params, nil
}

func permissionPolicy(value string) (json.RawMessage, error) {
	switch value {
	case "untrusted", "on-request", "never":
		data, _ := json.Marshal(value)
		return data, nil
	}
	var policy struct {
		Granular map[string]bool `json:"granular"`
	}
	if _, ok := reviewFields(json.RawMessage(value), nil); !ok {
		return nil, ErrSessionCommand
	}
	d := json.NewDecoder(strings.NewReader(value))
	d.DisallowUnknownFields()
	if err := d.Decode(&policy); err != nil || policy.Granular == nil {
		return nil, ErrSessionCommand
	}
	var raw struct {
		Granular map[string]json.RawMessage `json:"granular"`
	}
	_ = json.Unmarshal([]byte(value), &raw)
	for _, v := range raw.Granular {
		if string(v) != "true" && string(v) != "false" {
			return nil, ErrSessionCommand
		}
	}
	allowed := map[string]bool{"sandbox_approval": true, "rules": true, "skill_approval": true, "request_permissions": true, "mcp_elicitations": true}
	for key := range policy.Granular {
		if !allowed[key] {
			return nil, ErrSessionCommand
		}
	}
	for _, key := range []string{"sandbox_approval", "rules", "mcp_elicitations"} {
		if _, ok := policy.Granular[key]; !ok {
			return nil, ErrSessionCommand
		}
	}
	// Match the two serde(default) switches in Codex's GranularApprovalConfig.
	for _, key := range []string{"skill_approval", "request_permissions"} {
		if _, ok := policy.Granular[key]; !ok {
			policy.Granular[key] = false
		}
	}
	data, err := json.Marshal(policy)
	return data, err
}

// A granular switch controls whether Codex may ask, not whether permission
// is granted. Keep the executable option's original wire policy separate.
func describePolicy(raw json.RawMessage) (label, detail string, known bool) {
	var name string
	if json.Unmarshal(raw, &name) == nil && name != "" {
		titles := map[string]string{"on-request": "On request", "untrusted": "Untrusted commands", "never": "Never", "on-failure": "On failure"}
		if title := titles[name]; title != "" {
			return title, "", true
		}
		return name, "", false
	}
	normalized, err := permissionPolicy(string(raw))
	if err != nil {
		return "Unrecognised policy (inspect in Codex)", "", false
	}
	var policy struct{ Granular map[string]bool }
	if json.Unmarshal(normalized, &policy) != nil || policy.Granular == nil {
		return "Unavailable", "", false
	}
	var on, off []string
	for _, field := range [][2]string{{"sandbox_approval", "Shell commands"}, {"rules", "Command rules"}, {"skill_approval", "Skill scripts"}, {"request_permissions", "Permission requests"}, {"mcp_elicitations", "MCP requests"}} {
		if policy.Granular[field[0]] {
			on = append(on, field[1])
		} else {
			off = append(off, field[1])
		}
	}
	list := func(items []string) string {
		if len(items) == 0 {
			return "None"
		}
		return strings.Join(items, ", ")
	}
	return "Managed // " + list(on), "Approval prompts enabled: " + list(on) + "\nApproval prompts disabled: " + list(off), true
}

func policySummary(raw json.RawMessage) string {
	label, details, _ := describePolicy(raw)
	if details != "" {
		return label + "\n" + details
	}
	return label
}

func reviewerName(reviewer string) string {
	switch reviewer {
	case "user":
		return "Human"
	case "auto_review":
		return "Codex auto-review"
	}
	return reviewer
}

// Only order built-in sandboxes. Custom profiles, unknown policy, and a
// switch to an automatic reviewer must still go through explicit review.
func permissionChangeNarrows(current *sessionPermissions, params map[string]any) bool {
	if current == nil || current.Profile == nil {
		return false
	}
	for key := range params {
		switch key {
		case "threadId", "permissions", "approvalPolicy", "approvalsReviewer":
		default:
			return false
		}
	}
	profiles := map[string]int{":read-only": 1, ":workspace": 2, ":danger-full-access": 3}
	target, _ := params["permissions"].(string)
	from, to := profiles[current.Profile.ID], profiles[target]
	if to == 0 || to >= from {
		return false
	}
	var policy string
	if json.Unmarshal(current.Policy, &policy) != nil {
		return false
	}
	newPolicy := policy
	if value, set := params["approvalPolicy"]; set {
		raw, ok := value.(json.RawMessage)
		if !ok || json.Unmarshal(raw, &newPolicy) != nil {
			return false
		}
	}
	// On Request is not generally a tightening from Never: in a sandbox it
	// can let a user grant access that used to be denied without prompting.
	if newPolicy != policy && !(from == 3 && policy == "never" && newPolicy == "on-request") {
		return false
	}
	if policy != "on-request" && policy != "never" {
		return false
	}
	reviewer := current.Reviewer
	if value, set := params["approvalsReviewer"]; set {
		reviewer, _ = value.(string)
	}
	return reviewer == "user" && (current.Reviewer == "user" || current.Reviewer == "auto_review")
}

type permissionProfileOption struct {
	ID, Description string
	Allowed         bool
}

func (v permissionProfileOption) help() string {
	if strings.TrimSpace(v.Description) == "" {
		return "Configured permission profile."
	}
	return v.Description
}

func (v permissionProfileOption) choice(thread string, active *sessionPermissions) SessionCommandChoice {
	choice := SessionCommandChoice{Label: v.ID, Help: v.help(), Selected: active.Profile != nil && active.Profile.ID == v.ID}
	if v.Allowed {
		choice.method = "thread/settings/update"
		choice.params = map[string]any{"threadId": thread, "permissions": v.ID}
	} else {
		choice.Unavailable = "Disabled by Codex requirements."
	}
	return choice
}

// Codex CLI builds these presets from the server's profile catalogue. Each
// selectable preset applies all three settings together, not just the profile.
var nativePermissionPresets = [...]struct {
	label, help, profile, policy, reviewer string
}{
	{"Ask for approval", "Read and edit workspace files and run commands. Codex asks before accessing the internet or editing files outside the workspace.", ":workspace", "on-request", "user"},
	{"Approve for me", "Use the same workspace access with Codex's native reviewer. Mandatory human checkpoints still go to you.", ":workspace", "on-request", "auto_review"},
	{"Full Access", "Use with caution: Codex can edit files outside this workspace and access the internet without asking for approval.", ":danger-full-access", "never", "user"},
	{"Read Only", "Read workspace files. Codex asks you before allowing edits or internet access.", ":read-only", "on-request", "user"},
}

func nativePermissionChoices(threadID string, active *sessionPermissions, profiles map[string]permissionProfileOption, auto bool, allowed func(map[string]any) bool) []SessionCommandChoice {
	choices := make([]SessionCommandChoice, 0, len(nativePermissionPresets))
	if len(profiles) == 0 {
		return choices
	}
	for _, preset := range nativePermissionPresets {
		if preset.reviewer == "auto_review" && !auto {
			continue // The native CLI hides this preset when Guardian is off.
		}
		policy, _ := permissionPolicy(preset.policy)
		params := map[string]any{"threadId": threadID, "permissions": preset.profile, "approvalPolicy": policy, "approvalsReviewer": preset.reviewer}
		choice := SessionCommandChoice{Label: preset.label, Help: preset.help,
			Selected: active.Profile != nil && active.Profile.ID == preset.profile && equalPermissionPolicy(policy, active.Policy) && active.Reviewer == preset.reviewer}
		switch {
		case profiles[preset.profile].ID == "":
			choice.Unavailable = "Not available on this Codex server."
		case !allowed(params):
			choice.Unavailable = "Disabled by Codex requirements."
		default:
			choice.method, choice.params = "thread/settings/update", params
		}
		choices = append(choices, choice)
	}
	return choices
}

func (p *daemonStatusProvider) permissionMenu(ctx context.Context, t commandThread, path string) (SessionCommandMenu, error) {
	p.mu.Lock()
	conn := p.connection
	p.mu.Unlock()
	s, err := p.readPermissions(ctx, conn, t.ID)
	if err != nil {
		return SessionCommandMenu{}, err
	}
	if s.Cwd != t.Cwd {
		return SessionCommandMenu{}, ErrSessionCommand
	}
	m := SessionCommandMenu{Title: "/permissions", Help: "Change the native permission profile, approval policy or reviewer for subsequent turns. Auto-review is Codex's reviewer, not a Codexometer decision engine. Managed policy remains authoritative.", Choices: []SessionCommandChoice{}}
	m.permissions = &s
	m.Revision = commandDigest(s)
	if s.Profile != nil {
		m.Help += "\nCurrent profile: " + s.Profile.ID
	}
	if s.Reviewer != "" {
		m.Help += "\nSession default reviewer: " + reviewerName(s.Reviewer) + "\nCurrent approval policy: " + policySummary(s.Policy)
	}
	rows, err := p.commandRows(ctx, "permissionProfile/list", map[string]any{"cwd": t.Cwd})
	if err != nil {
		return m, err
	}
	profiles := make(map[string]permissionProfileOption, len(rows))
	ordered := make([]permissionProfileOption, 0, len(rows))
	for _, raw := range rows {
		var v permissionProfileOption
		if json.Unmarshal(raw, &v) != nil || !commandSafe(v.ID) {
			continue
		}
		if _, duplicate := profiles[v.ID]; duplicate {
			return m, ErrSessionCommand
		}
		profiles[v.ID] = v
		ordered = append(ordered, v)
	}
	if s.Reviewer == "" || len(s.Policy) == 0 {
		if path != "permissions" {
			return m, fmt.Errorf("native reviewer settings unavailable; update the shared Codex app-server")
		}
		for _, v := range ordered {
			if v.Allowed {
				m.Choices = append(m.Choices, v.choice(t.ID, &s))
			}
		}
		return m, nil
	}
	var response struct{ Requirements json.RawMessage }
	if err := p.requestOn(ctx, conn, "configRequirements/read", map[string]any{}, &response); err != nil {
		return m, err
	}
	if len(response.Requirements) == 0 {
		return m, ErrSessionCommand
	}
	var requirements struct {
		Policies  *[]json.RawMessage `json:"allowedApprovalPolicies"`
		Reviewers *[]string          `json:"allowedApprovalsReviewers"`
		Profiles  *map[string]bool   `json:"allowedPermissionProfiles"`
	}
	if string(response.Requirements) != "null" {
		if err := json.Unmarshal(response.Requirements, &requirements); err != nil {
			return m, err
		}
	}
	features, err := p.commandRows(ctx, "experimentalFeature/list", map[string]any{"threadId": t.ID})
	if err != nil {
		return m, err
	}
	auto := false
	for _, raw := range features {
		var f struct {
			Name    string
			Enabled bool
		}
		if json.Unmarshal(raw, &f) == nil && f.Name == "guardian_approval" {
			auto = f.Enabled
		}
	}
	allowed := func(params map[string]any) bool {
		if id, ok := params["permissions"].(string); ok && (!profiles[id].Allowed || requirements.Profiles != nil && !(*requirements.Profiles)[id]) {
			return false
		}
		if r, ok := params["approvalsReviewer"].(string); ok {
			if r != "user" && r != "auto_review" || r == "auto_review" && !auto {
				return false
			}
			if requirements.Reviewers != nil {
				found := false
				for _, v := range *requirements.Reviewers {
					found = found || v == r
				}
				if !found {
					return false
				}
			}
		}
		if policy, ok := params["approvalPolicy"]; ok && requirements.Policies != nil {
			found := false
			for _, v := range *requirements.Policies {
				found = found || equalPermissionPolicy(v, policy)
			}
			if !found {
				return false
			}
		}
		return true
	}
	add := func(label, help string, params map[string]any) {
		if allowed(params) {
			params["threadId"] = t.ID
			m.Choices = append(m.Choices, SessionCommandChoice{Label: label, Help: help, method: "thread/settings/update", params: params})
		}
	}
	switch path {
	case "permissions":
		m.Choices = nativePermissionChoices(t.ID, &s, profiles, auto, allowed)
		for _, v := range ordered {
			if !strings.HasPrefix(v.ID, ":") {
				v.Allowed = allowed(map[string]any{"permissions": v.ID})
				m.Choices = append(m.Choices, v.choice(t.ID, &s))
			}
		}
	case "permissions/policy":
		for _, v := range []string{"untrusted", "on-request", "never"} {
			policy, _ := permissionPolicy(v)
			add(v, "Native approval policy: "+v+". Sandbox and reviewer are unchanged.", map[string]any{"approvalPolicy": policy})
		}
		if requirements.Policies != nil {
			for _, v := range *requirements.Policies {
				if len(v) > 0 && v[0] == '{' {
					if label, details, known := describePolicy(v); known {
						add(label, details, map[string]any{"approvalPolicy": v})
					} else {
						m.Choices = append(m.Choices, SessionCommandChoice{Label: label, Unavailable: "Review this policy in Codex."})
					}
				}
			}
		}
	case "permissions/reviewer":
		if !auto {
			m.Help += "\nAuto-review is unavailable because Codex's guardian_approval feature is disabled. Enable it in Codex first; this menu does not edit global configuration."
		}
		add("Human", "Codex asks you to review eligible approval requests.", map[string]any{"approvalsReviewer": "user"})
		add("Auto-review", "Codex's native reviewer assesses eligible requests. Adds model usage; mandatory human checkpoints remain human. Does not promise only low-risk actions will pass.", map[string]any{"approvalsReviewer": "auto_review"})
	default:
		encoded, ok := strings.CutPrefix(path, "permissions/apply/")
		if !ok {
			return m, ErrSessionCommand
		}
		data, err := url.PathUnescape(encoded)
		if err != nil {
			return m, err
		}
		params, err := parsePermissionArgs(data)
		if err != nil {
			return m, err
		}
		if !allowed(params) {
			return m, ErrSessionCommand
		}
		profile := profiles[params["permissions"].(string)] // parsePermissionArgs requires this field.
		detail := "Profile: " + profile.ID + "\n" + profile.help()
		if policy, ok := params["approvalPolicy"].(json.RawMessage); ok {
			detail += "\nApproval policy: " + policySummary(policy)
		}
		if reviewer, ok := params["approvalsReviewer"].(string); ok {
			detail += "\nReviewer: " + reviewerName(reviewer)
		}
		add("Apply native permissions", detail, params)
	}
	return m, nil
}
