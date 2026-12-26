package natural

import (
	"testing"
	"time"
)

func jaCtx() testCtx {
	return testCtx{
		Locale:     "ja",
		RelativeTo: time.Date(2026, 3, 30, 12, 0, 0, 0, time.UTC), // Monday
	}
}

func TestJa_RelativeDate(t *testing.T) {
	ctx := jaCtx()
	loc := mustLoadLocation(t, "Asia/Tokyo")
	ref := time.Date(2026, 3, 30, 12, 0, 0, 0, loc)
	today := time.Date(ref.Year(), ref.Month(), ref.Day(), 0, 0, 0, 0, loc)

	tests := []struct {
		input string
		want  time.Time
	}{
		{"今日", today},
		{"明日", today.AddDate(0, 0, 1)},
		{"昨日", today.AddDate(0, 0, -1)},
		{"明後日", today.AddDate(0, 0, 2)},
		{"一昨日", today.AddDate(0, 0, -2)},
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

func TestJa_WeekRelative(t *testing.T) {
	// RelativeTo = 2026-03-30 (Monday)
	ctx := jaCtx()
	loc := mustLoadLocation(t, "Asia/Tokyo")

	tests := []struct {
		input    string
		wantDate time.Time
	}{
		// 来週月曜日 → 2026-04-06
		{"来週月曜日", time.Date(2026, 4, 6, 0, 0, 0, 0, loc)},
		// 今週金曜日 → 2026-04-03
		{"今週金曜日", time.Date(2026, 4, 3, 0, 0, 0, 0, loc)},
		// 先週水曜日 → 2026-03-25
		{"先週水曜日", time.Date(2026, 3, 25, 0, 0, 0, 0, loc)},
		// Without 日 suffix
		{"来週月曜", time.Date(2026, 4, 6, 0, 0, 0, 0, loc)},
		{"今週金曜", time.Date(2026, 4, 3, 0, 0, 0, 0, loc)},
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

func TestJa_DateTime(t *testing.T) {
	ctx := jaCtx()
	loc := mustLoadLocation(t, "Asia/Tokyo")
	today := time.Date(2026, 3, 30, 0, 0, 0, 0, loc)
	tomorrow := today.AddDate(0, 0, 1)

	tests := []struct {
		input    string
		wantTime time.Time
	}{
		// 来週金曜日の午後3時 → 2026-04-10 15:00
		{"来週金曜日の午後3時", time.Date(2026, 4, 10, 15, 0, 0, 0, loc)},
		// 明日の午前10時 → tomorrow 10:00
		{"明日の午前10時", time.Date(tomorrow.Year(), tomorrow.Month(), tomorrow.Day(), 10, 0, 0, 0, loc)},
		// 今日の午後2時30分 → today 14:30
		{"今日の午後2時30分", time.Date(today.Year(), today.Month(), today.Day(), 14, 30, 0, 0, loc)},
		{"今日の7時", time.Date(today.Year(), today.Month(), today.Day(), 7, 0, 0, 0, loc)},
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

func TestJa_Duration(t *testing.T) {
	ctx := jaCtx()
	hour := int64(time.Hour)
	minute := int64(time.Minute)

	tests := []struct {
		input     string
		wantNanos int64
	}{
		{"2時間後", 2 * hour},
		{"30分前", -30 * minute},
		{"1時間後", hour},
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

func TestJa_Period(t *testing.T) {
	ctx := jaCtx()
	tests := []struct {
		input     string
		wantYears int32
		wantDays  int32
	}{
		{input: "1年後", wantYears: 1},
		{input: "3日後", wantDays: 3},
	}
	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			r, ok := parseGrammar(tt.input, ctx)
			if !ok {
				t.Fatal("Parse returned ok=false")
			}
			if r.kind != kindPeriod {
				t.Fatalf("resultKind = %v, want kindPeriod", r.kind)
			}
			if r.periodYears != tt.wantYears {
				t.Errorf("PeriodYears = %d, want %d", r.periodYears, tt.wantYears)
			}
			if r.periodDays != tt.wantDays {
				t.Errorf("PeriodDays = %d, want %d", r.periodDays, tt.wantDays)
			}
		})
	}
}

func TestJa_NonMatch(t *testing.T) {
	ctx := jaCtx()
	tests := []string{"today", "今天", "2026-03-30", ""}
	for _, input := range tests {
		t.Run(input, func(t *testing.T) {
			_, ok := parseGrammar(input, ctx)
			if ok {
				t.Errorf("parseGrammar(%q) returned ok=true, want false", input)
			}
		})
	}
}

func TestJa_NonJaLocale(t *testing.T) {
	ctx := testCtx{Locale: "en", RelativeTo: time.Now()}
	_, ok := parseGrammar("今日", ctx)
	if ok {
		t.Error("ja parser should not handle 'en' locale")
	}
}

func TestJa_WeekRelative_AdditionalWeekdays(t *testing.T) {
	t.Parallel()

	ctx := jaCtx()
	loc := mustLoadLocation(t, "Asia/Tokyo")
	tests := []struct {
		input    string
		wantDate time.Time
	}{
		{input: "今週火曜日", wantDate: time.Date(2026, 3, 31, 0, 0, 0, 0, loc)},
		{input: "今週木曜日", wantDate: time.Date(2026, 4, 2, 0, 0, 0, 0, loc)},
		{input: "今週土曜日", wantDate: time.Date(2026, 4, 4, 0, 0, 0, 0, loc)},
		{input: "今週日曜日", wantDate: time.Date(2026, 4, 5, 0, 0, 0, 0, loc)},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			t.Parallel()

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
