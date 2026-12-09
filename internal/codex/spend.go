package codex

import (
	"regexp"
	"slices"
	"strings"
)

type SpendMeter struct {
	Capped  bool
	Reached *bool
}

func (s SpendMeter) Status() string {
	switch {
	case s.Reached != nil && *s.Reached:
		return "CAP REACHED"
	case !s.Capped:
		return ""
	case s.Reached == nil:
		return "CAP STATUS UNKNOWN"
	default:
		return "CAP NOT REACHED"
	}
}

func (l IndividualLimit) isCredit() bool { return l.Unit == "" || l.Unit == "credit" }

// SpendOnly reports a response with no ChatGPT usage window or credit limit.
// A provider's spend must not stand in for ChatGPT quota, even when the account
// identity itself was verified separately.
func (r RateLimitSnapshot) SpendOnly() bool {
	return r.Primary == nil && r.Secondary == nil && r.IndividualLimit != nil && !r.IndividualLimit.isCredit()
}

func (s Snapshot) SpendOnly() bool {
	if len(s.RateLimitsByLimitID) == 0 {
		return s.RateLimits.SpendOnly()
	}
	var spend bool
	for _, bucket := range s.RateLimitsByLimitID {
		if bucket.SpendOnly() {
			spend = true
		} else if bucket.Primary != nil || bucket.Secondary != nil || bucket.IndividualLimit != nil {
			return false
		}
	}
	return spend
}

// QuotaMeters excludes provider spend observations from ChatGPT quota actions.
func (s Snapshot) QuotaMeters() []Meter {
	return slices.DeleteFunc(s.Meters(), func(m Meter) bool { return m.Spend != nil })
}

// Validate without converting to a float or rounding away backend precision.
var spendDecimal = regexp.MustCompile(`^[0-9]+(\.[0-9]+)?$`)

func monthlySpendMeter(key, name string, bucket RateLimitSnapshot) Meter {
	limit := bucket.IndividualLimit
	spend := &SpendMeter{Reached: bucket.SpendControlReached}
	m := Meter{Bucket: SanitizeSessionContext(name), LimitID: key, Name: "MONTHLY SPEND", Kind: MeterMonthlySpend, Spend: spend}
	if limit.ResetsAt > 0 {
		m.Window.ResetsAt = new(limit.ResetsAt)
	}
	used, cap := strings.TrimSpace(limit.Used), strings.TrimSpace(limit.Limit)
	if limit.Unit != "usd" || !spendDecimal.MatchString(used) {
		m.Details = "SPEND AMOUNT UNAVAILABLE"
		return m
	}
	m.Details = "$" + used + " SPENT"
	switch {
	case cap == "unlimited":
		m.Details += " // NO CAP"
	case spendDecimal.MatchString(cap):
		m.Details += " // $" + cap + " CAP"
		spend.Capped = limit.RemainingPercent >= 0 && limit.RemainingPercent <= 100
		if spend.Capped {
			m.Window.UsedPercent = 100 - limit.RemainingPercent
		}
	default:
		m.Details += " // CAP UNKNOWN"
	}
	return m
}
