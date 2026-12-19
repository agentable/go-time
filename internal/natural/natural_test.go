package natural

import (
	"math"
	"testing"
	"time"
)

func TestRelativeUnitResult_CheckedBoundaries(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		unit      unitKind
		count     int64
		wantKind  Kind
		wantError ErrorKind
	}{
		{name: "zero exact duration", unit: unitHour, count: 0, wantKind: KindDuration},
		{name: "seconds", unit: unitSecond, count: 2, wantKind: KindDuration},
		{name: "year maximum", unit: unitYear, count: math.MaxInt32, wantKind: KindPeriod},
		{name: "year overflow", unit: unitYear, count: math.MaxInt32 + 1, wantKind: KindInvalid, wantError: ErrorOverflow},
		{name: "month minimum", unit: unitMonth, count: math.MinInt32, wantKind: KindPeriod},
		{name: "month overflow", unit: unitMonth, count: math.MinInt32 - 1, wantKind: KindInvalid, wantError: ErrorOverflow},
		{name: "week multiplication overflow", unit: unitWeek, count: math.MaxInt64, wantKind: KindInvalid, wantError: ErrorOverflow},
		{name: "duration multiplication overflow", unit: unitMinute, count: math.MaxInt64, wantKind: KindInvalid, wantError: ErrorOverflow},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := relativeUnitResult(tc.unit, tc.count)
			if got.Kind != tc.wantKind || got.ErrorKind != tc.wantError {
				t.Fatalf("relativeUnitResult(%q, %d) = %#v, want kind/error %v/%v", tc.unit, tc.count, got, tc.wantKind, tc.wantError)
			}
			if got.Kind == KindInvalid && got.ErrHint == "" {
				t.Fatalf("relativeUnitResult(%q, %d).ErrHint is empty", tc.unit, tc.count)
			}
		})
	}
}

func TestNaturalCurrentWeekFromSunday(t *testing.T) {
	t.Parallel()

	ctx := Context{
		Locale:     "en",
		RelativeTo: time.Date(2026, time.April, 5, 12, 0, 0, 0, time.UTC),
	}
	r, ok := Parse("this Monday", ctx)
	if !ok || r.Kind != KindDate || r.Year != 2026 || r.Month != time.March || r.Day != 30 {
		t.Fatalf("Parse(this Monday) = %#v/%v, want 2026-03-30", r, ok)
	}
}

func TestNaturalJaKoInvalidMarkedHour(t *testing.T) {
	t.Parallel()
	ref := time.Date(2026, time.March, 27, 12, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		locale, input string
	}{
		{"ja", "今日午前13時"},
		{"ja", "今日午後15時"},
		{"ja", "今日24時"},
		{"ja", "今日1時60分"},
		{"ko", "오늘 오후 15시"},
		{"ko", "오늘 오전 13시"},
		{"ko", "오늘 24시"},
		{"ko", "오늘 1시 60분"},
	} {
		r, ok := Parse(tc.input, Context{Locale: tc.locale, RelativeTo: ref})
		if !ok || r.Kind != KindInvalid || r.ErrorKind != ErrorInvalidTime || !r.NeedsReference || r.ErrHint == "" {
			t.Errorf("Parse(%q, %q) = %#v/%v, want KindInvalid/ErrorInvalidTime/NeedsReference", tc.input, tc.locale, r, ok)
		}
	}
}

func TestNaturalRussianCaseInsensitiveAndOverflow(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		input     string
		wantKind  Kind
		wantNanos int64
		wantDays  int32
	}{
		{"Через 2 часа", KindDuration, int64(2 * time.Hour), 0},
		{"3 ДНЯ НАЗАД", KindPeriod, 0, -3},
	} {
		r, ok := Parse(tc.input, Context{Locale: "ru"})
		if !ok || r.Kind != tc.wantKind || r.DurNanos != tc.wantNanos || r.PeriodDays != tc.wantDays {
			t.Errorf("Parse(%q, ru) = %#v/%v", tc.input, r, ok)
		}
	}
	if _, ok := Parse("через 2 часамусор", Context{Locale: "ru"}); ok {
		t.Error("garbage Russian unit suffix should not parse")
	}
	for _, tc := range []struct {
		locale, input string
	}{
		{"en", "in 9223372036854775808 seconds"},
		{"en", "9223372036854775808 seconds ago"},
		{"ja", "9223372036854775808秒後"},
		{"ko", "9223372036854775808초 후"},
		{"ar", "بعد 9223372036854775808 أيام"},
		{"hi", "9223372036854775808 दिन में"},
		{"ru", "через 9223372036854775808 дней"},
	} {
		r, ok := Parse(tc.input, Context{Locale: tc.locale})
		if !ok || r.Kind != KindInvalid || r.ErrorKind != ErrorOverflow || r.ErrHint == "" {
			t.Errorf("overflow Parse(%q, %q) = %#v/%v, want ErrorOverflow", tc.input, tc.locale, r, ok)
		}
	}
}

func TestNaturalAllLocalesSevenUnitCoverage(t *testing.T) {
	t.Parallel()
	cases := []struct {
		locale   string
		input    string
		wantKind Kind
		wantDur  int64
		wantYear int32
	}{
		{"en", "in 1 year", KindPeriod, 0, 1},
		{"en", "2 years ago", KindPeriod, 0, -2},
		{"zh-Hans", "30秒后", KindDuration, int64(30 * time.Second), 0},
		{"zh-Hans", "10秒前", KindDuration, int64(-10 * time.Second), 0},
		{"zh-Hans", "1年后", KindPeriod, 0, 1},
		{"zh-Hant", "兩年前", KindPeriod, 0, -2},
		{"zh-Hant", "5秒後", KindDuration, int64(5 * time.Second), 0},
		{"ar", "بعد 3 سنوات", KindPeriod, 0, 3},
		{"ar", "منذ 1 سنة", KindPeriod, 0, -1},
		{"ar", "بعد سنتين", KindPeriod, 0, 2},
		{"ar", "منذ عامين", KindPeriod, 0, -2},
		{"ar", "بعد 2 أعوام", KindPeriod, 0, 2},
		{"hi", "1 साल में", KindPeriod, 0, 1},
		{"hi", "2 वर्ष पहले", KindPeriod, 0, -2},
		{"fr", "dans 1 an", KindPeriod, 0, 1},
		{"fr", "il y a 2 ans", KindPeriod, 0, -2},
		{"de", "in 1 Jahr", KindPeriod, 0, 1},
		{"de", "in 2 Jahre", KindPeriod, 0, 2},
		{"de", "vor 2 Jahren", KindPeriod, 0, -2},
		{"es", "en 1 año", KindPeriod, 0, 1},
		{"es", "hace 2 años", KindPeriod, 0, -2},
		{"es", "en 1 ano", KindPeriod, 0, 1},
		{"pt", "em 1 ano", KindPeriod, 0, 1},
		{"pt", "há 2 anos", KindPeriod, 0, -2},
		{"ru", "через 1 год", KindPeriod, 0, 1},
		{"ru", "2 года назад", KindPeriod, 0, -2},
		{"ru", "5 лет назад", KindPeriod, 0, -5},
	}
	for _, tc := range cases {
		r, ok := Parse(tc.input, Context{Locale: tc.locale})
		if !ok || r.Kind != tc.wantKind || r.DurNanos != tc.wantDur || r.PeriodYears != tc.wantYear {
			t.Errorf("Parse(%q, %q) = %#v/%v, want kind=%v dur=%d years=%d",
				tc.input, tc.locale, r, ok, tc.wantKind, tc.wantDur, tc.wantYear)
		}
	}
}

func mustLoadLocation(t *testing.T, id string) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation(id)
	if err != nil {
		t.Fatalf("time.LoadLocation(%q): %v", id, err)
	}
	return loc
}

func equalCivil(r Result, want time.Time) bool {
	return r.Year == want.Year() &&
		r.Month == want.Month() &&
		r.Day == want.Day() &&
		r.Hour == want.Hour() &&
		r.Minute == want.Minute() &&
		r.Second == want.Second() &&
		r.Nanosecond == want.Nanosecond()
}

func civilTime(r Result) time.Time {
	return time.Date(r.Year, r.Month, r.Day, r.Hour, r.Minute, r.Second, r.Nanosecond, time.UTC)
}

func BenchmarkZhChineseNumeral(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		n, ok := zhChineseNumeral("一千零二十三")
		if !ok || n != 1023 {
			b.Fatalf("got %d, %v", n, ok)
		}
	}
}

func BenchmarkParseNatural(b *testing.B) {
	ref := time.Date(2026, time.March, 27, 0, 0, 0, 0, time.UTC)
	cases := []struct {
		name   string
		locale string
		input  string
	}{
		{"en_datetime", "en", "next friday at 3:30 pm"},
		{"zh_datetime", "zh-Hans", "明天下午三点半"},
		{"ja_datetime", "ja", "来週金曜日の午後3時30分"},
		{"ru_amount", "ru", "Через 2 часа"},
	}
	for _, tc := range cases {
		b.Run(tc.name, func(b *testing.B) {
			ctx := Context{Locale: tc.locale, RelativeTo: ref}
			b.ReportAllocs()
			for b.Loop() {
				if _, ok := Parse(tc.input, ctx); !ok {
					b.Fatalf("Parse(%q, %q) failed", tc.input, tc.locale)
				}
			}
		})
	}
}
