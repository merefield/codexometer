package codex

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"
)

type Snapshot struct {
	RateLimits              RateLimitSnapshot            `json:"rateLimits"`
	RateLimitsByLimitID     map[string]RateLimitSnapshot `json:"rateLimitsByLimitId"`
	RateLimitResetCredits   *ResetCredits                `json:"rateLimitResetCredits"`
	AccountFingerprint      string                       `json:"-"`
	OrdinaryUsageAllowed    *bool                        `json:"-"`
	QuotaPermissionReported bool                         `json:"-"`
	quotaWorkspace          string
	FetchedAt               time.Time `json:"-"`
}

// QuotaAccount is the identity for a quota-triggered write, not for display.
// A known workspace must never match an email-only snapshot.
func (s Snapshot) QuotaAccount() string {
	return quotaAccount(s.AccountFingerprint, s.quotaWorkspace)
}

type RateLimitSnapshot struct {
	LimitID              *string          `json:"limitId"`
	LimitName            *string          `json:"limitName"`
	Primary              *Window          `json:"primary"`
	Secondary            *Window          `json:"secondary"`
	PlanType             *string          `json:"planType"`
	RateLimitReachedType *string          `json:"rateLimitReachedType"`
	SpendControlReached  *bool            `json:"spendControlReached"`
	Credits              *Credits         `json:"credits"`
	IndividualLimit      *IndividualLimit `json:"individualLimit"`
}

type Window struct {
	UsedPercent        int    `json:"usedPercent"`
	WindowDurationMins *int64 `json:"windowDurationMins"`
	ResetsAt           *int64 `json:"resetsAt"`
}

type Credits struct {
	HasCredits bool    `json:"hasCredits"`
	Unlimited  bool    `json:"unlimited"`
	Balance    *string `json:"balance"`
}

type IndividualLimit struct {
	Unit             string `json:"unit,omitempty"`
	Limit            string `json:"limit"`
	Used             string `json:"used"`
	RemainingPercent int    `json:"remainingPercent"`
	ResetsAt         int64  `json:"resetsAt"`
}

type ResetCredits struct {
	AvailableCount int           `json:"availableCount"`
	Credits        []ResetCredit `json:"credits"`
}

type ResetCredit struct {
	ID          string `json:"id"`
	ResetType   string `json:"resetType"`
	Status      string `json:"status"`
	GrantedAt   int64  `json:"grantedAt"`
	ExpiresAt   *int64 `json:"expiresAt"`
	ExpiryKnown bool   `json:"-"`
	Title       string `json:"title"`
	Description string `json:"description"`
}

// HasKnownExpiry distinguishes a disclosed non-expiring credit (explicit null)
// from one for which the backend omitted expiry information altogether.
func (c ResetCredit) HasKnownExpiry() bool { return c.ExpiresAt != nil || c.ExpiryKnown }

func (c *ResetCredit) UnmarshalJSON(data []byte) error {
	type plain ResetCredit
	var wire struct {
		plain
		ExpiresAt json.RawMessage `json:"expiresAt"`
	}
	if err := json.Unmarshal(data, &wire); err != nil {
		return err
	}
	decoded := ResetCredit(wire.plain)
	decoded.ExpiryKnown = len(wire.ExpiresAt) > 0
	if decoded.ExpiryKnown {
		if err := json.Unmarshal(wire.ExpiresAt, &decoded.ExpiresAt); err != nil {
			return err
		}
	}
	*c = decoded
	return nil
}

func (c ResetCredit) MarshalJSON() ([]byte, error) {
	type plain ResetCredit
	var expiry json.RawMessage
	if c.HasKnownExpiry() {
		var err error
		expiry, err = json.Marshal(c.ExpiresAt)
		if err != nil {
			return nil, err
		}
	}
	return json.Marshal(struct {
		plain
		ExpiresAt json.RawMessage `json:"expiresAt,omitempty"`
	}{plain(c), expiry})
}

type Meter struct {
	Bucket  string
	LimitID string
	Name    string
	Window  Window
	Kind    MeterKind
	Details string
	Slot    int // Backend slot: primary=0, secondary=1; never a display label.
	Spend   *SpendMeter
}

// MeterKey identifies a backend allowance independently of labels, consumption
// or reset timestamps. Features may add account/plan/cycle boundaries to it.
type MeterKey struct {
	Limit string
	Slot  int
	Kind  MeterKind
}

func (m Meter) Key() MeterKey     { return MeterKey{Limit: m.LimitID, Slot: m.Slot, Kind: m.Kind} }
func (k MeterKey) String() string { return fmt.Sprintf("%s/%d/%d", k.Limit, k.Kind, k.Slot) }

// DefinitionKey also distinguishes a changed allowance duration, but not the
// reset timestamp: a scheduled quota-recovery follow-up must survive a reset.
func (m Meter) DefinitionKey() string {
	duration := int64(-1)
	if m.Window.WindowDurationMins != nil {
		duration = *m.Window.WindowDurationMins
	}
	return fmt.Sprintf("%s/%d", m.Key(), duration)
}

type MeterKind int

const (
	MeterQuotaWindow MeterKind = iota
	MeterIndividualLimit
	MeterMonthlySpend
)

// Meters flattens every returned limit bucket and window into display order.
func (s Snapshot) Meters() []Meter {
	buckets := s.RateLimitsByLimitID
	if len(buckets) == 0 {
		buckets = map[string]RateLimitSnapshot{"codex": s.RateLimits}
	}

	keys := make([]string, 0, len(buckets))
	for key := range buckets {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i] == "codex" {
			return true
		}
		if keys[j] == "codex" {
			return false
		}
		return keys[i] < keys[j]
	})

	meters := make([]Meter, 0, len(keys)*3)
	for _, key := range keys {
		bucket := buckets[key]
		name := key
		if bucket.LimitName != nil && *bucket.LimitName != "" {
			name = *bucket.LimitName
		}
		if bucket.Primary != nil {
			meters = append(meters, Meter{Bucket: name, LimitID: key, Name: windowName(*bucket.Primary), Window: *bucket.Primary})
		}
		if bucket.Secondary != nil {
			meters = append(meters, Meter{Bucket: name, LimitID: key, Name: windowName(*bucket.Secondary), Window: *bucket.Secondary, Slot: 1})
		}
		if bucket.IndividualLimit != nil {
			if !bucket.IndividualLimit.isCredit() {
				meters = append(meters, monthlySpendMeter(key, name, bucket))
				continue
			}
			limit := bucket.IndividualLimit
			var reset *int64
			if limit.ResetsAt > 0 {
				value := limit.ResetsAt
				reset = &value
			}
			details := ""
			if strings.TrimSpace(limit.Used) != "" && strings.TrimSpace(limit.Limit) != "" {
				details = fmt.Sprintf("%s OF %s CREDITS USED", strings.TrimSpace(limit.Used), strings.TrimSpace(limit.Limit))
			}
			meters = append(meters, Meter{
				Bucket:  name,
				LimitID: key,
				Name:    "MONTHLY CREDIT LIMIT",
				Window:  Window{UsedPercent: 100 - limit.RemainingPercent, ResetsAt: reset},
				Kind:    MeterIndividualLimit,
				Details: details,
			})
		}
	}
	return meters
}

// CreditStatus returns the first meaningful account credit balance, preferring
// the primary Codex bucket when the server returns multiple limit buckets.
func (s Snapshot) CreditStatus() (Credits, bool) {
	if len(s.RateLimitsByLimitID) == 0 {
		return meaningfulCredits(s.RateLimits.Credits)
	}
	if bucket, ok := s.RateLimitsByLimitID["codex"]; ok {
		if credits, ok := meaningfulCredits(bucket.Credits); ok {
			return credits, true
		}
	}
	keys := make([]string, 0, len(s.RateLimitsByLimitID))
	for key := range s.RateLimitsByLimitID {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		if credits, ok := meaningfulCredits(s.RateLimitsByLimitID[key].Credits); ok {
			return credits, true
		}
	}
	return meaningfulCredits(s.RateLimits.Credits)
}

func meaningfulCredits(credits *Credits) (Credits, bool) {
	hasBalance := credits != nil && credits.Balance != nil && strings.TrimSpace(*credits.Balance) != ""
	if credits == nil || (!credits.HasCredits && !credits.Unlimited && !hasBalance) {
		return Credits{}, false
	}
	return *credits, true
}

func windowName(window Window) string {
	if window.WindowDurationMins == nil {
		return "QUOTA WINDOW"
	}
	minutes := *window.WindowDurationMins
	switch {
	case minutes%10_080 == 0:
		return plural(minutes/10_080, "WEEK")
	case minutes%1_440 == 0:
		return plural(minutes/1_440, "DAY")
	case minutes%60 == 0:
		return plural(minutes/60, "HOUR")
	default:
		return plural(minutes, "MINUTE")
	}
}

func plural(value int64, unit string) string {
	if value == 1 {
		return fmt.Sprintf("1 %s", unit)
	}
	return fmt.Sprintf("%d %sS", value, unit)
}

func DemoSnapshot() Snapshot {
	primaryMinutes := int64(300)
	secondaryMinutes := int64(10_080)
	primaryReset := time.Now().Add(2*time.Hour + 17*time.Minute).Unix()
	secondaryReset := time.Now().Add(4*24*time.Hour + 9*time.Hour).Unix()
	limitID := "codex"
	plan := "plus"
	return Snapshot{
		RateLimits: RateLimitSnapshot{
			LimitID:  &limitID,
			PlanType: &plan,
			Primary:  &Window{UsedPercent: 62, WindowDurationMins: &primaryMinutes, ResetsAt: &primaryReset},
			Secondary: &Window{
				UsedPercent: 37, WindowDurationMins: &secondaryMinutes, ResetsAt: &secondaryReset,
			},
		},
		RateLimitResetCredits: &ResetCredits{AvailableCount: 1},
		FetchedAt:             time.Now(),
	}
}

func DisplayName(value string) string {
	return strings.ToUpper(strings.ReplaceAll(value, "_", " "))
}
