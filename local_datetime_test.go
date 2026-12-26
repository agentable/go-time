package gotime

import (
	"bytes"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"encoding/json/v2"
)

func TestLocalDateTimeResolveNormal(t *testing.T) {
	d := mustDate(2026, time.March, 27)
	clock := mustTime(9, 30, 0)
	z := MustLoadZone("Asia/Shanghai")

	ldt := NewLocalDateTime(d, clock)
	resolution := ldt.Resolve(z)

	if resolution.Status() != LocalResolved {
		t.Fatalf("Resolve status = %s, want %s", resolution.Status(), LocalResolved)
	}
	if !resolution.Zone().Equal(z) {
		t.Fatalf("Resolve zone = %s, want %s", resolution.Zone(), z)
	}
	if !resolution.Local().Date().Equal(d) || !resolution.Local().Time().Equal(clock) {
		t.Fatalf("Resolve local = %v, want date %v time %v", resolution.Local(), d, clock)
	}
	if got := len(resolution.Candidates()); got != 1 {
		t.Fatalf("Resolve candidates = %d, want 1", got)
	}

	dt, err := resolution.Only()
	if err != nil {
		t.Fatalf("Only() error = %v, want nil", err)
	}
	if got := dt.String(); got != "2026-03-27T09:30:00+08:00" {
		t.Fatalf("Only() = %s, want 2026-03-27T09:30:00+08:00", got)
	}
	earliest, err := resolution.Earliest()
	if err != nil || !earliest.Equal(dt) {
		t.Fatalf("Earliest() = (%v, %v), want (%v, nil)", earliest, err, dt)
	}
	latest, err := resolution.Latest()
	if err != nil || !latest.Equal(dt) {
		t.Fatalf("Latest() = (%v, %v), want (%v, nil)", latest, err, dt)
	}
}

func TestLocalDateTimeResolveNonexistent(t *testing.T) {
	d := mustDate(2026, time.March, 8)
	clock := mustTime(2, 30, 0)
	z := MustLoadZone("America/New_York")

	resolution := NewLocalDateTime(d, clock).Resolve(z)

	if resolution.Status() != LocalNonexistent {
		t.Fatalf("Resolve status = %s, want %s", resolution.Status(), LocalNonexistent)
	}
	if got := len(resolution.Candidates()); got != 0 {
		t.Fatalf("Resolve candidates = %d, want 0", got)
	}
	for _, fn := range []func() (DateTime, error){resolution.Only, resolution.Earliest, resolution.Latest} {
		got, err := fn()
		if !got.IsZero() {
			t.Errorf("got = %v, want zero DateTime", got)
		}
		if !errors.Is(err, ErrNonexistentTime) {
			t.Fatalf("error = %v, want ErrNonexistentTime", err)
		}
		var timeErr *TimeError
		if !errors.As(err, &timeErr) || timeErr.Hint == "" {
			t.Fatalf("error = %#v, want TimeError with hint", err)
		}
	}
}

func TestLocalDateTimeResolveSkippedDate(t *testing.T) {
	d := mustDate(2011, time.December, 30)
	clock := mustTime(12, 0, 0)
	z := MustLoadZone("Pacific/Apia")

	resolution := NewLocalDateTime(d, clock).Resolve(z)

	if resolution.Status() != LocalNonexistent {
		t.Fatalf("Resolve status = %s, want %s", resolution.Status(), LocalNonexistent)
	}
	if got := len(resolution.Candidates()); got != 0 {
		t.Fatalf("Resolve candidates = %d, want 0", got)
	}
	_, err := resolution.Only()
	if !errors.Is(err, ErrNonexistentTime) {
		t.Fatalf("Only() error = %v, want ErrNonexistentTime", err)
	}
	var te *TimeError
	if !errors.As(err, &te) {
		t.Fatalf("Only() error = %T, want *TimeError", err)
	}
	if !strings.Contains(te.Input, "2011-12-30T12:00:00") || !strings.Contains(te.Input, "Pacific/Apia") {
		t.Errorf("Input = %q, want full date/time and zone", te.Input)
	}
	if strings.Contains(te.Hint, "DST gap") || te.Hint == "" {
		t.Errorf("Hint = %q, must not assume DST gap for skipped calendar date", te.Hint)
	}
}

func TestLocalDateTimeResolveAmbiguous(t *testing.T) {
	d := mustDate(2026, time.November, 1)
	clock := mustTime(1, 30, 0)
	z := MustLoadZone("America/New_York")

	resolution := NewLocalDateTime(d, clock).Resolve(z)

	if resolution.Status() != LocalAmbiguous {
		t.Fatalf("Resolve status = %s, want %s", resolution.Status(), LocalAmbiguous)
	}
	candidates := resolution.Candidates()
	if got := len(candidates); got != 2 {
		t.Fatalf("Resolve candidates = %d, want 2", got)
	}
	got, err := resolution.Only()
	if !got.IsZero() {
		t.Errorf("Only() = %v, want zero DateTime", got)
	}
	if !errors.Is(err, ErrDuplicateTime) {
		t.Fatalf("Only() error = %v, want ErrDuplicateTime", err)
	}
	var timeErr *TimeError
	if !errors.As(err, &timeErr) || timeErr.Hint == "" {
		t.Fatalf("Only() error = %#v, want TimeError with hint", err)
	}

	first, second := candidates[0], candidates[1]
	if !first.Before(second) {
		t.Fatalf("candidates are not chronological: %s then %s", first, second)
	}
	if !first.Date().Equal(d) || !second.Date().Equal(d) {
		t.Fatalf("candidate dates = %s and %s, want %s", first.Date(), second.Date(), d)
	}
	if !first.Time().Equal(clock) || !second.Time().Equal(clock) {
		t.Fatalf("candidate clocks = %s and %s, want %s", first.Time(), second.Time(), clock)
	}
	_, firstOffset := first.Instant().Std().In(first.Zone().Location()).Zone()
	_, secondOffset := second.Instant().Std().In(second.Zone().Location()).Zone()
	if firstOffset == secondOffset {
		t.Fatalf("candidate offsets both = %d, want distinct offsets", firstOffset)
	}

	earliest, err := resolution.Earliest()
	if err != nil || !earliest.Equal(first) {
		t.Fatalf("Earliest() = (%v, %v), want (%v, nil)", earliest, err, first)
	}
	latest, err := resolution.Latest()
	if err != nil || !latest.Equal(second) {
		t.Fatalf("Latest() = (%v, %v), want (%v, nil)", latest, err, second)
	}

	// Mutating the returned slice must not affect subsequent calls.
	candidates[0] = DateTime{}
	if !resolution.Candidates()[0].Equal(first) {
		t.Fatal("mutating Candidates() slice corrupted LocalResolution")
	}
}

func TestLocalDateTimeResolveZeroZoneUsesUTC(t *testing.T) {
	d := mustDate(2026, time.March, 27)
	clock := mustTime(9, 30, 0)

	resolution := NewLocalDateTime(d, clock).Resolve(Zone{})

	if !resolution.Zone().Equal(UTC()) {
		t.Fatalf("Resolve zero zone = %s, want UTC", resolution.Zone())
	}
	dt, err := resolution.Only()
	if err != nil {
		t.Fatalf("Only() error = %v, want nil", err)
	}
	if got := dt.String(); got != "2026-03-27T09:30:00Z" {
		t.Fatalf("Only() = %s, want 2026-03-27T09:30:00Z", got)
	}
}

func TestLocalResolutionZeroValue(t *testing.T) {
	var zero LocalResolution
	if zero.Status() != "" || !zero.Zone().IsZero() || len(zero.Candidates()) != 0 {
		t.Fatalf("zero LocalResolution = %+v", zero)
	}
	for _, fn := range []func() (DateTime, error){zero.Only, zero.Earliest, zero.Latest} {
		got, err := fn()
		if !got.IsZero() {
			t.Errorf("got = %v, want zero DateTime", got)
		}
		if !errors.Is(err, ErrInvalidTime) {
			t.Fatalf("error = %v, want ErrInvalidTime", err)
		}
		var timeErr *TimeError
		if !errors.As(err, &timeErr) || timeErr.Hint == "" {
			t.Fatalf("error = %#v, want TimeError with hint", err)
		}
	}
}

func TestLocalDateTimeJSONRoundTrip(t *testing.T) {
	ldt := NewLocalDateTime(
		mustDate(2026, time.March, 27),
		mustTime(9, 30, 0),
	)

	b, err := json.Marshal(ldt)
	if err != nil {
		t.Fatalf("MarshalJSON() error = %v, want nil", err)
	}
	const want = `"2026-03-27T09:30:00"`
	if string(b) != want {
		t.Fatalf("MarshalJSON() = %s, want %s", b, want)
	}

	var got LocalDateTime
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatalf("UnmarshalJSON() error = %v, want nil", err)
	}
	if !got.Date().Equal(ldt.Date()) || !got.Time().Equal(ldt.Time()) {
		t.Fatalf("UnmarshalJSON() = %v, want %v", got, ldt)
	}
	again, err := json.Marshal(got)
	if err != nil || !bytes.Equal(again, b) {
		t.Fatalf("second Marshal(%v) = %s, %v; want %s", got, again, err, b)
	}
}

func TestLocalDateTimeJSONRoundTripFraction(t *testing.T) {
	ldt := NewLocalDateTime(
		mustDate(2026, time.March, 27),
		mustTimeNanos(9, 30, 0, 123_450_000),
	)

	b, err := json.Marshal(ldt)
	if err != nil {
		t.Fatalf("MarshalJSON() error = %v, want nil", err)
	}
	const want = `"2026-03-27T09:30:00.12345"`
	if string(b) != want {
		t.Fatalf("MarshalJSON() = %s, want %s", b, want)
	}

	var got LocalDateTime
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatalf("UnmarshalJSON() error = %v, want nil", err)
	}
	if !got.Date().Equal(ldt.Date()) || !got.Time().Equal(ldt.Time()) {
		t.Fatalf("UnmarshalJSON() = %v, want %v", got, ldt)
	}
	again, err := json.Marshal(got)
	if err != nil || !bytes.Equal(again, b) {
		t.Fatalf("second Marshal(%v) = %s, %v; want %s", got, again, err, b)
	}
}

func TestLocalDateTimeJSONRoundTripCivilBoundaries(t *testing.T) {
	for _, ldt := range []LocalDateTime{
		NewLocalDateTime(mustDate(0, time.January, 1), mustTimeNanos(0, 0, 0, 1)),
		NewLocalDateTime(mustDate(9999, time.December, 31), mustTimeNanos(23, 59, 59, 999_999_999)),
	} {
		b, err := json.Marshal(ldt)
		if err != nil {
			t.Fatalf("Marshal(%v) error = %v", ldt, err)
		}
		var got LocalDateTime
		if err := json.Unmarshal(b, &got); err != nil {
			t.Fatalf("Unmarshal(%s) error = %v", b, err)
		}
		again, err := json.Marshal(got)
		if err != nil || !bytes.Equal(again, b) {
			t.Fatalf("second Marshal(%v) = %s, %v; want %s", got, again, err, b)
		}
	}
}

func TestLocalDateTimeMarshalJSON_ZeroValueEncodes0001Jan01Midnight(t *testing.T) {
	b, err := json.Marshal(LocalDateTime{})
	if err != nil {
		t.Fatalf("Marshal(LocalDateTime{}) error = %v, want nil", err)
	}
	if string(b) != `"0001-01-01T00:00:00"` {
		t.Fatalf("Marshal(LocalDateTime{}) = %s, want %q", b, `"0001-01-01T00:00:00"`)
	}
}

func TestLocalDateTimeComparisonAndIsZero(t *testing.T) {
	t.Parallel()
	var zero LocalDateTime
	if !zero.IsZero() {
		t.Error("LocalDateTime{}.IsZero() = false, want true")
	}
	if NewLocalDateTime(Date{}, mustTime(0, 0, 1)).IsZero() {
		t.Error("LocalDateTime with non-zero Time should not be zero")
	}
	a := NewLocalDateTime(mustDate(2026, time.March, 27), mustTime(9, 0, 0))
	b := NewLocalDateTime(mustDate(2026, time.March, 27), timeFromComponents(9, 0, 0, 1))
	c := NewLocalDateTime(mustDate(2026, time.March, 28), mustTime(0, 0, 0))
	aCopy := a
	if !a.Equal(aCopy) || a.Equal(b) {
		t.Error("Equal failed")
	}
	if !a.Before(b) || !b.Before(c) || !c.After(b) || !b.After(a) || a.Before(aCopy) || a.After(aCopy) {
		t.Error("Before/After ordering failed")
	}
	items := []LocalDateTime{c, a, b}
	slices.SortFunc(items, LocalDateTime.Compare)
	if !items[0].Equal(a) || !items[1].Equal(b) || !items[2].Equal(c) {
		t.Errorf("sorted = %v, want [%v %v %v]", items, a, b, c)
	}
}
