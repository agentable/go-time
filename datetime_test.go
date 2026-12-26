package gotime

import (
	"encoding/json/v2"
	"errors"
	"strings"
	"testing"
	"time"
)

func testZoneTokyo() Zone   { return MustLoadZone("Asia/Tokyo") }
func testZoneNewYork() Zone { return MustLoadZone("America/New_York") }

func makeDateTime(year int, month time.Month, day, hour, min, sec int, z Zone) DateTime {
	d := mustDate(year, month, day)
	ct := mustTime(hour, min, sec)
	return mustDateTime(d, ct, z)
}

func TestNewDateTime_Components(t *testing.T) {
	d := mustDate(2026, time.March, 27)
	ct := mustTime(13, 0, 0)
	dt, err := NewDateTime(d, ct, testZoneTokyo())
	if err != nil {
		t.Fatalf("NewDateTime() error: %v", err)
	}

	if !dt.Date().Equal(d) {
		t.Errorf("Date() = %v, want %v", dt.Date(), d)
	}
	if !dt.Time().Equal(ct) {
		t.Errorf("Time() = %v, want %v", dt.Time(), ct)
	}
	if !dt.Zone().Equal(testZoneTokyo()) {
		t.Errorf("Zone() = %v, want Tokyo", dt.Zone())
	}
}

func TestNewDateTime_NonexistentLocalTime(t *testing.T) {
	d := mustDate(2026, time.March, 8)
	ct := mustTime(2, 30, 0)
	if _, err := NewDateTime(d, ct, testZoneNewYork()); err == nil {
		t.Fatal("NewDateTime(nonexistent local time) error = nil, want error")
	}
}

func TestNewDateTime_DuplicateLocalTime(t *testing.T) {
	d := mustDate(2026, time.November, 1)
	ct := mustTime(1, 30, 0)
	if _, err := NewDateTime(d, ct, testZoneNewYork()); err == nil {
		t.Fatal("NewDateTime(duplicate local time) error = nil, want error")
	}
}

func TestNewDateTime_DuplicateLocalTime_NonHourDSTTransition(t *testing.T) {
	d := mustDate(2026, time.April, 5)
	ct := mustTime(1, 45, 0)
	z := MustLoadZone("Australia/Lord_Howe")
	_, err := NewDateTime(d, ct, z)
	if !errors.Is(err, ErrDuplicateTime) {
		t.Fatalf("NewDateTime(non-hour duplicate local time) error = %v, want ErrDuplicateTime", err)
	}
}

func TestNewDateTime_NonexistentLocalDate(t *testing.T) {
	d := mustDate(2011, time.December, 30)
	ct := mustTime(12, 0, 0)
	z := MustLoadZone("Pacific/Apia")
	_, err := NewDateTime(d, ct, z)
	if !errors.Is(err, ErrNonexistentTime) {
		t.Fatalf("NewDateTime(skipped local date) error = %v, want ErrNonexistentTime", err)
	}
}

func TestDateTimeFromTime_RoundTrip(t *testing.T) {
	ts := time.Date(2026, 3, 27, 13, 0, 0, 0, testZoneTokyo().Location())
	dt, err := DateTimeFromStd(ts, testZoneTokyo())
	if err != nil {
		t.Fatalf("DateTimeFromStd() error = %v", err)
	}

	want := InstantFromStd(ts)
	if !dt.Instant().Equal(want) {
		t.Errorf("Instant() round-trip failed: got %v, want %v", dt.Instant(), want)
	}
}

func TestDateTimeFromTime_RejectsProjectedYearOutsideCivilDomain(t *testing.T) {
	tests := []struct {
		name string
		t    time.Time
		zone Zone
	}{
		{
			name: "below minimum after westward projection",
			t:    time.Date(0, time.January, 1, 0, 0, 0, 0, time.UTC),
			zone: testZoneNewYork(),
		},
		{
			name: "above maximum after eastward projection",
			t:    time.Date(9999, time.December, 31, 23, 59, 59, 0, time.UTC),
			zone: testZoneTokyo(),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := DateTimeFromStd(tc.t, tc.zone)
			if !errors.Is(err, ErrOverflow) {
				t.Fatalf("DateTimeFromStd(%v, %v) error = %v, want ErrOverflow", tc.t, tc.zone, err)
			}
			var te *TimeError
			if !errors.As(err, &te) || te.Hint == "" {
				t.Fatalf("DateTimeFromStd(%v, %v) error = %#v, want TimeError with hint", tc.t, tc.zone, err)
			}
		})
	}
}

func TestDateTime_Instant_In_RoundTrip(t *testing.T) {
	dt := makeDateTime(2026, time.March, 27, 13, 0, 0, testZoneTokyo())
	roundTripped := mustInstantIn(t, dt.Instant(), testZoneTokyo())
	if !roundTripped.Equal(dt) {
		t.Errorf("Instant().In(zone) round-trip failed: got %v, want %v", roundTripped, dt)
	}
}

func TestDateTime_In_SameMoment(t *testing.T) {
	dt := makeDateTime(2026, time.March, 27, 13, 0, 0, testZoneTokyo())
	dtUTC := mustDateTimeIn(t, dt, UTC())

	if !dtUTC.Instant().Equal(dt.Instant()) {
		t.Error("In(UTC).Instant() should equal original Instant()")
	}
	if !dtUTC.Zone().Equal(UTC()) {
		t.Errorf("after In(UTC), Zone() = %v, want UTC", dtUTC.Zone())
	}
}

func TestDateTime_In_ChangesZone(t *testing.T) {
	dt := makeDateTime(2026, time.March, 27, 13, 0, 0, testZoneTokyo())
	dtNY := mustDateTimeIn(t, dt, testZoneNewYork())
	if !dtNY.Zone().Equal(testZoneNewYork()) {
		t.Errorf("Zone after In(NY) = %v, want New_York", dtNY.Zone())
	}
}

func TestDateTime_InRejectsProjectedYearOutsideCivilDomain(t *testing.T) {
	tests := []struct {
		name string
		dt   DateTime
		zone Zone
	}{
		{
			name: "below minimum after westward projection",
			dt:   makeDateTime(0, time.January, 1, 0, 0, 0, UTC()),
			zone: testZoneNewYork(),
		},
		{
			name: "above maximum after eastward projection",
			dt:   makeDateTime(9999, time.December, 31, 23, 59, 59, UTC()),
			zone: testZoneTokyo(),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := tc.dt.In(tc.zone)
			if !errors.Is(err, ErrOverflow) {
				t.Fatalf("DateTime.In(%v) error = %v, want ErrOverflow", tc.zone, err)
			}
		})
	}
}

func TestDateTime_Add_Sub(t *testing.T) {
	dt := makeDateTime(2026, time.March, 27, 13, 0, 0, testZoneTokyo())
	dt2 := mustDateTimeAdd(t, dt, 2*Hour)
	got, err := dt2.Sub(dt)
	if err != nil {
		t.Fatalf("Add(2*Hour).Sub() error = %v", err)
	}
	if got.Hours() != 2.0 {
		t.Errorf("Add(2*Hour).Sub() = %v hours, want 2.0", got.Hours())
	}
}

func TestDateTime_AddRejectsCivilDomainOverflow(t *testing.T) {
	maxDate := mustDate(9999, time.December, 31)
	maxClock := mustTimeNanos(23, 59, 59, 999_999_999)
	maxDateTime := mustDateTime(maxDate, maxClock, UTC())
	tests := []struct {
		name string
		dt   DateTime
		add  Duration
	}{
		{
			name: "below minimum",
			dt:   makeDateTime(0, time.January, 1, 0, 0, 0, UTC()),
			add:  -Nanosecond,
		},
		{
			name: "above maximum",
			dt:   maxDateTime,
			add:  Nanosecond,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := tc.dt.Add(tc.add)
			if !errors.Is(err, ErrOverflow) {
				t.Fatalf("DateTime.Add(%v) error = %v, want ErrOverflow", tc.add, err)
			}
		})
	}
}

func TestDateTime_AddZeroPreservesCivilBoundary(t *testing.T) {
	dt := makeDateTime(0, time.January, 1, 0, 0, 0, UTC())
	got, err := dt.Add(0)
	if err != nil {
		t.Fatalf("DateTime.Add(0) error = %v", err)
	}
	if !got.Equal(dt) || !got.Zone().Equal(dt.Zone()) || !got.Time().Equal(dt.Time()) {
		t.Fatalf("DateTime.Add(0) = %v, want exact boundary value %v", got, dt)
	}
}

func TestDateTime_Sub_Negative(t *testing.T) {
	dt := makeDateTime(2026, time.March, 27, 13, 0, 0, testZoneTokyo())
	dt2 := mustDateTimeAdd(t, dt, -30*Minute)
	got, err := dt2.Sub(dt)
	if err != nil {
		t.Fatalf("Add(-30*Minute).Sub() error = %v", err)
	}
	if got.Minutes() != -30.0 {
		t.Errorf("Add(-30*Minute).Sub() = %v minutes, want -30.0", got.Minutes())
	}
}

func TestDateTime_SubRejectsOverflow(t *testing.T) {
	t.Parallel()

	start := makeDateTime(0, time.January, 1, 0, 0, 0, UTC())
	end := makeDateTime(9999, time.December, 31, 23, 59, 59, UTC())
	_, err := end.Sub(start)
	if !errors.Is(err, ErrOverflow) {
		t.Fatalf("Sub() error = %v, want ErrOverflow", err)
	}
}

func TestDateTime_BeforeAfter(t *testing.T) {
	dt1 := makeDateTime(2026, time.March, 27, 9, 0, 0, testZoneTokyo())
	dt2 := makeDateTime(2026, time.March, 27, 18, 0, 0, testZoneTokyo())

	if !dt1.Before(dt2) {
		t.Error("earlier datetime should be Before later")
	}
	if !dt2.After(dt1) {
		t.Error("later datetime should be After earlier")
	}
}

func TestDateTime_Equal_AcrossZones(t *testing.T) {
	// Same absolute moment, different zones
	dt1 := makeDateTime(2026, time.March, 27, 13, 0, 0, testZoneTokyo()) // UTC+9 → 04:00 UTC
	dt2 := mustDateTimeIn(t, dt1, UTC())
	if !dt1.Equal(dt2) {
		t.Error("same absolute moment in different zones should be Equal")
	}
}

func TestDateTime_Compare(t *testing.T) {
	dt := makeDateTime(2026, time.March, 27, 13, 0, 0, testZoneTokyo())
	dtCopy := makeDateTime(2026, time.March, 27, 13, 0, 0, testZoneTokyo())
	if dt.Compare(dtCopy) != 0 {
		t.Errorf("Compare(equal) = %d, want 0", dt.Compare(dtCopy))
	}

	earlier := makeDateTime(2026, time.March, 27, 12, 0, 0, testZoneTokyo())
	if dt.Compare(earlier) != 1 {
		t.Errorf("Compare(earlier) = %d, want 1", dt.Compare(earlier))
	}
	if earlier.Compare(dt) != -1 {
		t.Errorf("earlier.Compare(later) = %d, want -1", earlier.Compare(dt))
	}
}

func TestDateTime_IsZero(t *testing.T) {
	var dt DateTime
	if !dt.IsZero() {
		t.Error("zero DateTime should be zero")
	}
	if makeDateTime(2026, time.March, 27, 13, 0, 0, testZoneTokyo()).IsZero() {
		t.Error("non-zero DateTime should not be zero")
	}
	for _, z := range []Zone{UTC(), testZoneTokyo()} {
		zoned, err := (Instant{}).In(z)
		if err != nil {
			t.Fatalf("Instant{}.In(%s): %v", z, err)
		}
		if zoned.IsZero() {
			t.Errorf("Instant{}.In(%s).IsZero() = true, want false", z)
		}
	}
	type envelope struct {
		At DateTime `json:"at,omitzero"`
	}
	zeroBytes, err := json.Marshal(envelope{})
	if err != nil {
		t.Fatal(err)
	}
	if string(zeroBytes) != `{}` {
		t.Errorf("omitzero DateTime{} = %s, want {}", zeroBytes)
	}
	tokyoZero, err := (Instant{}).In(testZoneTokyo())
	if err != nil {
		t.Fatal(err)
	}
	zonedBytes, err := json.Marshal(envelope{At: tokyoZero})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(zonedBytes), `"Asia/Tokyo"`) {
		t.Errorf("omitzero Instant{}.In(Tokyo) = %s, want zone preserved", zonedBytes)
	}
}

func TestDateTime_AddCalendar_Basic(t *testing.T) {
	dt := makeDateTime(2026, time.March, 27, 13, 0, 0, testZoneTokyo())

	// +1 calendar day: same H:M:S, next date
	dt1 := mustDateTimeAddPeriod(t, dt, Days(1))
	if !dt1.Date().Equal(mustDate(2026, time.March, 28)) {
		t.Errorf("AddPeriod(+1) date = %v, want 2026-03-28", dt1.Date())
	}
	if !dt1.Time().Equal(dt.Time()) {
		t.Errorf("AddPeriod(+1) time = %v, want %v", dt1.Time(), dt.Time())
	}
	if !dt1.Zone().Equal(testZoneTokyo()) {
		t.Errorf("AddPeriod(+1) zone = %v, want Tokyo", dt1.Zone())
	}
}

func TestDateTime_AddCalendar_Negative(t *testing.T) {
	dt := makeDateTime(2026, time.March, 27, 13, 0, 0, testZoneTokyo())
	dt1 := mustDateTimeAddPeriod(t, dt, Days(-1))
	if !dt1.Date().Equal(mustDate(2026, time.March, 26)) {
		t.Errorf("AddPeriod(-1) date = %v, want 2026-03-26", dt1.Date())
	}
	if !dt1.Time().Equal(dt.Time()) {
		t.Errorf("AddPeriod(-1) time = %v, want %v", dt1.Time(), dt.Time())
	}
}

func TestDateTime_AddCalendar_Zero(t *testing.T) {
	dt := makeDateTime(2026, time.March, 27, 13, 0, 0, testZoneTokyo())
	dt0 := mustDateTimeAddPeriod(t, dt, Days(0))
	if !dt0.Equal(dt) {
		t.Errorf("AddPeriod(0) = %v, want %v", dt0, dt)
	}
}

func TestDateTime_AddCalendar_DST(t *testing.T) {
	// US/Eastern: 2026-03-08 02:00 clocks spring forward to 03:00 (UTC-5 → UTC-4)
	// A datetime at 01:30 on 2026-03-08 should produce 01:30 on 2026-03-09 after +1 calendar day
	zoneNY := testZoneNewYork()
	dt := makeDateTime(2026, time.March, 8, 1, 30, 0, zoneNY)
	dt1 := mustDateTimeAddPeriod(t, dt, Days(1))

	want := mustDate(2026, time.March, 9)
	if !dt1.Date().Equal(want) {
		t.Errorf("DST AddPeriod(+1) date = %v, want %v", dt1.Date(), want)
	}
	// Wall-clock time should still be 01:30 even though DST changed
	wantTime := mustTime(1, 30, 0)
	if !dt1.Time().Equal(wantTime) {
		t.Errorf("DST AddPeriod(+1) time = %v, want 01:30", dt1.Time())
	}
}

func TestDateTime_AddCalendar_Months_Simple(t *testing.T) {
	// Jan 15 + 1 month = Feb 15 (no clamping needed)
	dt := makeDateTime(2026, time.January, 15, 10, 0, 0, UTC())
	got := mustDateTimeAddPeriod(t, dt, Months(1))
	want := makeDateTime(2026, time.February, 15, 10, 0, 0, UTC())
	if !got.Equal(want) {
		t.Errorf("AddPeriod(Months(1)) = %v, want %v", got, want)
	}
}

func TestDateTime_AddCalendar_Months_CrossYear(t *testing.T) {
	// Nov 15 + 2 months = Jan 15 next year
	dt := makeDateTime(2025, time.November, 15, 10, 0, 0, UTC())
	got := mustDateTimeAddPeriod(t, dt, Months(2))
	want := makeDateTime(2026, time.January, 15, 10, 0, 0, UTC())
	if !got.Equal(want) {
		t.Errorf("AddPeriod(Months(2)) = %v, want %v", got, want)
	}
}

func TestDateTime_AddCalendar_Months_Negative(t *testing.T) {
	// Mar 15 - 1 month = Feb 15
	dt := makeDateTime(2026, time.March, 15, 10, 0, 0, UTC())
	got := mustDateTimeAddPeriod(t, dt, Months(-1))
	want := makeDateTime(2026, time.February, 15, 10, 0, 0, UTC())
	if !got.Equal(want) {
		t.Errorf("AddPeriod(Months(-1)) = %v, want %v", got, want)
	}
}

func TestDateTime_AddCalendar_EndOfMonth_Clamping(t *testing.T) {
	tests := []struct {
		name     string
		dt       DateTime
		d        Period
		wantDate Date
	}{
		{
			name:     "Jan31+1month=Feb28 non-leap",
			dt:       makeDateTime(2025, time.January, 31, 12, 0, 0, UTC()),
			d:        Months(1),
			wantDate: mustDate(2025, time.February, 28),
		},
		{
			name:     "Jan31+1month=Feb29 leap",
			dt:       makeDateTime(2024, time.January, 31, 12, 0, 0, UTC()),
			d:        Months(1),
			wantDate: mustDate(2024, time.February, 29),
		},
		{
			name:     "Mar31-1month=Feb28 non-leap",
			dt:       makeDateTime(2025, time.March, 31, 12, 0, 0, UTC()),
			d:        Months(-1),
			wantDate: mustDate(2025, time.February, 28),
		},
		{
			name:     "Nov30+3months=Feb28 non-leap",
			dt:       makeDateTime(2024, time.November, 30, 12, 0, 0, UTC()),
			d:        Months(3),
			wantDate: mustDate(2025, time.February, 28),
		},
		{
			name:     "Feb29+1year=Feb28 leap-to-non-leap",
			dt:       makeDateTime(2024, time.February, 29, 12, 0, 0, UTC()),
			d:        Years(1),
			wantDate: mustDate(2025, time.February, 28),
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := mustDateTimeAddPeriod(t, tc.dt, tc.d)
			if !got.Date().Equal(tc.wantDate) {
				t.Errorf("got date %v, want %v", got.Date(), tc.wantDate)
			}
			// Wall-clock time preserved
			if !got.Time().Equal(tc.dt.Time()) {
				t.Errorf("time-of-day changed: got %v, want %v", got.Time(), tc.dt.Time())
			}
		})
	}
}

func TestDateTime_AddCalendar_Years_Simple(t *testing.T) {
	dt := makeDateTime(2024, time.March, 15, 10, 0, 0, UTC())
	got := mustDateTimeAddPeriod(t, dt, Years(1))
	want := makeDateTime(2025, time.March, 15, 10, 0, 0, UTC())
	if !got.Equal(want) {
		t.Errorf("AddPeriod(Years(1)) = %v, want %v", got, want)
	}
}

func TestDateTime_AddCalendar_Months_LargeDelta(t *testing.T) {
	tests := []struct {
		name string
		dt   DateTime
		p    Period
		want DateTime
	}{
		{
			name: "positive delta clamps",
			dt:   makeDateTime(2024, time.January, 31, 10, 0, 0, UTC()),
			p:    Months(25),
			want: makeDateTime(2026, time.February, 28, 10, 0, 0, UTC()),
		},
		{
			name: "negative delta clamps",
			dt:   makeDateTime(2026, time.March, 31, 10, 0, 0, UTC()),
			p:    Months(-25),
			want: makeDateTime(2024, time.February, 29, 10, 0, 0, UTC()),
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := mustDateTimeAddPeriod(t, tc.dt, tc.p)
			if !got.Equal(tc.want) {
				t.Errorf("AddPeriod(%v) = %v, want %v", tc.p, got, tc.want)
			}
		})
	}
}

func TestDateTime_AddCalendar_Months_DST(t *testing.T) {
	// US/Eastern: adding 1 month to 2026-02-08 01:30 should yield 2026-03-08 01:30
	// (wall-clock preserved; result is in DST zone, 2026-03-08 is after spring-forward)
	zoneNY := testZoneNewYork()
	dt := makeDateTime(2026, time.February, 8, 1, 30, 0, zoneNY)
	got := mustDateTimeAddPeriod(t, dt, Months(1))
	wantDate := mustDate(2026, time.March, 8)
	wantTime := mustTime(1, 30, 0)
	if !got.Date().Equal(wantDate) {
		t.Errorf("date = %v, want %v", got.Date(), wantDate)
	}
	if !got.Time().Equal(wantTime) {
		t.Errorf("time = %v, want 01:30", got.Time())
	}
}

func TestDateTime_String(t *testing.T) {
	dt := makeDateTime(2026, time.March, 27, 13, 0, 0, testZoneTokyo())
	s := dt.String()
	// Should contain date and time
	if !strings.Contains(s, "2026") || !strings.Contains(s, "13:00") {
		t.Errorf("String() = %q, expected date 2026 and time 13:00", s)
	}
	// Should contain timezone offset
	if !strings.Contains(s, "+09:00") {
		t.Errorf("String() = %q, expected +09:00 offset for Tokyo", s)
	}
}

func TestDateTime_AddPeriod_Negated(t *testing.T) {
	t.Parallel()

	dt := makeDateTime(2026, time.March, 31, 9, 30, 0, UTC())
	negated, err := Months(1).Negate()
	if err != nil {
		t.Fatalf("Negate() error = %v", err)
	}
	got := mustDateTimeAddPeriod(t, dt, negated)
	want := makeDateTime(2026, time.February, 28, 9, 30, 0, UTC())
	if !got.Equal(want) {
		t.Errorf("AddPeriod(Months(1).Negate()) = %v, want %v", got, want)
	}
	if !got.Time().Equal(dt.Time()) {
		t.Errorf("calendar subtraction changed wall-clock time: got %v, want %v", got.Time(), dt.Time())
	}
}

func TestDateTime_AddPeriodMatchesExplicitLocalResolution(t *testing.T) {
	tests := []struct {
		name       string
		dt         DateTime
		period     Period
		wantStatus LocalResolutionStatus
	}{
		{
			name:       "end of month",
			dt:         makeDateTime(2026, time.January, 31, 12, 0, 0, testZoneNewYork()),
			period:     Months(1),
			wantStatus: LocalResolved,
		},
		{
			name:       "spring gap",
			dt:         makeDateTime(2026, time.March, 7, 2, 30, 0, testZoneNewYork()),
			period:     Days(1),
			wantStatus: LocalNonexistent,
		},
		{
			name:       "fall overlap",
			dt:         makeDateTime(2026, time.October, 31, 1, 30, 0, testZoneNewYork()),
			period:     Days(1),
			wantStatus: LocalAmbiguous,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := tc.dt.AddPeriod(tc.period)
			if err != nil {
				t.Fatalf("AddPeriod(%v) error = %v", tc.period, err)
			}
			targetDate, err := tc.dt.Date().Add(tc.period)
			if err != nil {
				t.Fatalf("Date.Add(%v) error = %v", tc.period, err)
			}
			want := NewLocalDateTime(targetDate, tc.dt.Time()).Resolve(tc.dt.Zone())
			if got.Status() != tc.wantStatus || got.Status() != want.Status() {
				t.Fatalf("AddPeriod(%v) status = %v, want %v", tc.period, got.Status(), tc.wantStatus)
			}
			if !got.Zone().Equal(want.Zone()) || !got.Local().Date().Equal(want.Local().Date()) || !got.Local().Time().Equal(want.Local().Time()) {
				t.Fatalf("AddPeriod(%v) context = %+v, want %+v", tc.period, got, want)
			}
			gotCands, wantCands := got.Candidates(), want.Candidates()
			if len(gotCands) != len(wantCands) {
				t.Fatalf("AddPeriod(%v) candidates = %d, want %d", tc.period, len(gotCands), len(wantCands))
			}
			for i := range gotCands {
				if !gotCands[i].Equal(wantCands[i]) {
					t.Fatalf("AddPeriod(%v) candidate %d = %v, want %v", tc.period, i, gotCands[i], wantCands[i])
				}
				if i > 0 && !gotCands[i-1].Before(gotCands[i]) {
					t.Fatalf("AddPeriod(%v) candidates are not chronological: %v", tc.period, gotCands)
				}
			}
			switch tc.wantStatus {
			case LocalResolved:
				if _, err := got.Only(); err != nil {
					t.Fatalf("AddPeriod(%v).Only() error = %v", tc.period, err)
				}
			case LocalNonexistent:
				if _, err := got.Only(); !errors.Is(err, ErrNonexistentTime) {
					t.Fatalf("AddPeriod(%v).Only() error = %v, want ErrNonexistentTime", tc.period, err)
				}
			case LocalAmbiguous:
				if _, err := got.Only(); !errors.Is(err, ErrDuplicateTime) {
					t.Fatalf("AddPeriod(%v).Only() error = %v, want ErrDuplicateTime", tc.period, err)
				}
			default:
				t.Fatalf("AddPeriod(%v) returned unknown status %q", tc.period, tc.wantStatus)
			}
		})
	}
}

func TestDateTime_AddPeriodRejectsCivilDomainOverflow(t *testing.T) {
	dt := makeDateTime(9999, time.December, 31, 12, 0, 0, UTC())
	resolution, err := dt.AddPeriod(Days(1))
	if !errors.Is(err, ErrOverflow) {
		t.Fatalf("AddPeriod(Days(1)) error = %v, want ErrOverflow", err)
	}
	if resolution.Status() != "" || !resolution.Zone().IsZero() || resolution.Local() != (LocalDateTime{}) || len(resolution.Candidates()) != 0 {
		t.Fatalf("AddPeriod(Days(1)) resolution = %+v, want zero", resolution)
	}
}
