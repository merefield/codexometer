//go:build unix

package codex

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
)

const scheduledGatewayLimits = `{"rateLimits":{"limitId":"gateway","individualLimit":{"unit":"usd","limit":"unlimited","used":"12.3456789"}}}`

func scheduledQuotaLimits() map[string]any {
	return map[string]any{"rateLimits": map[string]any{"limitId": "codex", "primary": map[string]int{"usedPercent": 12}}}
}

func TestQuotaAccountPreflight(t *testing.T) {
	const workspace = "workspace-from-quota"
	account := fingerprintAccount(json.RawMessage(scheduledPromptAccount))
	legacy := map[string]any{"rateLimits": map[string]any{"limitId": "codex"}}
	modern := map[string]any{"accountId": workspace}
	var gateway map[string]any
	if err := json.Unmarshal([]byte(scheduledGatewayLimits), &gateway); err != nil {
		t.Fatal(err)
	}
	byID := map[string]any{"rateLimitsByLimitId": map[string]any{"gateway": gateway["rateLimits"]}}
	for _, tc := range []struct {
		name, route, expected string
		limits                map[string]any
		want                  error
	}{
		{"new workspace on quota response", "", account, modern, ErrScheduledQuotaUnverified},
		{"scoped workspace matches", "", quotaAccount(account, workspace), modern, nil},
		{"scoped workspace changed", "", quotaAccount(account, "other"), modern, errQuotaAccountChanged},
		{"scoped workspace not reported", "", quotaAccount(account, workspace), legacy, ErrScheduledQuotaUnverified},
		{"legacy quota response", "", account, legacy, nil},
		{"gateway is not quota", "", account, gateway, ErrScheduledQuotaUnverified},
		{"invalid quota response", "", account, map[string]any{}, ErrScheduledQuotaUnverified},
		{"quota read failed", "", account, nil, ErrScheduledQuotaUnverified},
		{"routed workspace and confirmed quota", workspace, quotaAccount(account, workspace), scheduledQuotaLimits(), nil},
		{"routed workspace and gateway spend", workspace, quotaAccount(account, workspace), gateway, ErrScheduledQuotaUnverified},
		{"routed workspace and gateway spend by ID", workspace, quotaAccount(account, workspace), byID, ErrScheduledQuotaUnverified},
		{"routed workspace and failed quota read", workspace, quotaAccount(account, workspace), nil, ErrScheduledQuotaUnverified},
		{"account and quota responses disagree", "different", quotaAccount(account, "different"), modern, ErrScheduledQuotaUnverified},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, f := newQuotaDaemon(t)
			f.mu.Lock()
			accountReply := map[string]any{"account": map[string]any{"type": "chatgpt", "email": "test@example.test"}}
			if tc.route != "" {
				accountReply["workspaceRouting"] = map[string]string{"chatgptAccountId": tc.route}
			}
			f.catalogues = map[string]map[string]any{"account/read": accountReply}
			if tc.limits != nil {
				f.catalogues["account/rateLimits/read"] = tc.limits
			}
			f.mu.Unlock()
			ctx := context.Background()
			if err := p.ensureConnected(ctx); err != nil {
				t.Fatal(err)
			}
			p.mu.Lock()
			conn := p.connection
			p.mu.Unlock()
			if err := p.verifyQuotaAccount(ctx, conn, tc.expected); !errors.Is(err, tc.want) {
				t.Fatalf("preflight error = %v, want %v", err, tc.want)
			}
		})
	}
}
