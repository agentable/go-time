package gotime

import (
	"errors"
	"math"
	"strings"
	"testing"
	"time"
	"unsafe"
)

func TestInstantFromTime_ForcesUTC(t *testing.T) {
	loc := time.FixedZone("JST", 9*3600)
	ts := time.Date(2026, 3, 27, 13, 0, 0, 0, loc)
	i := InstantFromStd(ts)
	if i.Std().Location() != time.UTC {
		t.Errorf("Location() should be UTC, got %v", i.Std().Location())
	}
	if InstantFromStd(time.Time{}) != (Instant{}) {
		t.Errorf("InstantFromStd(time.Time{}) != Instant{}: %#v != %#v", InstantFromStd(time.Time{}), Instant{})
	}
	nowStd := time.Now()
	nowInst := InstantFromStd(nowStd)
	if nowInst.Std().Round(0) != nowInst.Std() {
		t.Errorf("InstantFromStd(time.Now()) retained monotonic reading: %v", nowInst.Std())
	}
}

func TestUnixNanos_Epoch(t *testing.T) {
	i := UnixNano(0)
	got, err := i.UnixNano()
	if err != nil {
		t.Fatalf("UnixNano() error = %v", err)
	}
	if got != 0 {
		t.Errorf("UnixNano() = %d, want 0", got)
	}
	want := time.Unix(0, 0).UTC()
	if !i.Std().Equal(want) {
		t.Errorf("time mismatch: got %v, want %v", i.Std(), want)
	}
}

func TestUnixMillis(t *testing.T) {
	i := UnixMilli(1000)
	gotNanos, err := i.UnixNano()
	if err != nil {
		t.Fatalf("UnixNano() error = %v", err)
	}
	if gotNanos != 1_000_000_000 {
		t.Errorf("UnixNano() = %d, want 1_000_000_000", gotNanos)
	}
	gotMillis, err := i.UnixMilli()
	if err != nil {
		t.Fatalf("UnixMilli() error = %v", err)
	}
	if gotMillis != 1000 {
		t.Errorf("UnixMilli() = %d, want 1000", gotMillis)
	}
}

func TestUnixSeconds(t *testing.T) {
	t.Parallel()

	i := mustUnixSeconds(t, 1234)
	want := time.Unix(1234, 0).UTC()
	if got := i.Std(); !got.Equal(want) {
		t.Errorf("Std() = %v, want %v", got, want)
	}
	got, err := i.UnixNano()
	if err != nil {
		t.Fatalf("UnixNano() error = %v", err)
	}
	if got != 1_234_000_000_000 {
		t.Errorf("UnixNano() = %d, want 1_234_000_000_000", got)
	}
}

func TestInstant_UnixNanoBoundaries(t *testing.T) {
	t.Parallel()

	for _, want := range []int64{math.MinInt64, math.MaxInt64} {
		instant := UnixNano(want)
		got, err := instant.UnixNano()
		if err != nil {
			t.Fatalf("UnixNano(%d).UnixNano() error = %v", want, err)
		}
		if got != want {
			t.Errorf("UnixNano(%d).UnixNano() = %d, want %d", want, got, want)
		}
		if !UnixNano(got).Equal(instant) {
			t.Errorf("UnixNano(%d) did not round-trip", got)
		}
	}
}

func TestInstant_UnixNanoRejectsOverflow(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		instant Instant
	}{
		{name: "below minimum", instant: mustInstantAdd(t, UnixNano(math.MinInt64), -Nanosecond)},
		{name: "above maximum", instant: mustInstantAdd(t, UnixNano(math.MaxInt64), Nanosecond)},
		{name: "zero value", instant: Instant{}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := tc.instant.UnixNano()
			if !errors.Is(err, ErrOverflow) {
				t.Fatalf("UnixNano() error = %v, want ErrOverflow", err)
			}
			var te *TimeError
			if !errors.As(err, &te) || te.Hint == "" {
				t.Fatalf("UnixNano() error = %#v, want TimeError with hint", err)
			}
		})
	}
}

func TestInstant_UnixMilliBoundaries(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		instant Instant
		want    int64
	}{
		{name: "minimum", instant: UnixMilli(math.MinInt64), want: math.MinInt64},
		{
			name:    "maximum",
			instant: mustInstantAdd(t, UnixMilli(math.MaxInt64), Millisecond-Nanosecond),
			want:    math.MaxInt64,
		},
	}
	for _, tc := range tests {
		got, err := tc.instant.UnixMilli()
		if err != nil {
			t.Fatalf("%s UnixMilli() error = %v", tc.name, err)
		}
		if got != tc.want {
			t.Errorf("%s UnixMilli() = %d, want %d", tc.name, got, tc.want)
		}
		if !UnixMilli(got).Equal(InstantFromStd(tc.instant.Std().Truncate(time.Millisecond))) {
			t.Errorf("%s UnixMilli(%d) did not round-trip to millisecond precision", tc.name, got)
		}
	}
}

func TestInstant_UnixMilliRejectsOverflow(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		instant Instant
	}{
		{name: "below minimum", instant: mustInstantAdd(t, UnixMilli(math.MinInt64), -Nanosecond)},
		{name: "above maximum", instant: mustInstantAdd(t, UnixMilli(math.MaxInt64), Millisecond)},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := tc.instant.UnixMilli()
			if !errors.Is(err, ErrOverflow) {
				t.Fatalf("UnixMilli() error = %v, want ErrOverflow", err)
			}
			var te *TimeError
			if !errors.As(err, &te) || te.Hint == "" {
				t.Fatalf("UnixMilli() error = %#v, want TimeError with hint", err)
			}
		})
	}
}

func TestInstant_ZeroUnixMilliIsRepresentable(t *testing.T) {
	t.Parallel()

	var instant Instant
	got, err := instant.UnixMilli()
	if err != nil {
		t.Fatalf("UnixMilli() error = %v", err)
	}
	if want := instant.Std().UnixMilli(); got != want {
		t.Errorf("UnixMilli() = %d, want %d", got, want)
	}
}

func TestNow_InstantNonZero(t *testing.T) {
	i := Now()
	if i.IsZero() {
		t.Error("Now() should not be zero")
	}
	// Should be close to current time
	diff := time.Since(i.Std())
	if diff < 0 || diff > time.Second {
		t.Errorf("Now() is not close to current time: diff=%v", diff)
	}
}

func TestInstant_AddSub(t *testing.T) {
	i := UnixNano(0)
	i2 := mustInstantAdd(t, i, (1 * Hour))
	d, err := i2.Sub(i)
	if err != nil {
		t.Fatalf("Sub after Add((1 * Hour)) error = %v", err)
	}
	if d.Hours() != 1.0 {
		t.Errorf("Sub after Add((1 * Hour)) = %v hours, want 1.0", d.Hours())
	}

	back, err := i.Sub(i2)
	if err != nil {
		t.Fatalf("reverse Sub error = %v", err)
	}
	if back != -d {
		t.Errorf("reverse Sub = %v, want %v", back, -d)
	}
}

func TestInstant_SubExactDurationBoundaries(t *testing.T) {
	t.Parallel()

	start := UnixNano(0)
	for _, want := range []Duration{Duration(math.MinInt64), Duration(math.MaxInt64)} {
		end := mustInstantAdd(t, start, want)
		got, err := end.Sub(start)
		if err != nil {
			t.Fatalf("Sub(%v) error = %v", want, err)
		}
		if got != want {
			t.Errorf("Sub(%v) = %v, want %v", want, got, want)
		}
		if !mustInstantAdd(t, start, got).Equal(end) {
			t.Errorf("start.Add(Sub) = %v, want %v", mustInstantAdd(t, start, got), end)
		}
	}
}

func TestInstant_SubRejectsOverflow(t *testing.T) {
	t.Parallel()

	start := UnixNano(0)
	tests := []struct {
		name string
		end  Instant
	}{
		{name: "positive", end: mustInstantAdd(t, mustInstantAdd(t, start, Duration(math.MaxInt64)), Nanosecond)},
		{name: "negative", end: mustInstantAdd(t, mustInstantAdd(t, start, Duration(math.MinInt64)), -Nanosecond)},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := tc.end.Sub(start)
			if !errors.Is(err, ErrOverflow) {
				t.Fatalf("Sub() error = %v, want ErrOverflow", err)
			}
			var te *TimeError
			if !errors.As(err, &te) || te.Hint == "" {
				t.Fatalf("Sub() error = %#v, want TimeError with hint", err)
			}
		})
	}
}

func TestInstant_BeforeAfterEqual(t *testing.T) {
	past := UnixNano(0)
	future := UnixNano(1_000_000_000)

	if !past.Before(future) {
		t.Error("past.Before(future) should be true")
	}
	if past.After(future) {
		t.Error("past.After(future) should be false")
	}
	if past.Equal(future) {
		t.Error("past.Equal(future) should be false")
	}
	if !past.Equal(UnixNano(0)) {
		t.Error("same instants should be equal")
	}
}

func TestInstant_Compare(t *testing.T) {
	i1 := UnixNano(0)
	i2 := UnixNano(1000)

	if i1.Compare(i2) != -1 {
		t.Errorf("Compare(before) = %d, want -1", i1.Compare(i2))
	}
	if i2.Compare(i1) != 1 {
		t.Errorf("Compare(after) = %d, want 1", i2.Compare(i1))
	}
	i1Copy := UnixNano(0)
	if i1.Compare(i1Copy) != 0 {
		t.Errorf("Compare(equal) = %d, want 0", i1.Compare(i1Copy))
	}
}

func TestInstant_IsZero(t *testing.T) {
	var i Instant
	if !i.IsZero() {
		t.Error("zero Instant should be zero")
	}
	if UnixNano(1).IsZero() {
		t.Error("non-zero Instant should not be zero")
	}
}

func TestInstant_In(t *testing.T) {
	i := UnixNano(0)
	dt, err := i.In(UTC())
	if err != nil {
		t.Fatalf("In(UTC) error = %v", err)
	}
	if !dt.Instant().Equal(i) {
		t.Error("In(UTC).Instant() should round-trip")
	}
}

func TestInstant_InRejectsProjectedYearOutsideCivilDomain(t *testing.T) {
	tests := []struct {
		name    string
		instant Instant
		zone    Zone
	}{
		{
			name:    "below minimum after westward projection",
			instant: InstantFromStd(time.Date(0, time.January, 1, 0, 0, 0, 0, time.UTC)),
			zone:    MustLoadZone("America/New_York"),
		},
		{
			name:    "above maximum after eastward projection",
			instant: InstantFromStd(time.Date(9999, time.December, 31, 23, 59, 59, 0, time.UTC)),
			zone:    MustLoadZone("Asia/Tokyo"),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := tc.instant.In(tc.zone)
			if !errors.Is(err, ErrOverflow) {
				t.Fatalf("Instant.In(%v) error = %v, want ErrOverflow", tc.zone, err)
			}
		})
	}
}

func TestInstant_String(t *testing.T) {
	i := UnixNano(0)
	s := i.String()
	// Should be a valid RFC3339Nano UTC string
	if !strings.HasSuffix(s, "Z") && !strings.Contains(s, "+00:00") {
		t.Errorf("String() = %q, expected UTC suffix", s)
	}
	// Should contain the epoch year
	if !strings.Contains(s, "1970") {
		t.Errorf("String() = %q, expected epoch year 1970", s)
	}
}

func TestInstantCheckedAddBoundaries(t *testing.T) {
	t.Parallel()
	upper := mustUnixSeconds(t, 9223371974719179007)
	lower := InstantFromStd(time.Unix(9223371974719179008, 0))
	for _, tc := range []struct {
		start    Instant
		delta    Duration
		overflow bool
	}{
		{mustUnixSeconds(t, 0), Duration(math.MinInt64), false}, {mustUnixSeconds(t, 0), Duration(math.MaxInt64), false},
		{upper, Nanosecond, false}, {upper, -Nanosecond, false}, {upper, Second, true}, {upper, Duration(math.MaxInt64), true}, {upper, Duration(math.MinInt64), false},
		{lower, -Nanosecond, true}, {lower, -Second, true}, {lower, Second, false}, {lower, Duration(math.MinInt64), true}, {lower, Duration(math.MaxInt64), false}, {lower, 0, false},
		{mustUnixSeconds(t, 0), -Second, false}, {mustUnixSeconds(t, 0), Nanosecond, false}, {InstantFromStd(time.Now()), 0, false},
	} {
		got, err := tc.start.Add(tc.delta)
		if tc.overflow {
			var detail *TimeError
			if !errors.Is(err, ErrOverflow) || !errors.As(err, &detail) || detail.Hint == "" || got != (Instant{}) {
				t.Errorf("add %d to %d: %v %v", tc.delta, tc.start.Std().Unix(), got, err)
			}
			continue
		}
		if err != nil {
			t.Errorf("add %d to %d: %v", tc.delta, tc.start.Std().Unix(), err)
			continue
		}
		// Decompose the requested displacement into two differences strictly inside
		// Duration's limits; saturation cannot satisfy either assertion.
		half := tc.delta / 2
		middle := tc.start.Std().Add(half.Std())
		if tc.delta == 0 {
			if !got.Equal(tc.start) {
				t.Error("zero moved instant")
			}
			continue
		}
		if middle.Sub(tc.start.Std()) != half.Std() || got.Std().Sub(middle) != (tc.delta-half).Std() {
			t.Errorf("inexact add %d", tc.delta)
		}
	}
}

func mustUnixSeconds(t *testing.T, seconds int64) Instant {
	t.Helper()
	instant, err := Unix(seconds)
	if err != nil {
		t.Fatalf("Unix(%d): %v", seconds, err)
	}
	return instant
}

func TestUnixSeconds_RuntimeBoundaries(t *testing.T) {
	t.Parallel()
	const maximum = int64(9223371974719179007)
	epoch := time.Unix(0, 0).UTC()
	var previous Instant
	for index, seconds := range []int64{math.MinInt64, -1, 0, 1, maximum - 1, maximum} {
		instant, err := Unix(seconds)
		if err != nil {
			t.Fatalf("Unix(%d): %v", seconds, err)
		}
		if got := instant.Std().Unix(); got != seconds {
			t.Errorf("Unix() = %d, want %d", got, seconds)
		}
		if (seconds < 0 && !instant.Std().Before(epoch)) || (seconds > 0 && !instant.Std().After(epoch)) || (seconds == 0 && !instant.Std().Equal(epoch)) {
			t.Errorf("Unix(%d) is on the wrong side of epoch", seconds)
		}
		if index > 0 && !instant.After(previous) {
			t.Errorf("Unix(%d) does not follow its predecessor", seconds)
		}
		previous = instant
	}
	for _, seconds := range []int64{maximum + 1, math.MaxInt64} {
		instant, err := Unix(seconds)
		if !errors.Is(err, ErrOverflow) || !instant.IsZero() {
			t.Errorf("Unix(%d) = %v, %v; want zero and ErrOverflow", seconds, instant, err)
		}
		var detail *TimeError
		if !errors.As(err, &detail) || detail.Hint == "" {
			t.Errorf("Unix(%d) error must include a TimeError hint", seconds)
		}
	}
}

func TestInstant_UnixBoundaries(t *testing.T) {
	t.Parallel()
	const maximum = int64(9223371974719179007)
	for _, want := range []int64{math.MinInt64, -1, 0, 1, maximum} {
		inst, err := Unix(want)
		if err != nil {
			t.Fatalf("Unix(%d): %v", want, err)
		}
		got, err := inst.Unix()
		if err != nil || got != want {
			t.Fatalf("Unix(%d) = (%d, %v), want (%d, nil)", want, got, err, want)
		}
	}
	below := InstantFromStd(time.Unix(9223371974719179008, 0))
	if _, err := below.Unix(); !errors.Is(err, ErrOverflow) {
		t.Fatalf("below-min Instant.Unix() error = %v, want ErrOverflow", err)
	}
}

func TestCoreValueMemoryBudgets(t *testing.T) {
	t.Parallel()
	if got := unsafe.Sizeof(Date{}); got != 4 {
		t.Errorf("sizeof(Date) = %d, want 4", got)
	}
	if got := unsafe.Sizeof(Time{}); got != 8 {
		t.Errorf("sizeof(Time) = %d, want 8", got)
	}
	if got := unsafe.Sizeof(LocalDateTime{}); got != 12 {
		t.Errorf("sizeof(LocalDateTime) = %d, want 12", got)
	}
	if got := unsafe.Sizeof(Instant{}); got != 16 {
		t.Errorf("sizeof(Instant) = %d, want 16", got)
	}
	if got := unsafe.Sizeof(Interval{}); got != 32 {
		t.Errorf("sizeof(Interval) = %d, want 32", got)
	}
	if got := unsafe.Sizeof(Zone{}); got != 8 {
		t.Errorf("sizeof(Zone) = %d, want 8", got)
	}
	if got := unsafe.Sizeof(DateTime{}); got != 24 {
		t.Errorf("sizeof(DateTime) = %d, want 24", got)
	}
}
