package gotime

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

var errInvalidOffset = errors.New("invalid timezone offset")

const (
	maxInt32 = int64(1<<31 - 1)
	maxInt64 = int64(1<<63 - 1)
	minInt64 = -1 << 63
)

func resolvedResult(input string, kind Kind, cfg *config) ParseResult {
	return ParseResult{
		status:    StatusResolved,
		kind:      kind,
		Input:     input,
		Zone:      cfg.zone,
		Reference: cfg.relativeTo,
	}
}

func invalidResult(input string, sentinel error, message, hint string) ParseResult {
	return ParseResult{
		status: StatusInvalid,
		Input:  input,
		Error:  newTimeError(sentinel, message, input, hint),
	}
}

func normalizeOffset(offset string) string {
	if offset == "Z" || offset == "z" {
		return "Z"
	}
	// Remove colon if missing: +0900 -> +09:00
	if len(offset) == 5 {
		return offset[:3] + ":" + offset[3:]
	}
	return offset
}

func parseOffsetLocation(offset string) (*time.Location, error) {
	norm := normalizeOffset(offset)
	seconds, err := parseOffsetSeconds(norm)
	if err != nil {
		return nil, err
	}
	return time.FixedZone(norm, seconds), nil
}

func parseOffsetSeconds(norm string) (int, error) {
	// Parse +/-HH:MM
	if len(norm) < 6 {
		return 0, errInvalidOffset
	}
	sign := 1
	switch norm[0] {
	case '-':
		sign = -1
	case '+':
	default:
		return 0, errInvalidOffset
	}
	h, err1 := strconv.Atoi(norm[1:3])
	m, err2 := strconv.Atoi(norm[4:6])
	if err1 != nil || err2 != nil || h > 23 || m > 59 {
		return 0, errInvalidOffset
	}
	return sign * (h*3600 + m*60), nil
}

func parseDateComponents(dateStr string) (year, mon, day int) {
	yearPart, rest, ok := strings.Cut(dateStr, "-")
	if !ok {
		return 0, 0, 0
	}
	monPart, dayPart, ok := strings.Cut(rest, "-")
	if !ok || strings.Contains(dayPart, "-") {
		return 0, 0, 0
	}
	return atoi(yearPart), atoi(monPart), atoi(dayPart)
}

func atoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}

func localDateTimeWarnings(cfg *config, z Zone, truncated bool) []Warning {
	var warnings []Warning
	if cfg.zoneSet {
		warnings = append(warnings, assumedZoneWarning(z))
	}
	if truncated {
		warnings = append(warnings, truncatedPrecisionWarning())
	}
	return warnings
}

func assumedZoneWarning(z Zone) Warning {
	return Warning{
		Code:    WarnAssumedZone,
		Message: fmt.Sprintf("zone %s applied to floating input", z.ID()),
		Hint:    "include an explicit timezone or offset in the input to silence this warning",
	}
}

func truncatedPrecisionWarning() Warning {
	return Warning{
		Code:    WarnTruncatedPrecision,
		Message: "fractional seconds exceeded nanosecond precision and were truncated",
		Hint:    "use at most 9 fractional second digits",
	}
}

func duplicateTimeWarning(t time.Time) Warning {
	return Warning{
		Code:    WarnDuplicateTime,
		Message: t.Format("MST (-07:00)"),
		Hint:    "Choose this candidate when its offset matches the intended occurrence.",
	}
}

func hasTruncatedFraction(s string) bool {
	idx := strings.IndexAny(s, ".,")
	return idx >= 0 && len(s[idx+1:]) > 9
}

func parseSecondFraction(frac string) (int, bool) {
	if frac == "" {
		return 0, false
	}
	truncated := len(frac) > 9
	if truncated {
		frac = frac[:9]
	}
	nanoseconds := atoi(frac)
	for range 9 - len(frac) {
		nanoseconds *= 10
	}
	return nanoseconds, truncated
}
