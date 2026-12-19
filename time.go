package gotime

import (
	"cmp"
	"fmt"
	"time"

	"encoding/json/v2"
)

// Time represents a clock time without a date or timezone.
type Time struct {
	hour       int
	minute     int
	second     int
	nanosecond int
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
	return Time{hour: hour, minute: minute, second: second, nanosecond: nanosecond}
}

// TimeFromTime extracts the clock time from a time.Time.
func TimeFromTime(t time.Time) Time {
	h, m, s := t.Clock()
	return timeFromComponents(h, m, s, t.Nanosecond())
}

// Hour returns the hour component (0-23).
func (t Time) Hour() int { return t.hour }

// Minute returns the minute component (0-59).
func (t Time) Minute() int { return t.minute }

// Second returns the second component (0-59).
func (t Time) Second() int { return t.second }

// Nanosecond returns the nanosecond component (0-999999999).
func (t Time) Nanosecond() int { return t.nanosecond }

// IsZero reports whether t is the zero value (midnight, 00:00:00.000000000).
func (t Time) IsZero() bool {
	return t.hour == 0 && t.minute == 0 && t.second == 0 && t.nanosecond == 0
}

func (t Time) nanosSinceMidnight() int64 {
	return int64(t.hour)*int64(time.Hour) +
		int64(t.minute)*int64(time.Minute) +
		int64(t.second)*int64(time.Second) +
		int64(t.nanosecond)
}

// Equal reports whether t and other represent the same clock time.
func (t Time) Equal(other Time) bool {
	return t.hour == other.hour && t.minute == other.minute &&
		t.second == other.second && t.nanosecond == other.nanosecond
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
	if t.hour < 0 || t.hour > 99 || t.minute < 0 || t.minute > 99 || t.second < 0 || t.second > 99 || t.nanosecond < 0 || t.nanosecond > 999_999_999 {
		if t.nanosecond == 0 {
			return fmt.Sprintf("%02d:%02d:%02d", t.hour, t.minute, t.second)
		}
		return fmt.Sprintf("%02d:%02d:%02d.%09d", t.hour, t.minute, t.second, t.nanosecond)
	}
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
	return appendTrimmedNanos(dst, t.nanosecond)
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

// MarshalJSON encodes the time as a JSON string.
func (t Time) MarshalJSON() ([]byte, error) {
	if msg := validateTimeComponents(t.hour, t.minute, t.second, t.nanosecond); msg != "" {
		return nil, newTimeError(
			ErrInvalidTime,
			msg,
			t.String(),
			"marshal a Time constructed with NewTime or NewTimeNanos",
		)
	}
	return json.Marshal(t.String())
}

// UnmarshalJSON decodes the time from a JSON string
// and replaces t. Callers must not read or write the same receiver concurrently.
func (t *Time) UnmarshalJSON(b []byte) error {
	value, err := unmarshalJSONString(b, "time")
	if err != nil {
		return err
	}
	parsed, err := time.Parse("15:04:05", value)
	if err != nil {
		return newTimeErrorWithCause(
			ErrInvalidTime,
			err,
			"time value is not a valid clock time",
			value,
			"use a clock time such as 13:30:45 or 13:30:45.123",
		)
	}
	if err := requireJSONClock(value); err != nil {
		return err
	}
	parsedTime := TimeFromTime(parsed)
	*t = parsedTime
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
