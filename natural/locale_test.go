package natural_test

import (
	"errors"
	"testing"
	"time"

	gotime "github.com/agentable/go-time"
	"github.com/agentable/go-time/natural"
)

func TestReferenceOverflowOnlyAffectsRelativeDates(t *testing.T) {
	t.Parallel()

	ref := gotime.InstantFromStd(time.Unix(10_737_418*146_097*86_400, 0))
	if _, err := natural.ParseDate("tomorrow", "en", gotime.UTC(), ref); !errors.Is(err, gotime.ErrOverflow) {
		t.Errorf("relative date with distant reference returned %v, want ErrOverflow", err)
	}
	r := natural.Parse("in 2 hours", "en", natural.WithZone(gotime.UTC()), natural.WithReference(ref))
	if d, ok := r.Duration(); !ok || d != 2*gotime.Hour {
		t.Errorf("duration with unused reference = %v, %v, want 2h", d, r.Err())
	}
}

func TestLocaleSuffixOnlyAffectsNaturalInput(t *testing.T) {
	t.Parallel()

	for _, locale := range []string{"en--US", "en-US-", "zh-Hans-!", "en-ü", "en-123456789"} {
		if natural.SupportsLocale(locale) {
			t.Errorf("SupportsLocale(%q) accepted a malformed suffix", locale)
		}
	}
	if !natural.SupportsLocale("en-x-abc12345") {
		t.Error("expected an eight-character private-use subtag to match")
	}
	if _, err := natural.ParseDuration("in 2 hours", "en--US"); !errors.Is(err, gotime.ErrInvalidFormat) {
		t.Errorf("malformed locale selected the English grammar, error = %v", err)
	}
	r := natural.Parse("2026-03-27", "en--US")
	if d, ok := r.Date(); !ok || d.String() != "2026-03-27" {
		t.Errorf("formal date = %v, %v, want 2026-03-27", d, r.Err())
	}
}
