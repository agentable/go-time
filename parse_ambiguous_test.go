package gotime

import (
	"errors"
	"testing"
	"time"
)

func TestParse_SlashDate_Strict_BothValid_ReturnsAmbiguous(t *testing.T) {
	t.Parallel()

	r := Parse("04/05/2026")
	if r.Status() != StatusAmbiguous {
		t.Fatalf("status = %v, want Ambiguous", r.Status())
	}
	cands := r.Candidates()
	if len(cands) != 2 {
		t.Fatalf("len(Candidates) = %d, want 2", len(cands))
	}
	dates := make([]Date, 0, len(cands))
	for _, c := range cands {
		if c.Kind() != KindDate {
			t.Fatalf("candidate kind = %q, want date", c.Kind())
		}
		d, ok := c.Date()
		if !ok {
			t.Fatal("candidate Date() ok=false, want true")
		}
		dates = append(dates, d)
		if ws := c.Warnings(); len(ws) == 0 || ws[0].Message == "" {
			t.Error("candidate Warnings must not be empty")
		}
	}
	if dates[0].Equal(dates[1]) {
		t.Fatalf("candidate dates are equal: %v", dates[0])
	}
}

func TestParse_SlashDate_DateOrder(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		order     DateOrder
		want      Status
		wantMonth time.Month
		wantDay   int
	}{
		{name: "month first", order: DateOrderMonthFirst, want: StatusResolved, wantMonth: time.April, wantDay: 5},
		{name: "day first", order: DateOrderDayFirst, want: StatusResolved, wantMonth: time.May, wantDay: 4},
		{name: "strict", order: DateOrderStrict, want: StatusAmbiguous},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := Parse("04/05/2026", WithDateOrder(tc.order))
			if r.Status() != tc.want {
				t.Fatalf("Parse(order %v) status = %v, want %v", tc.order, r.Status(), tc.want)
			}
			if tc.want != StatusResolved {
				return
			}
			d, ok := r.Date()
			if !ok {
				t.Fatalf("Parse(order %v).Date() ok = false", tc.order)
			}
			if d.Month() != tc.wantMonth || d.Day() != tc.wantDay {
				t.Fatalf("Parse(order %v) date = %v, want %s %d", tc.order, d, tc.wantMonth, tc.wantDay)
			}
		})
	}
}

func TestParse_SlashDate_Strict_OnlyOneValid_AutoResolves(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		input     string
		wantMonth time.Month
		wantDay   int
	}{
		{name: "day first only", input: "13/02/2026", wantMonth: time.February, wantDay: 13},
		{name: "month first only", input: "02/13/2026", wantMonth: time.February, wantDay: 13},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			r := Parse(tc.input)
			if r.Status() != StatusResolved {
				t.Fatalf("status = %v (err=%v), want Resolved", r.Status(), r.Err())
			}
			d, ok := r.Date()
			if !ok {
				t.Fatalf("Date() ok=false, want true")
			}
			if d.Month() != tc.wantMonth || d.Day() != tc.wantDay {
				t.Fatalf("date = %v, want %s %d", d, tc.wantMonth, tc.wantDay)
			}
			if hasWarning(r.Warnings(), WarnInferredCalendar) {
				t.Fatalf("warnings = %v, do not want WarnInferredCalendar", r.Warnings())
			}
		})
	}
}

func TestParse_SlashDate_InvalidDateReportsActionableError(t *testing.T) {
	t.Parallel()

	cases := []string{"31/02/2026", "13/13/2026"}
	for _, input := range cases {
		t.Run(input, func(t *testing.T) {
			t.Parallel()

			r := Parse(input, WithDateOrder(DateOrderDayFirst))
			if r.Status() != StatusInvalid {
				t.Fatalf("status = %v, want Invalid", r.Status())
			}
			if r.Err() == nil {
				t.Fatal("Err() is nil, want TimeError")
			}
			if r.Err().Code != CodeInvalidDate {
				t.Fatalf("error code = %q, want %q", r.Err().Code, CodeInvalidDate)
			}
			if r.Err().Hint == "" {
				t.Fatal("error Hint is empty")
			}
		})
	}
}

func TestParse_SlashDate_Strict_BothInvalid_ReturnsInvalid(t *testing.T) {
	t.Parallel()

	r := Parse("31/02/2026")
	if r.Status() != StatusInvalid {
		t.Fatalf("status = %v, want Invalid", r.Status())
	}
	if r.Err() == nil || r.Err().Code != CodeInvalidDate {
		t.Fatalf("error = %#v, want CodeInvalidDate", r.Err())
	}
	if r.Err().Hint == "" {
		t.Fatal("error Hint is empty")
	}
	if len(r.Candidates()) != 0 {
		t.Fatalf("len(Candidates) = %d, want 0", len(r.Candidates()))
	}
}

func TestParseDate_SlashDateValidInterpretationCount(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		input   string
		wantErr error
	}{
		{name: "zero", input: "31/02/2026", wantErr: ErrInvalidDate},
		{name: "one", input: "13/02/2026"},
		{name: "two", input: "04/05/2026", wantErr: ErrAmbiguousDate},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			_, err := ParseDate(tc.input)
			if tc.wantErr == nil && err != nil {
				t.Fatalf("ParseDate(%q) error = %v", tc.input, err)
			}
			if tc.wantErr != nil && !errors.Is(err, tc.wantErr) {
				t.Fatalf("ParseDate(%q) error = %v, want %v", tc.input, err, tc.wantErr)
			}
		})
	}
}

func TestParse_Invalid_Unparseable(t *testing.T) {
	r := Parse("not a time")
	if r.Status() != StatusInvalid {
		t.Fatalf("status = %v, want Invalid", r.Status())
	}
	if r.Err() == nil {
		t.Fatal("Err() must not be nil")
	}
	if r.Err().Code != CodeInvalidFormat {
		t.Errorf("error code = %q, want %q", r.Err().Code, CodeInvalidFormat)
	}
	if r.Err().Hint == "" {
		t.Error("error Hint must not be empty")
	}
}

func TestParse_Invalid_Empty(t *testing.T) {
	r := Parse("")
	if r.Status() != StatusInvalid {
		t.Fatalf("status = %v, want Invalid", r.Status())
	}
	if r.Err().Code != CodeInvalidFormat {
		t.Errorf("error code = %q, want %q", r.Err().Code, CodeInvalidFormat)
	}
}

func TestParse_Invalid_InputPreserved(t *testing.T) {
	input := "not a time"
	r := Parse(input)
	if r.Input() != input {
		t.Errorf("Input() = %q, want %q", r.Input(), input)
	}
	if r.Err().Input != input {
		t.Errorf("Err().Input = %q, want %q", r.Err().Input, input)
	}
}

func TestParse_Invalid_HintNeverEmpty(t *testing.T) {
	inputs := []string{"", "xyz", "99:99", "2026-99-01"}
	for _, input := range inputs {
		t.Run(input, func(t *testing.T) {
			r := Parse(input)
			if r.Status() != StatusInvalid {
				return
			}
			if r.Err().Hint == "" {
				t.Errorf("Parse(%q) error Hint is empty", input)
			}
		})
	}
}

func TestParsePreservesOriginalWhitespace(t *testing.T) {
	for _, input := range []string{"  2026-10-20  ", " \t ", "  invalid  ", "  04/05/2026  ", "  2026-10-20/2026-10-21  "} {
		t.Run(input, func(t *testing.T) {
			r := Parse(input)
			if r.Input() != input {
				t.Errorf("Input() = %q, want original %q", r.Input(), input)
			}
			if r.Err() != nil && r.Err().Input != input {
				t.Errorf("Err().Input = %q, want original %q", r.Err().Input, input)
			}
		})
	}
}
