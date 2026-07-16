package ai

import (
	"encoding/json"
	"fmt"
	"strings"

	"hyperliquid-agent/internal/config"
)

// DecisionParser extracts structured TradeDecisions from raw AI text responses.
type DecisionParser struct{}

// NewDecisionParser creates a new DecisionParser.
func NewDecisionParser() *DecisionParser {
	return &DecisionParser{}
}

// Parse extracts and validates TradeDecisions from an AI chat response.
// It handles JSON wrapped in ```json blocks, plain JSON arrays, and
// JSON objects with a "decisions" wrapper key.
func (p *DecisionParser) Parse(response *ChatResponse) ([]config.TradeDecision, error) {
	if response == nil || len(response.Choices) == 0 {
		return nil, fmt.Errorf("empty AI response")
	}

	text := response.Choices[0].Message.Content
	if text == "" {
		return nil, fmt.Errorf("empty AI response content")
	}

	// Extract JSON from the response text.
	jsonText, err := p.extractJSON(text)
	if err != nil {
		return nil, fmt.Errorf("extract JSON: %w", err)
	}

	decisions, err := p.parseJSON(jsonText)
	if err != nil {
		return nil, fmt.Errorf("parse JSON: %w", err)
	}

	// Validate and filter.
	valid := make([]config.TradeDecision, 0, len(decisions))
	for _, d := range decisions {
		if err := p.validate(&d); err != nil {
			// Log but continue — don't fail the entire batch.
			continue
		}
		// Filter out "hold" actions — they are noise.
		if d.Action == "hold" {
			continue
		}
		valid = append(valid, d)
	}

	return valid, nil
}

// extractJSON finds a JSON block in the raw AI response text.
// It looks for:
//   1. Text between ```json and ``` markers.
//   2. A raw JSON array starting with [.
//   3. A raw JSON object starting with {.
func (p *DecisionParser) extractJSON(text string) (string, error) {
	text = strings.TrimSpace(text)

	// Try to find ```json ... ``` block.
	if idx := strings.Index(text, "```json"); idx >= 0 {
		start := idx + len("```json")
		if end := strings.Index(text[start:], "```"); end >= 0 {
			jsonText := strings.TrimSpace(text[start : start+end])
			if jsonText != "" {
				return jsonText, nil
			}
		}
	}

	// Try ``` (without json specifier) block.
	if idx := strings.Index(text, "```"); idx >= 0 {
		start := idx + len("```")
		// Skip any language specifier on the same line.
		if nl := strings.Index(text[start:], "\n"); nl >= 0 && nl < 20 {
			start += nl + 1
		}
		if end := strings.Index(text[start:], "```"); end >= 0 {
			jsonText := strings.TrimSpace(text[start : start+end])
			if jsonText != "" && (strings.HasPrefix(jsonText, "[") || strings.HasPrefix(jsonText, "{")) {
				return jsonText, nil
			}
		}
	}

	// Try to find a JSON array.
	if arrStart := strings.Index(text, "["); arrStart >= 0 {
		// Find the matching closing bracket.
		arrEnd := p.findMatchingBracket(text, arrStart, '[', ']')
		if arrEnd > arrStart {
			return text[arrStart : arrEnd+1], nil
		}
	}

	// Try to find a JSON object.
	if objStart := strings.Index(text, "{"); objStart >= 0 {
		objEnd := p.findMatchingBracket(text, objStart, '{', '}')
		if objEnd > objStart {
			return text[objStart : objEnd+1], nil
		}
	}

	return "", fmt.Errorf("no valid JSON found in response")
}

// findMatchingBracket finds the matching closing bracket for the given opening bracket.
func (p *DecisionParser) findMatchingBracket(text string, start int, open, close byte) int {
	depth := 0
	inString := false
	escaped := false

	for i := start; i < len(text); i++ {
		ch := text[i]

		if escaped {
			escaped = false
			continue
		}

		if ch == '\\' && inString {
			escaped = true
			continue
		}

		if ch == '"' {
			inString = !inString
			continue
		}

		if inString {
			continue
		}

		if ch == open {
			depth++
		} else if ch == close {
			depth--
			if depth == 0 {
				return i
			}
		}
	}

	return -1
}

// parseJSON unmarshals the JSON text into trade decisions.
// It handles both top-level arrays and objects with a "decisions" key.
func (p *DecisionParser) parseJSON(jsonText string) ([]config.TradeDecision, error) {
	jsonText = strings.TrimSpace(jsonText)

	// Try parsing as a JSON array of decisions.
	if strings.HasPrefix(jsonText, "[") {
		var decisions []config.TradeDecision
		if err := json.Unmarshal([]byte(jsonText), &decisions); err != nil {
			return nil, fmt.Errorf("unmarshal decision array: %w", err)
		}
		return decisions, nil
	}

	// Try parsing as a JSON object with a "decisions" key.
	if strings.HasPrefix(jsonText, "{") {
		var wrapper map[string]json.RawMessage
		if err := json.Unmarshal([]byte(jsonText), &wrapper); err != nil {
			return nil, fmt.Errorf("unmarshal decision wrapper: %w", err)
		}

		// Look for "decisions" key.
		if raw, ok := wrapper["decisions"]; ok {
			var decisions []config.TradeDecision
			if err := json.Unmarshal(raw, &decisions); err != nil {
				return nil, fmt.Errorf("unmarshal wrapped decisions: %w", err)
			}
			return decisions, nil
		}

		// Look for "trades" key.
		if raw, ok := wrapper["trades"]; ok {
			var decisions []config.TradeDecision
			if err := json.Unmarshal(raw, &decisions); err != nil {
				return nil, fmt.Errorf("unmarshal wrapped trades: %w", err)
			}
			return decisions, nil
		}

		return nil, fmt.Errorf("no 'decisions' or 'trades' key found in JSON object")
	}

	return nil, fmt.Errorf("unrecognized JSON format")
}

// validate checks that a TradeDecision has all required fields.
func (p *DecisionParser) validate(d *config.TradeDecision) error {
	// Validate action.
	validActions := map[string]bool{
		"open_long":  true,
		"open_short": true,
		"close":      true,
		"hold":       true,
	}
	if !validActions[d.Action] {
		return fmt.Errorf("invalid action: %q", d.Action)
	}

	// Coin is required for all actions except "hold".
	if d.Action != "hold" && d.Coin == "" {
		return fmt.Errorf("coin is required for action %q", d.Action)
	}

	// Size is required for open actions.
	if (d.Action == "open_long" || d.Action == "open_short") && d.Size <= 0 {
		return fmt.Errorf("positive size required for %q, got %.4f", d.Action, d.Size)
	}

	// Confidence should be 0-100.
	if d.Confidence < 0 || d.Confidence > 100 {
		d.Confidence = clamp(d.Confidence, 0, 100)
	}

	// Leverage should be positive if set.
	if d.Leverage < 0 {
		d.Leverage = 0
	}

	return nil
}

// clamp constrains a value between min and max.
func clamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
