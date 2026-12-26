package natural

import (
	"testing"
	"time"
)

var hiBase = time.Date(2026, 3, 2, 12, 0, 0, 0, time.UTC)

func TestHindiRelativeDates(t *testing.T) {
	ctx := testCtx{Locale: "hi", RelativeTo: hiBase}
	tests := []struct {
		input    string
		wantDays int
	}{
		{"आज", 0},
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

func TestHindiFutureDuration(t *testing.T) {
	ctx := testCtx{Locale: "hi", RelativeTo: hiBase}
	tests := []struct {
		input     string
		wantNanos int64
	}{
		{"2 घंटे में", 2 * int64(time.Hour)},
		{"2 घंटे बाद", 2 * int64(time.Hour)},
		{"1 मिनट में", int64(time.Minute)},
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

func TestHindiFuturePeriod(t *testing.T) {
	ctx := testCtx{Locale: "hi", RelativeTo: hiBase}
	tests := []struct {
		input    string
		wantDays int32
	}{
		{"3 दिन बाद", 3},
		{"1 सप्ताह में", 7},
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

func TestHindiPastDuration(t *testing.T) {
	ctx := testCtx{Locale: "hi", RelativeTo: hiBase}
	tests := []struct {
		input     string
		wantNanos int64
	}{
		{"1 घंटे पहले", -int64(time.Hour)},
		{"2 मिनट पहले", -2 * int64(time.Minute)},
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

func TestHindiPastPeriod(t *testing.T) {
	ctx := testCtx{Locale: "hi", RelativeTo: hiBase}
	r, ok := parseGrammar("3 दिन पहले", ctx)
	if !ok {
		t.Fatal("Parse returned ok=false")
	}
	if r.kind != kindPeriod {
		t.Fatalf("resultKind = %v, want kindPeriod", r.kind)
	}
	if r.periodDays != -3 {
		t.Errorf("PeriodDays = %d, want -3", r.periodDays)
	}
}

func TestHindiLocalePrefixMatching(t *testing.T) {
	for _, tc := range []struct {
		input  string
		wantOK bool
	}{
		{input: "आज", wantOK: true},
		{input: "समय नहीं", wantOK: false},
	} {
		ctx := testCtx{Locale: "hi-IN", RelativeTo: hiBase}
		_, ok := parseGrammar(tc.input, ctx)
		if ok != tc.wantOK {
			t.Errorf("parseGrammar(%q, locale=hi-IN) ok = %v, want %v", tc.input, ok, tc.wantOK)
		}
	}
}
