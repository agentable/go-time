package gotime

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

// parseDuration dispatches a P-prefixed duration or period string to either Duration
// (time-only, e.g. PT1H30M) or Period (date-only, e.g. P1Y, P1M, P2W, P5D).
//
// Mixed inputs (date AND time components - e.g. P1Y2DT3H) are rejected with
// CodeInvalidFormat: the gotime type system splits exact-elapsed time
// (Duration) from calendar offsets (Period), and there is no single type
// that can carry both halves correctly. Callers should parse each half
// separately.
func parseDuration(input string) ParseResult {
	p, ok := scanISO8601Span(input, isoSpanAny)
	if !ok {
		return invalidResult(input, ErrInvalidFormat,
			"invalid duration or period format",
			"Use duration or period text, e.g. PT1H30M (Duration) or P1Y3M (Period)")
	}

	hasDateComp := p.y != "" || p.mo != "" || p.w != "" || p.d != ""
	hasTimeComp := p.h != "" || p.min != "" || p.s != ""

	if !hasDateComp && !hasTimeComp {
		return invalidResult(input, ErrInvalidFormat,
			"duration or period has no components",
			"Specify at least one component, e.g. PT0S (Duration) or P0D (Period)")
	}

	if p.hasT && !hasTimeComp {
		return invalidResult(input, ErrInvalidFormat,
			"time separator has no clock components",
			"Remove the empty T from the calendar period, or use a clock duration such as PT0S")
	}

	if hasDateComp && hasTimeComp {
		return invalidResult(input, ErrInvalidFormat,
			"input mixes calendar period and clock duration components",
			"Calendar offsets (Y/M/W/D) belong to Period; clock spans (H/M/S) belong to Duration. Parse each half separately.")
	}

	if hasDateComp {
		return parsePeriodParts(input, p)
	}
	return parseClockDurationParts(input, p)
}

func parsePeriodParts(input string, parts isoSpan) ParseResult {
	p, compName, err := accumulatePeriodComponents(parts.neg, parts.y, parts.mo, parts.w, parts.d)
	if err != nil {
		if errors.Is(err, ErrOverflow) {
			return invalidResult(input, ErrOverflow,
				"period "+compName+" component overflows int32",
				"Use smaller year, month, week, or day components")
		}
		if compName == "" {
			return invalidResult(input, ErrInvalidPeriod,
				"period combines a leading sign with component signs",
				"Use one leading sign for all components, or omit it and sign components individually")
		}
		return invalidResult(input, ErrInvalidPeriod,
			"period "+compName+" component must be a whole number",
			"Use whole-number calendar period components such as P1Y, P2M, P3W, or P4D")
	}
	return resolvedPeriod(input, p)
}

func parseClockDurationParts(input string, parts isoSpan) ParseResult {
	d, compName, err := accumulateClockDuration(parts.neg, parts.h, parts.min, parts.s)
	if err != nil {
		if errors.Is(err, ErrInvalidDuration) {
			if compName == "fraction-order" {
				return invalidResult(input, ErrInvalidDuration,
					"only the smallest present duration unit may have a decimal fraction",
					"place a decimal fraction only on the last unit, e.g. PT1H30M or PT1.5H")
			}
			return invalidResult(input, ErrInvalidDuration, "duration component exceeds supported decimal precision", "use at most nine fractional digits in each duration component")
		}
		if compName != "" {
			return ParseResult{
				input:  input,
				err:    newTimeErrorWithCause(ErrOverflow, err, "duration "+compName+" component overflows nanoseconds", input, "Use a smaller duration component"),
				status: statusInvalid,
			}
		}
		return durationOverflow(input)
	}
	return resolvedDuration(input, d)
}

// accumulateClockDuration is the single owner for exact clock-duration H/M/S
// parsing, ISO 8601 single-trailing-fraction enforcement, and uint64 overflow
// checks across ParseDuration and Duration.UnmarshalText.
func accumulateClockDuration(neg bool, hRaw, mRaw, sRaw string) (Duration, string, error) {
	limit := durationMagnitudeLimit(neg)
	var totalNs uint64
	seenFraction := false
	for _, component := range [...]struct {
		raw  string
		name string
		unit time.Duration
	}{
		{hRaw, "hour", time.Hour},
		{mRaw, "minute", time.Minute},
		{sRaw, "second", time.Second},
	} {
		if component.raw == "" {
			continue
		}
		if seenFraction {
			return 0, "fraction-order", ErrInvalidDuration
		}
		if strings.ContainsAny(component.raw, ".,") {
			seenFraction = true
		}
		ns, err := parseDurationComponent(component.raw, component.unit, limit)
		if err != nil {
			return 0, component.name, err
		}
		if ns > limit-totalNs {
			return 0, "", ErrOverflow
		}
		totalNs += ns
	}
	return durationFromMagnitude(totalNs, neg), "", nil
}

func parseDurationComponent(raw string, unit time.Duration, limit uint64) (uint64, error) {
	wholeText, fracText, hasFrac := cutDecimal(raw)
	if hasFrac && (fracText == "" || len(fracText) > 9) {
		return 0, ErrInvalidDuration
	}
	whole, err := strconv.ParseUint(wholeText, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%w: %w", ErrOverflow, err)
	}
	unitNs := uint64(unit) //nolint:gosec // Both callers pass only positive time.Hour, time.Minute, or time.Second constants.
	if whole > limit/unitNs {
		return 0, ErrOverflow
	}
	total := whole * unitNs
	if !hasFrac {
		return total, nil
	}
	frac, err := strconv.ParseUint(fracText, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%w: %w", ErrInvalidDuration, err)
	}
	scale := pow10(len(fracText))
	fractionNs := frac * (unitNs / scale)
	if fractionNs > limit-total {
		return 0, ErrOverflow
	}
	return total + fractionNs, nil
}

func cutDecimal(raw string) (whole, frac string, ok bool) {
	if whole, frac, ok = strings.Cut(raw, "."); ok {
		return whole, frac, true
	}
	whole, frac, ok = strings.Cut(raw, ",")
	return whole, frac, ok
}

func pow10(n int) uint64 {
	p := uint64(1)
	for range n {
		p *= 10
	}
	return p
}

func durationOverflow(input string) ParseResult {
	return invalidResult(input, ErrOverflow,
		"duration overflows nanoseconds",
		"Use a smaller duration")
}

func durationMagnitudeLimit(negative bool) uint64 {
	if negative {
		return 1 << 63
	}
	return 1<<63 - 1
}

func durationFromMagnitude(ns uint64, negative bool) Duration {
	if negative && ns == 1<<63 {
		return Duration(math.MinInt64)
	}
	d := Duration(ns) //nolint:gosec // Callers enforce the sign-specific limit; the sole value above MaxInt64 is handled above.
	if negative {
		return -d
	}
	return d
}
