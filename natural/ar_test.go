package natural

import (
	"testing"
	"time"
)

var arBase = time.Date(2026, 3, 2, 12, 0, 0, 0, time.UTC)

func TestArabicRelativeDates(t *testing.T) {
	ctx := testCtx{Locale: "ar", RelativeTo: arBase}
	tests := []struct {
		input    string
		wantDays int
	}{
		{"اليوم", 0},
		{"غداً", 1},
		{"غدا", 1}, // without tashkeel
		{"أمس", -1},
	}
	for _, tt := range tests {
		r, ok := parseGrammar(tt.input, ctx)
		if !ok {
			t.Errorf("parseGrammar(%q) not ok", tt.input)
			continue
		}
		if r.kind != kindDate {
			t.Errorf("parseGrammar(%q) kind=%v want kindDate", tt.input, r.kind)
			continue
		}
		wantDate := time.Date(2026, 3, 2+tt.wantDays, 0, 0, 0, 0, time.UTC)
		if !equalCivil(r, wantDate) {
			t.Errorf("parseGrammar(%q) time=%v want %v", tt.input, civilTime(r), wantDate)
		}
	}
}

func TestArabicNumericFutureDuration(t *testing.T) {
	ctx := testCtx{Locale: "ar", RelativeTo: arBase}
	tests := []struct {
		input     string
		wantNanos int64
	}{
		{"بعد 3 ساعات", 3 * int64(time.Hour)},
		{"بعد 1 دقيقة", int64(time.Minute)},
	}
	for _, tt := range tests {
		r, ok := parseGrammar(tt.input, ctx)
		if !ok {
			t.Errorf("parseGrammar(%q) not ok", tt.input)
			continue
		}
		if r.kind != kindDuration {
			t.Errorf("parseGrammar(%q) kind=%v want kindDuration", tt.input, r.kind)
			continue
		}
		if r.durNanos != tt.wantNanos {
			t.Errorf("parseGrammar(%q) nanos=%d want %d", tt.input, r.durNanos, tt.wantNanos)
		}
	}
}

func TestArabicNumericFuturePeriod(t *testing.T) {
	ctx := testCtx{Locale: "ar", RelativeTo: arBase}
	tests := []struct {
		input    string
		wantDays int32
	}{
		{"بعد 5 أيام", 5},
		{"بعد 2 أسابيع", 14},
	}
	for _, tt := range tests {
		r, ok := parseGrammar(tt.input, ctx)
		if !ok {
			t.Errorf("parseGrammar(%q) not ok", tt.input)
			continue
		}
		if r.kind != kindPeriod {
			t.Errorf("parseGrammar(%q) kind=%v want kindPeriod", tt.input, r.kind)
			continue
		}
		if r.periodDays != tt.wantDays {
			t.Errorf("parseGrammar(%q) days=%d want %d", tt.input, r.periodDays, tt.wantDays)
		}
	}
}

func TestArabicDualDuration(t *testing.T) {
	ctx := testCtx{Locale: "ar", RelativeTo: arBase}
	tests := []struct {
		input     string
		wantNanos int64
	}{
		{"بعد ساعتين", 2 * int64(time.Hour)},
		{"منذ ساعتين", -2 * int64(time.Hour)},
		{"بعد دقيقتين", 2 * int64(time.Minute)},
	}
	for _, tt := range tests {
		r, ok := parseGrammar(tt.input, ctx)
		if !ok {
			t.Errorf("parseGrammar(%q) not ok", tt.input)
			continue
		}
		if r.kind != kindDuration {
			t.Errorf("parseGrammar(%q) kind=%v want kindDuration", tt.input, r.kind)
			continue
		}
		if r.durNanos != tt.wantNanos {
			t.Errorf("parseGrammar(%q) nanos=%d want %d", tt.input, r.durNanos, tt.wantNanos)
		}
	}
}

func TestArabicDualPeriod(t *testing.T) {
	ctx := testCtx{Locale: "ar", RelativeTo: arBase}
	tests := []struct {
		input      string
		wantDays   int32
		wantMonths int32
	}{
		{input: "بعد يومين", wantDays: 2},
		{input: "بعد أسبوعين", wantDays: 14},
		{input: "بعد شهرين", wantMonths: 2},
	}
	for _, tt := range tests {
		r, ok := parseGrammar(tt.input, ctx)
		if !ok {
			t.Errorf("parseGrammar(%q) not ok", tt.input)
			continue
		}
		if r.kind != kindPeriod {
			t.Errorf("parseGrammar(%q) kind=%v want kindPeriod", tt.input, r.kind)
			continue
		}
		if r.periodDays != tt.wantDays {
			t.Errorf("parseGrammar(%q) days=%d want %d", tt.input, r.periodDays, tt.wantDays)
		}
		if r.periodMonths != tt.wantMonths {
			t.Errorf("parseGrammar(%q) months=%d want %d", tt.input, r.periodMonths, tt.wantMonths)
		}
	}
}

func TestArabicPastDuration(t *testing.T) {
	ctx := testCtx{Locale: "ar", RelativeTo: arBase}
	tests := []struct {
		input     string
		wantNanos int64
	}{
		{"منذ 1 ساعة", -int64(time.Hour)},
	}
	for _, tt := range tests {
		r, ok := parseGrammar(tt.input, ctx)
		if !ok {
			t.Errorf("parseGrammar(%q) not ok", tt.input)
			continue
		}
		if r.kind != kindDuration {
			t.Errorf("parseGrammar(%q) kind=%v want kindDuration", tt.input, r.kind)
			continue
		}
		if r.durNanos != tt.wantNanos {
			t.Errorf("parseGrammar(%q) nanos=%d want %d", tt.input, r.durNanos, tt.wantNanos)
		}
	}
}

func TestArabicPastPeriod(t *testing.T) {
	ctx := testCtx{Locale: "ar", RelativeTo: arBase}
	tests := []struct {
		input    string
		wantDays int32
	}{
		{"منذ 3 أيام", -3},
		{"منذ 2 أسابيع", -14},
	}
	for _, tt := range tests {
		r, ok := parseGrammar(tt.input, ctx)
		if !ok {
			t.Errorf("parseGrammar(%q) not ok", tt.input)
			continue
		}
		if r.kind != kindPeriod {
			t.Errorf("parseGrammar(%q) kind=%v want kindPeriod", tt.input, r.kind)
			continue
		}
		if r.periodDays != tt.wantDays {
			t.Errorf("parseGrammar(%q) days=%d want %d", tt.input, r.periodDays, tt.wantDays)
		}
	}
}

func TestArabicLocalePrefixMatching(t *testing.T) {
	tests := []struct {
		locale string
		input  string
		wantOK bool
	}{
		{"ar-SA", "اليوم", true},
		{"ar-EG", "غدا", true},
		{"ar-MA", "أمس", true},
		{"ar-SA", "ليس وقتا", false},
	}
	for _, tt := range tests {
		ctx := testCtx{Locale: tt.locale, RelativeTo: arBase}
		_, ok := parseGrammar(tt.input, ctx)
		if ok != tt.wantOK {
			t.Errorf("parseGrammar(%q, locale=%q) ok = %v, want %v", tt.input, tt.locale, ok, tt.wantOK)
		}
	}
}
