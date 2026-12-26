package gotime

import (
	"errors"
	"math"
	"testing"
	"time"
)

func TestDuration_Constants(t *testing.T) {
	if Nanosecond != 1 {
		t.Errorf("Nanosecond = %d, want 1", int64(Nanosecond))
	}
	if Microsecond != 1000*Nanosecond {
		t.Errorf("Microsecond mismatch")
	}
	if Millisecond != 1000*Microsecond {
		t.Errorf("Millisecond mismatch")
	}
	if Second != 1000*Millisecond {
		t.Errorf("Second mismatch")
	}
	if Minute != 60*Second {
		t.Errorf("Minute mismatch")
	}
	if Hour != 60*Minute {
		t.Errorf("Hour mismatch")
	}
}

func TestDuration_ConstArithmetic(t *testing.T) {
	d := 5 * Minute
	if d.Std() != 5*time.Minute {
		t.Errorf("5*Minute = %v, want 5m", d.Std())
	}
	d2 := 2 * Hour
	if d2.Hours() != 2.0 {
		t.Errorf("2*Hour.Hours() = %v, want 2.0", d2.Hours())
	}
}

func TestDuration_UnitConversions(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		d            Duration
		milliseconds int64
		seconds      float64
	}{
		{
			name:         "positive fractional second truncates milliseconds",
			d:            1500*Millisecond + 999*Microsecond,
			milliseconds: 1500,
			seconds:      1.500999,
		},
		{
			name:         "negative fractional second truncates milliseconds toward zero",
			d:            -(1500*Millisecond + 500*Microsecond),
			milliseconds: -1500,
			seconds:      -1.5005,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := tc.d.Milliseconds(); got != tc.milliseconds {
				t.Errorf("Milliseconds() = %d, want %d", got, tc.milliseconds)
			}
			if got := tc.d.Seconds(); math.Abs(got-tc.seconds) > 1e-12 {
				t.Errorf("Seconds() = %v, want %v", got, tc.seconds)
			}
		})
	}
}

func TestDuration_IsZero(t *testing.T) {
	if !Duration(0).IsZero() {
		t.Error("Duration(0).IsZero() should be true")
	}
	if (5 * Minute).IsZero() {
		t.Error("5*Minute.IsZero() should be false")
	}
}

func TestDuration_IsNegative(t *testing.T) {
	if !(-1 * Minute).IsNegative() {
		t.Error("-1*Minute.IsNegative() should be true")
	}
	if (5 * Minute).IsNegative() {
		t.Error("5*Minute.IsNegative() should be false")
	}
	if Duration(0).IsNegative() {
		t.Error("Duration(0).IsNegative() should be false")
	}
}

func TestDuration_Abs(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ d, want Duration }{
		{0, 0},
		{-5 * Minute, 5 * Minute},
		{5 * Minute, 5 * Minute},
		{math.MinInt64 + 1, math.MaxInt64},
		{math.MaxInt64, math.MaxInt64},
	} {
		if got, err := tc.d.Abs(); err != nil || got != tc.want {
			t.Errorf("(%v).Abs() = %v, %v; want %v", tc.d, got, err, tc.want)
		}
	}
}

func TestDuration_AbsRejectsOverflow(t *testing.T) {
	t.Parallel()

	a, b := UnixNano(math.MinInt64), UnixNano(0)
	d, err := a.Sub(b)
	if err != nil || d != math.MinInt64 {
		t.Fatalf("a.Sub(b) = %v, %v, want minimum duration", d, err)
	}
	got, err := d.Abs()
	var detail *TimeError
	if got != 0 || !errors.Is(err, ErrOverflow) || !errors.As(err, &detail) || detail.Hint == "" {
		t.Fatalf("minimum duration Abs() = %v, %v, want zero and ErrOverflow with hint", got, err)
	}
	if _, err := b.Sub(a); !errors.Is(err, ErrOverflow) {
		t.Fatalf("b.Sub(a) error = %v, want ErrOverflow", err)
	}
}

func TestDuration_String(t *testing.T) {
	tests := []struct {
		d    Duration
		want string
	}{
		{Duration(0), "PT0S"},
		{1 * Hour, "PT1H"},
		{90 * Minute, "PT1H30M"},
		{45 * Minute, "PT45M"},
		{30 * Second, "PT30S"},
		{Nanosecond, "PT0.000000001S"},
		{Microsecond, "PT0.000001S"},
		{Millisecond, "PT0.001S"},
		{Second + Nanosecond, "PT1.000000001S"},
		{-30 * Minute, "-PT30M"},
		{-Nanosecond, "-PT0.000000001S"},
		{2*Hour + 15*Minute, "PT2H15M"},
		{Duration(math.MinInt64), "-PT2562047H47M16.854775808S"},
		{Duration(math.MaxInt64), "PT2562047H47M16.854775807S"},
	}
	for _, tc := range tests {
		if got := tc.d.String(); got != tc.want {
			t.Errorf("(%d).String() = %q, want %q", int64(tc.d), got, tc.want)
		}
	}
}

func TestDuration_Std_RoundTrip(t *testing.T) {
	d := 90 * Minute
	std := d.Std()
	if std != 90*time.Minute {
		t.Errorf("Std() = %v, want 90m", std)
	}
	back := Duration(std)
	if back != d {
		t.Errorf("round trip mismatch: %v vs %v", back, d)
	}
}

func TestDuration_UnitProjectionMatchesStdlib(t *testing.T) {
	for _, d := range []Duration{0, 9007199999999999, -9007199999999999, 1, -1, 1500*Microsecond + 999*Nanosecond, Duration(math.MaxInt64), Duration(math.MinInt64)} {
		if d.Microseconds() != d.Std().Microseconds() || d.Milliseconds() != d.Std().Milliseconds() || d.Seconds() != d.Std().Seconds() || d.Minutes() != d.Std().Minutes() || d.Hours() != d.Std().Hours() {
			t.Errorf("unit projection differs from stdlib for %d nanoseconds", d.Nanoseconds())
		}
	}
}
