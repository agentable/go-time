package gotime

import "testing"

func TestWithZone(t *testing.T) {
	t.Parallel()

	zone := MustLoadZone("Asia/Tokyo")
	cfg := applyOptions([]Option{WithZone(zone)})
	if !cfg.zoneSet {
		t.Fatal("WithZone did not record option presence")
	}
	if !cfg.zone.Equal(zone) {
		t.Errorf("WithZone set zone = %q, want %q", cfg.zone.ID(), zone.ID())
	}
}

func TestWithDateOrder(t *testing.T) {
	t.Parallel()

	cfg := applyOptions([]Option{WithDateOrder(DateOrderDayFirst)})
	if cfg.dateOrder != DateOrderDayFirst {
		t.Errorf("WithDateOrder set dateOrder = %v, want DateOrderDayFirst", cfg.dateOrder)
	}
}

func TestOptions_ComposableAndLastWriterWins(t *testing.T) {
	t.Parallel()

	ny := MustLoadZone("America/New_York")
	tokyo := MustLoadZone("Asia/Tokyo")
	cfg := applyOptions([]Option{
		WithDateOrder(DateOrderMonthFirst),
		WithZone(ny),
		WithDateOrder(DateOrderDayFirst),
		WithZone(tokyo),
	})
	if cfg.dateOrder != DateOrderDayFirst {
		t.Errorf("dateOrder = %v, want DateOrderDayFirst (last writer wins)", cfg.dateOrder)
	}
	if !cfg.zone.Equal(tokyo) {
		t.Errorf("zone = %q, want Asia/Tokyo (last writer wins)", cfg.zone.ID())
	}
}

func TestParsers_IgnoreZeroOption(t *testing.T) {
	t.Parallel()

	t.Run("diagnostic parser", func(t *testing.T) {
		t.Parallel()

		result := Parse("2026-03-27", Option{})
		date, ok := result.Date()
		if result.Status() != StatusResolved || !ok || date.String() != "2026-03-27" {
			t.Fatalf("Parse() = %#v, want resolved Date 2026-03-27", result)
		}
	})

	t.Run("typed parser", func(t *testing.T) {
		t.Parallel()

		date, err := ParseDate("2026-03-27", Option{})
		if err != nil {
			t.Fatalf("ParseDate() error = %v", err)
		}
		if got := date.String(); got != "2026-03-27" {
			t.Errorf("ParseDate() = %s, want 2026-03-27", got)
		}
	})
}
