package agents

import (
	"encoding/json"
	"fmt"
	"strings"
)

// parseVote extracts an AgentVote from an LLM response string.
// Handles responses wrapped in markdown code fences.
func parseVote(raw string, defaultPrice float64) (*AgentVote, error) {
	content := extractJSON(raw)

	var v struct {
		Direction    string  `json:"direction"`
		Confidence   float64 `json:"confidence"`
		SizeFraction float64 `json:"size_fraction"`
		Veto         bool    `json:"veto"`
		VetoReason   string  `json:"veto_reason"`
		Rationale    string  `json:"rationale"`
		EntryPrice   float64 `json:"entry_price"`
	}

	if err := json.Unmarshal([]byte(content), &v); err != nil {
		return nil, fmt.Errorf("unmarshal vote: %w", err)
	}

	// Validate direction.
	switch v.Direction {
	case "long", "short", "flat":
	default:
		v.Direction = "flat"
	}

	// Clamp confidence to 0-1 range.
	if v.Confidence < 0 {
		v.Confidence = 0
	}
	if v.Confidence > 1 {
		v.Confidence = 1
	}

	// Clamp size_fraction to 0-1 range.
	if v.SizeFraction < 0 {
		v.SizeFraction = 0
	}
	if v.SizeFraction > 1 {
		v.SizeFraction = 1
	}

	// Default entry price.
	if v.EntryPrice <= 0 {
		v.EntryPrice = defaultPrice
	}

	// Veto reason cleanup.
	if !v.Veto {
		v.VetoReason = ""
	}

	return &AgentVote{
		Direction:    v.Direction,
		Confidence:   v.Confidence,
		SizeFraction: v.SizeFraction,
		Veto:         v.Veto,
		VetoReason:   v.VetoReason,
		Rationale:    v.Rationale,
		EntryPrice:   v.EntryPrice,
	}, nil
}

// parseChiefDecision extracts a ChiefDecision from an LLM response string.
func parseChiefDecision(raw string) (*ChiefDecision, error) {
	content := extractJSON(raw)

	var d struct {
		Action       string  `json:"action"`
		Symbol       string  `json:"symbol"`
		SizeFraction float64 `json:"size_fraction"`
		EntryPrice   float64 `json:"entry_price"`
		StopLoss     float64 `json:"stop_loss"`
		TakeProfit   float64 `json:"take_profit"`
		Rationale    string  `json:"rationale"`
		Confidence   float64 `json:"confidence"`
	}

	if err := json.Unmarshal([]byte(content), &d); err != nil {
		return nil, fmt.Errorf("unmarshal chief decision: %w", err)
	}

	// Validate action.
	switch d.Action {
	case "open_long", "open_short", "close", "hold":
	default:
		d.Action = "hold"
	}

	// Clamp fractions.
	if d.SizeFraction < 0 {
		d.SizeFraction = 0
	}
	if d.SizeFraction > 1 {
		d.SizeFraction = 1
	}
	if d.Confidence < 0 {
		d.Confidence = 0
	}
	if d.Confidence > 1 {
		d.Confidence = 1
	}

	return &ChiefDecision{
		Action:       d.Action,
		Symbol:       d.Symbol,
		SizeFraction: d.SizeFraction,
		EntryPrice:   d.EntryPrice,
		StopLoss:     d.StopLoss,
		TakeProfit:   d.TakeProfit,
		Rationale:    d.Rationale,
		Confidence:   d.Confidence,
	}, nil
}

// extractJSON strips markdown code fences and leading/trailing whitespace
// to isolate the JSON content from an LLM response.
func extractJSON(raw string) string {
	s := strings.TrimSpace(raw)

	// Remove markdown code fences: ```json ... ``` or ``` ... ```
	if strings.HasPrefix(s, "```") {
		s = strings.TrimPrefix(s, "```")
		// Remove optional language identifier.
		if idx := strings.Index(s, "\n"); idx > 0 {
			// Check if the first line is just a language tag (no '{').
			firstLine := strings.TrimSpace(s[:idx])
			if !strings.Contains(firstLine, "{") {
				s = s[idx+1:]
			}
		}
		// Remove trailing fences.
		s = strings.TrimSuffix(s, "```")
		s = strings.TrimSpace(s)
	}

	return s
}
