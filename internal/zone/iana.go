// Package zone provides internal IANA timezone data and DST projection utilities.
package zone

import (
	"fmt"
	"math"
	"time"
)

// OccurrenceLabel distinguishes repeated local times even when their
// abbreviations match and their offsets differ by less than a minute.
func OccurrenceLabel(t time.Time) string {
	name, offset := t.Zone()
	if offset%60 == 0 {
		return t.Format("MST (-07:00)")
	}
	sign, seconds := '+', int64(offset)
	if seconds < 0 {
		sign, seconds = '-', -seconds
	}
	label := fmt.Sprintf("%c%02d:%02d:%02d", sign, seconds/3600, seconds/60%60, seconds%60)
	if name == "" {
		return label
	}
	return name + " (" + label + ")"
}

// DSTStatus describes the DST classification of a projected local time.
type DSTStatus int

const (
	// DSTNormal means the local time maps to exactly one UTC instant.
	DSTNormal DSTStatus = iota
	// DSTNonexistent means the local time falls in a spring-forward gap (no such wall time exists).
	DSTNonexistent
	// DSTAmbiguous means the local time falls in a fall-back overlap (multiple UTC instants map to it).
	DSTAmbiguous
)

// LocalTimeResult holds the outcome of projecting a local wall-clock time into
// a timezone. Up to two matching instants are stored inline with zero heap
// allocations; rare 3+ overlaps spill into Extra.
type LocalTimeResult struct {
	Status DSTStatus
	Count  int
	Inline [2]time.Time
	Extra  []time.Time
}

// At returns the i-th chronological matching instant (0 <= i < Count).
func (r *LocalTimeResult) At(i int) time.Time {
	if i < len(r.Inline) {
		return r.Inline[i]
	}
	return r.Extra[i-len(r.Inline)]
}

// Slice returns all matching instants as a slice in chronological order.
func (r *LocalTimeResult) Slice() []time.Time {
	if r.Count == 0 {
		return nil
	}
	out := make([]time.Time, r.Count)
	n := min(r.Count, len(r.Inline))
	copy(out, r.Inline[:n])
	if r.Count > len(r.Inline) {
		copy(out[len(r.Inline):], r.Extra)
	}
	return out
}

func (r *LocalTimeResult) append(t time.Time) {
	if r.Count < len(r.Inline) {
		r.Inline[r.Count] = t
	} else {
		r.Extra = append(r.Extra, t)
	}
	r.Count++
}

// ProjectLocalTime resolves civil wall-clock time L into rules without hiding
// DST gaps or overlaps. For a valid civil time L, u = L - offset projects back
// to L iff loc's active UTC offset at u equals offset.
func ProjectLocalTime(rules *Rules, year int, month time.Month, day, hour, minute, second int) LocalTimeResult {
	civil := time.Date(year, month, day, hour, minute, second, 0, time.UTC)
	if rules == nil {
		return LocalTimeResult{Status: DSTNormal, Count: 1, Inline: [2]time.Time{civil}}
	}
	loc := rules.location
	if len(rules.offsets) == 1 {
		u := civil.Add(-time.Duration(rules.offsets[0]) * time.Second).In(loc)
		return LocalTimeResult{Status: DSTNormal, Count: 1, Inline: [2]time.Time{u}}
	}

	// O(1) non-transition fast path, strictly guarded below safeFastPathEnd so
	// Go's stdlib POSIX footer tzset ZoneBounds edge cases are never entered.
	civilUnix := civil.Unix()
	uMax := civilUnix - int64(rules.minOffset)
	if rules.safeFastPathEnd != math.MinInt64 && uMax < rules.safeFastPathEnd {
		_, probeOff := civil.In(loc).Zone()
		u0 := civil.Add(-time.Duration(probeOff) * time.Second).In(loc)
		if _, actualOff := u0.Zone(); actualOff == probeOff {
			start, end := u0.ZoneBounds()
			uMin := civilUnix - int64(rules.maxOffset)
			// Compare against zero struct time.Time{} (loc == nil = unbounded)
			// rather than IsZero(), which would misclassify a finite transition
			// at 0001-01-01T00:00:00Z.
			inLower := start == (time.Time{}) || uMin >= start.Unix() //nolint:staticcheck // QF1009: unbounded ZoneBounds returns zero time.Time{} (loc==nil), unlike a finite transition at 0001-01-01T00:00:00Z (loc!=nil).
			inUpper := end == (time.Time{}) || uMax < end.Unix()      //nolint:staticcheck // QF1009: same distinction for upper bound.
			if inLower && inUpper {
				return LocalTimeResult{Status: DSTNormal, Count: 1, Inline: [2]time.Time{u0}}
			}
		}
	}

	return projectLocalTimeScan(rules, civil)
}

// projectLocalTimeScan enumerates every unique offset in descending order so
// matching instants (civil - offset) are produced in strictly ascending
// chronological order without sorting.
func projectLocalTimeScan(rules *Rules, civil time.Time) LocalTimeResult {
	loc := rules.location
	offsets := rules.offsets
	var result LocalTimeResult
	for i := len(offsets) - 1; i >= 0; i-- {
		offset := offsets[i]
		candidate := civil.Add(-time.Duration(offset) * time.Second).In(loc)
		if _, actualOff := candidate.Zone(); actualOff == offset {
			result.append(candidate)
		}
	}
	switch result.Count {
	case 0:
		result.Status = DSTNonexistent
	case 1:
		result.Status = DSTNormal
	default:
		result.Status = DSTAmbiguous
	}
	return result
}
