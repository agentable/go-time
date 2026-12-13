package gotime

import (
	"fmt"
	"math"
	"time"

	"encoding/json/v2"
)

// Instant is an absolute UTC moment with nanosecond precision.
// It is the preferred type for storage, logging, and cross-system transfer.
type Instant struct {
	t time.Time // always UTC
}

var (
	unixNanoMinTime    = time.Unix(0, math.MinInt64).UTC()
	unixNanoMaxTime    = time.Unix(0, math.MaxInt64).UTC()
	unixMilliMinTime   = time.UnixMilli(math.MinInt64).UTC()
	unixMilliLimitTime = time.UnixMilli(math.MaxInt64).Add(time.Millisecond).UTC()
)

// InstantFromTime creates an Instant from a time.Time, forcing UTC.
func InstantFromTime(t time.Time) Instant {
	return Instant{t: t.UTC()}
}

// UnixSeconds creates an Instant from a Unix timestamp in seconds.
// It returns ErrOverflow when s is outside time.Time's runtime range.
func UnixSeconds(s int64) (Instant, error) {
	value := time.Unix(s, 0).UTC()
	epoch := time.Unix(0, 0).UTC()
	// time.Unix can wrap its internal seconds while Unix still round-trips s.
	// Check timeline ordering instead of imposing the narrower JSON year domain.
	if (s > 0 && !value.After(epoch)) || (s < 0 && !value.Before(epoch)) {
		return Instant{}, newTimeError(ErrOverflow,
			"Unix seconds exceed the time.Time range", fmt.Sprint(s),
			"use a Unix timestamp within the time.Time runtime range")
	}
	return Instant{t: value}, nil
}

// UnixMillis creates an Instant from a Unix timestamp in milliseconds.
func UnixMillis(ms int64) Instant { return Instant{t: time.UnixMilli(ms).UTC()} }

// UnixNanos creates an Instant from a Unix timestamp in nanoseconds.
func UnixNanos(ns int64) Instant { return Instant{t: time.Unix(0, ns).UTC()} }

// Std returns the underlying time.Time in UTC.
func (i Instant) Std() time.Time { return i.t }

// UnixNano returns the instant as Unix time in nanoseconds.
// It returns ErrOverflow when the value cannot be represented by int64.
func (i Instant) UnixNano() (int64, error) {
	if !i.t.Before(unixNanoMinTime) && !i.t.After(unixNanoMaxTime) {
		return i.t.UnixNano(), nil
	}
	return 0, newTimeError(
		ErrOverflow,
		"instant is outside the Unix nanosecond range",
		i.String(),
		"use UnixMilli when millisecond precision is sufficient or keep the Instant value",
	)
}

// UnixMilli returns the instant as Unix time in milliseconds.
// It returns ErrOverflow when the value cannot be represented by int64.
func (i Instant) UnixMilli() (int64, error) {
	if !i.t.Before(unixMilliMinTime) && i.t.Before(unixMilliLimitTime) {
		return i.t.UnixMilli(), nil
	}
	return 0, newTimeError(
		ErrOverflow,
		"instant is outside the Unix millisecond range",
		i.String(),
		"keep the Instant value or use a wider scalar representation in the caller's domain",
	)
}

// IsZero reports whether i is the zero value.
func (i Instant) IsZero() bool { return i.t.IsZero() }

// In projects the Instant into a timezone, returning a DateTime.
// It returns ErrOverflow when the projected year is outside 0000..9999.
func (i Instant) In(z Zone) (DateTime, error) {
	return DateTimeFromTime(i.t, z)
}

// Add returns a new Instant advanced by d, or ErrOverflow if the exact
// result cannot be represented by time.Time.
func (i Instant) Add(d Duration) (Instant, error) {
	seconds := int64(d / Second)
	nanos := int64(i.t.Nanosecond()) + int64(d%Second)
	if nanos < 0 {
		seconds--
		nanos += int64(Second)
	} else if nanos >= int64(Second) {
		seconds++
		nanos -= int64(Second)
	}
	result := i.t.Add(d.Std())
	// Unsigned subtraction cancels Unix's epoch offset even at scalar wraparound.
	// The ordering check also rejects a jump across the underlying timeline edge.
	delta := uint64(result.Unix()) - uint64(i.t.Unix())                   //nolint:gosec // Modular subtraction intentionally preserves all int64 bit patterns.
	if delta == uint64(seconds) && int64(result.Nanosecond()) == nanos && //nolint:gosec // Negative second deltas are compared modulo 2^64.
		((d == 0 && result.Equal(i.t)) || (d > 0 && result.After(i.t)) || (d < 0 && result.Before(i.t))) {
		return Instant{t: result}, nil
	}
	return Instant{}, newTimeError(ErrOverflow, "instant addition exceeds the time.Time range", i.String(), "use a smaller duration or an instant farther from the time.Time boundary")
}

// Sub returns the Duration from other to i.
// It returns ErrOverflow when the exact difference does not fit Duration.
func (i Instant) Sub(other Instant) (Duration, error) {
	d := i.t.Sub(other.t)
	if other.t.Add(d).Equal(i.t) {
		return Duration(d), nil
	}
	return 0, newTimeError(
		ErrOverflow,
		"instant difference exceeds the Duration range",
		fmt.Sprintf("start=%s end=%s", other, i),
		"use closer instants or keep the wider difference in the caller's domain",
	)
}

// Before reports whether i is before other.
func (i Instant) Before(other Instant) bool { return i.t.Before(other.t) }

// After reports whether i is after other.
func (i Instant) After(other Instant) bool { return i.t.After(other.t) }

// Equal reports whether i and other represent the same moment.
func (i Instant) Equal(other Instant) bool { return i.t.Equal(other.t) }

// Compare returns -1 if i < other, 0 if i == other, 1 if i > other.
// Use with slices.MinFunc / slices.MaxFunc / cmp.Or for selection and clamping:
//
//	earliest := slices.MinFunc(times, gotime.Instant.Compare)
func (i Instant) Compare(other Instant) int {
	return i.t.Compare(other.t)
}

// String returns the RFC3339Nano representation in UTC.
func (i Instant) String() string {
	return i.t.Format(time.RFC3339Nano)
}

// MarshalJSON encodes the instant as a JSON string.
func (i Instant) MarshalJSON() ([]byte, error) {
	iso, err := i.wireISO()
	if err != nil {
		return nil, err
	}
	return json.Marshal(iso)
}

// ValidateWire checks whether i can be encoded by [Instant.MarshalJSON] without
// formatting it. It returns [ErrOverflow] for a UTC year outside 0000..9999
// or [ErrInvalidFormat] for a nanosecond field outside 0..999999999.
func (i Instant) ValidateWire() error {
	t := i.t.UTC()
	if year := t.Year(); year < 0 || year > 9999 {
		return newTimeError(
			ErrOverflow,
			"instant year is outside the supported wire domain",
			fmt.Sprintf("year=%d", year),
			"marshal an instant whose UTC year is between 0000 and 9999",
		)
	}
	if nanos := t.Nanosecond(); nanos < 0 || nanos >= int(time.Second) {
		return newTimeError(
			ErrInvalidFormat,
			"instant nanosecond is outside the supported wire domain",
			fmt.Sprintf("nanosecond=%d", nanos),
			"marshal an instant whose nanosecond field is between 0 and 999999999",
		)
	}
	return nil
}

func (i Instant) wireISO() (string, error) {
	if err := i.ValidateWire(); err != nil {
		return "", err
	}
	return i.t.UTC().Format(time.RFC3339Nano), nil
}

// UnmarshalJSON decodes the instant from a JSON string
// and replaces i. Callers must not read or write the same receiver concurrently.
func (i *Instant) UnmarshalJSON(b []byte) error {
	var value string
	if err := unmarshalJSONWire(b, &value); err != nil {
		return err
	}
	if err := requireJSONString("instant", "", value); err != nil {
		return err
	}
	parsed, err := parseJSONInstant(value)
	if err != nil {
		return err
	}
	if err := parsed.ValidateWire(); err != nil {
		return err
	}
	*i = parsed
	return nil
}
