package gotime

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"strings"
	"testing"
	"time"

	"golang.org/x/text/language"
)

func FuzzParse(f *testing.F) {
	seeds := []string{
		"", "   ", "2026-03-27", "20260327", "2026-W13-5", "2026-086",
		"2026-03-27T13:00:00+09:00", "2026-03-27t13:00:00.1234567890z",
		"2026-03-08T02:30:00", "2026-11-01T01:30:00", "04/05/2026",
		"15:00", "3:30 pm", "PT1H30M", "-PT9223372036.854775808S",
		"P+1Y-2M+3D", "2026-03-27T00:00:00Z/PT1H", "Paris", "N/A",
		"tomorrow at 3pm", "明天下午三点", "今日午前13時", "Через 2 часа", "कल",
	}
	for _, s := range seeds {
		f.Add(s, "en-US")
		f.Add(s, "zh-Hans")
		f.Add(s, "ja")
		f.Add(s, "ru")
		f.Add(s, "hi")
	}

	z := MustLoadZone("America/New_York")
	ref := UnixMillis(1_774_612_800_000)

	f.Fuzz(func(t *testing.T, input, langTag string) {
		tag, _ := language.Parse(langTag)
		r := Parse(input, WithInputLocale(tag), WithZone(z), WithReference(ref))
		if r.Input != input {
			t.Fatalf("Input not preserved: got %q, want %q", r.Input, input)
		}
		switch r.Status() {
		case StatusInvalid:
			if r.Error == nil || r.Error.Code == "" || r.Error.Hint == "" || r.Error.Unwrap() == nil {
				t.Fatalf("malformed TimeError on %q: %#v", input, r.Error)
			}
			if len(input) > 32 && strings.Contains(r.Error.Error(), input) {
				t.Fatalf("Error() leaked untrusted input %q: %q", input, r.Error.Error())
			}
		case StatusResolved, StatusAmbiguous:
			if _, err := json.Marshal(r); err != nil {
				t.Fatalf("valid ParseResult failed diagnostic JSON marshal for %q: %v", input, err)
			}
		default:
			t.Fatalf("unknown ParseResult status %q for %q", r.Status(), input)
		}
	})
}

func FuzzUnmarshalJSON(f *testing.F) {
	for _, s := range []string{
		`""`, `null`, `{}`, `[]`, `123`,
		`"2026-03-27"`, `"13:30:45.123"`, `"2026-03-27T13:30:45"`,
		`"2026-03-27T04:00:00Z"`, `"0000-01-01T00:00:00+01:00"`,
		`{"instant":"2026-03-27T04:00:00Z","zone":"Asia/Tokyo"}`,
		`"PT1H30M"`, `"P+1Y-2M+3D"`, `"P2147483648D"`, `"Asia/Tokyo"`,
		`{"start":"2026-03-27T04:00:00Z","end":"2026-03-27T05:00:00Z"}`,
	} {
		f.Add([]byte(s))
	}

	tokyo := MustLoadZone("Asia/Tokyo")
	baseDate := mustDate(2026, time.March, 27)
	baseTime := mustTime(9, 30, 0)
	baseInstant := UnixMillis(1_774_612_800_000)
	baseDT := mustDateTime(baseDate, baseTime, tokyo)
	baseIV, err := NewInterval(baseInstant, baseInstant)
	if err != nil {
		f.Fatal(err)
	}

	f.Fuzz(func(t *testing.T, data []byte) {
		d := baseDate
		tm := baseTime
		ldt := NewLocalDateTime(baseDate, baseTime)
		inst := baseInstant
		dt := baseDT
		dur := Hour
		p := Days(1)
		iv := baseIV
		z := tokyo

		for _, target := range []interface{ UnmarshalJSON([]byte) error }{&d, &tm, &ldt, &inst, &dt, &dur, &p, &iv, &z} {
			before, err := json.Marshal(target)
			if err != nil {
				t.Fatalf("pre-marshal %T: %v", target, err)
			}
			// Direct UnmarshalJSON must never mutate receiver on any error.
			if err := target.UnmarshalJSON(data); err != nil {
				after, mErr := json.Marshal(target)
				if mErr != nil || !bytes.Equal(before, after) {
					t.Fatalf("failed UnmarshalJSON(%T) mutated receiver: before=%s after=%s err=%v", target, before, after, mErr)
				}
				if te, ok := errors.AsType[*TimeError](err); ok && (te.Code == "" || te.Hint == "") {
					t.Fatalf("TimeError missing Code or Hint on %T: %#v", target, te)
				}
			}
			// Restore before testing top-level json.Unmarshal.
			if err := json.Unmarshal(before, target); err != nil {
				t.Fatalf("restore %T: %v", target, err)
			}
			if err := json.Unmarshal(data, target); err != nil {
				if _, syn := errors.AsType[*jsontext.SyntacticError](err); !syn {
					after, mErr := json.Marshal(target)
					if mErr != nil || !bytes.Equal(before, after) {
						t.Fatalf("failed json.Unmarshal(%T) mutated receiver: before=%s after=%s err=%v", target, before, after, mErr)
					}
				}
				if te, ok := errors.AsType[*TimeError](err); ok && (te.Code == "" || te.Hint == "") {
					t.Fatalf("TimeError missing Code or Hint on %T: %#v", target, te)
				}
			}
		}
	})
}

func FuzzLoadZoneFromTZData(f *testing.F) {
	f.Add("Document/Zone", []byte("TZif2\x00\x00\x00\x00\x00"))
	f.Add("+08:00", []byte("invalid"))
	f.Add("UTC+8", []byte("invalid"))
	f.Add("Office/Zone", []byte{})

	f.Fuzz(func(t *testing.T, id string, data []byte) {
		z, err := LoadZoneFromTZData(id, data)
		if err != nil {
			if !z.IsZero() {
				t.Fatalf("failed LoadZoneFromTZData(%q) returned non-zero Zone %#v", id, z)
			}
			te, ok := errors.AsType[*TimeError](err)
			if !errors.Is(err, ErrInvalidZone) || !ok || te.Hint == "" {
				t.Fatalf("LoadZoneFromTZData(%q) error = %#v, want ErrInvalidZone *TimeError with hint", id, err)
			}
		}
	})
}
