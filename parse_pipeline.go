package gotime

import "strings"

func parseWithConfig(input string, cfg *config) (result ParseResult) {
	original := input
	defer func() { result.setInput(original) }()
	input = strings.TrimSpace(input)
	if input == "" {
		return invalidResult(input, ErrInvalidFormat, "input is empty",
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
	if r, ok := parseTimeStage(input); ok {
		return r
	}

	return invalidResult(input, ErrInvalidFormat,
		"cannot parse input as a date, time, or datetime",
		"Use ISO 8601 format (e.g. 2026-03-27, 2026-03-27T13:00:00+09:00, PT1H30M)")
}

func parseDateTimeStage(input string, cfg *config) (ParseResult, bool) {
	if r, ok := tryParseDateTime(input, cfg); ok {
		return r, true
	}
	return tryParseCompactDateTime(input, cfg)
}

func parseIntervalDurationStage(input string, cfg *config) (ParseResult, bool) {
	if sep := strings.IndexByte(input, '/'); sep >= 0 {
		if a, b, year, n := scanSlashDate(input); n > 0 {
			if n == len(input) {
				return parseSlashDate(input, a, b, year, cfg), true
			}
			// Keep a complete slash date together for endpoint validation.
			if input[n] == '/' {
				sep = n
			}
		}
		return parseInterval(input, sep, cfg)
	}
	if looksLikeDurationOrPeriod(input) {
		return parseDuration(input), true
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
	if r, ok := tryParseDate(input); ok {
		return r, true
	}
	if a, b, year, n := scanSlashDate(input); n > 0 && n == len(input) {
		return parseSlashDate(input, a, b, year, cfg), true
	}
	return ParseResult{}, false
}

func parseTimeStage(input string) (ParseResult, bool) {
	if r, ok := tryParseTime24(input); ok {
		return r, true
	}
	return tryParseTime12(input)
}

// setInput preserves the complete caller input on the result and its error.
func (r *ParseResult) setInput(input string) {
	r.input = input
	if r.err != nil {
		r.err.Input = input
	}
}
