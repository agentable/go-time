package natural_test

import (
	"errors"
	"testing"
	"time"

	gotime "github.com/agentable/go-time"
	"github.com/agentable/go-time/natural"
)

var fixedNow = gotime.InstantFromStd(time.Date(2026, time.March, 30, 12, 0, 0, 0, time.UTC))

func mustDate(t *testing.T, year int, month time.Month, day int) gotime.Date {
	t.Helper()
	d, err := gotime.NewDate(year, month, day)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func mustTime(t *testing.T, hour, min, sec int) gotime.Time {
	t.Helper()
	tm, err := gotime.NewTime(hour, min, sec)
	if err != nil {
		t.Fatal(err)
	}
	return tm
}

func TestSupportsLocale(t *testing.T) {
	t.Parallel()

	for _, okTag := range []string{
		"en", "en-US", "en-GB", "en-us", "EN-AU",
		"zh-Hans", "zh-hans-CN", "zh-Hant", "zh-Hant-TW", "zh-Hans-u-ca-gregory",
		"ja", "ja-JP", "ko", "ko-KR", "ar", "hi", "fr", "de", "es", "pt", "ru",
	} {
		if !natural.SupportsLocale(okTag) {
			t.Errorf("SupportsLocale(%q) = false, want true", okTag)
		}
	}
	for _, badTag := range []string{"", "zh", "zh-CN", "zh-TW", "sv", "xx", "en-"} {
		if natural.SupportsLocale(badTag) {
			t.Errorf("SupportsLocale(%q) = true, want false", badTag)
		}
	}
}

func TestParse_AllSupportedLocales(t *testing.T) {
	t.Parallel()

	zone := gotime.UTC()
	tests := []struct {
		name     string
		locale   string
		date     string
		duration string
		period   string
	}{
		{"Arabic", "ar", "اليوم", "بعد 2 ساعات", "بعد 2 أيام"},
		{"English", "en", "today", "in 2 hours", "in 2 days"},
		{"Hindi", "hi", "आज", "2 घंटे में", "3 दिन बाद"},
		{"Japanese", "ja", "今日", "2時間後", "3日後"},
		{"Korean", "ko", "오늘", "2시간 후", "3일 후"},
		{"French", "fr", "aujourd'hui", "dans 2 heures", "dans 3 jours"},
		{"German", "de", "heute", "in 2 Stunden", "vor 3 Tagen"},
		{"Spanish", "es", "hoy", "en 2 horas", "hace 3 días"},
		{"Portuguese", "pt", "hoje", "em 2 horas", "há 3 dias"},
		{"Russian", "ru", "сегодня", "через 2 часа", "3 дня назад"},
		{"Simplified Chinese", "zh-Hans", "今天", "两小时后", "3天后"},
		{"Traditional Chinese", "zh-Hant", "今天", "兩小時後", "3天後"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// Relative date requires both Reference and Zone.
			if r := natural.Parse(tc.date, tc.locale, natural.WithZone(zone)); r.Status() != gotime.StatusInvalid || !errors.Is(r.Err(), gotime.ErrInvalidFormat) {
				t.Fatalf("Parse(%q) without reference = %v/%v, want invalid/ErrInvalidFormat", tc.date, r.Status(), r.Err())
			}
			if r := natural.Parse(tc.date, tc.locale, natural.WithReference(fixedNow)); r.Status() != gotime.StatusInvalid || !errors.Is(r.Err(), gotime.ErrInvalidZone) {
				t.Fatalf("Parse(%q) without zone = %v/%v, want invalid/ErrInvalidZone", tc.date, r.Status(), r.Err())
			}
			if r := natural.Parse(tc.date, tc.locale, natural.WithReference(fixedNow), natural.WithZone(zone)); r.Status() != gotime.StatusResolved || r.Kind() != gotime.KindDate {
				t.Fatalf("Parse(%q) with context = %v/%v, want resolved/date", tc.date, r.Status(), r.Kind())
			}

			// Relative durations and periods do not require reference or zone.
			if r := natural.Parse(tc.duration, tc.locale); r.Status() != gotime.StatusResolved || r.Kind() != gotime.KindDuration {
				t.Fatalf("Parse(%q) = %v/%v, want resolved/duration", tc.duration, r.Status(), r.Kind())
			}
			if r := natural.Parse(tc.period, tc.locale); r.Status() != gotime.StatusResolved || r.Kind() != gotime.KindPeriod {
				t.Fatalf("Parse(%q) = %v/%v, want resolved/period", tc.period, r.Status(), r.Kind())
			}
		})
	}
}

func TestParse_FormalFirst(t *testing.T) {
	t.Parallel()

	// Formal RFC 3339 wins regardless of locale.
	r := natural.Parse("2026-03-27T13:00:00+09:00", "zh-Hans")
	if r.Status() != gotime.StatusResolved || r.Kind() != gotime.KindInstant {
		t.Fatalf("formal RFC3339 = %v/%v, want resolved/instant", r.Status(), r.Kind())
	}
}

func TestParse_SlashDatesIgnoreLocale(t *testing.T) {
	t.Parallel()
	const input = "04/05/2026"
	for _, locale := range []string{"en", "en-US", "en-GB", "en-AU", "en-Latn-US-u-ca-gregory", "zh-Hans"} {
		t.Run(locale, func(t *testing.T) {
			t.Parallel()
			r := natural.Parse(input, locale)
			candidates := r.Candidates()
			if _, ok := r.Date(); ok || r.Status() != gotime.StatusAmbiguous || r.Err() != nil || len(candidates) != 2 {
				t.Fatalf("Parse(%q) = %v, %v, want two candidates", input, r.Status(), r.Err())
			}
			for i, want := range []string{"2026-04-05", "2026-05-04"} {
				date, ok := candidates[i].Date()
				warnings := candidates[i].Warnings()
				if !ok || date.String() != want || len(warnings) != 1 || warnings[0].Code != gotime.WarnInferredCalendar {
					t.Errorf("candidate %d = %v, %v, want %s with calendar warning", i, date, warnings, want)
				}
			}
			if _, err := natural.ParseDate(input, locale, gotime.UTC(), fixedNow); !errors.Is(err, gotime.ErrAmbiguousDate) {
				t.Errorf("ParseDate(%q) error = %v, want ErrAmbiguousDate", input, err)
			}
			if _, err := natural.ParseDuration(input, locale); !errors.Is(err, gotime.ErrAmbiguousDate) {
				t.Errorf("ParseDuration(%q) error = %v, want ErrAmbiguousDate", input, err)
			}
			for s, want := range map[string]string{
				"13/02/2026": "2026-02-13",
				"02/13/2026": "2026-02-13",
				"05/05/2026": "2026-05-05",
			} {
				d, err := natural.ParseDate(s, locale, gotime.UTC(), fixedNow)
				if err != nil || d.String() != want {
					t.Errorf("ParseDate(%q) = %v, %v, want %s", s, d, err, want)
				}
			}
			if r := natural.Parse("31/02/2026", locale); !errors.Is(r.Err(), gotime.ErrInvalidDate) {
				t.Errorf("invalid date error = %v, want ErrInvalidDate", r.Err())
			}
		})
	}
}

func TestParse_ExplicitSlashDateOrder(t *testing.T) {
	t.Parallel()
	const input = "04/05/2026"
	monthFirst := natural.WithDateOrder(gotime.DateOrderMonthFirst)
	dayFirst := natural.WithDateOrder(gotime.DateOrderDayFirst)
	strict := natural.WithDateOrder(gotime.DateOrderStrict)
	if d, ok := natural.Parse(input, "en-GB", monthFirst).Date(); !ok || d.String() != "2026-04-05" {
		t.Errorf("month first = %v, %v, want 2026-04-05", d, ok)
	}
	if d, ok := natural.Parse(input, "en-US", dayFirst).Date(); !ok || d.String() != "2026-05-04" {
		t.Errorf("day first = %v, %v, want 2026-05-04", d, ok)
	}
	if r := natural.Parse(input, "en-US", monthFirst, strict); r.Status() != gotime.StatusAmbiguous {
		t.Errorf("strict after month first = %v, want ambiguous", r.Status())
	}
	if r := natural.Parse("13/02/2026", "en-US", monthFirst); !errors.Is(r.Err(), gotime.ErrInvalidDate) {
		t.Errorf("month 13 error = %v, want ErrInvalidDate", r.Err())
	}
}

func TestParseDateTimeChineseTwoOClock(t *testing.T) {
	t.Parallel()

	shanghai := gotime.MustLoadZone("Asia/Shanghai")
	for _, tc := range []struct{ input, locale string }{
		{"明天下午两点半", "zh-Hans"},
		{"明天下午兩點半", "zh-Hant"},
	} {
		dt, err := natural.ParseDateTime(tc.input, tc.locale, shanghai, fixedNow)
		if err != nil || dt.String() != "2026-03-31T14:30:00+08:00" {
			t.Errorf("ParseDateTime(%q) = %v, %v", tc.input, dt, err)
		}
	}

	ny := gotime.MustLoadZone("America/New_York")
	ref := gotime.InstantFromStd(time.Date(2026, time.March, 7, 12, 0, 0, 0, ny.Location()))
	if _, err := natural.ParseDateTime("明天两点半", "zh-Hans", ny, ref); !errors.Is(err, gotime.ErrNonexistentTime) {
		t.Errorf("ParseDateTime in spring gap = %v, want ErrNonexistentTime", err)
	}
}

func TestParse_NaturalDSTGapAndFold(t *testing.T) {
	t.Parallel()

	ny := gotime.MustLoadZone("America/New_York")
	tests := []struct {
		name      string
		input     string
		refDate   gotime.Date
		target    gotime.LocalDateTime
		wantState gotime.Status
	}{
		{
			name:      "spring forward gap",
			input:     "tomorrow at 2:30am",
			refDate:   mustDate(t, 2026, time.March, 7),
			target:    gotime.NewLocalDateTime(mustDate(t, 2026, time.March, 8), mustTime(t, 2, 30, 0)),
			wantState: gotime.StatusInvalid,
		},
		{
			name:      "fall back fold",
			input:     "tomorrow at 1:30am",
			refDate:   mustDate(t, 2026, time.October, 31),
			target:    gotime.NewLocalDateTime(mustDate(t, 2026, time.November, 1), mustTime(t, 1, 30, 0)),
			wantState: gotime.StatusAmbiguous,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			ref := gotime.InstantFromStd(time.Date(tc.refDate.Year(), tc.refDate.Month(), tc.refDate.Day(), 12, 0, 0, 0, ny.Location()))
			want := tc.target.Resolve(ny)
			got := natural.Parse(tc.input, "en", natural.WithZone(ny), natural.WithReference(ref))
			if got.Status() != tc.wantState {
				t.Fatalf("status = %v (err=%v), want %v", got.Status(), got.Err(), tc.wantState)
			}
			switch tc.wantState {
			case gotime.StatusResolved:
				t.Fatalf("unexpected resolved test fixture")
			case gotime.StatusInvalid:
				if !errors.Is(got.Err(), gotime.ErrNonexistentTime) {
					t.Fatalf("error = %v, want ErrNonexistentTime", got.Err())
				}
			case gotime.StatusAmbiguous:
				wantCands := want.Candidates()
				gotCands := got.Candidates()
				if len(gotCands) != len(wantCands) {
					t.Fatalf("len(Candidates) = %d, want %d", len(gotCands), len(wantCands))
				}
				for i, c := range gotCands {
					dt, ok := c.DateTime()
					if !ok || !dt.Instant().Equal(wantCands[i].Instant()) {
						t.Errorf("candidate[%d] = %v/%v, want %v", i, dt, ok, wantCands[i])
					}
				}
			}
		})
	}
}

func TestParse_HindiAmbiguousCandidates(t *testing.T) {
	t.Parallel()

	r := natural.Parse("कल", "hi", natural.WithZone(gotime.UTC()), natural.WithReference(fixedNow))
	if r.Status() != gotime.StatusAmbiguous || r.Kind() != gotime.KindDate {
		t.Fatalf("Parse(कल) = %v/%v, want ambiguous/date", r.Status(), r.Kind())
	}
	cands := r.Candidates()
	if len(cands) != 2 {
		t.Fatalf("len(Candidates) = %d, want 2", len(cands))
	}
	d0, _ := cands[0].Date()
	d1, _ := cands[1].Date()
	if d0.String() != "2026-03-29" || d1.String() != "2026-03-31" {
		t.Fatalf("Hindi candidates = [%s, %s], want [2026-03-29, 2026-03-31]", d0, d1)
	}
}

func TestParse_ReferenceZoneCalendarDateAndBounds(t *testing.T) {
	t.Parallel()

	// Reference 2026-03-31T00:30Z is still 2026-03-30 in America/New_York -> "tomorrow" = 2026-03-31.
	ny := gotime.MustLoadZone("America/New_York")
	ref := gotime.InstantFromStd(time.Date(2026, time.March, 31, 0, 30, 0, 0, time.UTC))
	d, err := natural.ParseDate("tomorrow", "en", ny, ref)
	if err != nil || d.String() != "2026-03-31" {
		t.Fatalf("ParseDate(tomorrow) = %v, %v; want 2026-03-31", d, err)
	}

	// Explicit zero Instant{} is valid (0001-01-01 + 1 day = 0001-01-02).
	dZero, err := natural.ParseDate("tomorrow", "en", gotime.Zone{}, gotime.Instant{})
	if err != nil || dZero.String() != "0001-01-02" {
		t.Fatalf("ParseDate(zero ref) = %v, %v; want 0001-01-02", dZero, err)
	}

	// Civil domain overflow returns ErrInvalidDate.
	_, errBefore := natural.ParseDate("yesterday", "en", gotime.UTC(), gotime.InstantFromStd(time.Date(0, time.January, 1, 12, 0, 0, 0, time.UTC)))
	if !errors.Is(errBefore, gotime.ErrInvalidDate) {
		t.Fatalf("before year 0 error = %v, want ErrInvalidDate", errBefore)
	}
	_, errAfter := natural.ParseDate("tomorrow", "en", gotime.UTC(), gotime.InstantFromStd(time.Date(9999, time.December, 31, 12, 0, 0, 0, time.UTC)))
	if !errors.Is(errAfter, gotime.ErrInvalidDate) {
		t.Fatalf("after year 9999 error = %v, want ErrInvalidDate", errAfter)
	}
}

func TestTypedHelpers(t *testing.T) {
	t.Parallel()

	tokyo := gotime.MustLoadZone("Asia/Tokyo")
	dt, err := natural.ParseDateTime("明天下午三点半", "zh-Hans", tokyo, fixedNow)
	if err != nil || dt.Date().String() != "2026-03-31" || dt.Time().Hour() != 15 || dt.Time().Minute() != 30 {
		t.Fatalf("ParseDateTime(zh) = %v, %v", dt, err)
	}

	dur, err := natural.ParseDuration("一百零一分钟后", "zh-Hans")
	if err != nil || dur != 101*gotime.Minute {
		t.Fatalf("ParseDuration(zh) = %v, %v", dur, err)
	}

	p, err := natural.ParsePeriod("in 2 weeks", "en")
	if err != nil || p != (gotime.Period{Days: 14}) {
		t.Fatalf("ParsePeriod(en) = %v, %v", p, err)
	}

	// Kind mismatch returns ErrIncompatibleTypes.
	if _, err := natural.ParseDuration("in 2 days", "en"); !errors.Is(err, gotime.ErrIncompatibleTypes) {
		t.Fatalf("ParseDuration(period) error = %v, want ErrIncompatibleTypes", err)
	}

	// Overflow preserves ErrOverflow.
	if _, err := natural.ParseDuration("9223372036854775808分钟后", "zh-Hans"); !errors.Is(err, gotime.ErrOverflow) {
		t.Fatalf("ParseDuration(overflow) error = %v, want ErrOverflow", err)
	}

	// Zero Option{} is a no-op.
	r := natural.Parse("in 2 hours", "en", natural.Option{})
	if d, ok := r.Duration(); !ok || d != 2*gotime.Hour {
		t.Fatalf("zero Option{} Parse = %v, %v; want 2h", d, ok)
	}
}
