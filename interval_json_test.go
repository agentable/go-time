package gotime

import (
	"bytes"
	"errors"
	"strings"
	"testing"
	"time"

	"encoding/json/v2"
)

func TestIntervalMarshalJSON(t *testing.T) {
	start := UnixNano(0)
	end := UnixNano(3_600_000_000_000) // +1h
	iv := mustInterval(t, start, end)
	b, err := json.Marshal(iv)
	if err != nil {
		t.Fatalf("Marshal error: %v", err)
	}
	want := `{"start":"1970-01-01T00:00:00Z","end":"1970-01-01T01:00:00Z"}`
	if string(b) != want {
		t.Errorf("got %s, want %s", b, want)
	}
}

func TestInterval_MarshalJSON_NoZone(t *testing.T) {
	iv := mustInterval(t, ivStart, ivEnd)
	b, err := json.Marshal(iv)
	if err != nil {
		t.Fatalf("MarshalJSON error: %v", err)
	}
	s := string(b)
	if strings.Contains(s, `"zone"`) {
		t.Errorf("JSON = %s, must not have zone field (Interval is zone-free)", s)
	}
}

func TestInterval_UnmarshalJSON_RoundTrip(t *testing.T) {
	orig := mustInterval(t, ivStart, ivEnd)
	b, err := json.Marshal(orig)
	if err != nil {
		t.Fatalf("MarshalJSON error: %v", err)
	}
	var decoded Interval
	if err := json.Unmarshal(b, &decoded); err != nil {
		t.Fatalf("UnmarshalJSON error: %v", err)
	}
	if !decoded.Start().Equal(orig.Start()) {
		t.Errorf("Start = %v, want %v", decoded.Start(), orig.Start())
	}
	if !decoded.End().Equal(orig.End()) {
		t.Errorf("End = %v, want %v", decoded.End(), orig.End())
	}
}

func TestIntervalUnmarshalJSON(t *testing.T) {
	var iv Interval
	input := `{"start":"1970-01-01T00:00:00Z","end":"1970-01-01T01:00:00Z"}`
	if err := json.Unmarshal([]byte(input), &iv); err != nil {
		t.Fatalf("Unmarshal error: %v", err)
	}
	start, err := iv.Start().UnixNano()
	if err != nil {
		t.Fatalf("start UnixNano() error = %v", err)
	}
	if start != 0 {
		t.Errorf("start = %d, want 0", start)
	}
	end, err := iv.End().UnixNano()
	if err != nil {
		t.Fatalf("end UnixNano() error = %v", err)
	}
	if end != 3_600_000_000_000 {
		t.Errorf("end = %d, want 3600000000000", end)
	}
}

func TestIntervalUnmarshalJSON_NormalizesOffsetInput(t *testing.T) {
	t.Parallel()

	var interval Interval
	input := []byte(`{"start":"1970-01-01T09:00:00+09:00","end":"1970-01-01T10:00:00+09:00"}`)
	if err := json.Unmarshal(input, &interval); err != nil {
		t.Fatalf("Unmarshal() error = %v", err)
	}
	if !interval.Start().Equal(UnixNano(0)) || !interval.End().Equal(UnixNano(int64(time.Hour))) {
		t.Fatalf("Unmarshal() = %v, want epoch through epoch+1h", interval)
	}
	got, err := json.Marshal(interval)
	if err != nil {
		t.Fatalf("Marshal() error = %v", err)
	}
	want := `{"start":"1970-01-01T00:00:00Z","end":"1970-01-01T01:00:00Z"}`
	if string(got) != want {
		t.Fatalf("Marshal() = %s, want %s", got, want)
	}
}

func TestIntervalJSONRoundTrip(t *testing.T) {
	start := UnixNano(1_000_000_007)
	end := UnixNano(2_000_000_009)
	orig := mustInterval(t, start, end)
	b, err := json.Marshal(orig)
	if err != nil {
		t.Fatalf("Marshal() error = %v", err)
	}
	var got Interval
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatalf("round-trip: %v", err)
	}
	if !orig.Start().Equal(got.Start()) || !orig.End().Equal(got.End()) {
		t.Errorf("round-trip mismatch: got %v, want %v", got, orig)
	}
	again, err := json.Marshal(got)
	if err != nil || !bytes.Equal(again, b) {
		t.Fatalf("second Marshal(%v) = %s, %v; want %s", got, again, err, b)
	}
}

func TestIntervalMarshalJSON_RejectsInvalidPrivateValues(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		iv   Interval
		want error
	}{
		{
			name: "reversed",
			iv:   Interval{start: mustUnixSeconds(t, 1), end: mustUnixSeconds(t, 0)},
			want: ErrIntervalReversed,
		},
		{
			name: "endpoint outside wire domain",
			iv: Interval{
				start: InstantFromStd(time.Date(10_000, time.January, 1, 0, 0, 0, 0, time.UTC)),
				end:   InstantFromStd(time.Date(10_000, time.January, 2, 0, 0, 0, 0, time.UTC)),
			},
			want: ErrOverflow,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, err := json.Marshal(tc.iv)
			if !errors.Is(err, tc.want) {
				t.Fatalf("Marshal() error = %v, want %v", err, tc.want)
			}
			var te *TimeError
			if !errors.As(err, &te) || te.Hint == "" {
				t.Fatalf("Marshal() error = %#v, want TimeError with hint", err)
			}
		})
	}
}

func TestIntervalUnmarshalJSON_Invalid(t *testing.T) {
	var iv Interval
	err := json.Unmarshal([]byte(`{}`), &iv)
	if err == nil {
		t.Error("expected error for missing start/end, got nil")
	}
}

func TestIntervalUnmarshalJSON_RejectsInvalidFields(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		json string
	}{
		{name: "invalid start", json: `{"start":"not-a-time","end":"1970-01-01T01:00:00Z"}`},
		{name: "invalid end", json: `{"start":"1970-01-01T00:00:00Z","end":"not-a-time"}`},
		{name: "end before start", json: `{"start":"1970-01-01T01:00:00Z","end":"1970-01-01T00:00:00Z"}`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var iv Interval
			err := json.Unmarshal([]byte(tc.json), &iv)
			if err == nil {
				t.Fatal("Unmarshal() error = nil, want error")
			}
		})
	}
}

func TestIntervalUnmarshalJSON_WrapsEndBeforeStartSentinel(t *testing.T) {
	t.Parallel()

	raw := []byte(`{"start":"1970-01-01T01:00:00Z","end":"1970-01-01T00:00:00Z"}`)
	var iv Interval
	err := json.Unmarshal(raw, &iv)
	if !errors.Is(err, ErrIntervalReversed) {
		t.Fatalf("Unmarshal() error = %v, want ErrIntervalReversed", err)
	}
	if strings.Contains(err.Error(), "gotime: ") {
		t.Errorf("Unmarshal() Error() = %q, must not include package prefix", err.Error())
	}
	if err.Error() != "json: cannot unmarshal into Go type gotime.Interval: interval end before start: interval end must not be before start" &&
		!strings.Contains(err.Error(), "interval end before start: interval end must not be before start") {
		t.Errorf("Unmarshal() Error() = %q, want descriptive TimeError text", err.Error())
	}
	var te *TimeError
	if !errors.As(err, &te) || te.Error() != "interval end before start: interval end must not be before start" {
		t.Errorf("TimeError.Error() = %v, want descriptive TimeError text", te)
	}
}
