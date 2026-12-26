package natural

import (
	"math"
	"strings"
	"testing"
	"time"

	gotime "github.com/agentable/go-time"
)

type testCtx struct {
	Locale     string
	RelativeTo time.Time
}

func parseGrammar(input string, ctx testCtx) (result, bool) {
	input = strings.TrimSpace(input)
	if input == "" || ctx.Locale == "" {
		return result{}, false
	}
	spec := lookupLocale(ctx.Locale)
	if spec == nil {
		return result{}, false
	}
	return parseWithSpec(input, ctx.RelativeTo, spec)
}

func TestRelativeUnitResult_CheckedBoundaries(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		unit      unitKind
		count     int64
		wantKind  resultKind
		wantError errorKind
	}{
		{name: "zero exact duration", unit: unitHour, count: 0, wantKind: kindDuration},
		{name: "seconds", unit: unitSecond, count: 2, wantKind: kindDuration},
		{name: "year maximum", unit: unitYear, count: math.MaxInt32, wantKind: kindPeriod},
		{name: "year overflow", unit: unitYear, count: math.MaxInt32 + 1, wantKind: kindInvalid, wantError: errorOverflow},
		{name: "month minimum", unit: unitMonth, count: math.MinInt32, wantKind: kindPeriod},
		{name: "month overflow", unit: unitMonth, count: math.MinInt32 - 1, wantKind: kindInvalid, wantError: errorOverflow},
		{name: "week multiplication overflow", unit: unitWeek, count: math.MaxInt64, wantKind: kindInvalid, wantError: errorOverflow},
		{name: "duration multiplication overflow", unit: unitMinute, count: math.MaxInt64, wantKind: kindInvalid, wantError: errorOverflow},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := relativeUnitResult(tc.unit, tc.count)
			if got.kind != tc.wantKind || got.errorKind != tc.wantError {
				t.Fatalf("relativeUnitResult(%q, %d) = %#v, want kind/error %v/%v", tc.unit, tc.count, got, tc.wantKind, tc.wantError)
			}
			if got.kind == kindInvalid && got.errHint == "" {
				t.Fatalf("relativeUnitResult(%q, %d).errHint is empty", tc.unit, tc.count)
			}
		})
	}
}

func TestNaturalCurrentWeekFromSunday(t *testing.T) {
	t.Parallel()

	ctx := testCtx{
		Locale:     "en",
		RelativeTo: time.Date(2026, time.April, 5, 12, 0, 0, 0, time.UTC),
	}
	r, ok := parseGrammar("this Monday", ctx)
	if !ok || r.kind != kindDate || r.year != 2026 || r.month != time.March || r.day != 30 {
		t.Fatalf("parseGrammar(this Monday) = %#v/%v, want 2026-03-30", r, ok)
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
		r, ok := parseGrammar(tc.input, testCtx{Locale: tc.locale, RelativeTo: ref})
		if !ok || r.kind != kindInvalid || r.errorKind != errorInvalidTime || !r.needsReference || r.errHint == "" {
			t.Errorf("parseGrammar(%q, %q) = %#v/%v, want kindInvalid/errorInvalidTime/NeedsReference", tc.input, tc.locale, r, ok)
		}
	}
}

func TestNaturalRussianCaseInsensitiveAndOverflow(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		input     string
		wantKind  resultKind
		wantNanos int64
		wantDays  int32
	}{
		{"Через 2 часа", kindDuration, int64(2 * time.Hour), 0},
		{"3 ДНЯ НАЗАД", kindPeriod, 0, -3},
	} {
		r, ok := parseGrammar(tc.input, testCtx{Locale: "ru"})
		if !ok || r.kind != tc.wantKind || r.durNanos != tc.wantNanos || r.periodDays != tc.wantDays {
			t.Errorf("parseGrammar(%q, ru) = %#v/%v", tc.input, r, ok)
		}
	}
	if _, ok := parseGrammar("через 2 часамусор", testCtx{Locale: "ru"}); ok {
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
		r, ok := parseGrammar(tc.input, testCtx{Locale: tc.locale})
		if !ok || r.kind != kindInvalid || r.errorKind != errorOverflow || r.errHint == "" {
			t.Errorf("overflow parseGrammar(%q, %q) = %#v/%v, want errorOverflow", tc.input, tc.locale, r, ok)
		}
	}
}

func TestNaturalAllLocalesSevenUnitCoverage(t *testing.T) {
	t.Parallel()
	cases := []struct {
		locale   string
		input    string
		wantKind resultKind
		wantDur  int64
		wantYear int32
	}{
		{"en", "in 1 year", kindPeriod, 0, 1},
		{"en", "2 years ago", kindPeriod, 0, -2},
		{"zh-Hans", "30秒后", kindDuration, int64(30 * time.Second), 0},
		{"zh-Hans", "10秒前", kindDuration, int64(-10 * time.Second), 0},
		{"zh-Hans", "1年后", kindPeriod, 0, 1},
		{"zh-Hant", "兩年前", kindPeriod, 0, -2},
		{"zh-Hant", "5秒後", kindDuration, int64(5 * time.Second), 0},
		{"ar", "بعد 3 سنوات", kindPeriod, 0, 3},
		{"ar", "منذ 1 سنة", kindPeriod, 0, -1},
		{"ar", "بعد سنتين", kindPeriod, 0, 2},
		{"ar", "منذ عامين", kindPeriod, 0, -2},
		{"ar", "بعد 2 أعوام", kindPeriod, 0, 2},
		{"hi", "1 साल में", kindPeriod, 0, 1},
		{"hi", "2 वर्ष पहले", kindPeriod, 0, -2},
		{"fr", "dans 1 an", kindPeriod, 0, 1},
		{"fr", "il y a 2 ans", kindPeriod, 0, -2},
		{"de", "in 1 Jahr", kindPeriod, 0, 1},
		{"de", "in 2 Jahre", kindPeriod, 0, 2},
		{"de", "vor 2 Jahren", kindPeriod, 0, -2},
		{"es", "en 1 año", kindPeriod, 0, 1},
		{"es", "hace 2 años", kindPeriod, 0, -2},
		{"es", "en 1 ano", kindPeriod, 0, 1},
		{"pt", "em 1 ano", kindPeriod, 0, 1},
		{"pt", "há 2 anos", kindPeriod, 0, -2},
		{"ru", "через 1 год", kindPeriod, 0, 1},
		{"ru", "2 года назад", kindPeriod, 0, -2},
		{"ru", "5 лет назад", kindPeriod, 0, -5},
	}
	for _, tc := range cases {
		r, ok := parseGrammar(tc.input, testCtx{Locale: tc.locale})
		if !ok || r.kind != tc.wantKind || r.durNanos != tc.wantDur || r.periodYears != tc.wantYear {
			t.Errorf("parseGrammar(%q, %q) = %#v/%v, want kind=%v dur=%d years=%d",
				tc.input, tc.locale, r, ok, tc.wantKind, tc.wantDur, tc.wantYear)
		}
	}
}

func mustLoadLocation(t *testing.T, id string) *time.Location {
	t.Helper()
	z, err := gotime.LoadZone(id)
	if err != nil {
		t.Fatalf("gotime.LoadZone(%q): %v", id, err)
	}
	return z.Location()
}

func equalCivil(r result, want time.Time) bool {
	return r.year == want.Year() &&
		r.month == want.Month() &&
		r.day == want.Day() &&
		r.hour == want.Hour() &&
		r.minute == want.Minute() &&
		r.second == want.Second() &&
		r.nanosecond == want.Nanosecond()
}

func civilTime(r result) time.Time {
	return time.Date(r.year, r.month, r.day, r.hour, r.minute, r.second, r.nanosecond, time.UTC)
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
			ctx := testCtx{Locale: tc.locale, RelativeTo: ref}
			b.ReportAllocs()
			for b.Loop() {
				if _, ok := parseGrammar(tc.input, ctx); !ok {
					b.Fatalf("parseGrammar(%q, %q) failed", tc.input, tc.locale)
				}
			}
		})
	}
}
