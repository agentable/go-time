package gotime

import (
	"fmt"
	"strings"
	"time"
)

func parseFourDigits(s string) (int, bool) {
	if len(s) < 4 {
		return 0, false
	}
	hi, okHi := parseTwoDigits(s[0], s[1])
	lo, okLo := parseTwoDigits(s[2], s[3])
	if !okHi || !okLo {
		return 0, false
	}
	return hi*100 + lo, true
}

func isDateTimeSep(b byte) bool {
	return b == 'T' || b == 't' || b == ' '
}

func isFormalOffsetShape(s string) bool {
	switch len(s) {
	case 1:
		return s[0] == 'Z' || s[0] == 'z'
	case 3:
		return (s[0] == '+' || s[0] == '-') && allASCIIDigits(s[1:3])
	case 5:
		return (s[0] == '+' || s[0] == '-') && allASCIIDigits(s[1:5])
	case 6:
		return (s[0] == '+' || s[0] == '-') && allASCIIDigits(s[1:3]) && s[3] == ':' && allASCIIDigits(s[4:6])
	default:
		return false
	}
}

func scanFraction(s string, i int) (frac string, next int, ok bool) {
	if i >= len(s) || (s[i] != '.' && s[i] != ',') {
		return "", i, true
	}
	start := i + 1
	end := start
	for end < len(s) && isASCIIDigit(s[end]) {
		end++
	}
	if end == start {
		return "", i, false
	}
	return s[start:end], end, true
}

// tryParseDateTime parses extended ISO 8601 / RFC 3339 datetimes with or without an offset.
func tryParseDateTime(input string, cfg *config) (ParseResult, bool) {
	if len(input) < 16 || input[4] != '-' || input[7] != '-' || !isDateTimeSep(input[10]) || input[13] != ':' {
		return ParseResult{}, false
	}
	year, okY := parseFourDigits(input[0:4])
	mon, okM := parseTwoDigits(input[5], input[6])
	day, okD := parseTwoDigits(input[8], input[9])
	hour, okH := parseTwoDigits(input[11], input[12])
	min, okMin := parseTwoDigits(input[14], input[15])
	if !okY || !okM || !okD || !okH || !okMin {
		return ParseResult{}, false
	}

	i := 16
	sec := 0
	fracStr := ""
	if i < len(input) && input[i] == ':' {
		if i+3 > len(input) {
			return ParseResult{}, false
		}
		var okS bool
		sec, okS = parseTwoDigits(input[i+1], input[i+2])
		if !okS {
			return ParseResult{}, false
		}
		i += 3
		var okF bool
		fracStr, i, okF = scanFraction(input, i)
		if !okF {
			return ParseResult{}, false
		}
	}

	offsetPart := input[i:]
	if offsetPart != "" && !isFormalOffsetShape(offsetPart) {
		return ParseResult{}, false
	}

	ns, truncated := parseSecondFraction(fracStr)
	if offsetPart == "" {
		return localDateTimeResult(input, cfg, year, mon, day, hour, min, sec, ns, truncated)
	}

	dateInvalid := validateDateComponents(year, mon, day) != ""
	timeInvalid := !dateInvalid && validateTimeComponents(hour, min, sec, ns) != ""
	if dateInvalid || timeInvalid {
		// Cold error path: preserve *time.ParseError cause required by SPECS/20-parsing.md.
		_, stdErr := time.Parse(time.RFC3339Nano, fmt.Sprintf("%04d-%02d-%02dT%02d:%02d:%02dZ", year, mon, day, hour, min, sec))
		if dateInvalid {
			return ParseResult{
				status: StatusInvalid,
				Input:  input,
				Error:  newTimeErrorWithCause(ErrInvalidDate, stdErr, fmt.Sprintf("invalid datetime %q", input), input, "Provide a valid calendar date"),
			}, true
		}
		return ParseResult{
			status: StatusInvalid,
			Input:  input,
			Error:  newTimeErrorWithCause(ErrInvalidTime, stdErr, fmt.Sprintf("invalid datetime %q", input), input, "Use hours 0-23 and minutes and seconds 0-59"),
		}, true
	}

	offsetSec := 0
	if !strings.EqualFold(offsetPart, "Z") {
		var err error
		offsetSec, err = parseOffsetSeconds(normalizeOffset(offsetPart))
		if err != nil {
			return invalidResult(input, ErrInvalidZone,
				fmt.Sprintf("invalid timezone offset %q", offsetPart),
				"Use an offset between -23:59 and +23:59, e.g. +09:00"), true
		}
	}

	t := time.Date(year, time.Month(mon), day, hour, min, sec, ns, time.UTC).Add(-time.Duration(offsetSec) * time.Second)
	r := instantResult(input, t, cfg)
	if truncated {
		r.Warnings = append(r.Warnings, truncatedPrecisionWarning())
	}
	return r, true
}

func localDateTimeResult(input string, cfg *config, year, mon, day, hour, min, sec, ns int, truncated bool) (ParseResult, bool) {
	if msg := validateDateComponents(year, mon, day); msg != "" {
		return invalidResult(input, ErrInvalidDate, msg,
			"Provide a valid local calendar date"), true
	}
	if msg := validateTimeComponents(hour, min, sec, ns); msg != "" {
		return invalidResult(input, ErrInvalidTime, msg,
			"Provide a valid local clock time"), true
	}
	ldt := NewLocalDateTime(
		dateFromComponents(year, time.Month(mon), day),
		timeFromComponents(hour, min, sec, ns),
	)
	return localDateTimeValidatedResult(input, cfg, ldt, truncated)
}

func localDateTimeValidatedResult(input string, cfg *config, ldt LocalDateTime, truncated bool) (ParseResult, bool) {
	if cfg.zoneSet {
		return resolveLocalDateTime(input, cfg, ldt, truncated)
	}
	r := resolvedResult(input, KindLocalDateTime, cfg)
	r.localDateTime = ldt
	if truncated {
		r.Warnings = append(r.Warnings, truncatedPrecisionWarning())
	}
	return r, true
}

func resolveLocalDateTime(input string, cfg *config, ldt LocalDateTime, truncated bool) (ParseResult, bool) {
	z := normalizeZone(cfg.zone)
	resolution := ldt.resolveValidated(z)

	switch resolution.Status {
	case LocalNonexistent:
		return ParseResult{
			status: StatusInvalid,
			Input:  input,
			Error:  nonexistentLocalTimeError(ldt, z.ID(), input),
		}, true
	case LocalAmbiguous:
		candidates := make([]ParseResult, 0, len(resolution.Candidates))
		for _, candidate := range resolution.Candidates {
			candidates = append(candidates, duplicateTimeCandidate(input, cfg, z, candidate.Std(), truncated))
		}

		r := resolvedResult(input, KindDateTime, cfg)
		r.Zone = z
		r.status = StatusAmbiguous
		r.Warnings = localDateTimeWarnings(cfg, z, truncated)
		r.Candidates = candidates
		r.ambiguity = ambiguityDuplicateTime
		return r, true
	case LocalResolved:
		dt := resolution.Candidates[0]
		r := resolvedResult(input, KindDateTime, cfg)
		r.Zone = z
		r.dateTime = dt
		r.Warnings = localDateTimeWarnings(cfg, z, truncated)
		return r, true
	case LocalInvalid:
		return invalidResult(input, ErrInvalidTime,
			fmt.Sprintf("invalid local datetime %q", input),
			"Provide a valid local calendar date and clock time"), true
	default:
		return invalidResult(input, ErrInvalidTime,
			fmt.Sprintf("cannot resolve local datetime %q", input),
			"Provide a valid local calendar date, clock time, and zone"), true
	}
}

func duplicateTimeCandidate(input string, cfg *config, z Zone, t time.Time, truncated bool) ParseResult {
	r := resolvedResult(input, KindDateTime, cfg)
	r.Zone = z
	r.dateTime = DateTime{t: t, zone: z}
	r.Warnings = append(localDateTimeWarnings(cfg, z, truncated), duplicateTimeWarning(t))
	return r
}

func tryParseCompactDateTime(input string, cfg *config) (ParseResult, bool) {
	if len(input) < 11 || !isDateTimeSep(input[8]) {
		return ParseResult{}, false
	}
	year, okY := parseFourDigits(input[0:4])
	mon, okM := parseTwoDigits(input[4], input[5])
	day, okD := parseTwoDigits(input[6], input[7])
	hour, okH := parseTwoDigits(input[9], input[10])
	if !okY || !okM || !okD || !okH {
		return ParseResult{}, false
	}

	i := 11
	min, sec := 0, 0
	hasSec := false
	if i+2 <= len(input) {
		if m, ok := parseTwoDigits(input[i], input[i+1]); ok {
			min = m
			i += 2
			if i+2 <= len(input) {
				if s, ok := parseTwoDigits(input[i], input[i+1]); ok {
					sec = s
					hasSec = true
					i += 2
				}
			}
		}
	}

	fracStr, next, okF := scanFraction(input, i)
	if !okF {
		return ParseResult{}, false
	}
	i = next

	offsetPart := input[i:]
	if offsetPart != "" && !isFormalOffsetShape(offsetPart) {
		return ParseResult{}, false
	}

	var nsec int
	truncated := false
	if fracStr != "" {
		if !hasSec {
			return invalidResult(input, ErrInvalidFormat, "fraction requires an explicit seconds component", "write seconds before the fraction, e.g. 20260327T133000.5"), true
		}
		nsec, truncated = parseSecondFraction(fracStr)
	}
	if msg := validateDateComponents(year, mon, day); msg != "" {
		return invalidResult(input, ErrInvalidDate, msg,
			"Provide a valid calendar date, e.g. 20260327T130000"), true
	}
	if msg := validateTimeComponents(hour, min, sec, nsec); msg != "" {
		return invalidResult(input, ErrInvalidTime, msg,
			"Provide a valid clock time, e.g. 20260327T130000"), true
	}
	if offsetPart == "" {
		ldt := NewLocalDateTime(
			dateFromComponents(year, time.Month(mon), day),
			timeFromComponents(hour, min, sec, nsec),
		)
		return localDateTimeValidatedResult(input, cfg, ldt, truncated)
	}

	offsetSec := 0
	if !strings.EqualFold(offsetPart, "Z") {
		var parseErr error
		offsetSec, parseErr = parseOffsetSeconds(normalizeOffset(offsetPart))
		if parseErr != nil {
			return invalidResult(input, ErrInvalidZone,
				fmt.Sprintf("invalid timezone offset %q", offsetPart),
				"Use an offset between -23:59 and +23:59, e.g. +0900"), true
		}
	}
	t := time.Date(year, time.Month(mon), day, hour, min, sec, nsec, time.UTC).Add(-time.Duration(offsetSec) * time.Second)
	r := instantResult(input, t, cfg)
	if truncated {
		r.Warnings = append(r.Warnings, truncatedPrecisionWarning())
	}
	return r, true
}

func instantResult(input string, t time.Time, cfg *config) ParseResult {
	r := resolvedResult(input, KindInstant, cfg)
	r.instant = InstantFromTime(t)
	r.HasZone = true
	return r
}
