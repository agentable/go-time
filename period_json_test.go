package gotime

import (
	"bytes"
	"encoding/json/v2"
	"errors"
	"fmt"
	"math"
	"testing"
)

func TestPeriodMarshalJSON_Months(t *testing.T) {
	p := Months(3)
	b, err := json.Marshal(p)
	if err != nil {
		t.Fatalf("Marshal error: %v", err)
	}
	want := `"P3M"`
	if string(b) != want {
		t.Errorf("got %s, want %s", b, want)
	}
}

func TestPeriod_JSONRoundTrip(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		orig Period
	}{
		{name: "zero", orig: Period{}},
		{name: "all negative", orig: Period{Years: -1, Months: -2, Days: -3}},
		{name: "minimum", orig: Period{Years: math.MinInt32, Months: math.MinInt32, Days: math.MinInt32}},
		{name: "maximum", orig: Period{Years: math.MaxInt32, Months: math.MaxInt32, Days: math.MaxInt32}},
		{name: "positive", orig: Period{Years: 1, Months: 3, Days: 14}},
		{name: "mixed signs", orig: Period{Years: 1, Months: -2, Days: 3}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			b, err := json.Marshal(tc.orig)
			if err != nil {
				t.Fatalf("json.Marshal: %v", err)
			}

			var got Period
			if err := json.Unmarshal(b, &got); err != nil {
				t.Fatalf("json.Unmarshal: %v", err)
			}

			if got != tc.orig {
				t.Errorf("Period round-trip = %+v, want %+v", got, tc.orig)
			}
			again, err := json.Marshal(got)
			if err != nil {
				t.Fatalf("json.Marshal(round-tripped): %v", err)
			}
			if !bytes.Equal(again, b) {
				t.Fatalf("Marshal after round-trip = %s, want %s", again, b)
			}
		})
	}
}

func TestPeriod_UnmarshalJSONWeeks(t *testing.T) {
	t.Parallel()

	var got Period
	if err := json.Unmarshal([]byte(`"-P2W"`), &got); err != nil {
		t.Fatalf("json.Unmarshal: %v", err)
	}

	want := Period{Days: -14}
	if got != want {
		t.Errorf("Period = %+v, want %+v", got, want)
	}
}

func TestPeriod_UnmarshalJSONInvalidText(t *testing.T) {
	t.Parallel()

	for _, iso := range []string{"P", "-P-1Y", "-P+1Y", "-P-1W+2D"} {
		t.Run(iso, func(t *testing.T) {
			t.Parallel()

			var got Period
			input := []byte(fmt.Sprintf(`%q`, iso))
			err := json.Unmarshal(input, &got)
			if !errors.Is(err, ErrInvalidPeriod) {
				t.Fatalf("json.Unmarshal(%q) error = %v, want ErrInvalidPeriod", iso, err)
			}
		})
	}
}

func TestPeriodUnmarshalRejectsLegacyAndDuplicateFields(t *testing.T) {
	t.Parallel()
	for _, input := range []string{
		`{"kind":"period","iso":"P1D"}`,
		`{"kind":"period","value":"P1D","iso":"P1D"}`,
		`{"kind":"period","value":"P1D","value":"P2D"}`,
	} {
		t.Run(input, func(t *testing.T) {
			t.Parallel()
			original := Period{Years: 2, Months: -3, Days: 4}
			got := original
			if err := json.Unmarshal([]byte(input), &got); err == nil {
				t.Fatal("Unmarshal accepted obsolete or duplicate member")
			}
			if got != original {
				t.Fatalf("Unmarshal changed receiver: got %v, want %v", got, original)
			}
		})
	}
}

func TestPeriod_UnmarshalJSONPreservesOverflow(t *testing.T) {
	t.Parallel()
	for _, iso := range []string{"P2147483648D", "P2147483648Y", "P500000000W", "P+306783378W+2D"} {
		t.Run(iso, func(t *testing.T) {
			t.Parallel()
			original := Period{Years: 1}
			got := original
			err := json.Unmarshal([]byte(fmt.Sprintf(`%q`, iso)), &got)
			if !errors.Is(err, ErrInvalidPeriod) || !errors.Is(err, ErrOverflow) {
				t.Fatalf("Unmarshal(%q) error = %v, want ErrInvalidPeriod + ErrOverflow", iso, err)
			}
			te, ok := errors.AsType[*TimeError](err)
			if !ok || te.Code != CodeInvalidPeriod || te.Hint == "" {
				t.Fatalf("Unmarshal(%q) detail = %#v, want CodeInvalidPeriod with hint", iso, te)
			}
			if got != original {
				t.Fatalf("Unmarshal(%q) mutated receiver", iso)
			}
		})
	}
	for _, tc := range []struct {
		iso  string
		want Period
	}{
		{"-P2147483648D", Period{Days: math.MinInt32}},
		{"-P306783378W2D", Period{Days: math.MinInt32}},
	} {
		var got Period
		if err := json.Unmarshal([]byte(fmt.Sprintf(`%q`, tc.iso)), &got); err != nil || got != tc.want {
			t.Errorf("Unmarshal(%q) = %+v, %v; want %+v, nil", tc.iso, got, err, tc.want)
		}
	}
}
