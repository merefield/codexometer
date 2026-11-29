//go:build unix

package codex

import (
	"fmt"
	"strings"

	"github.com/google/shlex"
)

func parseInlineModelArgs(input string) (model string, flags map[string]string, err error) {
	words, err := shlex.Split(input)
	if err != nil || len(words) == 0 || !commandSafe(input) {
		return "", nil, ErrSessionCommand
	}
	flags = make(map[string]string, 2)
	for i := 0; i < len(words); i++ {
		word := words[i]
		if !strings.HasPrefix(word, "-") {
			if model != "" || word == "" {
				return "", nil, ErrSessionCommand
			}
			model = word
			continue
		}
		key, value, inline := strings.Cut(word, "=")
		if !inline && i+1 < len(words) {
			i++
			value = words[i]
		}
		if (key != "--reasoning" && key != "--speed") || flags[key] != "" || value == "" || strings.HasPrefix(value, "-") {
			return "", nil, ErrSessionCommand
		}
		flags[key] = value
	}
	return model, flags, nil
}

func inlineModelSettings(args string, current QuotaSession, models []commandModel) (map[string]any, string, string, error) {
	name, flags, err := parseInlineModelArgs(args)
	if err != nil {
		return nil, "", "", err
	}
	model := name
	if model == "" {
		model = current.Model
	}
	for _, candidate := range models {
		if candidate.Model != model {
			continue
		}
		effort := flags["--reasoning"]
		if effort == "" && name == "" {
			effort = current.Effort
		}
		if effort == "" {
			effort = candidate.DefaultReasoningEffort
		}
		if !inlineReasoningAvailable(candidate, effort) {
			return nil, "", "", fmt.Errorf("requested reasoning is unavailable for this model: %w", ErrSessionCommand)
		}
		params := map[string]any{"model": candidate.Model, "effort": effort}
		speed := "Unchanged"
		if requested := flags["--speed"]; requested != "" {
			tier, ok := inlineModelTier(candidate, requested)
			if !ok {
				return nil, "", "", fmt.Errorf("requested speed is unavailable for this model: %w", ErrSessionCommand)
			}
			params["serviceTier"], speed = tier, requested
		} else if current.Model != candidate.Model {
			params["serviceTier"], speed = nil, "Server default"
		}
		help := fmt.Sprintf("Model: %s\nReasoning: %s\nSpeed: %s", candidate.Model, effort, speed)
		return params, "Apply model settings", help, nil
	}
	return nil, "", "", fmt.Errorf("requested model is unavailable: %w", ErrSessionCommand)
}

func inlineReasoningAvailable(model commandModel, effort string) bool {
	if !commandSafe(effort) {
		return false
	}
	if len(model.SupportedReasoningEfforts) == 0 {
		return effort == model.DefaultReasoningEffort
	}
	for _, option := range model.SupportedReasoningEfforts {
		if effort == option.ReasoningEffort {
			return true
		}
	}
	return false
}

func inlineModelTier(model commandModel, requested string) (string, bool) {
	switch requested {
	case "standard":
		return "default", true // Explicit Standard uses the native request sentinel.
	case "flex":
		return "flex", true // The native CLI accepts this literal routing ID.
	}
	for _, tier := range model.ServiceTiers {
		if commandSafe(tier.ID) && (tier.ID == requested || strings.EqualFold(tier.Name, requested)) {
			return tier.ID, true
		}
	}
	return "", false
}
