package gotime

import (
	"cmp"
	"fmt"
	"time"
)

// Time represents a valid clock time without a date or timezone.
// The zero value represents midnight (00:00:00).
type Time struct {
	nanosecond uint32 // 0..999_999_999
	hour       uint8  // 0..23
	minute     uint8  // 0..59
	second     uint8  // 0..59
}

// NewTime creates a Time from hour, minute, and second.
func NewTime(hour, minute, second int) (Time, error) {
	return NewTimeNanos(hour, minute, second, 0)
}

// NewTimeNanos creates a Time with sub-second precision.
func NewTimeNanos(hour, minute, second, nanosecond int) (Time, error) {
	if msg := validateTimeComponents(hour, minute, second, nanosecond); msg != "" {
		return Time{}, newTimeError(
			ErrInvalidTime,
			msg,
			fmt.Sprintf("hour=%d minute=%d second=%d nanosecond=%d", hour, minute, second, nanosecond),
			"provide a clock time with hour 0-23, minute/second 0-59, and nanosecond 0-999999999",
		)
	}
	return timeFromComponents(hour, minute, second, nanosecond), nil
}

func timeFromComponents(hour, minute, second, nanosecond int) Time {
	return Time{
		nanosecond: uint32(nanosecond), //nolint:gosec // Callers validate nanosecond in 0..999_999_999.
		hour:       uint8(hour),        //nolint:gosec // Callers validate hour in 0..23.
		minute:     uint8(minute),      //nolint:gosec // Callers validate minute in 0..59.
		second:     uint8(second),      //nolint:gosec // Callers validate second in 0..59.
	}
}

// TimeFromStd extracts the clock time from a time.Time.
func TimeFromStd(t time.Time) Time {
	h, m, s := t.Clock()
	return timeFromComponents(h, m, s, t.Nanosecond())
}

// Hour returns the hour component (0-23).
func (t Time) Hour() int { return int(t.hour) }

// Minute returns the minute component (0-59).
func (t Time) Minute() int { return int(t.minute) }

// Second returns the second component (0-59).
func (t Time) Second() int { return int(t.second) }

// Nanosecond returns the nanosecond component (0-999999999).
func (t Time) Nanosecond() int { return int(t.nanosecond) }

// IsZero reports whether t is the zero value (midnight, 00:00:00.000000000).
func (t Time) IsZero() bool {
	return t == (Time{})
}

func (t Time) nanosSinceMidnight() int64 {
	return int64(t.hour)*int64(time.Hour) +
		int64(t.minute)*int64(time.Minute) +
		int64(t.second)*int64(time.Second) +
		int64(t.nanosecond)
}

// Equal reports whether t and other represent the same clock time.
func (t Time) Equal(other Time) bool {
	return t == other
}

// Before reports whether t is before other.
func (t Time) Before(other Time) bool {
	return t.nanosSinceMidnight() < other.nanosSinceMidnight()
}

// After reports whether t is after other.
func (t Time) After(other Time) bool {
	return t.nanosSinceMidnight() > other.nanosSinceMidnight()
}

// String returns the canonical clock time as "HH:MM:SS[.fraction]".
func (t Time) String() string {
	var buf [18]byte
	return string(appendTime(buf[:0], t))
}

func appendTime(dst []byte, t Time) []byte {
	dst = append(dst,
		asciiDigits[t.hour/10],
		asciiDigits[t.hour%10],
		':',
		asciiDigits[t.minute/10],
		asciiDigits[t.minute%10],
		':',
		asciiDigits[t.second/10],
		asciiDigits[t.second%10],
	)
	if t.nanosecond == 0 {
		return dst
	}
	dst = append(dst, '.')
	return appendTrimmedNanos(dst, int(t.nanosecond))
}

func appendTrimmedNanos(dst []byte, ns int) []byte {
	var frac [9]byte
	for i := 8; i >= 0; i-- {
		frac[i] = asciiDigits[ns%10]
		ns /= 10
	}
	end := 9
	for end > 0 && frac[end-1] == '0' {
		end--
	}
	return append(dst, frac[:end]...)
}

// AppendText appends the canonical clock time "HH:MM:SS[.fraction]" to b.
func (t Time) AppendText(b []byte) ([]byte, error) {
	return appendTime(b, t), nil
}

// MarshalText encodes t as "HH:MM:SS[.fraction]".
func (t Time) MarshalText() ([]byte, error) {
	return t.AppendText(make([]byte, 0, 18))
}

// UnmarshalText decodes t from "HH:MM:SS[.fraction]" and replaces t only after
// validation succeeds. Callers must not read or write the same receiver concurrently.
func (t *Time) UnmarshalText(text []byte) error {
	parsed, err := parseWireTime(string(text))
	if err != nil {
		return attachTextInput(err, text)
	}
	*t = parsed
	return nil
}

func validateTimeComponents(hour, minute, second, nanosecond int) string {
	switch {
	case hour < 0 || hour > 23:
		return fmt.Sprintf("invalid hour %d: must be 0-23", hour)
	case minute < 0 || minute > 59:
		return fmt.Sprintf("invalid minute %d: must be 0-59", minute)
	case second < 0 || second > 59:
		return fmt.Sprintf("invalid second %d: must be 0-59", second)
	case nanosecond < 0 || nanosecond > 999_999_999:
		return fmt.Sprintf("invalid nanosecond %d: must be 0-999999999", nanosecond)
	default:
		return ""
	}
}

// Compare returns -1 if t is before other, 0 if equal, and 1 if after.
func (t Time) Compare(other Time) int {
	return cmp.Compare(t.nanosSinceMidnight(), other.nanosSinceMidnight())
}
