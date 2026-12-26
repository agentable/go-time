package gotime

import (
	"errors"
	"math"
	"testing"
	"time"
)

func TestNewDate(t *testing.T) {
	d, err := NewDate(2026, time.March, 27)
	if err != nil {
		t.Fatalf("NewDate() error: %v", err)
	}
	if d.Year() != 2026 {
		t.Errorf("Year() = %d, want 2026", d.Year())
	}
	if d.Month() != time.March {
		t.Errorf("Month() = %v, want March", d.Month())
	}
	if d.Day() != 27 {
		t.Errorf("Day() = %d, want 27", d.Day())
	}
}

func TestNewDate_Invalid(t *testing.T) {
	if _, err := NewDate(2026, time.February, 29); err == nil {
		t.Fatal("NewDate(invalid leap day) error = nil, want error")
	}
}

func TestDateFromTime(t *testing.T) {
	loc := time.FixedZone("JST", 9*3600)
	ts := time.Date(2026, 3, 26, 23, 0, 0, 0, time.UTC).In(loc)
	d, err := DateFromStd(ts)
	if err != nil {
		t.Fatalf("DateFromStd() error = %v", err)
	}
	if d.Year() != 2026 || d.Month() != time.March || d.Day() != 27 {
		t.Errorf("DateFromStd() = %v, want 2026-03-27", d)
	}
}

func TestDateFromTime_RejectsYearOutsideCivilDomain(t *testing.T) {
	for _, year := range []int{-1, 10_000} {
		t.Run(time.Date(year, time.January, 1, 0, 0, 0, 0, time.UTC).Format("2006"), func(t *testing.T) {
			d, err := DateFromStd(time.Date(year, time.January, 1, 0, 0, 0, 0, time.UTC))
			if !d.IsZero() || !errors.Is(err, ErrOverflow) {
				t.Fatalf("DateFromStd(year %d) = %v, %v, want zero date and ErrOverflow", year, d, err)
			}
			var te *TimeError
			if !errors.As(err, &te) || te.Hint == "" {
				t.Fatalf("DateFromStd(year %d) error = %#v, want TimeError with hint", year, err)
			}
		})
	}
}

func TestDate_Equal(t *testing.T) {
	d1 := mustDate(2026, time.March, 27)
	d2 := mustDate(2026, time.March, 27)
	d3 := mustDate(2026, time.March, 28)
	if !d1.Equal(d2) {
		t.Error("same dates should be equal")
	}
	if d1.Equal(d3) {
		t.Error("different dates should not be equal")
	}
}

func TestDate_Before(t *testing.T) {
	d1 := mustDate(2026, time.March, 27)
	d2 := mustDate(2026, time.March, 28)
	if !d1.Before(d2) {
		t.Error("earlier date should be Before later date")
	}
	if d2.Before(d1) {
		t.Error("later date should not be Before earlier date")
	}
	if d1.Before(d1) {
		t.Error("date should not be Before itself")
	}
}

func TestDate_After(t *testing.T) {
	d1 := mustDate(2026, time.March, 27)
	d2 := mustDate(2026, time.March, 28)
	if !d2.After(d1) {
		t.Error("later date should be After earlier date")
	}
	if d1.After(d2) {
		t.Error("earlier date should not be After later date")
	}
}

func TestDate_BeforeAcrossMonths(t *testing.T) {
	jan := mustDate(2026, time.January, 31)
	feb := mustDate(2026, time.February, 1)
	if !jan.Before(feb) {
		t.Error("Jan 31 should be before Feb 1")
	}
}

func TestDate_BeforeAcrossYears(t *testing.T) {
	y2025 := mustDate(2025, time.December, 31)
	y2026 := mustDate(2026, time.January, 1)
	if !y2025.Before(y2026) {
		t.Error("2025-12-31 should be before 2026-01-01")
	}
}

func TestDate_IsZero(t *testing.T) {
	var d Date
	if !d.IsZero() {
		t.Error("zero Date should be zero")
	}
	if mustDate(2026, time.March, 27).IsZero() {
		t.Error("non-zero Date should not be zero")
	}
}

func TestDate_Add(t *testing.T) {
	tests := []struct {
		name string
		d    Date
		days int32
		want Date
	}{
		{"add 3 days", mustDate(2026, time.March, 27), 3, mustDate(2026, time.March, 30)},
		{"subtract 1 day", mustDate(2026, time.March, 27), -1, mustDate(2026, time.March, 26)},
		{"add 0 days", mustDate(2026, time.March, 27), 0, mustDate(2026, time.March, 27)},
		{"month boundary", mustDate(2026, time.March, 31), 1, mustDate(2026, time.April, 1)},
		{"year boundary", mustDate(2026, time.December, 31), 1, mustDate(2027, time.January, 1)},
	}
	for _, tc := range tests {
		got, err := tc.d.Add(Days(tc.days))
		if err != nil {
			t.Fatalf("%s: Add(Days(%v)) error = %v", tc.name, tc.days, err)
		}
		if !got.Equal(tc.want) {
			t.Errorf("%s: Add(Days(%v)) = %v, want %v", tc.name, tc.days, got, tc.want)
		}
	}
}

func TestDate_AddRejectsOutOfDomainResult(t *testing.T) {
	tests := []struct {
		name string
		date Date
		add  Period
		want error
	}{
		{
			name: "below minimum",
			date: mustDate(0, time.January, 1),
			add:  Days(-1),
			want: ErrOverflow,
		},
		{
			name: "above maximum",
			date: mustDate(9999, time.December, 31),
			add:  Days(1),
			want: ErrOverflow,
		},
		{
			name: "max int32 days overflow",
			date: mustDate(2026, time.January, 15),
			add:  Days(math.MaxInt32),
			want: ErrOverflow,
		},
		{
			name: "min int32 days overflow",
			date: mustDate(2026, time.January, 15),
			add:  Days(math.MinInt32),
			want: ErrOverflow,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := tc.date.Add(tc.add)
			if !errors.Is(err, tc.want) {
				t.Fatalf("Date.Add(%v) error = %v, want %v", tc.add, err, tc.want)
			}
			var te *TimeError
			if !errors.As(err, &te) || te.Hint == "" {
				t.Fatalf("Date.Add(%v) error = %#v, want TimeError with hint", tc.add, err)
			}
		})
	}
}

func TestDate_AddMixedSignBoundary(t *testing.T) {
	tests := []struct {
		name string
		date Date
		add  Period
		want Date
	}{
		{
			name: "9999-12-01 +1M -31D stays in domain",
			date: mustDate(9999, time.December, 1),
			add:  Period{Months: 1, Days: -31},
			want: mustDate(9999, time.December, 1),
		},
		{
			name: "0000-01-01 -1M +31D stays in domain",
			date: mustDate(0, time.January, 1),
			add:  Period{Months: -1, Days: 31},
			want: mustDate(0, time.January, 1),
		},
		{
			name: "9999-12-31 +1Y -366D stays in domain (year 10000 leap)",
			date: mustDate(9999, time.December, 31),
			add:  Period{Years: 1, Days: -366},
			want: mustDate(9999, time.December, 31),
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := tc.date.Add(tc.add)
			if err != nil {
				t.Fatalf("Add(%v) error = %v, want %v", tc.add, err, tc.want)
			}
			if !got.Equal(tc.want) {
				t.Errorf("Add(%v) = %v, want %v", tc.add, got, tc.want)
			}
		})
	}
}

func TestDate_Compare(t *testing.T) {
	d1 := mustDate(2026, time.March, 27)
	d2 := mustDate(2026, time.March, 28)
	d3 := mustDate(2026, time.March, 27)

	if d1.Compare(d2) != -1 {
		t.Errorf("Compare(later) = %d, want -1", d1.Compare(d2))
	}
	if d2.Compare(d1) != 1 {
		t.Errorf("Compare(earlier) = %d, want 1", d2.Compare(d1))
	}
	if d1.Compare(d3) != 0 {
		t.Errorf("Compare(equal) = %d, want 0", d1.Compare(d3))
	}
}

func TestDate_Compare_ConsistentWithBeforeAfter(t *testing.T) {
	d1 := mustDate(2026, time.March, 27)
	d2 := mustDate(2026, time.March, 28)
	d1copy := mustDate(2026, time.March, 27)

	if (d1.Compare(d2) < 0) != d1.Before(d2) {
		t.Error("Compare < 0 should match Before")
	}
	if (d1.Compare(d2) > 0) != d1.After(d2) {
		t.Error("Compare > 0 should match After")
	}
	if (d1.Compare(d1copy) == 0) != d1.Equal(d1copy) {
		t.Error("Compare == 0 should match Equal")
	}
}

func TestDate_String(t *testing.T) {
	d := mustDate(2026, time.March, 27)
	if d.String() != "2026-03-27" {
		t.Errorf("String() = %q, want %q", d.String(), "2026-03-27")
	}
}

func TestDate_ZeroValueIs0001Jan01(t *testing.T) {
	var d Date
	if !d.IsZero() {
		t.Error("Date{}.IsZero() = false, want true")
	}
	if d.String() != "0001-01-01" {
		t.Errorf("Date{}.String() = %q, want 0001-01-01", d.String())
	}
	if !d.Equal(DateTime{}.Date()) {
		t.Errorf("Date{} = %v, want equal to DateTime{}.Date() = %v", d, DateTime{}.Date())
	}
	if d.Weekday() != time.Monday {
		t.Errorf("Date{}.Weekday() = %v, want Monday", d.Weekday())
	}
	if d.YearDay() != 1 || d.DaysInMonth() != 31 {
		t.Errorf("Date{} YearDay=%d DaysInMonth=%d, want 1 and 31", d.YearDay(), d.DaysInMonth())
	}
	y, w := d.ISOWeek()
	if y != 1 || w != 1 {
		t.Errorf("Date{}.ISOWeek() = (%d, %d), want (1, 1)", y, w)
	}
	y0 := mustDate(0, time.January, 1)
	if y0.IsZero() {
		t.Error("0000-01-01 should not be IsZero()")
	}
}

func TestDate_Weekday(t *testing.T) {
	tests := []struct {
		date Date
		want time.Weekday
	}{
		{mustDate(2026, time.March, 27), time.Friday},
		{mustDate(2026, time.January, 1), time.Thursday},
		{mustDate(2024, time.February, 29), time.Thursday}, // leap day
		{mustDate(2026, time.April, 5), time.Sunday},
		{mustDate(0, time.January, 1), time.Saturday},
		{mustDate(9999, time.December, 31), time.Friday},
	}
	for _, tc := range tests {
		if got := tc.date.Weekday(); got != tc.want {
			t.Errorf("%v.Weekday() = %v, want %v", tc.date, got, tc.want)
		}
	}
}

func TestDate_ISOWeek(t *testing.T) {
	tests := []struct {
		date     Date
		wantYear int
		wantWeek int
	}{
		{mustDate(2026, time.January, 1), 2026, 1},
		{mustDate(2025, time.December, 29), 2026, 1},
		{mustDate(2020, time.December, 31), 2020, 53},
		{mustDate(2021, time.January, 1), 2020, 53},
		{mustDate(0, time.January, 1), -1, 52},
	}
	for _, tc := range tests {
		year, week := tc.date.ISOWeek()
		if year != tc.wantYear || week != tc.wantWeek {
			t.Errorf("%v.ISOWeek() = (%d, %d), want (%d, %d)", tc.date, year, week, tc.wantYear, tc.wantWeek)
		}
	}
}

func TestDate_CalendarQueriesMatchStdlib(t *testing.T) {
	t.Parallel()
	years := []int{0, 1, 4, 100, 400, 1900, 1970, 1999, 2000, 2004, 2015, 2020, 2021, 2024, 2025, 2026, 2099, 2100, 9998, 9999}
	for _, y := range years {
		for _, m := range []time.Month{time.January, time.February, time.March, time.June, time.December} {
			for _, day := range []int{1, 2, 3, 4, 15, daysInMonth(int64(y), m) - 1, daysInMonth(int64(y), m)} {
				if day < 1 {
					continue
				}
				d := mustDate(y, m, day)
				std := time.Date(y, m, day, 0, 0, 0, 0, time.UTC)
				if got, want := d.Weekday(), std.Weekday(); got != want {
					t.Fatalf("%s Weekday() = %v, want %v", d, got, want)
				}
				if got, want := d.YearDay(), std.YearDay(); got != want {
					t.Fatalf("%s YearDay() = %d, want %d", d, got, want)
				}
				gotY, gotW := d.ISOWeek()
				wantY, wantW := std.ISOWeek()
				if gotY != wantY || gotW != wantW {
					t.Fatalf("%s ISOWeek() = (%d,%d), want (%d,%d)", d, gotY, gotW, wantY, wantW)
				}
			}
		}
	}
}

func TestDate_YearDay(t *testing.T) {
	tests := []struct {
		date Date
		want int
	}{
		{mustDate(2026, time.January, 1), 1},
		{mustDate(2026, time.December, 31), 365},
		{mustDate(2024, time.December, 31), 366},
	}
	for _, tc := range tests {
		if got := tc.date.YearDay(); got != tc.want {
			t.Errorf("%v.YearDay() = %d, want %d", tc.date, got, tc.want)
		}
	}
}

func TestDate_DaysInMonth(t *testing.T) {
	tests := []struct {
		date Date
		want int
	}{
		{mustDate(2026, time.January, 15), 31},
		{mustDate(2026, time.February, 1), 28},
		{mustDate(2024, time.February, 1), 29}, // leap year
		{mustDate(2026, time.April, 10), 30},
	}
	for _, tc := range tests {
		if got := tc.date.DaysInMonth(); got != tc.want {
			t.Errorf("%v.DaysInMonth() = %d, want %d", tc.date, got, tc.want)
		}
	}
}

func TestDate_IsLeapYear(t *testing.T) {
	tests := []struct {
		year int
		want bool
	}{
		{2024, true},  // divisible by 4
		{2026, false}, // not divisible by 4
		{1900, false}, // divisible by 100 but not 400
		{2000, true},  // divisible by 400
		{0, true},     // year zero is in the supported civil domain
	}
	for _, tc := range tests {
		d := mustDate(tc.year, time.January, 1)
		if got := d.IsLeapYear(); got != tc.want {
			t.Errorf("year %d: IsLeapYear() = %v, want %v", tc.year, got, tc.want)
		}
	}
}

func TestDate_StringLeadingZeros(t *testing.T) {
	d := mustDate(2026, time.January, 5)
	if d.String() != "2026-01-05" {
		t.Errorf("String() = %q, want %q", d.String(), "2026-01-05")
	}
}

func TestDate_Add_NegatedPeriod(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		d    Date
		p    Period
		want Date
	}{
		{name: "days", d: mustDate(2026, time.March, 27), p: Days(3), want: mustDate(2026, time.March, 24)},
		{name: "month clamps end of month", d: mustDate(2026, time.March, 31), p: Months(1), want: mustDate(2026, time.February, 28)},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			negated, err := tc.p.Negate()
			if err != nil {
				t.Fatalf("Negate() error = %v", err)
			}
			got, err := tc.d.Add(negated)
			if err != nil {
				t.Fatalf("Add(%v.Negate()) error = %v", tc.p, err)
			}
			if !got.Equal(tc.want) {
				t.Errorf("Add(%v.Negate()) = %v, want %v", tc.p, got, tc.want)
			}
		})
	}
}

func TestDate_DaysUntil(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		d     Date
		other Date
		want  int
	}{
		{name: "same date", d: mustDate(2026, time.March, 27), other: mustDate(2026, time.March, 27), want: 0},
		{name: "end of month to clamp target", d: mustDate(2026, time.January, 31), other: mustDate(2026, time.February, 28), want: 28},
		{name: "across leap day", d: mustDate(2024, time.February, 28), other: mustDate(2024, time.March, 1), want: 2},
		{name: "negative", d: mustDate(2026, time.March, 1), other: mustDate(2026, time.January, 31), want: -29},
		{name: "large civil range", d: mustDate(1, time.January, 1), other: mustDate(9999, time.December, 31), want: 3652058},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := tc.d.DaysUntil(tc.other)
			if got != tc.want {
				t.Errorf("DaysUntil() = %d, want %d", got, tc.want)
			}
			reverse := tc.other.DaysUntil(tc.d)
			if reverse != -tc.want {
				t.Errorf("reverse DaysUntil() = %d, want %d", reverse, -tc.want)
			}
		})
	}
}
