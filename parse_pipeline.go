package gotime

import (
	"fmt"
	"strings"
)

func parseWithConfig(input string, cfg *config) (result ParseResult) {
	original := input
	defer func() { result.setInput(original) }()
	input = strings.TrimSpace(input)
	if input == "" {
		return invalidResult(input, ErrEmptyInput, "input is empty",
			"Provide a date, time, or datetime string in ISO 8601 format")
	}

	if r, ok := parseDateTimeStage(input, cfg); ok {
		return r
	}
	if r, ok := parseIntervalDurationStage(input, cfg); ok {
		return r
	}
	if r, ok := parseDateStage(input, cfg); ok {
		return r
	}
	if r, ok := parseTimeStage(input, cfg); ok {
		return r
	}
	if r, ok := tryParseNatural(input, cfg); ok {
		return r
	}

	return invalidResult(input, ErrUnparseable,
		fmt.Sprintf("cannot parse %q as a date, time, or datetime", input),
		"Use ISO 8601 format (e.g. 2026-03-27, 2026-03-27T13:00:00+09:00, PT1H30M)")
}

func parseDateTimeStage(input string, cfg *config) (ParseResult, bool) {
	if r, ok := tryParseDateTime(input, cfg); ok {
		return r, true
	}
	return tryParseCompactDateTime(input, cfg)
}

func parseIntervalDurationStage(input string, cfg *config) (ParseResult, bool) {
	if strings.Contains(input, "/") {
		if _, _, _, ok := scanSlashDate(input); !ok {
			return parseInterval(input, cfg)
		}
	}
	if looksLikeDurationOrPeriod(input) {
		return parseDuration(input, cfg), true
	}
	return ParseResult{}, false
}

func looksLikeDurationOrPeriod(s string) bool {
	rest, ok := strings.CutPrefix(s, "-P")
	if !ok {
		rest, ok = strings.CutPrefix(s, "P")
	}
	if !ok {
		return false
	}
	if rest == "" {
		return true
	}
	b := rest[0]
	return b == 'T' || b == '+' || b == '-' || isASCIIDigit(b)
}

func parseDateStage(input string, cfg *config) (ParseResult, bool) {
	if r, ok := tryParseDate(input, cfg); ok {
		return r, true
	}
	if a, b, year, ok := scanSlashDate(input); ok {
		return parseSlashDate(input, a, b, year, cfg), true
	}
	return ParseResult{}, false
}

func parseTimeStage(input string, cfg *config) (ParseResult, bool) {
	if r, ok := tryParseTime24(input, cfg); ok {
		return r, true
	}
	return tryParseTime12(input, cfg)
}

// setInput preserves the complete caller input throughout diagnostic candidates.
func (r *ParseResult) setInput(input string) {
	r.Input = input
	if r.Error != nil {
		r.Error.Input = input
	}
	for i := range r.Candidates {
		r.Candidates[i].setInput(input)
	}
}
