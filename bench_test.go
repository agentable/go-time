package gotime

import (
	"testing"
	"time"

	"golang.org/x/text/language"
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
		{"SlashDate_US", "04/05/2026", []Option{WithInputLocale(language.AmericanEnglish)}},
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
					b.Fatalf("unexpected status %s: %v", r.Status(), r.Error)
				}
			}
		})
	}
}

func BenchmarkLocalDateTimeResolve(b *testing.B) {
	ny := MustLoadZone("America/New_York")
	normal := NewLocalDateTime(mustDate(2026, time.March, 27), mustTime(13, 0, 0))
	fold := NewLocalDateTime(mustDate(2026, time.November, 1), mustTime(1, 30, 0))

	b.Run("Normal", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if r := normal.Resolve(ny); r.Status != LocalResolved {
				b.Fatalf("unexpected status %s", r.Status)
			}
		}
	})
	b.Run("Fold", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if r := fold.Resolve(ny); r.Status != LocalAmbiguous {
				b.Fatalf("unexpected status %s", r.Status)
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
