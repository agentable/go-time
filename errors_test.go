package gotime

import (
	"errors"
	"strings"
	"testing"
	"time"

	"encoding/json/v2"
)

func TestTimeError_Error(t *testing.T) {
	e := &TimeError{
		Code:    CodeInvalidFormat,
		Message: "cannot parse input",
		Input:   "not a time",
		Hint:    "use ISO 8601 format",
	}
	if got, want := e.Error(), "invalid format: cannot parse input"; got != want {
		t.Fatalf("Error() = %q, want %q", got, want)
	}
}

func TestTimeError_ErrorNeverLeaksUntrustedInput(t *testing.T) {
	t.Parallel()

	// Custom TZif with a spring-forward gap (+00:00 -> +01:00) and fall-back fold (+01:00 -> +00:00).
	gapTx := time.Date(2026, 3, 8, 2, 0, 0, 0, time.UTC).Unix()
	foldTx := time.Date(2026, 11, 1, 1, 0, 0, 0, time.UTC).Unix()
	customZone, err := LoadZoneFromTZData("secret-token-zone", snapshotTZif([]int64{gapTx, foldTx}, []byte{1, 0}, []int32{0, 3600}, ""))
	if err != nil {
		t.Fatalf("LoadZoneFromTZData: %v", err)
	}
	gapLocal := NewLocalDateTime(mustDate(2026, 3, 8), mustTime(2, 30, 0))
	foldLocal := NewLocalDateTime(mustDate(2026, 11, 1), mustTime(1, 30, 0))

	const poison = "secret-token\n\x1b[31m"
	cases := []struct {
		name string
		err  error
	}{
		{"Parse unparseable", Parse(poison).Err()},
		{"Parse invalid datetime", Parse("2026-02-30T12:00:00" + poison).Err()},
		{"Parse invalid offset", Parse("2026-03-27T12:00:00+99:99").Err()},
		{"Parse invalid duration", Parse("P" + poison).Err()},
		{"LoadZone unknown", func() error { _, err := LoadZone(poison); return err }()},
		{"ResolveZone unknown", func() error { _, err := ResolveZone(poison); return err }()},
		{"custom TZif DST gap", func() error { _, err := gapLocal.Resolve(customZone).Only(); return err }()},
		{"custom TZif DST fold", func() error { _, err := foldLocal.Resolve(customZone).Only(); return err }()},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if tc.err == nil {
				t.Fatal("expected error")
			}
			msg := tc.err.Error()
			if strings.Contains(msg, "secret-token") || strings.ContainsAny(msg, "\n\r\x1b") {
				t.Fatalf("Error() leaked untrusted input or control bytes: %q", msg)
			}
			var te *TimeError
			if !errors.As(tc.err, &te) {
				t.Fatalf("error = %T, want *TimeError", tc.err)
			}
			if strings.Contains(te.Message, "secret-token") || strings.ContainsAny(te.Message, "\n\r\x1b") {
				t.Fatalf("TimeError.Message leaked untrusted input: %q", te.Message)
			}
		})
	}
}

func TestInvalidDateInputIsolation(t *testing.T) {
	t.Parallel()
	const input = "2026-02-30"
	var date Date
	_, parseErr := ParseDate(input)
	for _, tc := range []struct {
		name string
		err  error
	}{
		{"ParseDate", parseErr},
		{"Date.UnmarshalText", date.UnmarshalText([]byte(input))},
	} {
		detail, ok := errors.AsType[*TimeError](tc.err)
		if !ok || !errors.Is(tc.err, ErrInvalidDate) || detail.Input != input {
			t.Fatalf("%s returned %#v, want ErrInvalidDate with original input", tc.name, tc.err)
		}
		for _, text := range []string{detail.Message, detail.Hint, tc.err.Error()} {
			if text == "" || strings.Contains(text, input) {
				t.Errorf("%s diagnostic = %q, want a description without the input", tc.name, text)
			}
		}
	}
}

func TestTimeError_ErrorEdges(t *testing.T) {
	t.Parallel()

	var nilErr *TimeError
	if got := nilErr.Error(); got != "<nil>" {
		t.Fatalf("nil Error() = %q, want %q", got, "<nil>")
	}
	if got := nilErr.Unwrap(); got != nil {
		t.Fatalf("nil Unwrap() = %v, want nil", got)
	}

	tests := []struct {
		name string
		err  *TimeError
		want string
	}{
		{
			name: "code only",
			err:  &TimeError{Code: CodeInvalidFormat},
			want: "invalid format",
		},
		{
			name: "message without input",
			err:  &TimeError{Code: CodeInvalidFormat, Message: "bad format"},
			want: "invalid format: bad format",
		},
		{
			name: "unknown code",
			err:  &TimeError{Code: ErrorCode("secret-code"), Message: "secret-message"},
			want: "time error",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := tc.err.Error(); got != tc.want {
				t.Fatalf("Error() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestTimeError_JSON(t *testing.T) {
	e := &TimeError{
		Code:    CodeAmbiguousDate,
		Message: "Ambiguous date",
		Input:   "04/05/2026",
		Hint:    "Use explicit date order to disambiguate",
	}
	data, err := json.Marshal(e)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	var m map[string]string
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("json.Unmarshal: %v", err)
	}
	for key, want := range map[string]string{
		"code":    string(CodeAmbiguousDate),
		"message": "Ambiguous date",
		"input":   "04/05/2026",
		"hint":    "Use explicit date order to disambiguate",
	} {
		if got := m[key]; got != want {
			t.Errorf("JSON[%q] = %q, want %q", key, got, want)
		}
	}
}

func TestTimeError_NilJSON(t *testing.T) {
	var e *TimeError
	data, err := json.Marshal(e)
	if err != nil {
		t.Fatalf("json.Marshal(nil): %v", err)
	}
	if string(data) != "null" {
		t.Errorf("json.Marshal(nil *TimeError) = %q, want \"null\"", data)
	}
}

var allErrorSentinels = []error{
	ErrInvalidFormat,
	ErrInvalidDate,
	ErrInvalidTime,
	ErrInvalidDuration,
	ErrInvalidPeriod,
	ErrInvalidZone,
	ErrAmbiguousDate,
	ErrNonexistentTime,
	ErrDuplicateTime,
	ErrIntervalReversed,
	ErrIntervalsDisjoint,
	ErrOverflow,
	ErrIncompatibleTypes,
}

func TestErrorCodes_BijectionAndText(t *testing.T) {
	t.Parallel()

	seen := make(map[ErrorCode]bool, len(allErrorSentinels))
	for _, sentinel := range allErrorSentinels {
		if strings.HasPrefix(sentinel.Error(), "gotime:") {
			t.Errorf("sentinel text %q has redundant package prefix", sentinel)
		}
		code := codeForSentinel(sentinel)
		if code == "" {
			t.Fatalf("codeForSentinel(%v) is empty", sentinel)
		}
		if seen[code] {
			t.Fatalf("duplicate error code %q", code)
		}
		seen[code] = true
		if got := sentinelForCode(code); !errors.Is(got, sentinel) {
			t.Fatalf("sentinelForCode(%q) = %v, want %v", code, got, sentinel)
		}
	}
}

func TestTimeError_UnwrapsSentinel(t *testing.T) {
	err := newTimeError(ErrAmbiguousDate, "ambiguous", "04/05/2026", "use explicit date order")
	if !errors.Is(err, ErrAmbiguousDate) {
		t.Errorf("errors.Is(err, ErrAmbiguousDate) = false, want true")
	}
	if errors.Is(err, ErrInvalidZone) {
		t.Errorf("errors.Is(err, ErrInvalidZone) = true, want false")
	}
}

func TestTimeError_CodeDoesNotDriveMatching(t *testing.T) {
	err := &TimeError{Code: CodeAmbiguousDate}
	if errors.Is(err, ErrAmbiguousDate) {
		t.Errorf("errors.Is(err, ErrAmbiguousDate) = true, want false without Err sentinel")
	}
}

func TestTimeError_As(t *testing.T) {
	err := newTimeError(ErrInvalidZone, "unknown zone", "Mars/Olympus", "use IANA zone ids")
	var te *TimeError
	if !errors.As(err, &te) {
		t.Fatalf("errors.As(err, &te) = false, want true")
	}
	if te.Code != CodeInvalidZone {
		t.Errorf("te.Code = %q, want %q", te.Code, CodeInvalidZone)
	}
	if te.Input != "Mars/Olympus" {
		t.Errorf("te.Input = %q, want %q", te.Input, "Mars/Olympus")
	}
	if te.Hint == "" {
		t.Errorf("te.Hint must not be empty")
	}
}

func TestPublicSentinels_HaveBehaviorProducer(t *testing.T) {
	t.Parallel()

	newYork := MustLoadZone("America/New_York")
	mustInterval := func(start, end int64) Interval {
		t.Helper()
		iv, err := NewInterval(mustUnixSeconds(t, start), mustUnixSeconds(t, end))
		if err != nil {
			t.Fatalf("NewInterval(%d, %d): %v", start, end, err)
		}
		return iv
	}

	type producer struct {
		name string
		err  func() error
	}
	producers := map[error]producer{
		ErrInvalidFormat: {
			name: "empty Parse input",
			err: func() error {
				return Parse("").Err()
			},
		},
		ErrInvalidDate: {
			name: "invalid Date constructor",
			err: func() error {
				_, err := NewDate(2026, time.February, 30)
				return err
			},
		},
		ErrInvalidTime: {
			name: "invalid Time constructor",
			err: func() error {
				_, err := NewTime(24, 0, 0)
				return err
			},
		},
		ErrInvalidDuration: {
			name: "negative interval length",
			err: func() error {
				_, err := NewIntervalStartingAt(mustUnixSeconds(t, 0), -Second)
				return err
			},
		},
		ErrInvalidPeriod: {
			name: "fractional calendar period",
			err: func() error {
				return Parse("P1.5Y").Err()
			},
		},
		ErrInvalidZone: {
			name: "unknown zone",
			err: func() error {
				_, err := LoadZone("Mars/Olympus")
				return err
			},
		},
		ErrAmbiguousDate: {
			name: "ambiguous slash date",
			err: func() error {
				_, err := ParseDate("04/05/2026")
				return err
			},
		},
		ErrNonexistentTime: {
			name: "DST gap datetime",
			err: func() error {
				_, err := ParseDateTime("2026-03-08T02:30:00", newYork)
				return err
			},
		},
		ErrDuplicateTime: {
			name: "DST duplicate datetime",
			err: func() error {
				_, err := ParseDateTime("2026-11-01T01:30:00", newYork)
				return err
			},
		},
		ErrIntervalReversed: {
			name: "reversed interval constructor",
			err: func() error {
				_, err := NewInterval(mustUnixSeconds(t, 2), mustUnixSeconds(t, 1))
				return err
			},
		},
		ErrIntervalsDisjoint: {
			name: "disjoint interval union",
			err: func() error {
				left := mustInterval(0, 1)
				right := mustInterval(2, 3)
				_, err := left.Union(right)
				return err
			},
		},
		ErrOverflow: {
			name: "overflowing duration",
			err: func() error {
				return Parse("PT999999999999999999999999H").Err()
			},
		},
		ErrIncompatibleTypes: {
			name: "typed parser kind mismatch",
			err: func() error {
				_, err := ParseInstant("2026-03-27")
				return err
			},
		},
	}

	for _, sentinel := range allErrorSentinels {
		code := codeForSentinel(sentinel)
		tc, ok := producers[sentinel]
		if !ok {
			t.Fatalf("%v (%s) has no behavior producer in inventory", sentinel, code)
		}
		err := tc.err()
		if err == nil {
			t.Fatalf("%s produced nil error for %v", tc.name, sentinel)
		}
		if !errors.Is(err, sentinel) {
			t.Fatalf("%s error = %v, want errors.Is(..., %v)", tc.name, err, sentinel)
		}
		var te *TimeError
		if !errors.As(err, &te) {
			t.Fatalf("%s error = %T, want *TimeError in chain", tc.name, err)
		}
		if te.Code != code {
			t.Fatalf("%s code = %s, want %s", tc.name, te.Code, code)
		}
		if te.Hint == "" {
			t.Fatalf("%s hint is empty", tc.name)
		}
	}
}

func TestNewTimeErrorWithCause_AvoidsSelfJoinAndUsesDirectCode(t *testing.T) {
	t.Parallel()
	te := newTimeErrorWithCause(ErrOverflow, ErrOverflow, "overflow", "in", "hint")
	if !errors.Is(te.Err, ErrOverflow) {
		t.Fatalf("Err = %#v, want ErrOverflow", te.Err)
	}
	if _, joined := te.Err.(interface{ Unwrap() []error }); joined {
		t.Errorf("Err = %#v, want bare ErrOverflow without errors.Join", te.Err)
	}
	if te.Code != CodeOverflow {
		t.Errorf("Code = %s, want %s", te.Code, CodeOverflow)
	}
	dual := newTimeErrorWithCause(ErrInvalidDuration, ErrOverflow, "dur overflow", "in", "hint")
	if dual.Code != CodeInvalidDuration {
		t.Errorf("dual sentinel Code = %s, want %s", dual.Code, CodeInvalidDuration)
	}
}
