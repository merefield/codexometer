package codex

import (
	"encoding/json"
	"fmt"
	"testing"
)

func TestIndividualLimitUnitsAndCap(t *testing.T) {
	for _, tc := range []struct {
		name, unit, cap, reached, details, status string
		remaining, used                           int
		spend, capped                             bool
	}{
		{"legacy", "", "25", `null`, "12.3456789 OF 25 CREDITS USED", "", 50, 50, false, false},
		{"credit", `,"unit":"credit"`, "25", `null`, "12.3456789 OF 25 CREDITS USED", "", 50, 50, false, false},
		{"USD near cap", `,"unit":"usd"`, "12.35", `false`, "$12.3456789 SPENT // $12.35 CAP", "CAP NOT REACHED", 0, 100, true, true},
		{"USD zero cap", `,"unit":"usd"`, "0.00", `true`, "$12.3456789 SPENT // $0.00 CAP", "CAP REACHED", 0, 100, true, true},
		{"USD uncapped", `,"unit":"usd"`, "unlimited", `false`, "$12.3456789 SPENT // NO CAP", "", 100, 0, true, false},
		{"USD unknown status", `,"unit":"usd"`, "25", `null`, "$12.3456789 SPENT // $25 CAP", "CAP STATUS UNKNOWN", 50, 50, true, true},
		{"unrecognised", `,"unit":"other"`, "25", `null`, "SPEND AMOUNT UNAVAILABLE", "", 0, 0, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var snapshot Snapshot
			payload := fmt.Sprintf(`{"rateLimits":{"limitName":"Example","spendControlReached":%s,"individualLimit":{"limit":%q,"used":"12.3456789","remainingPercent":%d,"resetsAt":1798761600%s}}}`, tc.reached, tc.cap, tc.remaining, tc.unit)
			if err := json.Unmarshal([]byte(payload), &snapshot); err != nil {
				t.Fatal(err)
			}
			meters := snapshot.Meters()
			if len(meters) != 1 || snapshot.SpendOnly() != tc.spend || (len(snapshot.QuotaMeters()) == 0) != tc.spend {
				t.Fatalf("bad meter classification: %+v", meters)
			}
			m := meters[0]
			if m.Details != tc.details || m.Window.UsedPercent != tc.used || m.Window.ResetsAt == nil || *m.Window.ResetsAt != 1798761600 || (m.Spend != nil) != tc.spend {
				t.Fatalf("unexpected meter: %+v", m)
			}
			if m.Spend != nil && (m.Kind != MeterMonthlySpend || m.Spend.Capped != tc.capped || m.Spend.Status() != tc.status) {
				t.Fatalf("unexpected spend: %+v", m.Spend)
			}
		})
	}
}
