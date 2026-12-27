package gotime

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"strings"
	"testing"
)

func TestJSONDocumentAndStreamBoundaries(t *testing.T) {
	t.Parallel()

	start := UnixNano(0)
	checkJSONDocumentAndStream(t, mustInstantIn(t, start, UTC()))
	checkJSONDocumentAndStream(t, mustInterval(t, start, UnixNano(1)))
}

func checkJSONDocumentAndStream[T comparable](t *testing.T, initial T) {
	t.Helper()
	var zero T
	current := initial
	reload := func(data string) error {
		var next T
		if err := json.Unmarshal([]byte(data), &next); err != nil {
			return err
		}
		current = next
		return nil
	}
	if err := reload("null {}"); err == nil || current != initial {
		t.Fatalf("reloading %T with trailing data = %v, %v, want original value and an error", initial, current, err)
	}
	if err := reload("null"); err != nil || current != zero {
		t.Fatalf("reloading %T with null = %v, %v, want zero", initial, current, err)
	}

	dec := jsontext.NewDecoder(strings.NewReader("null " + string(mustJSON(t, initial))))
	current = initial
	if err := json.UnmarshalDecode(dec, &current); err != nil || current != zero {
		t.Fatalf("first %T in stream = %v, %v, want zero", initial, current, err)
	}
	if err := json.UnmarshalDecode(dec, &current); err != nil || current != initial {
		t.Fatalf("second %T in stream = %v, %v, want %v", initial, current, err, initial)
	}
}

func TestJSONZoneKeysUseNamedUTC(t *testing.T) {
	t.Parallel()

	var zero Zone
	raw := mustJSON(t, map[Zone]int{zero: 7})
	var counts map[Zone]int
	if err := json.Unmarshal(raw, &counts); err != nil {
		t.Fatal(err)
	}
	if len(counts) != 1 || counts[UTC()] != 7 {
		t.Errorf("decoded %s, want a single named UTC key", raw)
	}
	if _, err := json.Marshal(map[Zone]int{zero: 7, UTC(): 8}); !errors.Is(err, jsontext.ErrDuplicateName) {
		t.Errorf("zero and UTC keys returned %v, want ErrDuplicateName", err)
	}
	custom, err := LoadZoneFromTZData("Test/Fixed", snapshotTZif(nil, nil, []int32{3600}, ""))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := json.Marshal(map[Zone]int{custom: 7}); !errors.Is(err, ErrInvalidZone) {
		t.Errorf("custom zone key returned %v, want ErrInvalidZone", err)
	}
}
