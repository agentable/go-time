package gotime

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/agentable/go-time/internal/natural"

	"golang.org/x/text/language"
)

// fixedNow is a stable reference time for natural language tests: 2026-03-30 (Monday) 12:00 UTC
var fixedNow = InstantFromTime(time.Date(2026, 3, 30, 12, 0, 0, 0, time.UTC))

func TestParse_Natural_Zh(t *testing.T) {
	tests := []struct {
		input    string
		locale   string
		zone     string
		wantKind Kind
		wantDate [3]int // year, month, day (0 = don't check)
		wantHour int    // -1 = don't check
	}{
		{"今天", "zh-Hans", "Asia/Shanghai", KindDate, [3]int{2026, 3, 30}, -1},
		{"明天", "zh-Hans", "Asia/Shanghai", KindDate, [3]int{2026, 3, 31}, -1},
		{"昨天", "zh-Hans", "Asia/Shanghai", KindDate, [3]int{2026, 3, 29}, -1},
		{"今天下午三点", "zh-Hans", "Asia/Shanghai", KindDateTime, [3]int{2026, 3, 30}, 15},
	}
	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			r := Parse(tt.input,
				WithInputLocale(language.MustParse(tt.locale)),
				WithZone(MustLoadZone(tt.zone)),
				WithReference(fixedNow),
			)
			if r.Status() != StatusResolved {
				t.Fatalf("status = %v (err=%v), want Resolved", r.Status(), r.Error)
			}
			if r.Kind() != tt.wantKind {
				t.Fatalf("Kind = %v, want %v", r.Kind(), tt.wantKind)
			}
			if tt.wantKind == KindDate {
				d, _ := r.Date()
				if tt.wantDate[0] != 0 {
					if d.Year() != tt.wantDate[0] || int(d.Month()) != tt.wantDate[1] || d.Day() != tt.wantDate[2] {
						t.Errorf("date = %v, want %04d-%02d-%02d", d, tt.wantDate[0], tt.wantDate[1], tt.wantDate[2])
					}
				}
			}
			if tt.wantKind == KindDateTime && tt.wantHour >= 0 {
				dt, _ := r.DateTime()
				if dt.Clock().Hour() != tt.wantHour {
					t.Errorf("hour = %d, want %d", dt.Clock().Hour(), tt.wantHour)
				}
			}
		})
	}
}

func TestParse_Natural_En(t *testing.T) {
	tests := []struct {
		input    string
		wantKind Kind
		wantDate [3]int
		wantHour int
	}{
		{"tomorrow", KindDate, [3]int{2026, 3, 31}, -1},
		{"today", KindDate, [3]int{2026, 3, 30}, -1},
		{"tomorrow at 3pm", KindDateTime, [3]int{2026, 3, 31}, 15},
		{"in 2 hours", KindDuration, [3]int{}, -1},
	}
	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			r := Parse(tt.input,
				WithInputLocale(language.English),
				WithZone(MustLoadZone("America/New_York")),
				WithReference(fixedNow),
			)
			if r.Status() != StatusResolved {
				t.Fatalf("status = %v (err=%v), want Resolved", r.Status(), r.Error)
			}
			if r.Kind() != tt.wantKind {
				t.Fatalf("Kind = %v, want %v", r.Kind(), tt.wantKind)
			}
			if tt.wantKind == KindDuration {
				d, _ := r.Duration()
				want := 2 * time.Hour
				if d.Std() != want {
					t.Errorf("duration = %v, want %v", d.Std(), want)
				}
			}
		})
	}
}

func TestParse_Natural_RelativeDateRequiresReference(t *testing.T) {
	t.Parallel()

	r := Parse("tomorrow",
		WithInputLocale(language.English),
		WithZone(MustLoadZone("America/New_York")),
	)
	if r.Status() != StatusInvalid {
		t.Fatalf("Parse(tomorrow).Status = %s, want %s", r.Status(), StatusInvalid)
	}
	if !errors.Is(r.Error, ErrInvalidFormat) {
		t.Fatalf("Parse(tomorrow).Error = %v, want ErrInvalidFormat", r.Error)
	}
}

func TestParse_Natural_ExplicitZeroReferenceIsPresent(t *testing.T) {
	t.Parallel()

	r := Parse("tomorrow",
		WithInputLocale(language.English),
		WithZone(Zone{}),
		WithReference(Instant{}),
	)
	if r.Status() != StatusResolved || r.Kind() != KindDate {
		t.Fatalf("Parse(tomorrow) status/kind = %q/%q (error=%v), want resolved/date", r.Status(), r.Kind(), r.Error)
	}
	d, ok := r.Date()
	if !ok {
		t.Fatal("Date() ok=false, want true")
	}
	want := mustDate(1, time.January, 2)
	if !d.Equal(want) {
		t.Fatalf("Parse(tomorrow) date = %v, want %v", d, want)
	}
}

func TestParse_Natural_ReferenceUsesExplicitZoneDate(t *testing.T) {
	t.Parallel()

	zone := MustLoadZone("America/New_York")
	reference := InstantFromTime(time.Date(2026, time.March, 31, 0, 30, 0, 0, time.UTC))
	r := Parse("tomorrow",
		WithInputLocale(language.English),
		WithZone(zone),
		WithReference(reference),
	)
	if r.Status() != StatusResolved {
		t.Fatalf("Parse(tomorrow).Status = %s (error=%v), want %s", r.Status(), r.Error, StatusResolved)
	}
	d, ok := r.Date()
	if !ok {
		t.Fatal("Parse(tomorrow).Date() ok = false, want true")
	}
	want := mustDate(2026, time.March, 31)
	if !d.Equal(want) {
		t.Fatalf("Parse(tomorrow).Date() = %s, want %s", d, want)
	}
}

func TestParse_Natural_RelativeDateRejectsCivilDomainOverflow(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		input     string
		reference time.Time
	}{
		{name: "before year zero", input: "yesterday", reference: time.Date(0, time.January, 1, 12, 0, 0, 0, time.UTC)},
		{name: "after year 9999", input: "tomorrow", reference: time.Date(9999, time.December, 31, 12, 0, 0, 0, time.UTC)},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := Parse(
				tc.input,
				WithInputLocale(language.English),
				WithReference(InstantFromTime(tc.reference)),
				WithZone(UTC),
			)
			if r.Status() != StatusInvalid {
				t.Fatalf("Parse(%q) status = %s, want %s; date=%v", tc.input, r.Status(), StatusInvalid, r.date)
			}
			if !errors.Is(r.Error, ErrInvalidDate) {
				t.Fatalf("Parse(%q) error = %v, want ErrInvalidDate", tc.input, r.Error)
			}
		})
	}
}

func TestParse_Natural_DurationDoesNotRequireReference(t *testing.T) {
	t.Parallel()

	r := Parse("in 2 hours", WithInputLocale(language.English))
	if r.Status() != StatusResolved {
		t.Fatalf("Parse(in 2 hours).Status = %s (err=%v), want %s", r.Status(), r.Error, StatusResolved)
	}
	if r.Kind() != KindDuration {
		t.Fatalf("Parse(in 2 hours).Kind = %s, want %s", r.Kind(), KindDuration)
	}
	d, ok := r.Duration()
	if !ok {
		t.Fatal("Parse(in 2 hours).Duration() ok=false, want true")
	}
	if d != 2*Hour {
		t.Fatalf("Parse(in 2 hours).Duration() = %s, want 2h0m0s", d)
	}
}

func TestParse_Natural_ReferenceDependentInputRequiresZone(t *testing.T) {
	t.Parallel()

	for _, input := range []string{"tomorrow", "tomorrow at 3pm"} {
		t.Run(input, func(t *testing.T) {
			t.Parallel()

			r := Parse(input,
				WithInputLocale(language.English),
				WithReference(fixedNow),
			)
			if r.Status() != StatusInvalid {
				t.Fatalf("Parse(%q).Status = %s, want %s", input, r.Status(), StatusInvalid)
			}
			if !errors.Is(r.Error, ErrInvalidZone) {
				t.Fatalf("Parse(%q).Error = %v, want ErrInvalidZone", input, r.Error)
			}
			if r.Error.Hint == "" {
				t.Fatalf("Parse(%q).Error.Hint is empty", input)
			}
			if _, ok := r.Date(); ok {
				t.Fatalf("Parse(%q).Date() ok = true, want false", input)
			}
			if _, ok := r.DateTime(); ok {
				t.Fatalf("Parse(%q).DateTime() ok = true, want false", input)
			}
			if _, ok := r.LocalDateTime(); ok {
				t.Fatalf("Parse(%q).LocalDateTime() ok = true, want false", input)
			}
		})
	}
}

func TestParse_Natural_DateTimeUsesLocalResolution(t *testing.T) {
	t.Parallel()

	zone := MustLoadZone("America/New_York")
	tests := []struct {
		name           string
		input          string
		reference      time.Time
		wantStatus     Status
		wantErr        error
		wantCandidates int
	}{
		{
			name:       "spring gap",
			input:      "tomorrow at 2:30am",
			reference:  time.Date(2026, time.March, 7, 17, 0, 0, 0, time.UTC),
			wantStatus: StatusInvalid,
			wantErr:    ErrNonexistentTime,
		},
		{
			name:           "fall overlap",
			input:          "tomorrow at 1:30am",
			reference:      time.Date(2026, time.October, 31, 16, 0, 0, 0, time.UTC),
			wantStatus:     StatusAmbiguous,
			wantErr:        ErrDuplicateTime,
			wantCandidates: 2,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			opts := []Option{
				WithInputLocale(language.English),
				WithZone(zone),
				WithReference(InstantFromTime(tc.reference)),
			}
			r := Parse(tc.input, opts...)
			if r.Status() != tc.wantStatus {
				t.Fatalf("Parse(%q).Status = %q, want %q", tc.input, r.Status(), tc.wantStatus)
			}
			if len(r.Candidates) != tc.wantCandidates {
				t.Fatalf("len(Parse(%q).Candidates) = %d, want %d", tc.input, len(r.Candidates), tc.wantCandidates)
			}
			for i, candidate := range r.Candidates {
				if _, ok := candidate.DateTime(); !ok {
					t.Fatalf("Parse(%q).Candidates[%d].DateTime() ok = false, want true", tc.input, i)
				}
			}
			if len(r.Candidates) == 2 {
				first, _ := r.Candidates[0].DateTime()
				second, _ := r.Candidates[1].DateTime()
				if !first.Before(second) {
					t.Fatalf("Parse(%q) candidates are not chronological: %v, %v", tc.input, first, second)
				}
			}

			_, err := ParseDateTime(tc.input, opts...)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("ParseDateTime(%q) error = %v, want %v", tc.input, err, tc.wantErr)
			}
		})
	}
}

func TestParse_Natural_DateTimeMatchesExplicitResolution(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name          string
		zoneID        string
		referenceDate Date
		input         string
		targetDate    Date
		targetTime    Time
	}{
		{
			name:          "Lord Howe half-hour gap",
			zoneID:        "Australia/Lord_Howe",
			referenceDate: mustDate(2026, time.October, 3),
			input:         "tomorrow at 2:15am",
			targetDate:    mustDate(2026, time.October, 4),
			targetTime:    mustTime(2, 15, 0),
		},
		{
			name:          "Lord Howe half-hour overlap",
			zoneID:        "Australia/Lord_Howe",
			referenceDate: mustDate(2026, time.April, 4),
			input:         "tomorrow at 1:45am",
			targetDate:    mustDate(2026, time.April, 5),
			targetTime:    mustTime(1, 45, 0),
		},
		{
			name:          "Apia skipped date",
			zoneID:        "Pacific/Apia",
			referenceDate: mustDate(2011, time.December, 29),
			input:         "tomorrow at 12pm",
			targetDate:    mustDate(2011, time.December, 30),
			targetTime:    mustTime(12, 0, 0),
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			zone := MustLoadZone(tc.zoneID)
			reference := InstantFromTime(time.Date(
				tc.referenceDate.Year(), tc.referenceDate.Month(), tc.referenceDate.Day(),
				12, 0, 0, 0, zone.Location(),
			))
			want := NewLocalDateTime(tc.targetDate, tc.targetTime).Resolve(zone)
			got := Parse(tc.input,
				WithInputLocale(language.English),
				WithZone(zone),
				WithReference(reference),
			)

			switch want.Status {
			case LocalNonexistent:
				if got.Status() != StatusInvalid || !errors.Is(got.Error, ErrNonexistentTime) {
					t.Fatalf("Parse(%q) status/error = %q/%v, want invalid/ErrNonexistentTime", tc.input, got.Status(), got.Error)
				}
			case LocalAmbiguous:
				if got.Status() != StatusAmbiguous {
					t.Fatalf("Parse(%q).Status = %q, want ambiguous", tc.input, got.Status())
				}
				if len(got.Candidates) != len(want.Candidates) {
					t.Fatalf("len(Parse(%q).Candidates) = %d, want %d", tc.input, len(got.Candidates), len(want.Candidates))
				}
				for i, candidate := range got.Candidates {
					dt, ok := candidate.DateTime()
					if !ok {
						t.Fatalf("Parse(%q).Candidates[%d].DateTime() ok = false", tc.input, i)
					}
					if !dt.Instant().Equal(want.Candidates[i].Instant()) {
						t.Errorf("Parse(%q).Candidates[%d] instant = %s, want %s", tc.input, i, dt.Instant(), want.Candidates[i].Instant())
					}
				}
			default:
				t.Fatalf("explicit resolution status = %q, want nonexistent or ambiguous test fixture", want.Status)
			}
		})
	}
}

func TestParse_Natural_Ja(t *testing.T) {
	r := Parse("明日",
		WithInputLocale(language.Japanese),
		WithZone(MustLoadZone("Asia/Tokyo")),
		WithReference(fixedNow),
	)
	if r.Status() != StatusResolved {
		t.Fatalf("status = %v, want Resolved", r.Status())
	}
	if r.Kind() != KindDate {
		t.Fatalf("Kind = %v, want KindDate", r.Kind())
	}
	d, _ := r.Date()
	if d.Year() != 2026 || d.Month() != time.March || d.Day() != 31 {
		t.Errorf("date = %v, want 2026-03-31", d)
	}
}

func TestParse_Natural_Ko(t *testing.T) {
	r := Parse("오늘",
		WithInputLocale(language.Korean),
		WithZone(MustLoadZone("Asia/Seoul")),
		WithReference(fixedNow),
	)
	if r.Status() != StatusResolved {
		t.Fatalf("status = %v, want Resolved", r.Status())
	}
	if r.Kind() != KindDate {
		t.Fatalf("Kind = %v, want KindDate", r.Kind())
	}
}

func TestParse_Natural_ISO_Priority(t *testing.T) {
	// ISO 8601 must still take priority over natural language
	r := Parse("2026-03-27", WithInputLocale(language.MustParse("zh-Hans")))
	if r.Status() != StatusResolved {
		t.Fatalf("status = %v, want Resolved", r.Status())
	}
	if r.Kind() != KindDate {
		t.Fatalf("Kind = %v, want KindDate", r.Kind())
	}
	d, _ := r.Date()
	if d.Year() != 2026 || d.Month() != time.March || d.Day() != 27 {
		t.Errorf("date = %v, want 2026-03-27", d)
	}
}

func TestParse_Natural_NoLocale(t *testing.T) {
	// Without locale, natural parsing should be skipped
	r := Parse("今天") // no locale
	if r.Status() != StatusInvalid {
		t.Fatalf("status = %v, want Invalid (no locale → no natural parse)", r.Status())
	}
}

func TestParse_Natural_SupportedLanguagesUseExplicitContext(t *testing.T) {
	t.Parallel()

	zone := MustLoadZone("UTC")
	tests := []struct {
		name     string
		locale   language.Tag
		date     string
		duration string
		period   string
	}{
		{name: "Arabic", locale: language.Arabic, date: "اليوم", duration: "بعد 2 ساعات", period: "بعد 2 أيام"},
		{name: "English", locale: language.English, date: "today", duration: "in 2 hours", period: "in 2 days"},
		{name: "Hindi", locale: language.Hindi, date: "आज", duration: "2 घंटे में", period: "3 दिन बाद"},
		{name: "Japanese", locale: language.Japanese, date: "今日", duration: "2時間後", period: "3日後"},
		{name: "Korean", locale: language.Korean, date: "오늘", duration: "2시간 후", period: "3일 후"},
		{name: "French", locale: language.French, date: "aujourd'hui", duration: "dans 2 heures", period: "dans 3 jours"},
		{name: "German", locale: language.German, date: "heute", duration: "in 2 Stunden", period: "vor 3 Tagen"},
		{name: "Spanish", locale: language.Spanish, date: "hoy", duration: "en 2 horas", period: "hace 3 días"},
		{name: "Portuguese", locale: language.Portuguese, date: "hoje", duration: "em 2 horas", period: "há 3 dias"},
		{name: "Russian", locale: language.Russian, date: "сегодня", duration: "через 2 часа", period: "3 дня назад"},
		{name: "Simplified Chinese", locale: language.SimplifiedChinese, date: "今天", duration: "两小时后", period: "3天后"},
		{name: "Traditional Chinese", locale: language.TraditionalChinese, date: "今天", duration: "兩小時後", period: "3天後"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if r := Parse(tc.date); r.Status() != StatusInvalid {
				t.Fatalf("Parse(%q) without locale status = %s, want %s", tc.date, r.Status(), StatusInvalid)
			}
			if r := Parse(tc.date, WithInputLocale(tc.locale), WithZone(zone)); r.Status() != StatusInvalid || !errors.Is(r.Error, ErrInvalidFormat) {
				t.Fatalf("Parse(%q) without reference = %#v, want ErrInvalidFormat", tc.date, r)
			}
			if r := Parse(tc.date, WithInputLocale(tc.locale), WithReference(fixedNow)); r.Status() != StatusInvalid || !errors.Is(r.Error, ErrInvalidZone) {
				t.Fatalf("Parse(%q) without zone = %#v, want ErrInvalidZone", tc.date, r)
			}
			if r := Parse(tc.date, WithInputLocale(tc.locale), WithReference(fixedNow), WithZone(zone)); r.Status() != StatusResolved || r.Kind() != KindDate {
				t.Fatalf("Parse(%q) with explicit context = %#v, want resolved date", tc.date, r)
			}

			if r := Parse(tc.duration); r.Status() != StatusInvalid {
				t.Fatalf("Parse(%q) without locale status = %s, want %s", tc.duration, r.Status(), StatusInvalid)
			}
			if r := Parse(tc.duration, WithInputLocale(tc.locale)); r.Status() != StatusResolved || r.Kind() != KindDuration {
				t.Fatalf("Parse(%q) with locale = %#v, want reference-independent duration", tc.duration, r)
			}
			if r := Parse(tc.period); r.Status() != StatusInvalid {
				t.Fatalf("Parse(%q) without locale status = %s, want %s", tc.period, r.Status(), StatusInvalid)
			}
			if r := Parse(tc.period, WithInputLocale(tc.locale)); r.Status() != StatusResolved || r.Kind() != KindPeriod {
				t.Fatalf("Parse(%q) with locale = %#v, want reference-independent period", tc.period, r)
			}
		})
	}
}

func TestParse_Natural_Unrecognised(t *testing.T) {
	r := Parse("hello world", WithInputLocale(language.English))
	if r.Status() != StatusInvalid {
		t.Fatalf("status = %v, want Invalid", r.Status())
	}
	if r.Error == nil {
		t.Fatal("Error must not be nil when status is Invalid")
	}
	if r.Error.Code != CodeUnparseable {
		t.Errorf("error code = %q, want %q", r.Error.Code, CodeUnparseable)
	}
}

func TestParse_Natural_OverflowPreservesSentinel(t *testing.T) {
	t.Parallel()

	for _, input := range []string{
		"in 3000000000 months",
		"in 3000000000 hours",
	} {
		r := Parse(input, WithInputLocale(language.English))
		if r.Status() != StatusInvalid {
			t.Fatalf("Parse(%q).Status = %v, want Invalid", input, r.Status())
		}
		if r.Error == nil {
			t.Fatalf("Parse(%q).Error = nil, want error", input)
		}
		if !errors.Is(r.Error, ErrOverflow) {
			t.Fatalf("Parse(%q).Error = %v, want ErrOverflow", input, r.Error)
		}
		if r.Error.Code != CodeOverflow {
			t.Errorf("Parse(%q).Error.Code = %q, want %q", input, r.Error.Code, CodeOverflow)
		}
		if r.Error.Hint == "" {
			t.Errorf("Parse(%q).Error.Hint is empty", input)
		}
	}
}

func TestParse_Natural_ChineseNumericAndOverflow(t *testing.T) {
	t.Parallel()

	resolved := Parse("一百零一分钟后", WithInputLocale(language.SimplifiedChinese))
	if resolved.Status() != StatusResolved || resolved.Kind() != KindDuration {
		t.Fatalf("Parse(一百零一分钟后) = %#v, want resolved duration", resolved)
	}
	duration, ok := resolved.Duration()
	if !ok || duration != 101*Minute {
		t.Fatalf("Parse(一百零一分钟后).Duration() = %v/%v, want 101 minutes", duration, ok)
	}

	const input = "9223372036854775808分钟后"
	r := Parse(input, WithInputLocale(language.SimplifiedChinese))
	if r.Status() != StatusInvalid || !errors.Is(r.Error, ErrOverflow) {
		t.Fatalf("Parse(%q) = %#v, want ErrOverflow", input, r)
	}
	if r.Error.Code != CodeOverflow || r.Error.Hint == "" {
		t.Fatalf("Parse(%q).Error = %#v, want CodeOverflow with hint", input, r.Error)
	}
}

func TestNaturalResultRejectsUnknownErrorKind(t *testing.T) {
	t.Parallel()

	r := natural.Result{
		Kind:       natural.KindInvalid,
		ErrorKind:  natural.ErrorKind(255),
		ErrMessage: "unknown internal failure",
		ErrHint:    "do not expose this hint",
	}
	got := resultFromNatural("input", &r, &config{})
	if got.Status() != StatusInvalid || got.Error == nil {
		t.Fatalf("result = %#v, want invalid result with error", got)
	}
	if !errors.Is(got.Error, ErrUnparseable) || got.Error.Code != CodeUnparseable {
		t.Fatalf("error = %#v, want ErrUnparseable and CodeUnparseable", got.Error)
	}
	if got.Error.Hint == "" {
		t.Fatal("error Hint is empty")
	}
}

func TestParse_Natural_Duration_En(t *testing.T) {
	r := Parse("in 2 hours",
		WithInputLocale(language.English),
		WithReference(fixedNow),
	)
	if r.Status() != StatusResolved {
		t.Fatalf("status = %v, want Resolved", r.Status())
	}
	if r.Kind() != KindDuration {
		t.Fatalf("Kind = %v, want KindDuration", r.Kind())
	}
	d, _ := r.Duration()
	if d.Std() != 2*time.Hour {
		t.Errorf("duration = %v, want 2h", d.Std())
	}
}

func TestParse_Natural_CalendarUnits_En(t *testing.T) {
	t.Parallel()

	tests := []struct {
		input string
		want  Period
	}{
		{input: "in 2 days", want: Period{Days: 2}},
		{input: "in 1 week", want: Period{Days: 7}},
		{input: "3 days ago", want: Period{Days: -3}},
		{input: "2 weeks ago", want: Period{Days: -14}},
	}
	for _, tc := range tests {
		t.Run(tc.input, func(t *testing.T) {
			t.Parallel()

			r := Parse(tc.input,
				WithInputLocale(language.English),
				WithReference(fixedNow),
			)
			if r.Status() != StatusResolved {
				t.Fatalf("Parse(%q).Status = %v (err=%v), want Resolved", tc.input, r.Status(), r.Error)
			}
			if r.Kind() != KindPeriod {
				t.Fatalf("Parse(%q).Kind = %v, want KindPeriod", tc.input, r.Kind())
			}
			got, ok := r.Period()
			if !ok {
				t.Fatalf("Parse(%q).Period() ok = false, want true", tc.input)
			}
			if got != tc.want {
				t.Errorf("Parse(%q).Period() = %+v, want %+v", tc.input, got, tc.want)
			}
		})
	}
}

func TestParse_Natural_Race(t *testing.T) {
	t.Parallel()
	zone := MustLoadZone("Asia/Shanghai")
	var wg sync.WaitGroup
	for range 50 {
		wg.Go(func() {
			Parse("明天", WithInputLocale(language.MustParse("zh-Hans")), WithZone(zone), WithReference(fixedNow))
		})
	}
	wg.Wait()
}

func TestParseNaturalCalendarWeeks(t *testing.T) {
	t.Parallel()
	for _, monday := range []time.Time{time.Date(2026, 3, 30, 12, 0, 0, 0, time.UTC), time.Date(2025, 12, 29, 12, 0, 0, 0, time.UTC)} {
		for day := range 7 {
			ref := InstantFromTime(monday.AddDate(0, 0, day))
			for _, tc := range []struct {
				locale    string
				modifiers [3]string
				weekdays  [2]string
				clock     string
			}{
				{"zh-Hans", [3]string{"上周", "本周", "下周"}, [2]string{"五", "日"}, "下午三点"},
				{"ja", [3]string{"先週", "今週", "来週"}, [2]string{"金曜日", "日曜日"}, "午後3時"},
				{"ko", [3]string{"지난 주 ", "이번 주 ", "다음 주 "}, [2]string{"금요일", "일요일"}, " 오후 3시"},
			} {
				opts := []Option{WithInputLocale(language.MustParse(tc.locale)), WithReference(ref), WithZone(UTC)}
				for week, modifier := range tc.modifiers {
					for wd, weekday := range tc.weekdays {
						want := monday.AddDate(0, 0, (week-1)*7+4+wd*2).Format("2006-01-02")
						input := modifier + weekday
						d, err := ParseDate(input, opts...)
						if err != nil || d.String() != want {
							t.Errorf("ref=%s %s: %v %v want %s", ref, input, d, err, want)
						}
						dt, err := ParseDateTime(input+tc.clock, opts...)
						if err != nil || dt.Date().String() != want || dt.Clock().Hour() != 15 {
							t.Errorf("ref=%s %s: %v %v want %s 15:00", ref, input, dt, err, want)
						}
					}
				}
			}
		}
	}
}

func TestParseNaturalEnglishHourDomain(t *testing.T) {
	t.Parallel()
	opts := []Option{WithInputLocale(language.English), WithReference(fixedNow), WithZone(UTC)}
	for _, input := range []string{"tomorrow at 0am", "tomorrow at 0pm", "tomorrow at 13am", "tomorrow at 13pm", "tomorrow at 23am", "tomorrow at 23pm", "tomorrow at 1:60am"} {
		_, err := ParseDateTime(input, opts...)
		var detail *TimeError
		if !errors.Is(err, ErrInvalidTime) || !errors.As(err, &detail) || detail.Hint == "" {
			t.Errorf("%s: %v", input, err)
		}
		r := Parse(input, opts...)
		if r.Status() != StatusInvalid || !errors.Is(r.Error, ErrInvalidTime) {
			t.Errorf("%s: %#v", input, r)
		}
	}
	for _, tc := range []struct {
		input string
		hour  int
	}{{"1am", 1}, {"11am", 11}, {"12am", 0}, {"1pm", 13}, {"11pm", 23}, {"12pm", 12}} {
		dt, err := ParseDateTime("tomorrow at "+tc.input, opts...)
		if err != nil || dt.Clock().Hour() != tc.hour || dt.Date().String() != "2026-03-31" {
			t.Errorf("%s: %v %v", tc.input, dt, err)
		}
	}
}

func TestParseNaturalJapaneseKoreanHourDomain(t *testing.T) {
	t.Parallel()
	for _, grammar := range []struct {
		locale, date, suffix string
		markers              []string
	}{
		{"ja", "今日", "時", []string{"午前", "午後"}},
		{"ko", "오늘 ", "시", []string{"오전", "오후"}},
	} {
		opts := []Option{WithInputLocale(language.Make(grammar.locale)), WithReference(fixedNow), WithZone(UTC)}
		for _, marker := range grammar.markers {
			for _, hour := range []int{13, 23} {
				input := fmt.Sprintf("%s%s%d%s", grammar.date, marker, hour, grammar.suffix)
				r := Parse(input, opts...)
				_, err := ParseDateTime(input, opts...)
				var detail *TimeError
				if r.Status() != StatusInvalid || !errors.Is(r.Error, ErrInvalidTime) || !errors.Is(err, ErrInvalidTime) || !errors.As(err, &detail) || detail.Input != input || detail.Hint == "" || strings.Contains(detail.Message, "-1") {
					t.Errorf("%s: status=%s error=%v msg=%q", input, r.Status(), err, detail.Message)
				}
			}
		}
		for _, hour := range []int{0, 1, 11, 12, 13, 23, 24} {
			input := fmt.Sprintf("%s%d%s", grammar.date, hour, grammar.suffix)
			dt, err := ParseDateTime(input, opts...)
			if hour == 24 {
				if !errors.Is(err, ErrInvalidTime) {
					t.Errorf("%s: %v", input, err)
				}
			} else if err != nil || dt.Clock().Hour() != hour {
				t.Errorf("%s: %v %v", input, dt, err)
			}
		}
		for _, hour := range []int{0, 1, 11, 12} {
			input := fmt.Sprintf("%s%s%d%s", grammar.date, grammar.markers[0], hour, grammar.suffix)
			want := hour % 12
			if dt, err := ParseDateTime(input, opts...); err != nil || dt.Clock().Hour() != want {
				t.Errorf("%s: %v %v", input, dt, err)
			}
		}
		minute := "60分"
		if grammar.locale == "ko" {
			minute = "60분"
		}
		if _, err := ParseDateTime(grammar.date+"1"+grammar.suffix+minute, opts...); !errors.Is(err, ErrInvalidTime) {
			t.Errorf("minute 60 accepted: %v", err)
		}
	}
}

func TestParseNaturalChineseTwelveHourBoundaries(t *testing.T) {
	t.Parallel()
	for _, locale := range []string{"zh-Hans", "zh-Hant"} {
		opts := []Option{WithInputLocale(language.Make(locale)), WithReference(fixedNow), WithZone(UTC)}
		for _, marker := range []string{"上午", "早上", "晚上"} {
			for _, hour := range []string{"十二", "12"} {
				for _, suffix := range []string{"点", "點", "点30分", "點半"} {
					input := "今天" + marker + hour + suffix
					r := Parse(input, opts...)
					_, err := ParseDateTime(input, opts...)
					var detail *TimeError
					if r.Status() != StatusInvalid || !errors.Is(r.Error, ErrInvalidTime) || !errors.Is(err, ErrInvalidTime) || !errors.As(err, &detail) || detail.Input != input || !strings.Contains(detail.Hint, "ISO") {
						t.Errorf("%s %s: status=%s error=%v", locale, input, r.Status(), err)
					}
				}
			}
		}
		for _, tc := range []struct {
			input string
			hour  int
		}{{"今天下午十二点", 12}, {"今天下午三点", 15}, {"今天晚上八点", 20}, {"今天下午十一点", 23}, {"今天13点45分", 13}} {
			if dt, err := ParseDateTime(tc.input, opts...); err != nil || dt.Clock().Hour() != tc.hour {
				t.Errorf("%s: %v %v", tc.input, dt, err)
			}
		}
	}
}

func TestParseNaturalHindiDateAmbiguity(t *testing.T) {
	t.Parallel()
	for _, reference := range []string{"2026-10-07T12:00:00Z", "2026-03-01T12:00:00Z", "2026-01-01T12:00:00Z", "0000-01-01T12:00:00Z", "9999-12-31T12:00:00Z"} {
		instant, err := ParseInstant(reference)
		if err != nil {
			t.Fatal(err)
		}
		for _, tc := range []struct {
			word string
			days int
		}{{"कल", 1}, {"परसों", 2}} {
			opts := []Option{WithInputLocale(language.Hindi), WithReference(instant), WithZone(UTC)}
			r := Parse(tc.word, opts...)
			_, err := ParseDate(tc.word, opts...)
			if strings.HasPrefix(reference, "0000") || strings.HasPrefix(reference, "9999") {
				if r.Status() != StatusInvalid || !errors.Is(err, ErrInvalidDate) {
					t.Errorf("boundary %s %s: %s %v", reference, tc.word, r.Status(), err)
				}
				continue
			}
			if r.Status() != StatusAmbiguous || r.Kind() != KindDate || len(r.Candidates) != 2 || !errors.Is(err, ErrAmbiguousDate) {
				t.Errorf("%s %s: status=%s candidates=%d error=%v", reference, tc.word, r.Status(), len(r.Candidates), err)
				continue
			}
			for i, days := range []int{-tc.days, tc.days} {
				candidate := r.Candidates[i]
				d, ok := candidate.Date()
				want := instant.Std().AddDate(0, 0, days).Format("2006-01-02")
				if !ok || d.String() != want || candidate.Input != tc.word || len(candidate.Warnings) != 0 {
					t.Errorf("candidate %d: %v want %s", i, candidate, want)
				}
			}
			for _, missing := range []struct {
				options []Option
				want    error
			}{
				{[]Option{WithInputLocale(language.Hindi), WithZone(UTC)}, ErrInvalidFormat},
				{[]Option{WithInputLocale(language.Hindi), WithReference(instant)}, ErrInvalidZone},
			} {
				if _, err := ParseDate(tc.word, missing.options...); !errors.Is(err, missing.want) {
					t.Errorf("missing context: %v", err)
				}
			}
		}
	}
}

func TestParseNaturalKoreanWeekWhitespace(t *testing.T) {
	t.Parallel()
	opts := []Option{WithInputLocale(language.Korean), WithReference(fixedNow), WithZone(UTC)}
	for _, tc := range []struct{ modifier, want string }{{"지난", "2026-03-27"}, {"이번", "2026-04-03"}, {"다음", "2026-04-10"}} {
		for _, space := range []string{"", " ", "   ", "\t"} {
			input := tc.modifier + space + "주" + space + "금요일"
			d, err := ParseDate(input, opts...)
			if err != nil || d.String() != tc.want {
				t.Errorf("%q: %v %v", input, d, err)
			}
			dt, err := ParseDateTime(input+" 오후 3시", opts...)
			if err != nil || dt.Date().String() != tc.want {
				t.Errorf("%q: %v %v", input, dt, err)
			}
		}
	}
	if r := Parse("잘못 주 금요일", opts...); r.Status() != StatusInvalid {
		t.Errorf("invalid modifier: %s", r.Status())
	}
}

func TestParseNaturalRussianWholeUnits(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		forms    [3]string
		duration Duration
		period   Period
	}{
		{[3]string{"секунду", "секунды", "секунд"}, Second, Period{}},
		{[3]string{"минуту", "минуты", "минут"}, Minute, Period{}},
		{[3]string{"час", "часа", "часов"}, Hour, Period{}},
		{[3]string{"день", "дня", "дней"}, 0, Days(1)},
		{[3]string{"неделю", "недели", "недель"}, 0, Days(7)},
		{[3]string{"месяц", "месяца", "месяцев"}, 0, Months(1)},
	} {
		for index, n := range []int{1, 2, 5} {
			unit := tc.forms[index]
			for _, past := range []bool{false, true} {
				input := fmt.Sprintf("через %d %s", n, unit)
				sign := 1
				if past {
					input = fmt.Sprintf("%d %s назад", n, unit)
					sign = -1
				}
				opts := []Option{WithInputLocale(language.Russian)}
				if tc.duration != 0 {
					d, err := ParseDuration(input, opts...)
					if err != nil || d != Duration(sign*n)*tc.duration {
						t.Errorf("%s: %v %v", input, d, err)
					}
				} else {
					p, err := ParsePeriod(input, opts...)
					want := Period{Months: int32(sign*n) * tc.period.Months, Days: int32(sign*n) * tc.period.Days}
					if err != nil || p != want {
						t.Errorf("%s: %v %v", input, p, err)
					}
				}
				invalid := strings.Replace(input, unit, unit+"мусор", 1)
				r := Parse(invalid, opts...)
				if r.Status() != StatusInvalid || !errors.Is(r.Error, ErrUnparseable) {
					t.Errorf("garbage accepted: %s", invalid)
				}
			}
		}
	}
}

func TestParseNaturalJapaneseTags(t *testing.T) {
	t.Parallel()
	for _, tag := range []string{"ja", "ja-JP", "ja-u-ca-japanese"} {
		opts := []Option{WithInputLocale(language.MustParse(tag)), WithReference(fixedNow), WithZone(UTC)}
		d, err := ParseDate("明日", opts...)
		if err != nil || d.String() != "2026-03-31" {
			t.Errorf("%s: %v %v", tag, d, err)
		}
		dt, err := ParseDateTime("明日午前0時", opts...)
		if err != nil || dt.Clock().Hour() != 0 {
			t.Errorf("%s: %v %v", tag, dt, err)
		}
	}
	for _, tag := range []string{"en", "ko", "zh-Hans"} {
		if r := Parse("明日", WithInputLocale(language.MustParse(tag)), WithReference(fixedNow), WithZone(UTC)); r.Status() != StatusInvalid {
			t.Errorf("unexpected match: %s", tag)
		}
	}
	if _, ok := natural.Parse("明日", natural.Context{Locale: "jax", RelativeTo: fixedNow.Std()}); ok {
		t.Error("matched jax")
	}
}

func TestParseNaturalChineseHourDomain(t *testing.T) {
	t.Parallel()
	hours := []int{0, 1, 11, 12, 13, 23, 24, 99}
	for _, locale := range []string{"zh-Hans", "zh-Hant"} {
		opts := []Option{WithInputLocale(language.Make(locale)), WithReference(fixedNow), WithZone(UTC)}
		for _, tc := range []struct {
			marker string
			want   []int // -1 denotes an unsupported time.
		}{
			{"早上", []int{-1, 1, 11, -1, -1, -1, -1, -1}},
			{"上午", []int{-1, 1, 11, -1, -1, -1, -1, -1}},
			{"下午", []int{-1, 13, 23, 12, 13, 23, -1, -1}},
			{"晚上", []int{-1, 13, 23, -1, 13, 23, -1, -1}},
			{"", []int{0, 1, 11, 12, 13, 23, -1, -1}},
		} {
			for i, hour := range hours {
				for _, suffix := range []string{"点", "點"} {
					input := fmt.Sprintf("  明天%s%02d%s  ", tc.marker, hour, suffix)
					r := Parse(input, opts...)
					dt, err := ParseDateTime(input, opts...)
					if tc.want[i] >= 0 {
						parsed, ok := r.DateTime()
						if err != nil || !ok || !parsed.Equal(dt) || dt.Clock().Hour() != tc.want[i] {
							t.Errorf("%s %q: %v %v, want hour %d", locale, input, dt, err, tc.want[i])
						}
						continue
					}
					var detail *TimeError
					_, ok := r.DateTime()
					if r.Status() != StatusInvalid || ok || !dt.IsZero() || !errors.Is(r.Error, ErrInvalidTime) || !errors.Is(err, ErrInvalidTime) || !errors.As(err, &detail) || detail.Input != input || detail.Hint == "" {
						t.Errorf("%s %q: status=%s value=%v error=%v", locale, input, r.Status(), dt, err)
					}
				}
			}
			if _, err := ParseDateTime("明天"+tc.marker+"1点60分", opts...); !errors.Is(err, ErrInvalidTime) {
				t.Errorf("minute 60: %v", err)
			}
		}
		for _, input := range []string{"明天上午13点", "明天晚上0点"} {
			if _, err := ParseDateTime(input, WithInputLocale(language.Make(locale)), WithZone(UTC)); !errors.Is(err, ErrInvalidFormat) {
				t.Errorf("missing reference: %v", err)
			}
			if _, err := ParseDateTime(input, WithInputLocale(language.Make(locale)), WithReference(fixedNow)); !errors.Is(err, ErrInvalidZone) {
				t.Errorf("missing zone: %v", err)
			}
		}
	}
}

func TestParseNaturalChineseMonthReference(t *testing.T) {
	t.Parallel()
	for _, locale := range []string{"zh-Hans", "zh-Hant"} {
		for _, reference := range []string{"2026-01-31T12:00:00Z", "2024-02-15T12:00:00Z", "2026-12-31T12:00:00Z"} {
			ref, err := ParseInstant(reference)
			if err != nil {
				t.Fatal(err)
			}
			opts := []Option{WithInputLocale(language.Make(locale)), WithReference(ref), WithZone(UTC)}
			for _, phrase := range []string{"下个月", "下個月", "上个月", "上個月"} {
				input := "  " + phrase + "  "
				r := Parse(input, opts...)
				d, err := ParseDate(input, opts...)
				var detail *TimeError
				_, ok := r.Date()
				if r.Status() != StatusInvalid || ok || !d.IsZero() || !errors.Is(r.Error, ErrInvalidDate) || !errors.Is(err, ErrInvalidDate) || !errors.As(err, &detail) || detail.Input != input || !strings.Contains(detail.Hint, "day") {
					t.Errorf("%s %s %q: status=%s date=%v error=%v", locale, reference, input, r.Status(), d, err)
				}
				if _, err := ParseDate(input, WithInputLocale(language.Make(locale)), WithZone(UTC)); !errors.Is(err, ErrInvalidFormat) {
					t.Errorf("missing reference: %v", err)
				}
				if _, err := ParseDate(input, WithInputLocale(language.Make(locale)), WithReference(ref)); !errors.Is(err, ErrInvalidZone) {
					t.Errorf("missing zone: %v", err)
				}
			}
			want := time.Date(ref.Std().Year(), ref.Std().Month()+1, 0, 0, 0, 0, 0, time.UTC)
			got, err := ParseDate("本月底", opts...)
			if err != nil || got.String() != want.Format("2006-01-02") {
				t.Errorf("month end %s: %v %v", reference, got, err)
			}
		}
		p, err := ParsePeriod("1个月后", WithInputLocale(language.Make(locale)))
		if err != nil || p != Months(1) {
			t.Errorf("month period: %v %v", p, err)
		}
	}
}
