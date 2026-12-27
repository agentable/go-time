package gotime

import (
	"bytes"
	"errors"
	"testing"
	"time"

	"encoding/json/v2"
)

func TestDateTimeMarshalJSON(t *testing.T) {
	z := MustLoadZone("Asia/Tokyo")
	d := mustDate(2026, 3, 27)
	tm := mustTime(13, 0, 0)
	dt := mustDateTime(d, tm, z)

	b, err := json.Marshal(dt)
	if err != nil {
		t.Fatalf("Marshal error: %v", err)
	}
	want := `{"instant":"2026-03-27T04:00:00Z","zone":"Asia/Tokyo"}`
	if string(b) != want {
		t.Errorf("got %s, want %s", b, want)
	}
}

func TestDateTimeUnmarshalJSON(t *testing.T) {
	var dt DateTime
	input := `{"instant":"2026-03-27T04:00:00Z","zone":"Asia/Tokyo"}`
	if err := json.Unmarshal([]byte(input), &dt); err != nil {
		t.Fatalf("Unmarshal error: %v", err)
	}
	if dt.Zone().ID() != "Asia/Tokyo" {
		t.Errorf("zone ID = %q, want %q", dt.Zone().ID(), "Asia/Tokyo")
	}
	if dt.Date().Year() != 2026 || dt.Date().Month() != time.March || dt.Date().Day() != 27 {
		t.Errorf("date = %v, want 2026-03-27", dt.Date())
	}
	if dt.Time().Hour() != 13 {
		t.Errorf("hour = %d, want 13", dt.Time().Hour())
	}
}

func TestDateTimeJSONRoundTrip(t *testing.T) {
	z := MustLoadZone("Asia/Tokyo")
	orig := mustDateTime(mustDate(2026, 3, 27), mustTimeNanos(13, 0, 0, 123_456_789), z)
	b, err := json.Marshal(orig)
	if err != nil {
		t.Fatalf("Marshal() error = %v", err)
	}
	var got DateTime
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatalf("round-trip: %v", err)
	}
	if !orig.Equal(got) {
		t.Errorf("instant mismatch: got %v, want %v", got, orig)
	}
	if got.Zone().ID() != orig.Zone().ID() {
		t.Errorf("zone mismatch: got %q, want %q", got.Zone().ID(), orig.Zone().ID())
	}
	again, err := json.Marshal(got)
	if err != nil || !bytes.Equal(again, b) {
		t.Fatalf("second Marshal() = %s, %v; want %s", again, err, b)
	}
}

func TestDateTimeJSONRoundTripPreservesOccurrences(t *testing.T) {
	t.Parallel()
	zone := MustLoadZone("America/New_York")
	local := NewLocalDateTime(mustDate(2026, time.November, 1), mustTime(1, 30, 0))
	choices := local.Resolve(zone).Candidates()
	if len(choices) != 2 {
		t.Fatalf("01:30 has %d occurrences, want 2", len(choices))
	}

	// An offset selects a specific occurrence. Even a clock reading in
	// the spring gap identifies an instant when the input has an offset.
	for _, tc := range []struct {
		input string
		want  DateTime
	}{
		{"2026-11-01T01:30:00-04:00", choices[0]},
		{"2026-11-01T01:30:00-05:00", choices[1]},
		{"2026-03-08T02:30:00-05:00", mustDateTime(mustDate(2026, time.March, 8), mustTime(3, 30, 0), zone)},
	} {
		instant, err := ParseInstant(tc.input)
		if err != nil {
			t.Fatal(err)
		}
		observed := mustDateTimeFromTime(t, instant.Std(), zone)
		var got DateTime
		if err := json.Unmarshal(mustJSON(t, observed), &got); err != nil {
			t.Fatal(err)
		}
		if !got.Equal(tc.want) || !got.Zone().Equal(zone) {
			t.Errorf("reopened %s as %v in %v, want %v in %v", tc.input, got, got.Zone(), tc.want, zone)
		}
	}
}

func TestDateTimeMarshalJSON_ZeroZoneProjectionsUseUTC(t *testing.T) {
	t.Parallel()

	base := mustUnixSeconds(t, 0)
	tests := []struct {
		name string
		dt   DateTime
	}{
		{name: "instant in zero zone", dt: mustInstantIn(t, base, Zone{})},
		{name: "datetime in zero zone", dt: mustDateTimeIn(t, mustInstantIn(t, base, MustLoadZone("Asia/Tokyo")), Zone{})},
		{name: "stdlib time in zero zone", dt: mustDateTimeFromTime(t, base.Std(), Zone{})},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if tc.dt.Zone().ID() != "UTC" {
				t.Fatalf("zone = %q, want UTC", tc.dt.Zone().ID())
			}
			b, err := json.Marshal(tc.dt)
			if err != nil {
				t.Fatalf("Marshal error: %v", err)
			}
			want := `{"instant":"1970-01-01T00:00:00Z","zone":"UTC"}`
			if string(b) != want {
				t.Fatalf("Marshal() = %s, want %s", b, want)
			}
		})
	}
}

func TestDateTimeUnmarshalJSON_NoZone(t *testing.T) {
	var dt DateTime
	input := `{"instant":"2026-03-27T04:00:00Z"}`
	err := json.Unmarshal([]byte(input), &dt)
	if !errors.Is(err, ErrInvalidFormat) {
		t.Fatalf("Unmarshal error = %v, want ErrInvalidFormat", err)
	}
}

func TestDateTimeUnmarshalJSON_ProjectsStoredInstantInZone(t *testing.T) {
	var dt DateTime
	input := `{"instant":"2026-03-27T04:00:00Z","zone":"Asia/Tokyo"}`
	if err := json.Unmarshal([]byte(input), &dt); err != nil {
		t.Fatalf("Unmarshal error = %v", err)
	}
	if got := dt.String(); got != "2026-03-27T13:00:00+09:00" {
		t.Fatalf("Unmarshal projection = %s, want 2026-03-27T13:00:00+09:00", got)
	}
}

func TestDateTimeUnmarshalJSON_RejectsInvalidInstantOrZone(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  error
	}{
		{name: "invalid instant", input: `{"instant":"not-a-time","zone":"UTC"}`, want: ErrInvalidFormat},
		{name: "invalid zone", input: `{"instant":"2026-03-27T04:00:00Z","zone":"Mars/Olympus"}`, want: ErrInvalidZone},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var dt DateTime
			err := json.Unmarshal([]byte(tc.input), &dt)
			if !errors.Is(err, tc.want) {
				t.Fatalf("Unmarshal(%s) error = %v, want %v", tc.input, err, tc.want)
			}
			var te *TimeError
			if !errors.As(err, &te) || te.Hint == "" {
				t.Fatalf("Unmarshal(%s) error = %#v, want TimeError with hint", tc.input, err)
			}
		})
	}
}

func TestDateTimeMarshalJSON_RejectsInstantOutsideWireDomain(t *testing.T) {
	dt := DateTime{instant: InstantFromStd(time.Date(10_000, time.January, 1, 0, 0, 0, 0, time.UTC)), zone: UTC()}
	_, err := json.Marshal(dt)
	if !errors.Is(err, ErrOverflow) {
		t.Fatalf("Marshal(year 10000) error = %v, want ErrOverflow", err)
	}
	var te *TimeError
	if !errors.As(err, &te) || te.Hint == "" {
		t.Fatalf("Marshal(year 10000) error = %#v, want TimeError with hint", err)
	}
}

func TestDateTimeMarshalJSON_RejectsProjectedCivilYearOutsideWireDomain(t *testing.T) {
	z := MustLoadZone("Asia/Tokyo")
	dt := DateTime{
		instant: InstantFromStd(time.Date(10_000, time.January, 1, 0, 0, 0, 0, z.Location())),
		zone:    z,
	}

	_, err := json.Marshal(dt)
	if !errors.Is(err, ErrOverflow) {
		t.Fatalf("Marshal(projected year 10000) error = %v, want ErrOverflow", err)
	}
	var te *TimeError
	if !errors.As(err, &te) || te.Hint == "" {
		t.Fatalf("Marshal(projected year 10000) error = %#v, want TimeError with hint", err)
	}
}
