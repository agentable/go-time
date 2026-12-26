package natural

import (
	"testing"
	"time"
)

var latinBase = time.Date(2026, 3, 2, 12, 0, 0, 0, time.UTC)

// ── French ───────────────────────────────────────────────────────────────────

func TestFrenchRelativeDates(t *testing.T) {
	ctx := testCtx{Locale: "fr", RelativeTo: latinBase}
	tests := []struct {
		input    string
		wantDays int
	}{
		{"aujourd'hui", 0},
		{"demain", 1},
		{"hier", -1},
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

func TestFrenchFutureDuration(t *testing.T) {
	ctx := testCtx{Locale: "fr", RelativeTo: latinBase}
	tests := []struct {
		input     string
		wantNanos int64
	}{
		{"dans 2 heures", 2 * int64(time.Hour)},
		{"dans 1 minute", int64(time.Minute)},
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

func TestFrenchFuturePeriod(t *testing.T) {
	ctx := testCtx{Locale: "fr", RelativeTo: latinBase}
	tests := []struct {
		input    string
		wantDays int32
	}{
		{"dans 3 jours", 3},
		{"dans 1 semaine", 7},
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

func TestFrenchPastDuration(t *testing.T) {
	ctx := testCtx{Locale: "fr", RelativeTo: latinBase}
	tests := []struct {
		input     string
		wantNanos int64
	}{
		{"il y a 1 heure", -int64(time.Hour)},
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

func TestFrenchPastPeriod(t *testing.T) {
	ctx := testCtx{Locale: "fr", RelativeTo: latinBase}
	r, ok := parseGrammar("il y a 3 jours", ctx)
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

// ── German ───────────────────────────────────────────────────────────────────

func TestGermanTier2(t *testing.T) {
	ctx := testCtx{Locale: "de", RelativeTo: latinBase}
	tests := []struct {
		input     string
		wantKind  resultKind
		wantDays  int
		wantNanos int64
	}{
		{"heute", kindDate, 0, 0},
		{"morgen", kindDate, 1, 0},
		{"gestern", kindDate, -1, 0},
		{"in 2 Stunden", kindDuration, 0, 2 * int64(time.Hour)},
		{"in 1 Minute", kindDuration, 0, int64(time.Minute)},
		{"vor 3 Tagen", kindPeriod, -3, 0},
		{"vor 1 Stunde", kindDuration, 0, -int64(time.Hour)},
	}
	for _, tt := range tests {
		r, ok := parseGrammar(tt.input, ctx)
		if !ok {
			t.Errorf("parseGrammar(%q) not ok", tt.input)
			continue
		}
		if r.kind != tt.wantKind {
			t.Errorf("parseGrammar(%q) kind=%v want %v", tt.input, r.kind, tt.wantKind)
			continue
		}
		switch tt.wantKind {
		case kindDate:
			wantDate := time.Date(2026, 3, 2+tt.wantDays, 0, 0, 0, 0, time.UTC)
			if !equalCivil(r, wantDate) {
				t.Errorf("parseGrammar(%q) time=%v want %v", tt.input, civilTime(r), wantDate)
			}
		case kindPeriod:
			if r.periodDays != int32(tt.wantDays) {
				t.Errorf("parseGrammar(%q) days=%d want %d", tt.input, r.periodDays, tt.wantDays)
			}
		case kindDuration:
			if r.durNanos != tt.wantNanos {
				t.Errorf("parseGrammar(%q) nanos=%d want %d", tt.input, r.durNanos, tt.wantNanos)
			}
		default:
			t.Fatalf("unhandled wantKind %v", tt.wantKind)
		}
	}
}

// ── Spanish ──────────────────────────────────────────────────────────────────

func TestSpanishTier2(t *testing.T) {
	ctx := testCtx{Locale: "es", RelativeTo: latinBase}
	tests := []struct {
		input     string
		wantKind  resultKind
		wantDays  int
		wantNanos int64
	}{
		{"hoy", kindDate, 0, 0},
		{"mañana", kindDate, 1, 0},
		{"ayer", kindDate, -1, 0},
		{"en 2 horas", kindDuration, 0, 2 * int64(time.Hour)},
		{"en 1 minuto", kindDuration, 0, int64(time.Minute)},
		{"hace 3 días", kindPeriod, -3, 0},
		{"hace 1 hora", kindDuration, 0, -int64(time.Hour)},
	}
	for _, tt := range tests {
		r, ok := parseGrammar(tt.input, ctx)
		if !ok {
			t.Errorf("parseGrammar(%q) not ok", tt.input)
			continue
		}
		if r.kind != tt.wantKind {
			t.Errorf("parseGrammar(%q) kind=%v want %v", tt.input, r.kind, tt.wantKind)
			continue
		}
		switch tt.wantKind {
		case kindDate:
			wantDate := time.Date(2026, 3, 2+tt.wantDays, 0, 0, 0, 0, time.UTC)
			if !equalCivil(r, wantDate) {
				t.Errorf("parseGrammar(%q) time=%v want %v", tt.input, civilTime(r), wantDate)
			}
		case kindPeriod:
			if r.periodDays != int32(tt.wantDays) {
				t.Errorf("parseGrammar(%q) days=%d want %d", tt.input, r.periodDays, tt.wantDays)
			}
		case kindDuration:
			if r.durNanos != tt.wantNanos {
				t.Errorf("parseGrammar(%q) nanos=%d want %d", tt.input, r.durNanos, tt.wantNanos)
			}
		default:
			t.Fatalf("unhandled wantKind %v", tt.wantKind)
		}
	}
}

// ── Portuguese ───────────────────────────────────────────────────────────────

func TestPortugueseTier2(t *testing.T) {
	ctx := testCtx{Locale: "pt", RelativeTo: latinBase}
	tests := []struct {
		input     string
		wantKind  resultKind
		wantDays  int
		wantNanos int64
	}{
		{"hoje", kindDate, 0, 0},
		{"amanhã", kindDate, 1, 0},
		{"ontem", kindDate, -1, 0},
		{"em 2 horas", kindDuration, 0, 2 * int64(time.Hour)},
		{"em 1 minuto", kindDuration, 0, int64(time.Minute)},
		{"há 3 dias", kindPeriod, -3, 0},
		{"ha 1 hora", kindDuration, 0, -int64(time.Hour)},
	}
	for _, tt := range tests {
		r, ok := parseGrammar(tt.input, ctx)
		if !ok {
			t.Errorf("parseGrammar(%q) not ok", tt.input)
			continue
		}
		if r.kind != tt.wantKind {
			t.Errorf("parseGrammar(%q) kind=%v want %v", tt.input, r.kind, tt.wantKind)
			continue
		}
		switch tt.wantKind {
		case kindDate:
			wantDate := time.Date(2026, 3, 2+tt.wantDays, 0, 0, 0, 0, time.UTC)
			if !equalCivil(r, wantDate) {
				t.Errorf("parseGrammar(%q) time=%v want %v", tt.input, civilTime(r), wantDate)
			}
		case kindPeriod:
			if r.periodDays != int32(tt.wantDays) {
				t.Errorf("parseGrammar(%q) days=%d want %d", tt.input, r.periodDays, tt.wantDays)
			}
		case kindDuration:
			if r.durNanos != tt.wantNanos {
				t.Errorf("parseGrammar(%q) nanos=%d want %d", tt.input, r.durNanos, tt.wantNanos)
			}
		default:
			t.Fatalf("unhandled wantKind %v", tt.wantKind)
		}
	}
}

// ── Russian ───────────────────────────────────────────────────────────────────

func TestRussianTier2(t *testing.T) {
	ctx := testCtx{Locale: "ru", RelativeTo: latinBase}
	tests := []struct {
		input     string
		wantKind  resultKind
		wantDays  int
		wantNanos int64
	}{
		{"сегодня", kindDate, 0, 0},
		{"завтра", kindDate, 1, 0},
		{"вчера", kindDate, -1, 0},
		{"через 2 часа", kindDuration, 0, 2 * int64(time.Hour)},
		{"через 1 минуту", kindDuration, 0, int64(time.Minute)},
		{"3 дня назад", kindPeriod, -3, 0},
		{"1 час назад", kindDuration, 0, -int64(time.Hour)},
	}
	for _, tt := range tests {
		r, ok := parseGrammar(tt.input, ctx)
		if !ok {
			t.Errorf("parseGrammar(%q) not ok", tt.input)
			continue
		}
		if r.kind != tt.wantKind {
			t.Errorf("parseGrammar(%q) kind=%v want %v", tt.input, r.kind, tt.wantKind)
			continue
		}
		switch tt.wantKind {
		case kindDate:
			wantDate := time.Date(2026, 3, 2+tt.wantDays, 0, 0, 0, 0, time.UTC)
			if !equalCivil(r, wantDate) {
				t.Errorf("parseGrammar(%q) time=%v want %v", tt.input, civilTime(r), wantDate)
			}
		case kindPeriod:
			if r.periodDays != int32(tt.wantDays) {
				t.Errorf("parseGrammar(%q) days=%d want %d", tt.input, r.periodDays, tt.wantDays)
			}
		case kindDuration:
			if r.durNanos != tt.wantNanos {
				t.Errorf("parseGrammar(%q) nanos=%d want %d", tt.input, r.durNanos, tt.wantNanos)
			}
		default:
			t.Fatalf("unhandled wantKind %v", tt.wantKind)
		}
	}
}

// ── exact seconds and calendar months ────────────────────────────────────────

func TestFrenchSecondsAndMonths(t *testing.T) {
	ctx := testCtx{Locale: "fr", RelativeTo: latinBase}
	durationTests := []struct {
		input string
		want  int64
	}{
		{"dans 30 secondes", 30 * int64(time.Second)},
		{"il y a 1 seconde", -int64(time.Second)},
	}
	for _, tt := range durationTests {
		r, ok := parseGrammar(tt.input, ctx)
		if !ok {
			t.Errorf("parseGrammar(%q) not ok", tt.input)
			continue
		}
		if r.kind != kindDuration {
			t.Errorf("parseGrammar(%q) kind=%v want kindDuration", tt.input, r.kind)
			continue
		}
		if r.durNanos != tt.want {
			t.Errorf("parseGrammar(%q) nanos=%d want %d", tt.input, r.durNanos, tt.want)
		}
	}

	periodTests := []struct {
		input      string
		wantMonths int32
	}{
		{"dans 2 mois", 2},
		{"il y a 3 mois", -3},
	}
	for _, tt := range periodTests {
		r, ok := parseGrammar(tt.input, ctx)
		if !ok {
			t.Errorf("parseGrammar(%q) not ok", tt.input)
			continue
		}
		if r.kind != kindPeriod {
			t.Errorf("parseGrammar(%q) kind=%v want kindPeriod", tt.input, r.kind)
			continue
		}
		if r.periodMonths != tt.wantMonths {
			t.Errorf("parseGrammar(%q) months=%d want %d", tt.input, r.periodMonths, tt.wantMonths)
		}
	}
}

// ── Russian prefix-based unit lookup ─────────────────────────────────────────

func TestRussianUnitPrefixes(t *testing.T) {
	ctx := testCtx{Locale: "ru", RelativeTo: latinBase}
	tests := []struct {
		input      string
		wantNanos  int64
		wantMonths int32
		wantDays   int32
	}{
		// недели/недель covers prefix "недел"
		{input: "через 2 недели", wantDays: 14},
		{input: "1 неделю назад", wantDays: -7},
		// дней/дня covers prefix "ден" and "дн"
		{input: "5 дней назад", wantDays: -5},
		{input: "через 1 день", wantDays: 1},
		// месяца/месяцев covers prefix "месяц"
		{input: "через 2 месяца", wantMonths: 2},
		{input: "3 месяца назад", wantMonths: -3},
		// секунд/секунды covers prefix "секунд"
		{input: "через 10 секунд", wantNanos: 10 * int64(time.Second)},
		// минут covers prefix "минут"
		{input: "через 5 минут", wantNanos: 5 * int64(time.Minute)},
	}
	for _, tt := range tests {
		r, ok := parseGrammar(tt.input, ctx)
		if !ok {
			t.Errorf("parseGrammar(%q) not ok", tt.input)
			continue
		}
		if tt.wantMonths != 0 {
			if r.kind != kindPeriod {
				t.Errorf("parseGrammar(%q) kind=%v want kindPeriod", tt.input, r.kind)
				continue
			}
			if r.periodMonths != tt.wantMonths {
				t.Errorf("parseGrammar(%q) months=%d want %d", tt.input, r.periodMonths, tt.wantMonths)
			}
			continue
		}
		if tt.wantDays != 0 {
			if r.kind != kindPeriod {
				t.Errorf("parseGrammar(%q) kind=%v want kindPeriod", tt.input, r.kind)
				continue
			}
			if r.periodDays != tt.wantDays {
				t.Errorf("parseGrammar(%q) days=%d want %d", tt.input, r.periodDays, tt.wantDays)
			}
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

// ── Locale prefix matching ────────────────────────────────────────────────────

func TestLatinLocalePrefixMatching(t *testing.T) {
	tests := []struct {
		locale string
		input  string
		wantOK bool
	}{
		{"fr-FR", "aujourd'hui", true},
		{"fr-CA", "demain", true},
		{"de-DE", "heute", true},
		{"de-AT", "morgen", true},
		{"es-ES", "hoy", true},
		{"es-MX", "mañana", true},
		{"pt-BR", "hoje", true},
		{"pt-PT", "amanhã", true},
		{"ru-RU", "сегодня", true},
		{"fr-FR", "pas une date", false},
	}
	for _, tt := range tests {
		ctx := testCtx{Locale: tt.locale, RelativeTo: latinBase}
		_, ok := parseGrammar(tt.input, ctx)
		if ok != tt.wantOK {
			t.Errorf("parseGrammar(%q, locale=%q) ok = %v, want %v", tt.input, tt.locale, ok, tt.wantOK)
		}
	}
}
