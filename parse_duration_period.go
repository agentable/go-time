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
type durationParts struct {
	neg       bool
	hasT      bool
	y, mo     string
	w, d      string
	h, min, s string
}

// scanDurationOrPeriod scans (-?)P([+-]?\d+([.,]\d+)?[YMWD])*(T(\d+([.,]\d+)?[HMS])*)? without regexes.
func scanDurationOrPeriod(input string) (durationParts, bool) {
	var p durationParts
	s := input
	if rest, cut := strings.CutPrefix(s, "-"); cut {
		p.neg = true
		s = rest
	}
	s, ok := strings.CutPrefix(s, "P")
	if !ok {
		return durationParts{}, false
	}

	dateUnits := [4]byte{'Y', 'M', 'W', 'D'}
	dateDests := [4]*string{&p.y, &p.mo, &p.w, &p.d}
	dateIdx := 0
	i := 0
	for i < len(s) && s[i] != 'T' {
		start := i
		if s[i] == '+' || s[i] == '-' {
			i++
		}
		digStart := i
		for i < len(s) && isASCIIDigit(s[i]) {
			i++
		}
		if i == digStart {
			return durationParts{}, false
		}
		if i < len(s) && (s[i] == '.' || s[i] == ',') {
			i++
			fracStart := i
			for i < len(s) && isASCIIDigit(s[i]) {
				i++
			}
			if i == fracStart {
				return durationParts{}, false
			}
		}
		if i >= len(s) {
			return durationParts{}, false
		}
		tag := s[i]
		matched := false
		for dateIdx < len(dateUnits) {
			if dateUnits[dateIdx] == tag {
				*dateDests[dateIdx] = s[start:i]
				dateIdx++
				matched = true
				break
			}
			dateIdx++
		}
		if !matched {
			return durationParts{}, false
		}
		i++
	}

	if i < len(s) && s[i] == 'T' {
		p.hasT = true
		i++
		timeUnits := [3]byte{'H', 'M', 'S'}
		timeDests := [3]*string{&p.h, &p.min, &p.s}
		timeIdx := 0
		for i < len(s) {
			start := i
			for i < len(s) && isASCIIDigit(s[i]) {
				i++
			}
			if i == start {
				return durationParts{}, false
			}
			if i < len(s) && (s[i] == '.' || s[i] == ',') {
				i++
				fracStart := i
				for i < len(s) && isASCIIDigit(s[i]) {
					i++
				}
				if i == fracStart {
					return durationParts{}, false
				}
			}
			if i >= len(s) {
				return durationParts{}, false
			}
			tag := s[i]
			matched := false
			for timeIdx < len(timeUnits) {
				if timeUnits[timeIdx] == tag {
					*timeDests[timeIdx] = s[start:i]
					timeIdx++
					matched = true
					break
				}
				timeIdx++
			}
			if !matched {
				return durationParts{}, false
			}
			i++
		}
	}
	return p, i == len(s)
}

func parseDuration(input string, cfg *config) ParseResult {
	p, ok := scanDurationOrPeriod(input)
	if !ok {
		return invalidResult(input, ErrInvalidFormat,
			fmt.Sprintf("invalid duration/period text: %q", input),
			"Use duration or period text, e.g. PT1H30M (Duration) or P1Y3M (Period)")
	}

	hasDateComp := p.y != "" || p.mo != "" || p.w != "" || p.d != ""
	hasTimeComp := p.h != "" || p.min != "" || p.s != ""

	if !hasDateComp && !hasTimeComp {
		return invalidResult(input, ErrInvalidFormat,
			fmt.Sprintf("empty duration: %q", input),
			"Specify at least one component, e.g. PT0S (Duration) or P0D (Period)")
	}

	if p.hasT && !hasTimeComp {
		return invalidResult(input, ErrInvalidFormat,
			"time separator has no clock components",
			"Remove the empty T from the calendar period, or use a clock duration such as PT0S")
	}

	if hasDateComp && hasTimeComp {
		return invalidResult(input, ErrInvalidFormat,
			fmt.Sprintf("input mixes date and time components: %q", input),
			"Calendar offsets (Y/M/W/D) belong to Period; clock spans (H/M/S) belong to Duration. Parse each half separately.")
	}

	if hasDateComp {
		return parsePeriodParts(input, p, cfg)
	}
	return parseClockDurationParts(input, p, cfg)
}

func parsePeriodParts(input string, parts durationParts, cfg *config) ParseResult {
	p, compName, err := accumulatePeriodComponents(parts.neg, parts.y, parts.mo, parts.w, parts.d)
	if err != nil {
		if errors.Is(err, ErrOverflow) {
			return invalidResult(input, ErrOverflow,
				fmt.Sprintf("period %s component overflows int32: %q", compName, input),
				"Use smaller year, month, week, or day components")
		}
		if compName == "" {
			return invalidResult(input, ErrInvalidPeriod,
				fmt.Sprintf("period combines a leading sign with component signs: %q", input),
				"Use one leading sign for all components, or omit it and sign components individually")
		}
		return invalidResult(input, ErrInvalidPeriod,
			fmt.Sprintf("period %s component must be a whole number: %q", compName, input),
			"Use whole-number calendar period components such as P1Y, P2M, P3W, or P4D")
	}
	r := resolvedResult(input, KindPeriod, cfg)
	r.period = p
	return r
}

func parseClockDurationParts(input string, parts durationParts, cfg *config) ParseResult {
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
			return ParseResult{status: StatusInvalid, Input: input, Error: newTimeErrorWithCause(
				ErrOverflow, err, fmt.Sprintf("duration %s component overflows nanoseconds: %q", compName, input), input, "Use a smaller duration component")}
		}
		return durationOverflow(input)
	}
	r := resolvedResult(input, KindDuration, cfg)
	r.duration = d
	return r
}

// accumulateClockDuration is the single owner for exact clock-duration H/M/S
// parsing, ISO 8601 single-trailing-fraction enforcement, and uint64 overflow
// checks across ParseDuration and Duration.UnmarshalJSON.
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
		fmt.Sprintf("duration overflows nanoseconds: %q", input),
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
