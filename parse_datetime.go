package gotime

import "time"

func isDateTimeSep(b byte) bool {
	return b == 'T' || b == 't' || b == ' '
}

// tryParseDateTime parses extended ISO 8601 / RFC 3339 datetimes with or without an offset.
func tryParseDateTime(input string, cfg *config) (ParseResult, bool) {
	year, mon, day, hour, min, sec, ns, offsetPart, truncated, ok := scanExtendedDateTime(input)
	if !ok {
		return ParseResult{}, false
	}
	if offsetPart == "" {
		return localDateTimeResult(input, cfg, year, mon, day, hour, min, sec, ns, truncated)
	}
	return offsetDateTimeResult(input, year, mon, day, hour, min, sec, ns, truncated, offsetPart, true)
}

func offsetDateTimeResult(input string, year, mon, day, hour, min, sec, ns int, truncated bool, offsetPart string, extended bool) (ParseResult, bool) {
	offsetSec, rangeOK, shapeOK := scanOffsetSeconds(offsetPart, false)
	if !shapeOK {
		return ParseResult{}, false
	}

	dateMsg := validateDateComponents(year, mon, day)
	timeMsg := ""
	if dateMsg == "" {
		timeMsg = validateTimeComponents(hour, min, sec, ns)
	}
	if dateMsg != "" || timeMsg != "" {
		if extended {
			// Only attach a stdlib error when the timestamp uses RFC 3339 syntax.
			var stdErr error
			if rangeOK && input[10] == 'T' && (offsetPart == "Z" || len(offsetPart) == 6) {
				clock := input[11 : len(input)-len(offsetPart)]
				if _, _, _, _, _, ok := scanWireClock(clock); ok {
					_, stdErr = time.Parse(time.RFC3339Nano, input)
				}
			}
			if dateMsg != "" {
				return ParseResult{
					input:  input,
					err:    newTimeErrorWithCause(ErrInvalidDate, stdErr, "datetime contains an invalid calendar date", input, "Provide a valid calendar date"),
					status: statusInvalid,
				}, true
			}
			return ParseResult{
				input:  input,
				err:    newTimeErrorWithCause(ErrInvalidTime, stdErr, "datetime contains an invalid clock time", input, "Use hours 0-23 and minutes and seconds 0-59"),
				status: statusInvalid,
			}, true
		}
		if dateMsg != "" {
			return invalidResult(input, ErrInvalidDate, dateMsg, "Provide a valid calendar date, e.g. 20260327T130000"), true
		}
		return invalidResult(input, ErrInvalidTime, timeMsg, "Provide a valid clock time, e.g. 20260327T130000"), true
	}

	if !rangeOK {
		return invalidResult(input, ErrInvalidZone,
			"invalid timezone offset",
			"Use an offset between -23:59 and +23:59, e.g. +09:00"), true
	}

	r := resolvedInstant(input, buildOffsetInstant(year, mon, day, hour, min, sec, ns, offsetSec))
	if truncated {
		r.warnings = append(r.warnings, truncatedPrecisionWarning())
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
	var warnings []Warning
	if truncated {
		warnings = []Warning{truncatedPrecisionWarning()}
	}
	return resolvedLocalDateTime(input, ldt, warnings), true
}

func resolveLocalDateTime(input string, cfg *config, ldt LocalDateTime, truncated bool) (ParseResult, bool) {
	z := normalizeZone(cfg.zone)
	resolution := ldt.resolveValidated(z)

	switch resolution.Status() {
	case LocalNonexistent:
		return ParseResult{
			input:  input,
			err:    nonexistentLocalTimeError(input),
			status: statusInvalid,
		}, true
	case LocalAmbiguous:
		candidates := make([]Candidate, 0, resolution.count)
		for i := range resolution.count {
			dt := resolution.candidateAt(i)
			candidates = append(candidates, Candidate{
				warnings: append(localDateTimeWarnings(cfg, z, truncated), duplicateTimeWarning(dt.Std())),
				zone:     z,
				payload:  parsedPayload{a: dt.instant},
				kind:     kindDateTime,
			})
		}
		return ParseResult{
			input:      input,
			warnings:   localDateTimeWarnings(cfg, z, truncated),
			candidates: candidates,
			zone:       z,
			status:     statusAmbiguous,
			kind:       kindDateTime,
			ambiguity:  ambiguityDuplicateTime,
		}, true
	case LocalResolved:
		return resolvedDateTime(input, resolution.inline[0], localDateTimeWarnings(cfg, z, truncated)), true
	default:
		return invalidResult(input, ErrInvalidTime,
			"cannot resolve local datetime",
			"Provide a valid local calendar date, clock time, and zone"), true
	}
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

	fracStr, next, okF := scanFraction(input, i, true)
	if !okF {
		return ParseResult{}, false
	}
	i = next

	offsetPart := input[i:]
	if offsetPart != "" {
		if _, _, shapeOK := scanOffsetSeconds(offsetPart, false); !shapeOK {
			return ParseResult{}, false
		}
	}

	var nsec int
	truncated := false
	if fracStr != "" {
		if !hasSec {
			return invalidResult(input, ErrInvalidFormat, "fraction requires an explicit seconds component", "write seconds before the fraction, e.g. 20260327T133000.5"), true
		}
		nsec, truncated = parseSecondFraction(fracStr)
	}
	if offsetPart == "" {
		return localDateTimeResult(input, cfg, year, mon, day, hour, min, sec, nsec, truncated)
	}
	return offsetDateTimeResult(input, year, mon, day, hour, min, sec, nsec, truncated, offsetPart, false)
}
