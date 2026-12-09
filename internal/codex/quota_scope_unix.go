//go:build unix

package codex

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/gorilla/websocket"
)

var errQuotaAccountChanged = errors.New("scheduled quota account changed")

func (p *daemonStatusProvider) accountNotificationLocked(raw json.RawMessage) {
	p.lastStatusAt = time.Time{}
	if workspaceRoutingReady(raw) {
		return // This event specifically confirms the authenticated owner did not change.
	}
	p.commandGeneration++
	clear(p.readStates)
	p.finderNotificationLocked("account/updated", raw)
}

// verifyQuotaAccount uses the same connection as the subsequent mutation.
// Some backends only expose their workspace ID on the quota response.
func (p *daemonStatusProvider) verifyQuotaAccount(ctx context.Context, conn *websocket.Conn, expected string) error {
	var raw json.RawMessage
	if conn == nil || expected == "" || p.requestOn(ctx, conn, "account/read", map[string]bool{"refreshToken": false}, &raw) != nil {
		return ErrScheduledQuotaUnverified
	}
	account := fingerprintAccount(raw)
	if account == "" {
		return ErrScheduledQuotaUnverified
	}
	scoped := IsWorkspaceQuotaAccount(expected)
	if !scoped && account != expected {
		return errQuotaAccountChanged
	}
	workspace := workspaceRoutingID(raw)
	// Identity alone does not prove that the current provider supplies quota.
	// Re-read limits even if account/read already confirmed the workspace.
	var limits struct {
		AccountID           string                       `json:"accountId"`
		RateLimits          *RateLimitSnapshot           `json:"rateLimits"`
		RateLimitsByLimitID map[string]RateLimitSnapshot `json:"rateLimitsByLimitId"`
	}
	if p.requestOn(ctx, conn, "account/rateLimits/read", map[string]bool{"excludeResetCreditDetails": true}, &limits) != nil {
		return ErrScheduledQuotaUnverified
	}
	if (limits.RateLimits != nil && limits.RateLimits.SpendOnly()) || (Snapshot{RateLimitsByLimitID: limits.RateLimitsByLimitID}).SpendOnly() {
		return ErrScheduledQuotaUnverified
	}
	if limits.AccountID == "" && limits.RateLimits == nil && len(limits.RateLimitsByLimitID) == 0 {
		return ErrScheduledQuotaUnverified
	}
	if workspace != "" && limits.AccountID != "" && workspace != limits.AccountID {
		return ErrScheduledQuotaUnverified
	}
	if workspace == "" {
		workspace = limits.AccountID
		if workspace == "" && scoped {
			return ErrScheduledQuotaUnverified
		}
	}
	if quotaAccount(account, workspace) != expected {
		// Don't upgrade an older email-only authorisation to a newly known
		// workspace. Wait for the scheduler's next workspace-aware sample.
		if !scoped {
			return ErrScheduledQuotaUnverified
		}
		return errQuotaAccountChanged
	}
	return nil
}
