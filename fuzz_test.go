package gotime

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"strings"
	"testing"
	"time"
)

func FuzzParse(f *testing.F) {
	seeds := []string{
		"", "   ", "2026-03-27", "20260327", "2026-W13-5", "2026-086",
		"2026-03-27T13:00:00+09:00", "2026-03-27t13:00:00.1234567890z",
		"2026-03-08T02:30:00", "2026-11-01T01:30:00", "04/05/2026",
		"15:00", "3:30 pm", "PT1H30M", "-PT9223372036.854775808S",
		"P+1Y-2M+3D", "2026-03-27T00:00:00Z/PT1H", "Paris", "N/A",
	}
	for _, s := range seeds {
		f.Add(s, uint8(DateOrderStrict))
		f.Add(s, uint8(DateOrderMonthFirst))
		f.Add(s, uint8(DateOrderDayFirst))
	}

	z := MustLoadZone("America/New_York")

	f.Fuzz(func(t *testing.T, input string, order uint8) {
		r := Parse(input, WithDateOrder(DateOrder(order%3)), WithZone(z))
		if r.Input() != input {
			t.Fatalf("Input not preserved: got %q, want %q", r.Input(), input)
		}
		switch r.Status() {
		case StatusInvalid:
			if r.Err() == nil || r.Err().Code == "" || r.Err().Hint == "" || r.Err().Unwrap() == nil {
				t.Fatalf("malformed TimeError on %q: %#v", input, r.Err())
			}
			if len(input) > 32 && strings.Contains(r.Err().Error(), input) {
				t.Fatalf("Error() leaked untrusted input %q: %q", input, r.Err().Error())
			}
		case StatusResolved:
			if r.Value() == nil {
				t.Fatalf("resolved ParseResult has nil Value() for %q", input)
			}
		case StatusAmbiguous:
			if len(r.Candidates()) < 2 {
				t.Fatalf("ambiguous ParseResult has %d candidates for %q", len(r.Candidates()), input)
			}
		default:
			t.Fatalf("unknown ParseResult status %q for %q", r.Status(), input)
		}
	})
}

func FuzzUnmarshalJSON(f *testing.F) {
	for _, s := range []string{
		`""`, `null`, `{}`, `[]`, `123`,
		`"2026-03-27"`, `"13:30:45.123"`, `"2026-03-27T13:30:45"`,
		`"2026-03-27T04:00:00Z"`, `"0000-01-01T00:00:00+01:00"`,
		`{"instant":"2026-03-27T04:00:00Z","zone":"Asia/Tokyo"}`,
		`"PT1H30M"`, `"P+1Y-2M+3D"`, `"P2147483648D"`, `"Asia/Tokyo"`,
		`{"start":"2026-03-27T04:00:00Z","end":"2026-03-27T05:00:00Z"}`,
	} {
		f.Add([]byte(s))
	}

	tokyo := MustLoadZone("Asia/Tokyo")
	baseDate := mustDate(2026, time.March, 27)
	baseTime := mustTime(9, 30, 0)
	baseInstant := UnixMilli(1_774_612_800_000)
	baseDT := mustDateTime(baseDate, baseTime, tokyo)
	baseIV, err := NewInterval(baseInstant, baseInstant)
	if err != nil {
		f.Fatal(err)
	}

	f.Fuzz(func(t *testing.T, data []byte) {
		d := baseDate
		tm := baseTime
		ldt := NewLocalDateTime(baseDate, baseTime)
		inst := baseInstant
		dt := baseDT
		dur := Hour
		p := Days(1)
		iv := baseIV
		z := tokyo

		for _, target := range []any{&d, &tm, &ldt, &inst, &dt, &dur, &p, &iv, &z} {
			before, err := json.Marshal(target)
			if err != nil {
				t.Fatalf("pre-marshal %T: %v", target, err)
			}
			// Direct UnmarshalText on scalar types must never mutate receiver on error.
			if tu, ok := target.(interface{ UnmarshalText([]byte) error }); ok {
				if err := tu.UnmarshalText(data); err != nil {
					after, mErr := json.Marshal(target)
					if mErr != nil || !bytes.Equal(before, after) {
						t.Fatalf("failed UnmarshalText(%T) mutated receiver: before=%s after=%s err=%v", target, before, after, mErr)
					}
					if te, ok := errors.AsType[*TimeError](err); ok && (te.Code == "" || te.Hint == "") {
						t.Fatalf("TimeError missing Code or Hint on %T: %#v", target, te)
					}
				}
				if err := json.Unmarshal(before, target); err != nil {
					t.Fatalf("restore %T: %v", target, err)
				}
			}
			if err := json.Unmarshal(data, target); err != nil {
				if _, syn := errors.AsType[*jsontext.SyntacticError](err); !syn {
					after, mErr := json.Marshal(target)
					if mErr != nil || !bytes.Equal(before, after) {
						t.Fatalf("failed json.Unmarshal(%T) mutated receiver: before=%s after=%s err=%v", target, before, after, mErr)
					}
				}
				if te, ok := errors.AsType[*TimeError](err); ok && (te.Code == "" || te.Hint == "") {
					t.Fatalf("TimeError missing Code or Hint on %T: %#v", target, te)
				}
			}
		}
	})
}

func FuzzLoadZoneFromTZData(f *testing.F) {
	f.Add("Document/Zone", []byte("TZif2\x00\x00\x00\x00\x00"))
	f.Add("+08:00", []byte("invalid"))
	f.Add("UTC+8", []byte("invalid"))
	f.Add("Office/Zone", []byte{})

	f.Fuzz(func(t *testing.T, id string, data []byte) {
		z, err := LoadZoneFromTZData(id, data)
		if err != nil {
			if !z.IsZero() {
				t.Fatalf("failed LoadZoneFromTZData(%q) returned non-zero Zone %#v", id, z)
			}
			te, ok := errors.AsType[*TimeError](err)
			if !errors.Is(err, ErrInvalidZone) || !ok || te.Hint == "" {
				t.Fatalf("LoadZoneFromTZData(%q) error = %#v, want ErrInvalidZone *TimeError with hint", id, err)
			}
		}
	})
}

func FuzzDateCalendarRoundTrip(f *testing.F) {
	f.Add(2026, 3, 27, 45)
	f.Add(0, 1, 1, 0)
	f.Add(2024, 2, 29, -365)
	f.Add(9999, 12, 31, -1000)

	f.Fuzz(func(t *testing.T, year, month, day, delta int) {
		y := ((year % 10000) + 10000) % 10000
		m := time.Month(((month%12)+12)%12 + 1)
		maxDay := daysInMonth(int64(y), m)
		dy := ((day%maxDay)+maxDay)%maxDay + 1

		d, err := NewDate(y, m, dy)
		if err != nil {
			t.Fatalf("NewDate(%d, %d, %d): %v", y, m, dy, err)
		}
		std := time.Date(y, m, dy, 0, 0, 0, 0, time.UTC)
		if d.Weekday() != std.Weekday() {
			t.Fatalf("%s Weekday() = %v, want %v", d, d.Weekday(), std.Weekday())
		}
		if d.YearDay() != std.YearDay() {
			t.Fatalf("%s YearDay() = %d, want %d", d, d.YearDay(), std.YearDay())
		}
		gy, gw := d.ISOWeek()
		wy, ww := std.ISOWeek()
		if gy != wy || gw != ww {
			t.Fatalf("%s ISOWeek() = (%d,%d), want (%d,%d)", d, gy, gw, wy, ww)
		}

		text, err := d.MarshalText()
		if err != nil {
			t.Fatalf("%s MarshalText: %v", d, err)
		}
		var roundTripped Date
		if err := roundTripped.UnmarshalText(text); err != nil || roundTripped != d {
			t.Fatalf("UnmarshalText(%q) = %v, %v; want %v", text, roundTripped, err, d)
		}

		// Bounded delta verifies Add(Days(n)) and DaysUntil are exact inverses.
		n := int32(delta % 400000)
		moved, err := d.Add(Days(n))
		if err == nil {
			if got := d.DaysUntil(moved); got != int(n) {
				t.Fatalf("%s.DaysUntil(%s) = %d, want %d", d, moved, got, n)
			}
			if back, err := moved.Add(Days(-n)); err != nil || back != d {
				t.Fatalf("inverse Add(%d) = %v, %v; want %v", -n, back, err, d)
			}
		}
	})
}

func FuzzIntervalAlgebra(f *testing.F) {
	f.Add(int64(0), int64(100), int64(50), int64(150), int64(60))
	f.Add(int64(100), int64(100), int64(100), int64(200), int64(-30))

	f.Fuzz(func(t *testing.T, a1, a2, b1, b2, shift int64) {
		const bound = 1_000_000_000
		a1, a2 = a1%bound, a2%bound
		b1, b2 = b1%bound, b2%bound
		if a1 > a2 {
			a1, a2 = a2, a1
		}
		if b1 > b2 {
			b1, b2 = b2, b1
		}
		ivA, err := NewInterval(UnixNano(a1), UnixNano(a2))
		if err != nil {
			t.Fatal(err)
		}
		ivB, err := NewInterval(UnixNano(b1), UnixNano(b2))
		if err != nil {
			t.Fatal(err)
		}

		interAB, okAB := ivA.Intersect(ivB)
		interBA, okBA := ivB.Intersect(ivA)
		if okAB != okBA || (okAB && !interAB.Equal(interBA)) {
			t.Fatalf("Intersect not commutative: %v/%v vs %v/%v", interAB, okAB, interBA, okBA)
		}
		if ivA.Overlaps(ivB) != okAB {
			t.Fatalf("Overlaps(%v, %v) != Intersect ok", ivA, ivB)
		}
		if okAB && !ivA.Contains(interAB.Start()) {
			t.Fatalf("intersection start %s not in %s", interAB.Start(), ivA)
		}

		uAB, errAB := ivA.Union(ivB)
		uBA, errBA := ivB.Union(ivA)
		if (errAB == nil) != (errBA == nil) {
			t.Fatalf("Union symmetry failed: %v vs %v", errAB, errBA)
		}
		if errAB == nil && !uAB.Equal(uBA) {
			t.Fatalf("Union not commutative: %v vs %v", uAB, uBA)
		}

		delta := Duration(shift % bound)
		shifted, err := ivA.Shift(delta)
		if err != nil {
			t.Fatal(err)
		}
		lenBefore, _ := ivA.Length()
		lenAfter, _ := shifted.Length()
		if lenBefore != lenAfter {
			t.Fatalf("Shift changed length: %v -> %v", lenBefore, lenAfter)
		}
	})
}

func FuzzDurationPeriodWireRoundTrip(f *testing.F) {
	f.Add(int64(0), int32(0), int32(0), int32(0))
	f.Add(int64(-1<<63), int32(-1<<31), int32(1<<31-1), int32(-7))
	f.Add(int64(1<<63-1), int32(1), int32(-2), int32(3))

	f.Fuzz(func(t *testing.T, nanos int64, years, months, days int32) {
		d := Duration(nanos)
		txt, err := d.MarshalText()
		if err != nil {
			t.Fatalf("Duration(%d).MarshalText: %v", nanos, err)
		}
		var gotD Duration
		if err := gotD.UnmarshalText(txt); err != nil || gotD != d {
			t.Fatalf("Duration UnmarshalText(%q) = %v, %v; want %v", txt, gotD, err, d)
		}
		if parsedD, err := ParseDuration(d.String()); err != nil || parsedD != d {
			t.Fatalf("ParseDuration(%q) = %v, %v; want %v", d.String(), parsedD, err, d)
		}

		p := Period{Years: years, Months: months, Days: days}
		ptxt, err := p.MarshalText()
		if err != nil {
			t.Fatalf("Period(%+v).MarshalText: %v", p, err)
		}
		var gotP Period
		if err := gotP.UnmarshalText(ptxt); err != nil || gotP != p {
			t.Fatalf("Period UnmarshalText(%q) = %+v, %v; want %+v", ptxt, gotP, err, p)
		}
		if parsedP, err := ParsePeriod(p.String()); err != nil || parsedP != p {
			t.Fatalf("ParsePeriod(%q) = %+v, %v; want %+v", p.String(), parsedP, err, p)
		}
	})
}
