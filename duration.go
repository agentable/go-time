package gotime

import (
	"math"
	"strconv"
	"time"
)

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

// Abs returns the exact magnitude of d. It returns zero and [ErrOverflow]
// for math.MinInt64 nanoseconds, whose magnitude cannot fit in a Duration.
// Use d.Std().Abs() when saturation to math.MaxInt64 is acceptable.
func (d Duration) Abs() (Duration, error) {
	if d == math.MinInt64 {
		return 0, newTimeError(
			ErrOverflow,
			"duration magnitude exceeds the signed nanosecond range",
			d.String(),
			"keep the signed duration or use a wider representation for its magnitude",
		)
	}
	if d < 0 {
		return -d, nil
	}
	return d, nil
}

// String returns the canonical ISO 8601 duration string, e.g. "PT1H30M",
// "-PT30M", "PT0S". Sub-second precision uses fractional seconds.
// For Go's stdlib formatting ("1h30m0s"), call d.Std().String().
func (d Duration) String() string {
	if d == 0 {
		return "PT0S"
	}
	var buf [32]byte
	return string(appendDuration(buf[:0], d))
}

func appendDuration(dst []byte, d Duration) []byte {
	if d == 0 {
		return append(dst, "PT0S"...)
	}
	var u uint64
	if d < 0 {
		dst = append(dst, '-', 'P', 'T')
		u = uint64(-d)
	} else {
		dst = append(dst, 'P', 'T')
		u = uint64(d)
	}
	h := u / uint64(Hour)
	u %= uint64(Hour)
	m := u / uint64(Minute)
	u %= uint64(Minute)
	s := u / uint64(Second)
	ns := int(u % uint64(Second))
	if h > 0 {
		dst = strconv.AppendUint(dst, h, 10)
		dst = append(dst, 'H')
	}
	if m > 0 {
		dst = strconv.AppendUint(dst, m, 10)
		dst = append(dst, 'M')
	}
	if s > 0 || ns > 0 {
		dst = strconv.AppendUint(dst, s, 10)
		if ns > 0 {
			dst = append(dst, '.')
			dst = appendTrimmedNanos(dst, ns)
		}
		dst = append(dst, 'S')
	}
	return dst
}

// AppendText appends the canonical ISO 8601 duration encoding of d to b.
func (d Duration) AppendText(b []byte) ([]byte, error) {
	return appendDuration(b, d), nil
}

// MarshalText encodes d as canonical ISO 8601 duration text.
func (d Duration) MarshalText() ([]byte, error) {
	return d.AppendText(make([]byte, 0, 32))
}

// UnmarshalText decodes d from ISO 8601 clock duration text and replaces d only
// after validation succeeds. Callers must not read or write the same receiver concurrently.
func (d *Duration) UnmarshalText(text []byte) error {
	if len(text) == 0 {
		return emptyTextError("duration")
	}
	s := string(text)
	span, ok := scanISO8601Span(s, isoSpanWireDuration)
	if !ok {
		return newTimeError(
			ErrInvalidDuration,
			"duration value is not a valid ISO 8601 clock duration",
			s,
			"use an ISO 8601 clock duration such as PT1H30M",
		)
	}
	parsed, _, err := accumulateClockDuration(span.neg, span.h, span.min, span.s)
	if err != nil {
		return newTimeErrorWithCause(
			ErrInvalidDuration,
			err,
			"duration value is not a valid exact duration",
			s,
			"use an ISO 8601 clock duration such as PT1H30M",
		)
	}
	*d = parsed
	return nil
}
