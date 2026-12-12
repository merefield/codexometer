package codex

import (
	"context"
	"fmt"
	"math"
	"strings"
	"testing"
	"time"
)

func TestRequestedTierPremium(t *testing.T) {
	for _, test := range []struct {
		model, tier string
		premium     float64
		known       bool
	}{
		{"gpt-6-astra", "fast", 3, true},
		{"gpt-6-sol", "fast", 3, true},
		{"gpt-6.1-sol", "fast", 3, true},
		{"gpt-6.1-terra", "fast", 3, true},
		{" GPT-6.1-TERRA-2026-10-27 ", " PRIORITY ", 3, true},
		{"gpt-6.1-terra", "flex", -1.5, true},
		{"gpt-6.1-terra", "ultrafast", 0, false},
		{"gpt-6.1-terra-preview", "fast", 0, false},
		{"gpt-6-terra", "fast", 0, false},
		{" GPT-6.1-SOL-2026-09-30 ", " PRIORITY ", 3, true},
		{"gpt-6.1-sol-preview", "fast", 0, false},
		{"gpt-6-luna", "priority", 3, true},
		{" GPT-6-SOL-2026-09-22 ", " PRIORITY ", 3, true},
		{"gpt-6-luna-preview", "fast", 0, false},
		{"gpt-5.6-sol", "priority", 3, true},
		{"gpt-5.6-terra", "fast", 3, true},
		{"gpt-5.6-luna", "fast", 3, true},
		{" GPT-6-ASTRA-2026-09-01 ", " PRIORITY ", 3, true},
		{"gpt-6-astra", "default", 0, true},
		{"gpt-6-astra", "", 0, true},
		{"gpt-6-astra", "flex", -1.5, true},
		{"gpt-6-astra-preview", "fast", 0, false},
		{"gpt-5.4", "fast", 3, true},
		{"unknown", "fast", 0, false},
	} {
		t.Run(test.model+test.tier, func(t *testing.T) {
			premium, known := requestedTierPremium(test.model, test.tier, 3, time.Time{})
			if premium != test.premium || known != test.known {
				t.Fatalf("got %v, %v", premium, known)
			}
		})
	}
}

func TestMaintainedTierMultipliersMatchPublishedRates(t *testing.T) {
	// Reviewed against the Standard, Fast, Flex and Ultrafast tables on
	// https://developers.openai.com/api/docs/pricing, 2026-12-12.
	for _, test := range []struct {
		model                 string
		fast, flex, ultrafast float64
	}{
		{"gpt-6.3-astra", 2, 0, 0},
		{"gpt-6.2-astra", 2, 0, 3},
		{"gpt-6.2-sol", 2, 0, 3},
		{"gpt-6-astra", 2, 0.5, 6},
		{"gpt-6.1-sol", 2, 0.5, 6},
		{"gpt-6.1-terra", 2, 0.5, 0},
		{"gpt-6-sol", 2, 0.5, 0},
		{"gpt-6-luna", 2, 0.5, 0},
		{"gpt-5.6-sol", 2, 0.5, 0},
		{"gpt-5.6-terra", 2, 0.5, 0},
		{"gpt-5.6-luna", 2, 0.5, 0},
		{"gpt-5.5", 2.5, 0.5, 0},
		{"gpt-5.4", 2, 0, 0},
		{"gpt-5.4-mini", 2, 0, 0},
		{"gpt-5.3-codex", 2, 0, 0},
		{"gpt-5.2", 2, 0.5, 0},
	} {
		for tier, want := range map[string]float64{"standard": 1, "fast": test.fast, "priority": test.fast, "flex": test.flex, "ultrafast": test.ultrafast} {
			got, known := requestedTierMultiplier(test.model, tier, time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC))
			// Zero denotes a deliberately unmaintained combination, not free usage.
			if known != (want > 0) || known && got != want {
				t.Errorf("%s %s = %g, known %v; want %g", test.model, tier, got, known, want)
			}
		}
	}
}

func TestGPT62UltrafastPricingByResponseTime(t *testing.T) {
	end := time.Date(2027, 3, 1, 8, 0, 0, 0, time.UTC)
	for _, model := range []struct {
		name                         string
		input, cached, write, output float64
	}{
		{"gpt-6.2-astra", 8, 0.4, 10, 40},
		{" GPT-6.2-SOL-2026-11-17 ", 2, 0.1, 2.5, 10},
	} {
		for _, sample := range []struct {
			at        time.Time
			factor    float64 // Zero means the response cannot be priced safely.
			estimated bool
		}{
			{time.Time{}, 0, false},
			{end, 0, true},
			{end.Add(-time.Nanosecond), 3, false},
			{end, 6, false},
			{end.Add(time.Hour), 6, false},
		} {
			for _, input := range []int64{272000, 272001} {
				usage := BenchmarkUsage{InputTokens: input, CachedInputTokens: 1000, CacheWriteInputTokens: 2000, OutputTokens: 100, TotalTokens: input + 100}
				call := LiveModelCall{Model: model.name, RequestedServiceTier: "ultrafast", At: sample.at, timestampEstimated: sample.estimated}
				r := &LiveUsageReader{}
				r.finalizeCallPricing(&call, usage)
				if sample.factor == 0 {
					if call.APIEqKnown || call.APIEqIssue == "" || r.apiEqPricedCalls != 0 {
						t.Fatalf("missing timestamp was priced: %+v", call)
					}
					continue
				}
				inFactor, outFactor := 1.0, 1.0
				if input > 272000 {
					inFactor, outFactor = 2, 1.5
				}
				standard := ((float64(input-3000)*model.input+1000*model.cached+2000*model.write)*inFactor + 100*model.output*outFactor) / 1e6
				wantPremium := standard * (sample.factor - 1)
				if !call.APIEqKnown || math.Abs(r.apiEqUSD-standard) > 1e-12 || math.Abs(r.apiEqTierPremiumUSD-wantPremium) > 1e-12 {
					t.Fatalf("%s at %s input %d: %+v; want Standard %g, premium %g", model.name, sample.at, input, call, standard, wantPremium)
				}
			}
		}
	}
	for _, model := range []string{"gpt-6.2-astra", "gpt-6.2-sol", "gpt-6.2-sol-preview", "gpt-6.2-terra"} {
		if _, known := requestedTierMultiplier(model, "flex", end); known {
			t.Fatalf("unpublished Flex rate for %s", model)
		}
	}
}

func TestFastPricingPreservesTokenClassesAndLongContext(t *testing.T) {
	for _, input := range []int64{272000, 272001} {
		r := &LiveUsageReader{}
		call := LiveModelCall{Model: "gpt-6-astra", RequestedServiceTier: "fast"}
		usage := BenchmarkUsage{InputTokens: input, CachedInputTokens: 1000, CacheWriteInputTokens: 2000, OutputTokens: 100, ReasoningOutputTokens: 50, TotalTokens: input + 100}
		r.finalizeCallPricing(&call, usage)
		in, cached, write, out := 10.0, 1.0, 12.5, 50.0
		if input > 272000 {
			in, cached, write, out = 20, 2, 25, 75
		}
		standard := (float64(input-3000)*in + 1000*cached + 2000*write + 100*out) / 1e6
		if !call.APIEqKnown || math.Abs(r.apiEqUSD-standard) > 1e-12 || math.Abs(r.apiEqTierPremiumUSD-standard) > 1e-12 {
			t.Fatalf("input %d: %+v", input, call)
		}
	}
}

func TestGPT62MissingRolloutTimestampDoesNotSelectPromotion(t *testing.T) {
	for _, exact := range []bool{false, true} {
		t.Run(fmt.Sprintf("exact=%v", exact), func(t *testing.T) {
			r, path, _ := astraUsageReader(t, 100)
			r.statusProvider = nil
			r.files[path].currentModel = "gpt-6.2-astra"
			r.files[path].currentServiceTier = "ultrafast"
			line := richTokenCountLine(time.Time{}, 1200, 1000, 200, 30, 100)
			if exact {
				line = exactLine(t, time.Time{}, "astra-accounting", "t", "r1", BenchmarkUsage{InputTokens: 1000, OutputTokens: 100, TotalTokens: 1100})
			}
			appendRollout(t, path, line+"\n")
			usage, err := r.FetchTokenUsage(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			if usage.TotalTokens != 1100 || usage.APIEqPricedCalls != 0 || usage.APIEqUnpricedCalls != 1 {
				t.Fatalf("missing date should preserve usage but not select a promotional price: %+v", usage)
			}
		})
	}
}

func tierSettingsLine(at time.Time, tier string) string {
	return fmt.Sprintf(`{"timestamp":%q,"type":"event_msg","payload":{"type":"thread_settings_applied","thread_settings":{"model":"gpt-6-astra","service_tier":%s}}}`, at.Format(time.RFC3339Nano), tier)
}

func TestRolloutTierRecord(t *testing.T) {
	now := time.Now()
	for _, tier := range []string{`"fast"`, `null`, `""`} {
		got, _, _, ok := rolloutTierRecord([]byte(tierSettingsLine(now, tier)))
		want := "default"
		if tier == `"fast"` {
			want = "fast"
		}
		if !ok || got != want {
			t.Fatalf("%s: %s %v", tier, got, ok)
		}
	}
	for _, line := range []string{`{`, `{"type":"event_msg","payload":{"type":"thread_settings_applied"}}`, `{"type":"response_item","payload":{"type":"thread_settings_applied","thread_settings":{"model":"gpt-6-astra","service_tier":"fast"}}}`} {
		if _, _, _, ok := rolloutTierRecord([]byte(line)); ok {
			t.Fatalf("accepted %s", line)
		}
	}
}

func TestLiveTierChangesAndStartup(t *testing.T) {
	home := t.TempDir()
	now := time.Now().UTC().Truncate(time.Millisecond)
	path := testRolloutPath(t, home, now.Add(-time.Hour), "tier")
	writeRollout(t, path, sessionMetaLine("tier", `"cli"`, "/work/tier", nil)+"\n"+
		tierSettingsLine(now, `"fast"`)+"\n"+turnContextLine(now, "gpt-6-astra")+"\n"+
		tokenCountLine(now, 100)+"\n"+
		// A setting changed during the current turn must only price the next
		// turn; startup must recover both the active and pending settings.
		tierSettingsLine(now, `null`)+"\n")
	r, err := NewLiveUsageReader(home)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = r.FetchTokenUsage(context.Background()); err != nil {
		t.Fatal(err)
	}
	appendRollout(t, path, richTokenCountLine(now, 1200, 1000, 200, 100, 100)+"\n")
	first, err := r.FetchTokenUsage(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if first.APIEqTierPremiumUSD <= 0 || first.APIEqTierPremiumUSD != first.APIEqUSD || first.APIEqUnknownTierCalls != 0 {
		t.Fatalf("fast %+v", first)
	}
	appendRollout(t, path, turnContextLine(now, "gpt-6-astra")+"\n"+richTokenCountLine(now, 2300, 1000, 200, 100, 100)+"\n")
	second, err := r.FetchTokenUsage(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if second.APIEqTierPremiumUSD != first.APIEqTierPremiumUSD || second.APIEqUSD != 2*first.APIEqUSD || second.APIEqPricedCalls != 2 {
		t.Fatalf("default %+v", second)
	}
	// Repeated polling is idempotent.
	third, err := r.FetchTokenUsage(context.Background())
	if err != nil || third.APIEqTierPremiumUSD != second.APIEqTierPremiumUSD {
		t.Fatalf("repeat %+v %v", third, err)
	}
}

func TestPendingResolutionRetainsCallTier(t *testing.T) {
	u := BenchmarkUsage{InputTokens: 100, OutputTokens: 10, TotalTokens: 110}
	r := &LiveUsageReader{files: map[string]*rolloutCursor{"a": {modelCalls: []LiveModelCall{{Sequence: 1, Model: "gpt-5.6-sol", RequestedServiceTier: "fast"}}}},
		pendingModelResolutions: []pendingModelResolution{{callSequence: 1, threadID: "a", turnID: "t", usage: u, cumulativeTotal: 110}},
		resolvedObservations:    []resolvedModelObservation{{ThreadID: "a", TurnID: "t", Model: "gpt-6-astra", Usage: u, CumulativeTotal: 110}}}
	r.reconcilePendingModelResolutions(nil)
	if r.apiEqTierPremiumUSD <= 0 || r.apiEqTierPremiumUSD != r.apiEqUSD || r.apiEqPricedCalls != 1 {
		t.Fatalf("reader %+v", r)
	}
	r.reconcilePendingModelResolutions(nil)
	if r.apiEqPricedCalls != 1 {
		t.Fatal("double counted")
	}
}

func TestTierBootstrapLookbackAndOwnership(t *testing.T) {
	now := time.Now()
	for _, test := range []struct {
		name    string
		padding int
		tail    int
		child   bool
		want    string
	}{
		{"chunk boundary", 70000, 0, false, "fast"},
		{"long tail after model", 70000, 5 * 1024 * 1024, false, "fast"},
		{"bounded startup", 5 * 1024 * 1024, 0, false, ""},
		{"bounded startup with long tail", 5 * 1024 * 1024, 5 * 1024 * 1024, false, ""},
		{"inherited settings", 0, 0, true, ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			path := testRolloutPath(t, t.TempDir(), now, "bootstrap")
			// A child's copied legacy history precedes its own creation.
			writeRollout(t, path, tierSettingsLine(now.Add(-time.Hour), `"fast"`)+"\n"+
				strings.Repeat("{}\n", test.padding/3)+turnContextLine(now, "gpt-6-astra")+"\n"+
				strings.Repeat("{}\n", test.tail/3))
			cursor := &rolloutCursor{nonRoot: test.child, startedAt: now}
			model, err := latestRolloutModel(path, cursor)
			if err != nil || model != "gpt-6-astra" || cursor.currentServiceTier != test.want {
				t.Fatalf("%s %+v %v", model, cursor, err)
			}
		})
	}
}

func TestTierAccountingIsPerSession(t *testing.T) {
	now := time.Now()
	home := t.TempDir()
	paths := make(map[string]string)
	for _, id := range []string{"fast", "standard"} {
		paths[id] = testRolloutPath(t, home, now.Add(-time.Hour), id)
		writeRollout(t, paths[id], sessionMetaLine(id, `"cli"`, "/work/"+id, nil)+"\n")
	}
	r, err := NewLiveUsageReader(home)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = r.FetchTokenUsage(context.Background()); err != nil {
		t.Fatal(err)
	}
	for id, path := range paths {
		tier := `null`
		if id == "fast" {
			tier = `"fast"`
		}
		appendRollout(t, path, tierSettingsLine(now, tier)+"\n"+turnContextLine(now, "gpt-6-astra")+"\n"+richTokenCountLine(now, 1100, 1000, 200, 100, 100)+"\n")
	}
	u, err := r.FetchTokenUsage(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if u.APIEqPricedCalls != 2 || u.APIEqUSD != 2*u.APIEqTierPremiumUSD {
		t.Fatalf("%+v", u)
	}
	for _, s := range u.Sessions {
		if len(s.ModelCalls) != 1 {
			t.Fatalf("%+v", s)
		}
		if (s.ModelCalls[0].APIEqTierPremiumUSD > 0) != (s.ID == "fast") {
			t.Fatalf("tier leaked: %+v", s)
		}
	}
}

func TestVerifiedTierPricingForAstraAndFallbacks(t *testing.T) {
	for _, input := range []int64{272000, 272001} {
		u := BenchmarkUsage{InputTokens: input, CachedInputTokens: 1000, CacheWriteInputTokens: 2000, OutputTokens: 100, ReasoningOutputTokens: 80, TotalTokens: input + 100}
		standard, _, _ := EstimateStandardAPIEqCost("gpt-6-astra", u)
		for tier, factor := range map[string]float64{"default": 1, "fast": 2, "ultrafast": 6, "flex": 0.5} {
			r := &LiveUsageReader{}
			call := LiveModelCall{Model: "gpt-6-astra", RequestedServiceTier: tier}
			r.finalizeCallPricing(&call, u)
			if !call.APIEqKnown || r.apiEqUnknownCalls != 0 || math.Abs((r.apiEqUSD+r.apiEqTierPremiumUSD)-standard*factor) > 1e-12 {
				t.Fatal("tier lost token classes or context boundary", input, tier, call)
			}
		}
	}
	u := BenchmarkUsage{InputTokens: 1000, CachedInputTokens: 100, OutputTokens: 100, TotalTokens: 1100}
	cost, known, _ := EstimateStandardAPIEqCost("gpt-5.2-2025-12-11", u)
	if !known || math.Abs(cost-(900*1.75+100*.175+100*14)/1e6) > 1e-12 {
		t.Fatal("fallback snapshot not priced", cost, known)
	}
	for _, model := range []string{"gpt-reserve", "openai.gpt-6-astra", "gpt-6-astra-preview"} {
		if _, known, _ := EstimateStandardAPIEqCost(model, u); known {
			t.Fatal("unverified model/provider mapping guessed", model)
		}
	}
}
