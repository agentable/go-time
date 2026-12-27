package gotime

import (
	"errors"
	"testing"
	"time"
)

func TestCivilProjectionChecksYearBeforeNarrowing(t *testing.T) {
	t.Parallel()

	// These dates are 10,737,418 complete Gregorian cycles either side of
	// 1970. Their years narrow to 1874 and 2066 on a 32-bit platform.
	const seconds = 10_737_418 * 146_097 * 86_400
	for _, s := range []int64{seconds, -seconds} {
		stamp := time.Unix(s, 0).UTC()
		if d, err := DateFromStd(stamp); !errors.Is(err, ErrOverflow) || !d.IsZero() {
			t.Errorf("DateFromStd at %d = %v, %v, want zero and ErrOverflow", s, d, err)
		}
		if dt, err := DateTimeFromStd(stamp, UTC()); !errors.Is(err, ErrOverflow) || !dt.IsZero() {
			t.Errorf("DateTimeFromStd at %d = %v, %v, want zero and ErrOverflow", s, dt, err)
		}
		if dt, err := InstantFromStd(stamp).In(UTC()); !errors.Is(err, ErrOverflow) || !dt.IsZero() {
			t.Errorf("Instant.In at %d = %v, %v, want zero and ErrOverflow", s, dt, err)
		}
	}
}

func TestCivilProjectionUsesLocalDayAtYearLimits(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		utc    time.Time
		offset int
		want   string
	}{
		{time.Date(-1, 12, 31, 23, 59, 59, 0, time.UTC), 1, "0000-01-01"},
		{time.Date(10000, 1, 1, 0, 0, 0, 999999999, time.UTC), -1, "9999-12-31"},
	} {
		d, err := DateFromStd(tc.utc.In(time.FixedZone("edge", tc.offset)))
		if err != nil || d.String() != tc.want {
			t.Errorf("DateFromStd(%v, offset %d) = %v, %v, want %s", tc.utc, tc.offset, d, err, tc.want)
		}
	}
}
