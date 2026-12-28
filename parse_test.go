package gotime

import (
	"errors"
	"testing"
	"unsafe"
)

func TestParseResult_MemoryBudgets(t *testing.T) {
	t.Parallel()

	if got := unsafe.Sizeof(ParseResult{}); got > 144 {
		t.Errorf("unsafe.Sizeof(ParseResult{}) = %d B, want <= 144 B", got)
	}
	if got := unsafe.Sizeof(Candidate{}); got > 96 {
		t.Errorf("unsafe.Sizeof(Candidate{}) = %d B, want <= 96 B", got)
	}
}

func TestParseResult_ZeroValue(t *testing.T) {
	var r ParseResult
	if r.Status() != "" {
		t.Errorf("zero ParseResult.Status = %q, want empty", r.Status())
	}
	if r.Kind() != "" {
		t.Errorf("zero ParseResult.Kind = %q, want empty", r.Kind())
	}
	if r.Warnings() != nil {
		t.Errorf("zero ParseResult.Warnings = %v, want nil", r.Warnings())
	}
	if r.Candidates() != nil {
		t.Errorf("zero ParseResult.Candidates = %v, want nil", r.Candidates())
	}
	if r.Err() != nil {
		t.Errorf("zero ParseResult.Err = %v, want nil", r.Err())
	}
	if r.Value() != nil {
		t.Errorf("zero ParseResult.Value = %v, want nil", r.Value())
	}
}

func TestParseResult_Accessors_ZeroValue(t *testing.T) {
	t.Parallel()

	var r ParseResult
	if _, ok := r.DateTime(); ok {
		t.Error("zero ParseResult.DateTime() should report ok=false")
	}
	if _, ok := r.LocalDateTime(); ok {
		t.Error("zero ParseResult.LocalDateTime() should report ok=false")
	}
	if _, ok := r.Date(); ok {
		t.Error("zero ParseResult.Date() should report ok=false")
	}
	if _, ok := r.Time(); ok {
		t.Error("zero ParseResult.Time() should report ok=false")
	}
	if _, ok := r.Duration(); ok {
		t.Error("zero ParseResult.Duration() should report ok=false")
	}
	if _, ok := r.Instant(); ok {
		t.Error("zero ParseResult.Instant() should report ok=false")
	}
	if _, ok := r.Period(); ok {
		t.Error("zero ParseResult.Period() should report ok=false")
	}
	if _, ok := r.Interval(); ok {
		t.Error("zero ParseResult.Interval() should report ok=false")
	}
}

func TestParseResult_Accessors_ByKindAndValueSwitch(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		input    string
		opts     []Option
		wantKind Kind
		assert   func(*testing.T, ParseResult)
	}{
		{
			name:     "instant",
			input:    "2026-03-27T04:00:00Z",
			wantKind: KindInstant,
			assert: func(t *testing.T, r ParseResult) {
				t.Helper()
				v, ok := r.Instant()
				if !ok {
					t.Fatal("Instant() ok=false, want true")
				}
				if got, ok := r.Value().(Instant); !ok || !got.Equal(v) {
					t.Fatalf("Value() = %T(%v), want Instant(%v)", r.Value(), r.Value(), v)
				}
			},
		},
		{
			name:     "datetime",
			input:    "2026-03-27T13:00:00",
			opts:     []Option{WithZone(MustLoadZone("Asia/Tokyo"))},
			wantKind: KindDateTime,
			assert: func(t *testing.T, r ParseResult) {
				t.Helper()
				v, ok := r.DateTime()
				if !ok {
					t.Fatal("DateTime() ok=false, want true")
				}
				if got, ok := r.Value().(DateTime); !ok || !got.Equal(v) {
					t.Fatalf("Value() = %T(%v), want DateTime(%v)", r.Value(), r.Value(), v)
				}
			},
		},
		{
			name:     "local datetime",
			input:    "20260327T13",
			wantKind: KindLocalDateTime,
			assert: func(t *testing.T, r ParseResult) {
				t.Helper()
				v, ok := r.LocalDateTime()
				if !ok {
					t.Fatal("LocalDateTime() ok=false, want true")
				}
				if got, ok := r.Value().(LocalDateTime); !ok || !got.Equal(v) {
					t.Fatalf("Value() = %T(%v), want LocalDateTime(%v)", r.Value(), r.Value(), v)
				}
			},
		},
		{
			name:     "date",
			input:    "2026-03-27",
			wantKind: KindDate,
			assert: func(t *testing.T, r ParseResult) {
				t.Helper()
				v, ok := r.Date()
				if !ok {
					t.Fatal("Date() ok=false, want true")
				}
				if got, ok := r.Value().(Date); !ok || !got.Equal(v) {
					t.Fatalf("Value() = %T(%v), want Date(%v)", r.Value(), r.Value(), v)
				}
			},
		},
		{
			name:     "time",
			input:    "13:00:00",
			wantKind: KindTime,
			assert: func(t *testing.T, r ParseResult) {
				t.Helper()
				v, ok := r.Time()
				if !ok {
					t.Fatal("Time() ok=false, want true")
				}
				if got, ok := r.Value().(Time); !ok || !got.Equal(v) {
					t.Fatalf("Value() = %T(%v), want Time(%v)", r.Value(), r.Value(), v)
				}
			},
		},
		{
			name:     "duration",
			input:    "PT1H30M",
			wantKind: KindDuration,
			assert: func(t *testing.T, r ParseResult) {
				t.Helper()
				v, ok := r.Duration()
				if !ok {
					t.Fatal("Duration() ok=false, want true")
				}
				if got, ok := r.Value().(Duration); !ok || got != v {
					t.Fatalf("Value() = %T(%v), want Duration(%v)", r.Value(), r.Value(), v)
				}
			},
		},
		{
			name:     "period",
			input:    "P1Y2M3D",
			wantKind: KindPeriod,
			assert: func(t *testing.T, r ParseResult) {
				t.Helper()
				v, ok := r.Period()
				if !ok {
					t.Fatal("Period() ok=false, want true")
				}
				if got, ok := r.Value().(Period); !ok || got != v {
					t.Fatalf("Value() = %T(%v), want Period(%v)", r.Value(), r.Value(), v)
				}
			},
		},
		{
			name:     "interval",
			input:    "2026-03-27T00:00:00Z/2026-03-28T00:00:00Z",
			wantKind: KindInterval,
			assert: func(t *testing.T, r ParseResult) {
				t.Helper()
				v, ok := r.Interval()
				if !ok {
					t.Fatal("Interval() ok=false, want true")
				}
				if got, ok := r.Value().(Interval); !ok || !got.Equal(v) {
					t.Fatalf("Value() = %T(%v), want Interval(%v)", r.Value(), r.Value(), v)
				}
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			r := Parse(tc.input, tc.opts...)
			if r.Status() != StatusResolved {
				t.Fatalf("Parse(%q).Status = %q, want resolved", tc.input, r.Status())
			}
			if r.Kind() != tc.wantKind {
				t.Fatalf("Parse(%q).Kind = %q, want %q", tc.input, r.Kind(), tc.wantKind)
			}
			tc.assert(t, r)
		})
	}
}

func TestParseResult_ImmutabilityAndConstructors(t *testing.T) {
	t.Parallel()

	r := Parse("04/05/2026")
	cands := r.Candidates()
	cands[0] = Candidate{}
	if _, ok := r.Candidates()[0].Date(); !ok {
		t.Fatal("mutating returned Candidates() slice corrupted ParseResult")
	}
	invMut := Parse("not a time")
	errCopy := invMut.Err()
	errCopy.Message = "tampered"
	if invMut.Err().Message == "tampered" {
		t.Fatal("mutating returned Err() pointer corrupted ParseResult")
	}

	c1, err := NewCandidate(mustDate(2026, 4, 5))
	if err != nil {
		t.Fatal(err)
	}
	c2, err := NewCandidate(mustDate(2026, 5, 4))
	if err != nil {
		t.Fatal(err)
	}
	ambig, err := NewAmbiguousResult("04/05/2026", []Candidate{c1, c2})
	if err != nil || ambig.Status() != StatusAmbiguous || ambig.Kind() != KindDate {
		t.Fatalf("NewAmbiguousResult = %v, %v", ambig, err)
	}
	if _, err := NewAmbiguousResult("04/05/2026", []Candidate{c1}); !errors.Is(err, ErrInvalidFormat) {
		t.Fatalf("NewAmbiguousResult(<2) error = %v, want ErrInvalidFormat", err)
	}
	cDur, _ := NewCandidate(Hour)
	if _, err := NewAmbiguousResult("mix", []Candidate{c1, cDur}); !errors.Is(err, ErrInvalidFormat) {
		t.Fatalf("NewAmbiguousResult(mixed kinds) error = %v, want ErrInvalidFormat", err)
	}
	if _, err := NewResolvedResult("nil", nil); !errors.Is(err, ErrInvalidFormat) {
		t.Fatalf("NewResolvedResult(nil) error = %v, want ErrInvalidFormat", err)
	}
	inv := NewInvalidResult("bad", nil)
	if inv.Status() != StatusInvalid || !errors.Is(inv.Err(), ErrInvalidFormat) {
		t.Fatalf("NewInvalidResult(nil) = %v, %v", inv.Status(), inv.Err())
	}
}

func TestParseResult_Accessors_NonResolvedReturnFalse(t *testing.T) {
	t.Parallel()

	r := Parse("nonsense gibberish 12345!@#")
	if r.Status() == StatusResolved {
		t.Fatalf("expected non-resolved status, got %q", r.Status())
	}
	if _, ok := r.Date(); ok {
		t.Fatal("Date() ok=true, want false")
	}
	if r.Value() != nil {
		t.Fatalf("invalid Value() = %v, want nil", r.Value())
	}
}

func TestParseResult_Accessors_AmbiguousReturnFalse(t *testing.T) {
	t.Parallel()

	r := Parse("04/05/2026")
	if r.Status() != StatusAmbiguous || r.Kind() != KindDate {
		t.Fatalf("Parse status/kind = %q/%q, want ambiguous/date", r.Status(), r.Kind())
	}
	if _, ok := r.Date(); ok {
		t.Fatal("ambiguous Date() ok=true, want false")
	}
	if r.Value() != nil {
		t.Fatalf("ambiguous Value() = %v, want nil", r.Value())
	}
}
