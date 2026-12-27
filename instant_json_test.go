package gotime

import (
	"bytes"
	"encoding/binary"
	"errors"
	"strconv"
	"testing"
	"time"

	"encoding/json/v2"
)

func TestInstantMarshalJSON(t *testing.T) {
	i := UnixNano(0)
	b, err := json.Marshal(i)
	if err != nil {
		t.Fatalf("Marshal error: %v", err)
	}
	want := `"1970-01-01T00:00:00Z"`
	if string(b) != want {
		t.Errorf("got %s, want %s", b, want)
	}
}

func TestInstantUnmarshalJSON(t *testing.T) {
	var i Instant
	if err := json.Unmarshal([]byte(`"1970-01-01T00:00:00Z"`), &i); err != nil {
		t.Fatalf("Unmarshal error: %v", err)
	}
	got, err := i.UnixNano()
	if err != nil {
		t.Fatalf("UnixNano() error = %v", err)
	}
	if got != 0 {
		t.Errorf("got UnixNano=%d, want 0", got)
	}
}

func TestInstantUnmarshalJSON_NormalizesOffsetInput(t *testing.T) {
	t.Parallel()

	var instant Instant
	input := []byte(`"1970-01-01T09:00:00+09:00"`)
	if err := json.Unmarshal(input, &instant); err != nil {
		t.Fatalf("Unmarshal() error = %v", err)
	}
	if !instant.Equal(UnixNano(0)) {
		t.Fatalf("Unmarshal() = %v, want Unix epoch", instant)
	}
	got, err := json.Marshal(instant)
	if err != nil {
		t.Fatalf("Marshal() error = %v", err)
	}
	want := `"1970-01-01T00:00:00Z"`
	if string(got) != want {
		t.Fatalf("Marshal() = %s, want %s", got, want)
	}
}

func TestInstantJSONRoundTrip(t *testing.T) {
	orig := UnixNano(1_000_000_007) // nanosecond precision
	b, err := json.Marshal(orig)
	if err != nil {
		t.Fatalf("Marshal() error = %v", err)
	}
	var got Instant
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatalf("round-trip: %v", err)
	}
	if !orig.Equal(got) {
		t.Errorf("round-trip mismatch: got %v, want %v", got, orig)
	}
	again, err := json.Marshal(got)
	if err != nil {
		t.Fatalf("second Marshal() error = %v", err)
	}
	if !bytes.Equal(again, b) {
		t.Fatalf("Marshal -> Unmarshal -> Marshal = %s, want %s", again, b)
	}
}

func TestInstantValidateWireUTCYears(t *testing.T) {
	t.Parallel()
	first := time.Date(0, 1, 1, 0, 0, 0, 0, time.UTC)
	last := time.Date(9999, 12, 31, 23, 59, 59, 999999999, time.UTC)
	west := time.FixedZone("west", -3601)
	east := time.FixedZone("east", 3601)
	for _, tc := range []struct {
		native time.Time
		want   string
	}{
		{time.Time{}, `"0001-01-01T00:00:00Z"`},
		{first.In(west), `"0000-01-01T00:00:00Z"`},
		{last.In(east), `"9999-12-31T23:59:59.999999999Z"`},
	} {
		i := InstantFromStd(tc.native)
		if err := i.validateWire(); err != nil {
			t.Fatalf("ValidateWire(%v) = %v", tc.native, err)
		}
		if got, err := json.Marshal(i); err != nil || string(got) != tc.want {
			t.Fatalf("Marshal(%v) = %s, %v, want %s", tc.native, got, err, tc.want)
		}
	}
	for _, native := range []time.Time{first.Add(-time.Nanosecond).In(east), last.Add(time.Nanosecond).In(west)} {
		i := InstantFromStd(native)
		_, marshalErr := json.Marshal(i)
		for _, err := range []error{i.validateWire(), marshalErr} {
			var detail *TimeError
			if !errors.Is(err, ErrOverflow) || !errors.As(err, &detail) || detail.Code != CodeOverflow || detail.Hint == "" {
				t.Fatalf("UTC year %d: got %v, want ErrOverflow with hint", i.Std().Year(), err)
			}
			if want := "year=" + strconv.Itoa(i.Std().Year()); detail.Input != want {
				t.Errorf("encoding error input = %q, want %q", detail.Input, want)
			}
		}
	}
}

func TestInstantMarshalJSON_RejectsOutOfRangeNanoseconds(t *testing.T) {
	t.Parallel()

	data, err := (time.Time{}).MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	// The binary encoding stores nanoseconds after the version byte and seconds.
	binary.BigEndian.PutUint32(data[9:13], 1_000_000_000)
	var native time.Time
	if err := native.UnmarshalBinary(data); err != nil || native.Nanosecond() < 1_000_000_000 {
		t.Skip("time.Time.UnmarshalBinary did not preserve out-of-range nanoseconds")
	}
	i := InstantFromStd(native)
	_, marshalErr := json.Marshal(i)
	for _, err := range []error{i.validateWire(), marshalErr} {
		var detail *TimeError
		if !errors.Is(err, ErrInvalidFormat) || !errors.As(err, &detail) || detail.Code != CodeInvalidFormat || detail.Hint == "" {
			t.Fatalf("nanoseconds %d: got %v, want ErrInvalidFormat with hint", native.Nanosecond(), err)
		}
	}
}

func BenchmarkInstantValidateWire(b *testing.B) {
	native := time.Date(2026, 10, 21, 9, 30, 1, 123456789, time.UTC)
	b.ReportAllocs()
	for b.Loop() {
		if err := InstantFromStd(native).validateWire(); err != nil {
			b.Fatal(err)
		}
	}
}

func TestInstantUnmarshalJSON_Invalid(t *testing.T) {
	var i Instant
	err := json.Unmarshal([]byte(`"not-a-time"`), &i)
	if err == nil {
		t.Error("expected error for invalid instant, got nil")
	}
}
