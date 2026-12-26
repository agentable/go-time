package natural

import (
	"testing"
	"time"
)

// zhCtx returns a testCtx with a fixed civil reference (2026-03-30 Monday).
func zhCtx(locale string) testCtx {
	return testCtx{
		Locale:     locale,
		RelativeTo: time.Date(2026, 3, 30, 12, 0, 0, 0, time.UTC),
	}
}

func TestZh_RelativeDate(t *testing.T) {
	ctx := zhCtx("zh-Hans")
	loc := mustLoadLocation(t, "Asia/Shanghai")
	ref := time.Date(2026, 3, 30, 12, 0, 0, 0, loc)
	today := time.Date(ref.Year(), ref.Month(), ref.Day(), 0, 0, 0, 0, loc)

	tests := []struct {
		input string
		want  time.Time
	}{
		{"今天", today},
		{"明天", today.AddDate(0, 0, 1)},
		{"昨天", today.AddDate(0, 0, -1)},
		{"后天", today.AddDate(0, 0, 2)},
		{"後天", today.AddDate(0, 0, 2)},
		{"前天", today.AddDate(0, 0, -2)},
	}
	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			r, ok := parseGrammar(tt.input, ctx)
			if !ok {
				t.Fatalf("parseGrammar(%q) returned ok=false", tt.input)
			}
			if r.kind != kindDate {
				t.Fatalf("resultKind = %v, want kindDate", r.kind)
			}
			if !equalCivil(r, tt.want) {
				t.Errorf("Time = %v, want %v", civilTime(r), tt.want)
			}
		})
	}
}

func TestZh_WeekRelative(t *testing.T) {
	// RelativeTo = 2026-03-30 (Monday)
	ctx := zhCtx("zh-Hans")
	loc := mustLoadLocation(t, "Asia/Shanghai")

	tests := []struct {
		input    string
		wantDate time.Time
	}{
		// 下周五 with RelativeTo=Monday 2026-03-30 → 2026-04-10 (Friday)
		{"下周五", time.Date(2026, 4, 10, 0, 0, 0, 0, loc)},
		// 本周五 → 2026-04-03 (this week's Friday)
		{"本周五", time.Date(2026, 4, 3, 0, 0, 0, 0, loc)},
		// 上周三 → 2026-03-25 (last Wednesday)
		{"上周三", time.Date(2026, 3, 25, 0, 0, 0, 0, loc)},
		// Traditional variants
		{"下週五", time.Date(2026, 4, 10, 0, 0, 0, 0, loc)},
		{"本週五", time.Date(2026, 4, 3, 0, 0, 0, 0, loc)},
		{"上週三", time.Date(2026, 3, 25, 0, 0, 0, 0, loc)},
		{"這週一", time.Date(2026, 3, 30, 0, 0, 0, 0, loc)},
		{"本周二", time.Date(2026, 3, 31, 0, 0, 0, 0, loc)},
		{"本周四", time.Date(2026, 4, 2, 0, 0, 0, 0, loc)},
		{"本周六", time.Date(2026, 4, 4, 0, 0, 0, 0, loc)},
		{"本周日", time.Date(2026, 4, 5, 0, 0, 0, 0, loc)},
		{"本週天", time.Date(2026, 4, 5, 0, 0, 0, 0, loc)},
	}
	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			r, ok := parseGrammar(tt.input, ctx)
			if !ok {
				t.Fatalf("parseGrammar(%q) returned ok=false", tt.input)
			}
			if r.kind != kindDate {
				t.Fatalf("resultKind = %v, want kindDate", r.kind)
			}
			if !equalCivil(r, tt.wantDate) {
				t.Errorf("Time = %v, want %v", civilTime(r), tt.wantDate)
			}
		})
	}
}

func TestZh_MonthRelative(t *testing.T) {
	ctx := zhCtx("zh-Hans")
	for _, input := range []string{"下个月", "下個月", "上个月", "上個月"} {
		r, ok := parseGrammar(input, ctx)
		if !ok || r.kind != kindInvalid || r.errorKind != errorInvalidDate || !r.needsReference || r.errHint == "" {
			t.Errorf("%s: %+v, recognized=%v", input, r, ok)
		}
	}
	r, ok := parseGrammar("本月底", ctx)
	if !ok || r.kind != kindDate || r.year != 2026 || r.month != time.March || r.day != 31 {
		t.Errorf("month end: %+v, recognized=%v", r, ok)
	}
}

func TestZh_DateTime(t *testing.T) {
	ctx := zhCtx("zh-Hans")
	loc := mustLoadLocation(t, "Asia/Shanghai")
	today := time.Date(2026, 3, 30, 0, 0, 0, 0, loc)
	tomorrow := today.AddDate(0, 0, 1)

	tests := []struct {
		input    string
		wantTime time.Time
	}{
		// 今天下午三点 → today 15:00
		{"今天下午三点", time.Date(today.Year(), today.Month(), today.Day(), 15, 0, 0, 0, loc)},
		// 明天早上九点半 → tomorrow 09:30
		{"明天早上九点半", time.Date(tomorrow.Year(), tomorrow.Month(), tomorrow.Day(), 9, 30, 0, 0, loc)},
		// 今天上午十点 → today 10:00
		{"今天上午十点", time.Date(today.Year(), today.Month(), today.Day(), 10, 0, 0, 0, loc)},
		// 今天晚上八点 → today 20:00
		{"今天晚上八点", time.Date(today.Year(), today.Month(), today.Day(), 20, 0, 0, 0, loc)},
		{"今天下午十二点", time.Date(today.Year(), today.Month(), today.Day(), 12, 0, 0, 0, loc)},
		{"今天下午十一点", time.Date(today.Year(), today.Month(), today.Day(), 23, 0, 0, 0, loc)},
		{"今天13点45分", time.Date(today.Year(), today.Month(), today.Day(), 13, 45, 0, 0, loc)},
		{"今天九点半", time.Date(today.Year(), today.Month(), today.Day(), 9, 30, 0, 0, loc)},
		{"下周五下午三点", time.Date(2026, 4, 10, 15, 0, 0, 0, loc)},
	}
	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			r, ok := parseGrammar(tt.input, ctx)
			if !ok {
				t.Fatalf("parseGrammar(%q) returned ok=false", tt.input)
			}
			if r.kind != kindDateTime {
				t.Fatalf("resultKind = %v, want kindDateTime", r.kind)
			}
			if !equalCivil(r, tt.wantTime) {
				t.Errorf("Time = %v, want %v", civilTime(r), tt.wantTime)
			}
		})
	}
}

func TestZh_Duration(t *testing.T) {
	ctx := zhCtx("zh-Hans")
	hour := int64(time.Hour)
	minute := int64(time.Minute)

	tests := []struct {
		input     string
		wantNanos int64
	}{
		{"两小时后", 2 * hour},
		{"2小时后", 2 * hour},
		{"30分钟前", -30 * minute},
		// Traditional
		{"兩小時後", 2 * hour},
		{"30分鐘前", -30 * minute},
		{"十一分钟后", 11 * minute},
		{"十二分钟后", 12 * minute},
		{"二十分钟后", 20 * minute},
		{"二十一分钟后", 21 * minute},
		{"四分钟后", 4 * minute},
		{"五分钟后", 5 * minute},
		{"六分钟后", 6 * minute},
		{"七分钟后", 7 * minute},
		{"一百分钟后", 100 * minute},
		{"一百零一分钟后", 101 * minute},
		{"两百零一分钟后", 201 * minute},
		{"兩百零一分鐘後", 201 * minute},
		{"一百二十一分钟后", 121 * minute},
		{"一千零一十分钟后", 1010 * minute},
		{"一千一百一十一分钟后", 1111 * minute},
	}
	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			r, ok := parseGrammar(tt.input, ctx)
			if !ok {
				t.Fatalf("parseGrammar(%q) returned ok=false", tt.input)
			}
			if r.kind != kindDuration {
				t.Fatalf("resultKind = %v, want kindDuration", r.kind)
			}
			if r.durNanos != tt.wantNanos {
				t.Errorf("DurNanos = %d, want %d", r.durNanos, tt.wantNanos)
			}
		})
	}
}

func TestZh_InvalidNumericComposition(t *testing.T) {
	t.Parallel()

	for _, input := range []string{
		"十十分钟后",
		"一二分钟后",
		"百百天后",
		"一百一分鐘後",
		"一千一分鐘後",
		"零一分钟后",
		"两十分钟后",
		"二十一百分钟后",
		"一千一十分钟后",
		"一百零两分钟后",
		"一百零兩分鐘後",
	} {
		t.Run(input, func(t *testing.T) {
			t.Parallel()

			if r, ok := parseGrammar(input, zhCtx("zh-Hans")); ok {
				t.Fatalf("parseGrammar(%q) = %#v, true; want no match", input, r)
			}
		})
	}
}

func TestZh_Overflow(t *testing.T) {
	t.Parallel()

	for _, input := range []string{
		"9223372036854775808分钟后",
		"2562048小时后",
		"2147483648天后",
		"306783379周后",
	} {
		t.Run(input, func(t *testing.T) {
			t.Parallel()

			r, ok := parseGrammar(input, zhCtx("zh-Hans"))
			if !ok {
				t.Fatalf("parseGrammar(%q) returned ok=false, want recognized overflow", input)
			}
			if r.kind != kindInvalid || r.errorKind != errorOverflow {
				t.Fatalf("parseGrammar(%q) = %#v, want errorOverflow", input, r)
			}
			if r.errHint == "" {
				t.Fatalf("parseGrammar(%q).errHint is empty", input)
			}
		})
	}
}

func TestZh_Period(t *testing.T) {
	ctx := zhCtx("zh-Hans")
	tests := []struct {
		input      string
		wantDays   int32
		wantMonths int32
	}{
		{input: "3天后", wantDays: 3},
		{input: "3个月后", wantMonths: 3},
	}
	for _, tc := range tests {
		t.Run(tc.input, func(t *testing.T) {
			r, ok := parseGrammar(tc.input, ctx)
			if !ok {
				t.Fatal("Parse returned ok=false")
			}
			if r.kind != kindPeriod {
				t.Fatalf("resultKind = %v, want kindPeriod", r.kind)
			}
			if r.periodDays != tc.wantDays || r.periodMonths != tc.wantMonths {
				t.Errorf("period days/months = %d/%d, want %d/%d", r.periodDays, r.periodMonths, tc.wantDays, tc.wantMonths)
			}
		})
	}
}

func TestZh_NonMatch(t *testing.T) {
	ctx := zhCtx("zh-Hans")
	tests := []string{
		"hello",
		"tomorrow",
		"2026-03-30",
		"",
	}
	for _, input := range tests {
		t.Run(input, func(t *testing.T) {
			_, ok := parseGrammar(input, ctx)
			if ok {
				t.Errorf("parseGrammar(%q) returned ok=true, want false", input)
			}
		})
	}
}

func TestZh_NonZhLocale(t *testing.T) {
	ctx := testCtx{Locale: "en", RelativeTo: time.Now()}
	_, ok := parseGrammar("今天", ctx)
	if ok {
		t.Error("zh parser should not handle 'en' locale")
	}
}
