package gotime

import (
	"strings"
	"time"
)

// Typed parse helpers return (T, error) directly while accepting only the
// options that apply to T. On the happy path they bypass ParseResult and
// warning slice allocations; on mismatches or errors they share the exact
// diagnostic rules of Parse.

// ParseInstant parses an explicit-offset RFC 3339 / ISO 8601 timestamp into an Instant.
func ParseInstant(input string) (Instant, error) {
	trimmed := strings.TrimSpace(input)
	if inst, ok := fastParseInstant(trimmed); ok {
		return inst, nil
	}
	var cfg config
	r := parseWithConfig(input, &cfg)
	if err := parseResultError(&r, kindInstant); err != nil {
		return Instant{}, err
	}
	return r.payload.a, nil
}

// ParseDateTime parses a floating local date-time and resolves it in zone.
// Inputs carrying an explicit offset parse as Instant and return ErrIncompatibleTypes.
func ParseDateTime(input string, zone Zone) (DateTime, error) {
	trimmed := strings.TrimSpace(input)
	if ldt, ok := fastParseLocalDateTime(trimmed); ok {
		res := ldt.resolveValidated(zone)
		if res.Status() == LocalResolved {
			return res.inline[0], nil
		}
	}
	cfg := config{zone: normalizeZone(zone), zoneSet: true}
	r := parseWithConfig(input, &cfg)
	if err := parseResultError(&r, kindDateTime); err != nil {
		return DateTime{}, err
	}
	return DateTime{instant: r.payload.a, zone: r.zone}, nil
}

// ParseLocalDateTime parses a floating local date-time without a zone or offset.
func ParseLocalDateTime(input string) (LocalDateTime, error) {
	trimmed := strings.TrimSpace(input)
	if ldt, ok := fastParseLocalDateTime(trimmed); ok {
		return ldt, nil
	}
	var cfg config
	r := parseWithConfig(input, &cfg)
	if err := parseResultError(&r, kindLocalDateTime); err != nil {
		return LocalDateTime{}, err
	}
	return r.payload.local, nil
}

// ParseDate parses a calendar date. Pass WithDateOrder to disambiguate slash dates.
func ParseDate(input string, opts ...Option) (Date, error) {
	trimmed := strings.TrimSpace(input)
	if len(trimmed) == 10 {
		if y, m, d, ok := scanISODate(trimmed); ok && validateDateComponents(y, m, d) == "" {
			return dateFromComponents(y, time.Month(m), d), nil
		}
	}
	cfg := applyOptions(opts)
	r := parseWithConfig(input, &cfg)
	if err := parseResultError(&r, kindDate); err != nil {
		return Date{}, err
	}
	return r.payload.local.date, nil
}

// ParseTime parses a 24-hour or 12-hour clock time.
func ParseTime(input string) (Time, error) {
	trimmed := strings.TrimSpace(input)
	if hour, min, sec, nsec, precExceeded, shapeOK := scanWireClock(trimmed); shapeOK && !precExceeded &&
		validateTimeComponents(hour, min, sec, nsec) == "" {
		return timeFromComponents(hour, min, sec, nsec), nil
	}
	var cfg config
	r := parseWithConfig(input, &cfg)
	if err := parseResultError(&r, kindTime); err != nil {
		return Time{}, err
	}
	return r.payload.local.time, nil
}

// ParseDuration parses an exact ISO 8601 clock duration (e.g. "PT1H30M").
// Calendar period inputs (e.g. "P1Y", "P5D") return ErrIncompatibleTypes.
func ParseDuration(input string) (Duration, error) {
	trimmed := strings.TrimSpace(input)
	if span, ok := scanISO8601Span(trimmed, isoSpanWireDuration); ok {
		if d, _, err := accumulateClockDuration(span.neg, span.h, span.min, span.s); err == nil {
			return d, nil
		}
	}
	var cfg config
	r := parseWithConfig(input, &cfg)
	if err := parseResultError(&r, kindDuration); err != nil {
		return 0, err
	}
	return Duration(r.payload.a.sec), nil
}

// ParsePeriod parses a calendar period (e.g. "P1Y3M7D", "P+1Y-2M").
// Clock duration inputs (e.g. "PT1H") return ErrIncompatibleTypes.
func ParsePeriod(input string) (Period, error) {
	trimmed := strings.TrimSpace(input)
	if span, ok := scanISO8601Span(trimmed, isoSpanWirePeriod); ok {
		if p, _, err := accumulatePeriodComponents(span.neg, span.y, span.mo, span.w, span.d); err == nil {
			return p, nil
		}
	}
	var cfg config
	r := parseWithConfig(input, &cfg)
	if err := parseResultError(&r, kindPeriod); err != nil {
		return Period{}, err
	}
	return r.payload.period, nil
}

// ParseInterval parses an ISO 8601 interval (start/end, start/duration, or duration/end).
// Pass WithZone when an endpoint is a floating local date-time.
func ParseInterval(input string, opts ...Option) (Interval, error) {
	cfg := applyOptions(opts)
	r := parseWithConfig(input, &cfg)
	if err := parseResultError(&r, kindInterval); err != nil {
		return Interval{}, err
	}
	return Interval{start: r.payload.a, end: r.payload.b}, nil
}

func scanExtendedDateTime(s string) (year, mon, day, hour, min, sec, nsec int, offsetPart string, truncated, ok bool) {
	if len(s) < 16 || s[4] != '-' || s[7] != '-' || !isDateTimeSep(s[10]) || s[13] != ':' {
		return 0, 0, 0, 0, 0, 0, 0, "", false, false
	}
	var okY, okM, okD, okH, okMin bool
	year, okY = parseFourDigits(s[0:4])
	mon, okM = parseTwoDigits(s[5], s[6])
	day, okD = parseTwoDigits(s[8], s[9])
	hour, okH = parseTwoDigits(s[11], s[12])
	min, okMin = parseTwoDigits(s[14], s[15])
	if !okY || !okM || !okD || !okH || !okMin {
		return 0, 0, 0, 0, 0, 0, 0, "", false, false
	}
	i := 16
	fracStr := ""
	if i < len(s) && s[i] == ':' {
		if i+3 > len(s) {
			return 0, 0, 0, 0, 0, 0, 0, "", false, false
		}
		var okS bool
		sec, okS = parseTwoDigits(s[i+1], s[i+2])
		if !okS {
			return 0, 0, 0, 0, 0, 0, 0, "", false, false
		}
		i += 3
		var okF bool
		fracStr, i, okF = scanFraction(s, i, true)
		if !okF {
			return 0, 0, 0, 0, 0, 0, 0, "", false, false
		}
	}
	nsec, truncated = parseSecondFraction(fracStr)
	return year, mon, day, hour, min, sec, nsec, s[i:], truncated, true
}

func fastParseInstant(s string) (Instant, bool) {
	year, mon, day, hour, min, sec, ns, offsetPart, truncated, ok := scanExtendedDateTime(s)
	if !ok || truncated || offsetPart == "" {
		return Instant{}, false
	}
	offsetSec, rangeOK, shapeOK := scanOffsetSeconds(offsetPart, false)
	if !shapeOK || !rangeOK {
		return Instant{}, false
	}
	if validateDateComponents(year, mon, day) != "" || validateTimeComponents(hour, min, sec, ns) != "" {
		return Instant{}, false
	}
	return buildOffsetInstant(year, mon, day, hour, min, sec, ns, offsetSec), true
}

func fastParseLocalDateTime(s string) (LocalDateTime, bool) {
	year, mon, day, hour, min, sec, ns, offsetPart, truncated, ok := scanExtendedDateTime(s)
	if !ok || truncated || offsetPart != "" {
		return LocalDateTime{}, false
	}
	if validateDateComponents(year, mon, day) != "" || validateTimeComponents(hour, min, sec, ns) != "" {
		return LocalDateTime{}, false
	}
	return NewLocalDateTime(
		dateFromComponents(year, time.Month(mon), day),
		timeFromComponents(hour, min, sec, ns),
	), true
}

// parseResultError maps a ParseResult to a typed (value, error) error half.
func parseResultError(r *ParseResult, want kindTag) error {
	switch r.status {
	case statusResolved:
		if r.kind == want {
			for _, warning := range r.warnings {
				if warning.Code == WarnTruncatedPrecision {
					return newTimeError(
						ErrInvalidFormat,
						"fractional seconds exceed nanosecond precision",
						r.input,
						"use at most nine fractional second digits, or call Parse to inspect the truncated value",
					)
				}
			}
			return nil
		}
		return newTimeError(
			ErrIncompatibleTypes,
			"parsed value has a different kind than the typed parser expected",
			r.input,
			"input parsed as "+string(r.kind.kind())+", call "+parserName(r.kind)+" instead",
		)
	case statusAmbiguous:
		hint, sentinel := ambiguityDetails(r)
		return newTimeError(
			sentinel,
			"input is ambiguous; inspect Parse(...).Candidates() to choose",
			r.input,
			hint,
		)
	case statusInvalid:
		if r.err != nil {
			return r.err
		}
		return newTimeError(
			ErrInvalidFormat,
			"parse failed",
			r.input,
			"check the input syntax and include the components required by the typed parser",
		)
	default:
		return newTimeError(
			ErrInvalidFormat,
			"parse returned unknown status",
			r.input,
			"call Parse to inspect Status before using a typed parser",
		)
	}
}

func ambiguityDetails(r *ParseResult) (string, error) {
	switch r.ambiguity {
	case ambiguityDuplicateTime:
		return "call Parse to inspect candidates and choose the intended offset", ErrDuplicateTime
	case ambiguityDateOrder:
		return "pass WithDateOrder or call Parse to inspect candidates", ErrAmbiguousDate
	default:
		return "call Parse to inspect candidates", ErrAmbiguousDate
	}
}

func parserName(k kindTag) string {
	switch k {
	case kindInstant:
		return "ParseInstant"
	case kindDateTime:
		return "ParseDateTime"
	case kindLocalDateTime:
		return "ParseLocalDateTime"
	case kindDate:
		return "ParseDate"
	case kindTime:
		return "ParseTime"
	case kindDuration:
		return "ParseDuration"
	case kindPeriod:
		return "ParsePeriod"
	case kindInterval:
		return "ParseInterval"
	default:
		return "the matching typed parser"
	}
}
