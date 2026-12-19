package gotime

import (
	"errors"
	"fmt"
	"time"
)

var errInvalidOffset = errors.New("invalid timezone offset")

func resolvedResult(input string, kind Kind, cfg *config) ParseResult {
	return ParseResult{
		status:    StatusResolved,
		kind:      kind,
		Input:     input,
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
	if len(offset) == 5 {
		return offset[:3] + ":" + offset[3:]
	}
	return offset
}

func parseOffsetSeconds(norm string) (int, error) {
	if len(norm) != 6 || norm[3] != ':' {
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
	h, okH := parseTwoDigits(norm[1], norm[2])
	m, okM := parseTwoDigits(norm[4], norm[5])
	if !okH || !okM || h > 23 || m > 59 {
		return 0, errInvalidOffset
	}
	return sign * (h*3600 + m*60), nil
}

func parseTwoDigits(a, b byte) (int, bool) {
	if a < '0' || a > '9' || b < '0' || b > '9' {
		return 0, false
	}
	return int(a-'0')*10 + int(b-'0'), true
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

func parseSecondFraction(frac string) (int, bool) {
	if frac == "" {
		return 0, false
	}
	truncated := len(frac) > 9
	if truncated {
		frac = frac[:9]
	}
	nanoseconds := 0
	for i := range len(frac) {
		nanoseconds = nanoseconds*10 + int(frac[i]-'0')
	}
	for range 9 - len(frac) {
		nanoseconds *= 10
	}
	return nanoseconds, truncated
}
