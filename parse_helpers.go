package gotime

import (
	"fmt"
	"time"

	"github.com/agentable/go-time/internal/zone"
)

func invalidResult(input string, sentinel error, message, hint string) ParseResult {
	return ParseResult{
		input:  input,
		err:    newTimeError(sentinel, message, input, hint),
		status: statusInvalid,
	}
}

func resolvedInstant(input string, inst Instant) ParseResult {
	return ParseResult{
		input:   input,
		payload: parsedPayload{a: inst},
		status:  statusResolved,
		kind:    kindInstant,
	}
}

func resolvedDateTime(input string, dt DateTime, warnings []Warning) ParseResult {
	return ParseResult{
		input:    input,
		warnings: warnings,
		zone:     dt.zone,
		payload:  parsedPayload{a: dt.instant},
		status:   statusResolved,
		kind:     kindDateTime,
	}
}

func resolvedLocalDateTime(input string, ldt LocalDateTime, warnings []Warning) ParseResult {
	return ParseResult{
		input:    input,
		warnings: warnings,
		payload:  parsedPayload{local: ldt},
		status:   statusResolved,
		kind:     kindLocalDateTime,
	}
}

func resolvedDate(input string, d Date) ParseResult {
	return ParseResult{
		input:   input,
		payload: parsedPayload{local: LocalDateTime{date: d}},
		status:  statusResolved,
		kind:    kindDate,
	}
}

func resolvedTime(input string, tm Time, warnings []Warning) ParseResult {
	return ParseResult{
		input:    input,
		warnings: warnings,
		payload:  parsedPayload{local: LocalDateTime{time: tm}},
		status:   statusResolved,
		kind:     kindTime,
	}
}

func resolvedDuration(input string, d Duration) ParseResult {
	return ParseResult{
		input:   input,
		payload: parsedPayload{a: Instant{sec: int64(d)}},
		status:  statusResolved,
		kind:    kindDuration,
	}
}

func resolvedPeriod(input string, p Period) ParseResult {
	return ParseResult{
		input:   input,
		payload: parsedPayload{period: p},
		status:  statusResolved,
		kind:    kindPeriod,
	}
}

func resolvedInterval(input string, iv Interval, zone Zone, warnings []Warning) ParseResult {
	return ParseResult{
		input:    input,
		warnings: warnings,
		zone:     zone,
		payload:  parsedPayload{a: iv.start, b: iv.end},
		status:   statusResolved,
		kind:     kindInterval,
	}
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
		Message: zone.OccurrenceLabel(t),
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
