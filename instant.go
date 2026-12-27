package gotime

import (
	"cmp"
	"fmt"
	"math"
	"time"
)

const (
	// unixToInternal is the number of seconds between 0001-01-01T00:00:00Z and
	// 1970-01-01T00:00:00Z, matching Go's time.Time internal epoch.
	unixToInternal int64 = (1969*365 + 1969/4 - 1969/100 + 1969/400) * 86400

	// Wire domain bounds in internal seconds (0001-01-01T00:00:00Z == 0):
	// 0000-01-01T00:00:00Z through 9999-12-31T23:59:59Z.
	minWireSec int64 = -366 * 86400
	maxWireSec int64 = 3_652_058*86400 + 86399

	// Unix millisecond int64 boundary points in Unix seconds + nanoseconds.
	minUnixMilliSec  int64 = -9_223_372_036_854_776
	minUnixMilliNsec int32 = 192_000_000
	maxUnixMilliSec  int64 = 9_223_372_036_854_775
	maxUnixMilliNsec int32 = 807_999_999

	maxUnixSeconds int64 = math.MaxInt64 - unixToInternal
	minUnixSecInt  int64 = math.MinInt64 + unixToInternal

	nsPerSec     int64 = 1_000_000_000
	maxDurSec    int64 = math.MaxInt64 / nsPerSec
	minDurSec    int64 = math.MinInt64 / nsPerSec
	maxDurRemNs  int64 = math.MaxInt64 % nsPerSec
	minDurRemNs  int64 = math.MinInt64 % nsPerSec
	civilEpoch01 int64 = 306 // daysFromCivil(1, time.January, 1)
)

var unixEpochInstant = Instant{sec: unixToInternal}

// Instant is an absolute UTC moment with nanosecond precision.
// It is the preferred type for storage, logging, and cross-system transfer.
// The zero value represents 0001-01-01T00:00:00Z.
type Instant struct {
	sec  int64 // seconds since 0001-01-01T00:00:00Z
	nsec int32 // nanoseconds in [0, 999_999_999]
}

// InstantFromStd creates an Instant from a time.Time, forcing UTC and
// stripping any monotonic clock reading.
func InstantFromStd(t time.Time) Instant {
	// Wrapping addition cancels Go's internalToUnix offset across the full int64
	// range of time.Time, including ext == math.MinInt64.
	sec := int64(uint64(t.Unix()) + uint64(unixToInternal)) //nolint:gosec // Exact two's-complement recovery of time.Time wall seconds.
	return Instant{sec: sec, nsec: int32(t.Nanosecond())}   //nolint:gosec // time.Time.Nanosecond fits in int32.
}

// Unix creates an Instant from a Unix timestamp in seconds.
// It returns ErrOverflow when s is outside time.Time's runtime range.
func Unix(s int64) (Instant, error) {
	if s > maxUnixSeconds {
		return Instant{}, newTimeError(ErrOverflow,
			"Unix seconds exceed the time.Time range", fmt.Sprint(s),
			"use a Unix timestamp within the time.Time runtime range")
	}
	return Instant{sec: s + unixToInternal}, nil
}

// UnixMilli creates an Instant from a Unix timestamp in milliseconds.
func UnixMilli(ms int64) Instant {
	s := ms / 1000
	rem := ms % 1000
	if rem < 0 {
		s--
		rem += 1000
	}
	return Instant{sec: s + unixToInternal, nsec: int32(rem * 1_000_000)}
}

// UnixNano creates an Instant from a Unix timestamp in nanoseconds.
func UnixNano(ns int64) Instant {
	s := ns / nsPerSec
	rem := ns % nsPerSec
	if rem < 0 {
		s--
		rem += nsPerSec
	}
	return Instant{sec: s + unixToInternal, nsec: int32(rem)}
}

// Std returns the underlying time.Time in UTC without a monotonic reading.
func (i Instant) Std() time.Time {
	unixSec := int64(uint64(i.sec) - uint64(unixToInternal)) //nolint:gosec // Exact inverse of InstantFromStd across full int64 range.
	return time.Unix(unixSec, int64(i.nsec)).UTC()
}

// Unix returns the instant as Unix time in seconds.
// It returns ErrOverflow when the value cannot be represented by int64.
func (i Instant) Unix() (int64, error) {
	if i.sec < minUnixSecInt {
		return 0, newTimeError(
			ErrOverflow,
			"instant is outside the Unix second range",
			i.String(),
			"keep the Instant value or use a wider scalar representation in the caller's domain",
		)
	}
	return i.sec - unixToInternal, nil
}

// UnixNano returns the instant as Unix time in nanoseconds.
// It returns ErrOverflow when the value cannot be represented by int64.
func (i Instant) UnixNano() (int64, error) {
	d, err := i.Sub(unixEpochInstant)
	if err != nil {
		return 0, newTimeError(
			ErrOverflow,
			"instant is outside the Unix nanosecond range",
			i.String(),
			"use UnixMilli when millisecond precision is sufficient or keep the Instant value",
		)
	}
	return int64(d), nil
}

// UnixMilli returns the instant as Unix time in milliseconds.
// It returns ErrOverflow when the value cannot be represented by int64.
func (i Instant) UnixMilli() (int64, error) {
	if i.sec >= minUnixSecInt {
		unixSec := i.sec - unixToInternal
		switch {
		case unixSec > minUnixMilliSec && unixSec < maxUnixMilliSec:
			return unixSec*1000 + int64(i.nsec/1_000_000), nil
		case unixSec == minUnixMilliSec && i.nsec >= minUnixMilliNsec:
			return math.MinInt64 + int64(i.nsec/1_000_000-192), nil
		case unixSec == maxUnixMilliSec && i.nsec <= maxUnixMilliNsec:
			return unixSec*1000 + int64(i.nsec/1_000_000), nil
		}
	}
	return 0, newTimeError(
		ErrOverflow,
		"instant is outside the Unix millisecond range",
		i.String(),
		"keep the Instant value or use a wider scalar representation in the caller's domain",
	)
}

// IsZero reports whether i is the zero value (0001-01-01T00:00:00Z).
func (i Instant) IsZero() bool { return i.sec == 0 && i.nsec == 0 }

// In projects the Instant into a timezone, returning a DateTime.
// It returns ErrOverflow when the projected year is outside 0000..9999.
func (i Instant) In(z Zone) (DateTime, error) {
	return DateTimeFromStd(i.Std(), z)
}

// Add returns a new Instant advanced by d, or ErrOverflow if the exact
// result cannot be represented by time.Time.
func (i Instant) Add(d Duration) (Instant, error) {
	secDelta := int64(d / Second)
	nsec := int64(i.nsec) + int64(d%Second)
	if nsec < 0 {
		secDelta--
		nsec += nsPerSec
	} else if nsec >= nsPerSec {
		secDelta++
		nsec -= nsPerSec
	}
	sec := i.sec + secDelta
	if (secDelta > 0 && sec < i.sec) || (secDelta < 0 && sec > i.sec) {
		return Instant{}, newTimeError(ErrOverflow, "instant addition exceeds the time.Time range", i.String(), "use a smaller duration or an instant farther from the time.Time boundary")
	}
	return Instant{sec: sec, nsec: int32(nsec)}, nil //nolint:gosec // nsec is normalized into [0, 999_999_999].
}

// Sub returns the Duration from other to i.
// It returns ErrOverflow when the exact difference does not fit Duration.
func (i Instant) Sub(other Instant) (Duration, error) {
	if (other.sec < 0 && i.sec > math.MaxInt64+other.sec) || (other.sec > 0 && i.sec < math.MinInt64+other.sec) {
		return 0, instantSubOverflow(other, i)
	}
	secDiff := i.sec - other.sec
	if secDiff > maxDurSec+1 || secDiff < minDurSec-1 {
		return 0, instantSubOverflow(other, i)
	}
	nsDiff := int64(i.nsec) - int64(other.nsec)
	if secDiff > 0 && nsDiff < 0 {
		secDiff--
		nsDiff += nsPerSec
	} else if secDiff < 0 && nsDiff > 0 {
		secDiff++
		nsDiff -= nsPerSec
	}
	if secDiff > maxDurSec || (secDiff == maxDurSec && nsDiff > maxDurRemNs) ||
		secDiff < minDurSec || (secDiff == minDurSec && nsDiff < minDurRemNs) {
		return 0, instantSubOverflow(other, i)
	}
	return Duration(secDiff*nsPerSec + nsDiff), nil
}

func instantSubOverflow(start, end Instant) error {
	return newTimeError(
		ErrOverflow,
		"instant difference exceeds the Duration range",
		fmt.Sprintf("start=%s end=%s", start, end),
		"use closer instants or keep the wider difference in the caller's domain",
	)
}

// Before reports whether i is before other.
func (i Instant) Before(other Instant) bool { return i.Compare(other) < 0 }

// After reports whether i is after other.
func (i Instant) After(other Instant) bool { return i.Compare(other) > 0 }

// Equal reports whether i and other represent the same moment.
func (i Instant) Equal(other Instant) bool { return i.sec == other.sec && i.nsec == other.nsec }

// Compare returns -1 if i < other, 0 if i == other, 1 if i > other.
// Use with slices.MinFunc / slices.MaxFunc / cmp.Or for selection and clamping:
//
//	earliest := slices.MinFunc(times, gotime.Instant.Compare)
func (i Instant) Compare(other Instant) int {
	return cmp.Or(cmp.Compare(i.sec, other.sec), cmp.Compare(i.nsec, other.nsec))
}

// String returns the RFC3339Nano representation in UTC.
func (i Instant) String() string {
	if !i.inWireYearRange() || i.nsec < 0 || int64(i.nsec) >= nsPerSec {
		return i.Std().Format(time.RFC3339Nano)
	}
	var buf [30]byte
	return string(appendInstant(buf[:0], i))
}

func appendInstant(dst []byte, i Instant) []byte {
	days := divFloor64(i.sec, 86400)
	daySec := int(i.sec - days*86400)
	d := civilFromDays(days + civilEpoch01)
	h := daySec / 3600
	daySec %= 3600
	m := daySec / 60
	s := daySec % 60
	dst = appendDate(dst, d)
	dst = append(dst, 'T')
	dst = appendTime(dst, timeFromComponents(h, m, s, int(i.nsec)))
	return append(dst, 'Z')
}

// AppendText appends the canonical UTC RFC3339Nano encoding of i to b.
func (i Instant) AppendText(b []byte) ([]byte, error) {
	if err := i.validateWire(); err != nil {
		return nil, err
	}
	return appendInstant(b, i), nil
}

// MarshalText encodes i as canonical UTC RFC3339Nano text.
func (i Instant) MarshalText() ([]byte, error) {
	return i.AppendText(make([]byte, 0, 30))
}

func (i Instant) inWireYearRange() bool {
	return i.sec >= minWireSec && i.sec <= maxWireSec
}

func (i Instant) validateWire() error {
	if !i.inWireYearRange() {
		return newTimeError(
			ErrOverflow,
			"instant year is outside the supported wire domain",
			fmt.Sprintf("year=%d", i.Std().Year()),
			"marshal an instant whose UTC year is between 0000 and 9999",
		)
	}
	if i.nsec < 0 || int64(i.nsec) >= nsPerSec {
		return newTimeError(
			ErrInvalidFormat,
			"instant nanosecond is outside the supported wire domain",
			fmt.Sprintf("nanosecond=%d", i.nsec),
			"marshal an instant whose nanosecond field is between 0 and 999999999",
		)
	}
	return nil
}

// UnmarshalText decodes i from wire RFC3339Nano text and replaces i only after
// validation succeeds. Callers must not read or write the same receiver concurrently.
func (i *Instant) UnmarshalText(text []byte) error {
	parsed, err := parseWireInstant(string(text))
	if err != nil {
		return attachTextInput(err, text)
	}
	*i = parsed
	return nil
}
