package gotime

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"encoding/json/v2"
)

// errInvalidISO8601Duration is returned when an ISO 8601 duration string cannot be parsed.
var errInvalidISO8601Duration = errors.New("invalid ISO 8601 duration")

// Duration represents an exact elapsed time with nanosecond precision.
// It is a defined type with time.Duration as its underlying type, so const arithmetic works:
// callers write 5 * gotime.Minute exactly like stdlib.
//
// Use Duration for exact-time math (timers, spans, sampling intervals).
// Use Period for calendar-aware math (months, years, "next Monday").
// They are deliberately distinct types — the type system prevents mixing.
//
// Day is intentionally NOT a Duration constant. A calendar day is a Period
// concept (Days(n)) and crosses DST boundaries safely; an exact 24-hour span
// is 24 * Hour. Conflating them is a frequent source of bugs.
type Duration time.Duration

// Duration unit constants mirror time.Duration's constants and support
// const arithmetic such as 5 * gotime.Minute.
const (
	Nanosecond  Duration = 1
	Microsecond          = 1000 * Nanosecond
	Millisecond          = 1000 * Microsecond
	Second               = 1000 * Millisecond
	Minute               = 60 * Second
	Hour                 = 60 * Minute
)

// Std returns d as a stdlib time.Duration.
func (d Duration) Std() time.Duration { return time.Duration(d) }

// Nanoseconds returns d in nanoseconds.
func (d Duration) Nanoseconds() int64 { return int64(d) }

// Microseconds returns d in whole microseconds.
func (d Duration) Microseconds() int64 { return d.Std().Microseconds() }

// Milliseconds returns d in whole milliseconds.
func (d Duration) Milliseconds() int64 { return d.Std().Milliseconds() }

// Seconds returns d in seconds as a float64.
func (d Duration) Seconds() float64 { return d.Std().Seconds() }

// Minutes returns d in minutes as a float64.
func (d Duration) Minutes() float64 { return d.Std().Minutes() }

// Hours returns d in hours as a float64.
func (d Duration) Hours() float64 { return d.Std().Hours() }

// IsZero reports whether d is zero.
func (d Duration) IsZero() bool { return d == 0 }

// IsNegative reports whether d is negative.
func (d Duration) IsNegative() bool { return d < 0 }

// Abs returns the absolute value of d.
// Like time.Duration.Abs, it saturates MinInt64 to MaxInt64, which is one
// nanosecond less than the mathematical absolute value.
func (d Duration) Abs() Duration {
	return Duration(time.Duration(d).Abs())
}

// String returns d in the same format as time.Duration.String() ("1h30m0s",
// "500ms"). Identical to stdlib so round-trip with time.Duration is exact and
// callers can rely on a single well-known Stringer contract.
func (d Duration) String() string { return time.Duration(d).String() }

// ISO8601 returns the ISO 8601 duration string, e.g. "PT1H30M", "-PT30M", "PT0S".
// Sub-second precision uses fractional seconds.
func (d Duration) ISO8601() string {
	if d == 0 {
		return "PT0S"
	}
	c := d.Decompose()
	h, m, s := c.Hours, c.Minutes, c.Seconds
	ns := c.Milliseconds*1_000_000 + c.Microseconds*1_000 + c.Nanoseconds
	neg := d < 0
	if neg {
		h, m, s, ns = -h, -m, -s, -ns
	}
	var b strings.Builder
	if neg {
		b.WriteByte('-')
	}
	b.WriteString("PT")
	if h > 0 {
		fmt.Fprintf(&b, "%dH", h)
	}
	if m > 0 {
		fmt.Fprintf(&b, "%dM", m)
	}
	if s > 0 || ns > 0 {
		if ns == 0 {
			fmt.Fprintf(&b, "%dS", s)
		} else {
			var fracBuf [9]byte
			fmt.Fprintf(&b, "%d.%sS", s, appendTrimmedNanos(fracBuf[:0], int(ns)))
		}
	}
	return b.String()
}

// scanWireDuration scans (-?)PT(\d+H)?(\d+M)?(\d+(\.\d+)?S)? without regexes.
func scanWireDuration(s string) (neg bool, h, m, sec string, ok bool) {
	if rest, cut := strings.CutPrefix(s, "-"); cut {
		neg = true
		s = rest
	}
	s, ok = strings.CutPrefix(s, "PT")
	if !ok || s == "" {
		return false, "", "", "", false
	}
	i := 0
	// Optional H
	if dStart := i; i < len(s) && isASCIIDigit(s[i]) {
		for i < len(s) && isASCIIDigit(s[i]) {
			i++
		}
		if i < len(s) && s[i] == 'H' {
			h = s[dStart:i]
			i++
		} else {
			i = dStart
		}
	}
	// Optional M
	if dStart := i; i < len(s) && isASCIIDigit(s[i]) {
		for i < len(s) && isASCIIDigit(s[i]) {
			i++
		}
		if i < len(s) && s[i] == 'M' {
			m = s[dStart:i]
			i++
		} else {
			i = dStart
		}
	}
	// Optional S (with optional decimal point)
	if i < len(s) {
		sStart := i
		if !isASCIIDigit(s[i]) {
			return false, "", "", "", false
		}
		for i < len(s) && isASCIIDigit(s[i]) {
			i++
		}
		if i < len(s) && s[i] == '.' {
			i++
			fracStart := i
			for i < len(s) && isASCIIDigit(s[i]) {
				i++
			}
			if i == fracStart {
				return false, "", "", "", false
			}
		}
		if i != len(s)-1 || s[i] != 'S' {
			return false, "", "", "", false
		}
		sec = s[sStart:i]
		i++
	}
	if i != len(s) || (h == "" && m == "" && sec == "") {
		return false, "", "", "", false
	}
	return neg, h, m, sec, true
}

// parseISO8601Duration parses the subset of ISO 8601 duration strings produced by ISO8601().
func parseISO8601Duration(s string) (Duration, error) {
	neg, h, m, sec, ok := scanWireDuration(s)
	if !ok {
		return 0, fmt.Errorf("duration %q: %w", s, errInvalidISO8601Duration)
	}
	d, name, err := accumulateClockDuration(neg, h, m, sec)
	if err != nil {
		if name != "" {
			return 0, fmt.Errorf("duration %s component: %w: %w", name, errInvalidISO8601Duration, err)
		}
		return 0, fmt.Errorf("duration %q overflows nanoseconds: %w: %w", s, errInvalidISO8601Duration, err)
	}
	return d, nil
}

// Decompose breaks d into renderable slots: Hours, Minutes, Seconds,
// Milliseconds, Microseconds, and Nanoseconds. Days/Months/Years are not
// extracted — Duration is exact wall-clock-free time, and elevating 24h to
// "1 day" presumes a calendar relationship the type does not carry. Callers
// can roll Hours into Days themselves if desired.
//
// The sign of d is preserved across every non-zero slot; for example
// (-2*Hour - 30*Minute).Decompose() yields Hours=-2, Minutes=-30.
func (d Duration) Decompose() DurationComponents {
	// Go's integer / and % truncate toward zero, so each slot inherits the
	// sign of d without an explicit negation pass.
	ns := int64(d)
	h := ns / int64(time.Hour)
	ns %= int64(time.Hour)
	m := ns / int64(time.Minute)
	ns %= int64(time.Minute)
	s := ns / int64(time.Second)
	ns %= int64(time.Second)
	ms := ns / 1_000_000
	ns %= 1_000_000
	us := ns / 1_000
	ns %= 1_000
	return DurationComponents{
		Hours:        h,
		Minutes:      m,
		Seconds:      s,
		Milliseconds: ms,
		Microseconds: us,
		Nanoseconds:  ns,
	}
}

// MarshalJSON encodes the duration as a JSON string.
// The ISO 8601 string is the single source of truth; callers that need
// structured slots can run d.Decompose() at the call site.
func (d Duration) MarshalJSON() ([]byte, error) {
	return json.Marshal(d.ISO8601())
}

// UnmarshalJSON decodes the duration from a JSON string
// and replaces d. Callers must not read or write the same receiver concurrently.
func (d *Duration) UnmarshalJSON(b []byte) error {
	value, err := unmarshalJSONString(b, "duration")
	if err != nil {
		return err
	}
	parsed, err := parseISO8601Duration(value)
	if err != nil {
		return newTimeErrorWithCause(
			ErrInvalidDuration,
			err,
			"duration iso is not a valid exact duration",
			value,
			"use an ISO 8601 clock duration such as PT1H30M",
		)
	}
	*d = parsed
	return nil
}
