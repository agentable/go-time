package gotime

import (
	"encoding/json/jsontext"
	"fmt"
	"time"
)

// Interval is a half-open time range [start, end) bounded by two Instants.
// Interval is zone-free — projection zone for display is the caller's concern;
// bridge via iv.StdRange() and format outside this package.
// Arithmetic is UTC-based on the underlying Instants.
type Interval struct {
	start Instant
	end   Instant
}

// NewInterval creates an Interval. Returns ErrIntervalReversed if end < start.
func NewInterval(start, end Instant) (Interval, error) {
	if end.Before(start) {
		return Interval{}, newTimeError(
			ErrIntervalReversed,
			"interval end must not be before start",
			fmt.Sprintf("start=%s end=%s", start, end),
			"swap start and end, or check the upstream parsing",
		)
	}
	return Interval{start: start, end: end}, nil
}

// NewIntervalStartingAt creates an Interval from a start Instant and non-negative length.
func NewIntervalStartingAt(start Instant, length Duration) (Interval, error) {
	if length.IsNegative() {
		return Interval{}, newTimeError(
			ErrInvalidDuration,
			"interval length must not be negative",
			length.String(),
			"provide a non-negative length or use NewIntervalEndingAt for an interval ending at a known instant",
		)
	}
	end, err := start.Add(length)
	if err != nil {
		return Interval{}, err
	}
	return NewInterval(start, end)
}

// NewIntervalEndingAt creates an Interval from an end Instant and non-negative length.
func NewIntervalEndingAt(end Instant, length Duration) (Interval, error) {
	if length.IsNegative() {
		return Interval{}, newTimeError(
			ErrInvalidDuration,
			"interval length must not be negative",
			length.String(),
			"provide a non-negative length or use NewIntervalStartingAt for an interval starting at a known instant",
		)
	}
	start, err := end.Add(-length)
	if err != nil {
		return Interval{}, err
	}
	return NewInterval(start, end)
}

// Start returns the start instant (inclusive).
func (iv Interval) Start() Instant { return iv.start }

// End returns the end instant (exclusive).
func (iv Interval) End() Instant { return iv.end }

// Length returns the duration of the interval.
// It returns ErrOverflow when the exact length does not fit Duration.
func (iv Interval) Length() (Duration, error) { return iv.end.Sub(iv.start) }

// StdRange returns the underlying start and end as stdlib time.Time values in UTC.
// Use this to bridge an Interval to any API expecting (time.Time, time.Time).
func (iv Interval) StdRange() (start, end time.Time) {
	return iv.start.Std(), iv.end.Std()
}

// IsZero reports whether iv is the zero value.
func (iv Interval) IsZero() bool { return iv.start.IsZero() && iv.end.IsZero() }

// IsEmpty reports whether iv is a zero-length interval [t, t).
// Unlike checking Length() == 0, IsEmpty is total and never overflows on long intervals.
func (iv Interval) IsEmpty() bool { return iv.start.Equal(iv.end) }

// Equal reports whether iv and other have equal start and end instants.
func (iv Interval) Equal(other Interval) bool {
	return iv.start.Equal(other.start) && iv.end.Equal(other.end)
}

// Contains reports whether i is within the half-open interval [start, end).
func (iv Interval) Contains(i Instant) bool {
	return !i.Before(iv.start) && i.Before(iv.end)
}

// Overlaps reports whether iv and other share any moment.
// Half-open intervals [a, b) and [b, c) do NOT overlap — they are adjacent.
func (iv Interval) Overlaps(other Interval) bool {
	_, ok := iv.Intersect(other)
	return ok
}

// Adjacent reports whether iv's end equals other's start or vice versa.
// For non-empty half-open intervals, [a, b) and [b, c) are adjacent with no overlap and no gap.
// An empty interval [t, t) is adjacent to itself and to any interval starting or ending at t.
func (iv Interval) Adjacent(other Interval) bool {
	return iv.end.Equal(other.start) || other.end.Equal(iv.start)
}

// Intersect returns the overlapping portion of iv and other.
// Returns (zero, false) if they are disjoint.
func (iv Interval) Intersect(other Interval) (Interval, bool) {
	start := laterInstant(iv.start, other.start)
	end := earlierInstant(iv.end, other.end)
	if end.Compare(start) <= 0 {
		return Interval{}, false
	}
	return Interval{start: start, end: end}, true
}

// Union returns the smallest interval containing both iv and other.
// Adjacent intervals and empty anchors within either boundary can be unioned.
// Returns an error if the intervals are disjoint with a gap between them.
func (iv Interval) Union(other Interval) (Interval, error) {
	if iv.end.Before(other.start) || other.end.Before(iv.start) {
		return Interval{}, newTimeError(
			ErrIntervalsDisjoint,
			"intervals are disjoint",
			fmt.Sprintf("%s and %s", iv, other),
			"only overlapping, adjacent, or contained empty intervals can be unioned",
		)
	}
	return Interval{
		start: earlierInstant(iv.start, other.start),
		end:   laterInstant(iv.end, other.end),
	}, nil
}

func earlierInstant(a, b Instant) Instant {
	if a.Compare(b) <= 0 {
		return a
	}
	return b
}

func laterInstant(a, b Instant) Instant {
	if a.Compare(b) >= 0 {
		return a
	}
	return b
}

// Shift returns a new Interval with start and end each advanced by d.
func (iv Interval) Shift(d Duration) (Interval, error) {
	start, err := iv.start.Add(d)
	if err != nil {
		return Interval{}, err
	}
	end, err := iv.end.Add(d)
	if err != nil {
		return Interval{}, err
	}
	return NewInterval(start, end)
}

// String returns the ISO 8601 interval notation "<start>/<end>".
func (iv Interval) String() string {
	if iv.start.validateWire() == nil && iv.end.validateWire() == nil {
		var buf [64]byte
		b := appendInstant(buf[:0], iv.start)
		b = append(b, '/')
		b = appendInstant(b, iv.end)
		return string(b)
	}
	return iv.start.String() + "/" + iv.end.String()
}

// MarshalJSONTo encodes iv as {"start":"<RFC3339Nano>","end":"<RFC3339Nano>"}.
func (iv Interval) MarshalJSONTo(enc *jsontext.Encoder) error {
	if _, err := NewInterval(iv.start, iv.end); err != nil {
		return err
	}
	if err := iv.start.validateWire(); err != nil {
		return err
	}
	if err := iv.end.validateWire(); err != nil {
		return err
	}
	var startBuf, endBuf [30]byte
	startText := string(appendInstant(startBuf[:0], iv.start))
	endText := string(appendInstant(endBuf[:0], iv.end))
	if err := enc.WriteToken(jsontext.BeginObject); err != nil {
		return err
	}
	if err := enc.WriteToken(jsontext.String("start")); err != nil {
		return err
	}
	if err := enc.WriteToken(jsontext.String(startText)); err != nil {
		return err
	}
	if err := enc.WriteToken(jsontext.String("end")); err != nil {
		return err
	}
	if err := enc.WriteToken(jsontext.String(endText)); err != nil {
		return err
	}
	return enc.WriteToken(jsontext.EndObject)
}

// UnmarshalJSONFrom decodes iv from {"start":"<RFC3339Nano>","end":"<RFC3339Nano>"}
// and replaces iv only after validation succeeds. JSON null resets iv to its zero value.
// Callers must not read or write the same receiver concurrently.
func (iv *Interval) UnmarshalJSONFrom(dec *jsontext.Decoder) error {
	switch dec.PeekKind() {
	case 0:
		_, err := dec.ReadToken()
		return err
	case 'n':
		if _, err := dec.ReadToken(); err != nil {
			return err
		}
		*iv = Interval{}
		return nil
	case '{':
	default:
		if err := dec.SkipValue(); err != nil {
			return err
		}
		return newTimeError(
			ErrInvalidFormat,
			"interval JSON must be an object",
			"",
			"provide {\"start\":\"<RFC3339Nano>\",\"end\":\"<RFC3339Nano>\"}",
		)
	}
	if _, err := dec.ReadToken(); err != nil {
		return err
	}
	var startText, endText string
	var seenStart, seenEnd bool
	for dec.PeekKind() != '}' {
		keyTok, err := dec.ReadToken()
		if err != nil {
			return err
		}
		key := keyTok.String()
		valKind := dec.PeekKind()
		if valKind == 0 {
			_, err := dec.ReadToken()
			return err
		}
		if key != "start" && key != "end" {
			if err := dec.SkipValue(); err != nil {
				return err
			}
			return newTimeError(ErrInvalidFormat, "unknown field in interval JSON", "", "provide only start and end fields")
		}
		if valKind != '"' {
			if err := dec.SkipValue(); err != nil {
				return err
			}
			return newTimeError(
				ErrInvalidFormat,
				"interval field value must be a JSON string",
				"",
				"provide string values for start and end",
			)
		}
		valTok, err := dec.ReadToken()
		if err != nil {
			return err
		}
		switch key {
		case "start":
			if seenStart {
				return newTimeError(ErrInvalidFormat, "duplicate start field in interval JSON", "", "include start at most once")
			}
			seenStart = true
			startText = valTok.String()
		case "end":
			if seenEnd {
				return newTimeError(ErrInvalidFormat, "duplicate end field in interval JSON", "", "include end at most once")
			}
			seenEnd = true
			endText = valTok.String()
		}
	}
	if _, err := dec.ReadToken(); err != nil {
		return err
	}
	if !seenStart || startText == "" {
		return newTimeError(ErrInvalidFormat, "interval start is required", "", "include a non-empty start field in interval JSON")
	}
	if !seenEnd || endText == "" {
		return newTimeError(ErrInvalidFormat, "interval end is required", "", "include a non-empty end field in interval JSON")
	}
	start, err := parseWireInstant(startText)
	if err != nil {
		return attachStringInput(err, startText)
	}
	end, err := parseWireInstant(endText)
	if err != nil {
		return attachStringInput(err, endText)
	}
	result, err := NewInterval(start, end)
	if err != nil {
		return err
	}
	*iv = result
	return nil
}
