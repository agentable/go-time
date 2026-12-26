package gotime

import (
	"encoding/json/v2"
	"testing"
	"time"
)

func BenchmarkParseFormal(b *testing.B) {
	ny := MustLoadZone("America/New_York")
	cases := []struct {
		name  string
		input string
		opts  []Option
	}{
		{"RFC3339_Z", "2026-03-27T13:00:00Z", nil},
		{"RFC3339_Offset", "2026-03-27T13:00:00.123456789+09:00", nil},
		{"LocalDateTime", "2026-03-27T13:00:00", nil},
		{"LocalWithZone", "2026-03-27T13:00:00", []Option{WithZone(ny)}},
		{"CompactDateTime", "20260327T130000+0900", nil},
		{"ISODate", "2026-03-27", nil},
		{"SlashDate_MonthFirst", "04/05/2026", []Option{WithDateOrder(DateOrderMonthFirst)}},
		{"Time24", "13:30:45.123", nil},
		{"Duration", "PT1H30M45.5S", nil},
		{"Period", "P+1Y-2M+3D", nil},
		{"Interval", "2026-03-27T04:00:00Z/PT1H30M", nil},
	}
	for _, tc := range cases {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				r := Parse(tc.input, tc.opts...)
				if r.Status() != StatusResolved {
					b.Fatalf("unexpected status %s: %v", r.Status(), r.Err())
				}
			}
		})
	}
}

func BenchmarkParseTyped(b *testing.B) {
	ny := MustLoadZone("America/New_York")

	b.Run("ParseInstant", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if _, err := ParseInstant("2026-03-27T13:00:00.123456789+09:00"); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("ParseDateTime", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if _, err := ParseDateTime("2026-03-27T13:00:00", ny); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("ParseDate", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if _, err := ParseDate("2026-03-27"); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("ParseTime", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if _, err := ParseTime("13:30:45.123"); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("ParseDuration", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if _, err := ParseDuration("PT1H30M45.5S"); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("ParsePeriod", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if _, err := ParsePeriod("P+1Y-2M+3D"); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("ParseInterval", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if _, err := ParseInterval("2026-03-27T04:00:00Z/PT1H30M"); err != nil {
				b.Fatal(err)
			}
		}
	})
}

func BenchmarkLocalDateTimeResolve(b *testing.B) {
	ny := MustLoadZone("America/New_York")
	normal := NewLocalDateTime(mustDate(2026, time.March, 27), mustTime(13, 0, 0))
	fold := NewLocalDateTime(mustDate(2026, time.November, 1), mustTime(1, 30, 0))

	b.Run("Normal", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if r := normal.Resolve(ny); r.Status() != LocalResolved {
				b.Fatalf("unexpected status %s", r.Status())
			}
		}
	})
	b.Run("Fold", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if r := fold.Resolve(ny); r.Status() != LocalAmbiguous {
				b.Fatalf("unexpected status %s", r.Status())
			}
		}
	})
}

func BenchmarkDateTimeAddPeriod(b *testing.B) {
	ny := MustLoadZone("America/New_York")
	dt := mustDateTime(mustDate(2026, time.January, 31), mustTime(9, 30, 0), ny)
	p := Months(1)
	b.ReportAllocs()
	for b.Loop() {
		if _, err := dt.AddPeriod(p); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkCalendarQueries(b *testing.B) {
	d1 := mustDate(2026, time.March, 27)
	d2 := mustDate(2028, time.February, 29)
	b.Run("Weekday", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if d1.Weekday() != time.Friday {
				b.Fatal("unexpected weekday")
			}
		}
	})
	b.Run("ISOWeek", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			y, w := d1.ISOWeek()
			if y != 2026 || w != 13 {
				b.Fatal("unexpected ISO week")
			}
		}
	})
	b.Run("DaysUntil", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if d1.DaysUntil(d2) != 704 {
				b.Fatal("unexpected days")
			}
		}
	})
}

func BenchmarkAppendText(b *testing.B) {
	inst := InstantFromStd(time.Date(2026, time.March, 27, 4, 0, 0, 123456789, time.UTC))
	d := mustDate(2026, time.March, 27)
	tm := mustTimeNanos(13, 30, 45, 123456789)
	dur := 90*Minute + 500*Millisecond
	p := Period{Years: 1, Months: -2, Days: 3}

	var buf [64]byte
	b.Run("Instant", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if _, err := inst.AppendText(buf[:0]); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("Date", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if _, err := d.AppendText(buf[:0]); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("Time", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if _, err := tm.AppendText(buf[:0]); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("Duration", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if _, err := dur.AppendText(buf[:0]); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("Period", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if _, err := p.AppendText(buf[:0]); err != nil {
				b.Fatal(err)
			}
		}
	})
}

func BenchmarkJSONv2Composite(b *testing.B) {
	tokyo := MustLoadZone("Asia/Tokyo")
	dt := mustDateTime(mustDate(2026, time.March, 27), mustTime(13, 0, 0), tokyo)
	dtRaw, err := json.Marshal(dt)
	if err != nil {
		b.Fatal(err)
	}
	end, err := dt.Instant().Add(Hour)
	if err != nil {
		b.Fatal(err)
	}
	iv, err := NewInterval(dt.Instant(), end)
	if err != nil {
		b.Fatal(err)
	}
	ivRaw, err := json.Marshal(iv)
	if err != nil {
		b.Fatal(err)
	}

	b.Run("DateTime_Marshal", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if _, err := json.Marshal(dt); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("DateTime_Unmarshal", func(b *testing.B) {
		var out DateTime
		b.ReportAllocs()
		for b.Loop() {
			if err := json.Unmarshal(dtRaw, &out); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("Interval_Marshal", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if _, err := json.Marshal(iv); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("Interval_Unmarshal", func(b *testing.B) {
		var out Interval
		b.ReportAllocs()
		for b.Loop() {
			if err := json.Unmarshal(ivRaw, &out); err != nil {
				b.Fatal(err)
			}
		}
	})
}

func BenchmarkLoadZone(b *testing.B) {
	if _, err := LoadZone("America/New_York"); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		if _, err := LoadZone("America/New_York"); err != nil {
			b.Fatal(err)
		}
	}
}
