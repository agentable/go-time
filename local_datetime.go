package gotime

import (
	"cmp"
	"fmt"
	"time"

	ianazone "github.com/agentable/go-time/internal/zone"
)

// LocalDateTime is a calendar date plus a clock time, without a zone.
// The zero value represents 0001-01-01T00:00:00.
// Resolving it in a Zone may produce zero, one, or multiple DateTime candidates.
type LocalDateTime struct {
	date Date
	time Time
}

// NewLocalDateTime combines a Date and Time without resolving them into a zone.
func NewLocalDateTime(d Date, t Time) LocalDateTime {
	return LocalDateTime{date: d, time: t}
}

// Date returns the calendar date component.
func (ldt LocalDateTime) Date() Date { return ldt.date }

// Time returns the clock time component.
func (ldt LocalDateTime) Time() Time { return ldt.time }

// IsZero reports whether both Date and Time are their Go zero values (0001-01-01T00:00:00).
func (ldt LocalDateTime) IsZero() bool { return ldt.date.IsZero() && ldt.time.IsZero() }

// Equal reports whether ldt and other represent the same civil date and clock time.
func (ldt LocalDateTime) Equal(other LocalDateTime) bool {
	return ldt == other
}

// Compare orders civil wall-clock values lexicographically by Date then Time.
// It does not compare timeline instants across zones or DST transitions.
func (ldt LocalDateTime) Compare(other LocalDateTime) int {
	return cmp.Or(ldt.date.Compare(other.date), ldt.time.Compare(other.time))
}

// Before reports whether ldt is lexicographically before other in civil wall-clock order.
func (ldt LocalDateTime) Before(other LocalDateTime) bool { return ldt.Compare(other) < 0 }

// After reports whether ldt is lexicographically after other in civil wall-clock order.
func (ldt LocalDateTime) After(other LocalDateTime) bool { return ldt.Compare(other) > 0 }

// String returns the ISO 8601 local date-time string "YYYY-MM-DDTHH:MM:SS[.fraction]".
func (ldt LocalDateTime) String() string {
	var buf [29]byte
	return string(appendLocalDateTime(buf[:0], ldt))
}

func appendLocalDateTime(dst []byte, ldt LocalDateTime) []byte {
	dst = appendDate(dst, ldt.date)
	dst = append(dst, 'T')
	return appendTime(dst, ldt.time)
}

// AppendText appends the canonical local date-time "YYYY-MM-DDTHH:MM:SS[.fraction]" to b.
func (ldt LocalDateTime) AppendText(b []byte) ([]byte, error) {
	return appendLocalDateTime(b, ldt), nil
}

// MarshalText encodes ldt as "YYYY-MM-DDTHH:MM:SS[.fraction]".
func (ldt LocalDateTime) MarshalText() ([]byte, error) {
	return ldt.AppendText(make([]byte, 0, 29))
}

// UnmarshalText decodes ldt from "YYYY-MM-DDTHH:MM:SS[.fraction]" and replaces ldt
// only after validation succeeds. Callers must not read or write the same receiver concurrently.
func (ldt *LocalDateTime) UnmarshalText(text []byte) error {
	parsed, err := parseWireLocalDateTime(string(text))
	if err != nil {
		return attachTextInput(err, text)
	}
	*ldt = parsed
	return nil
}

// LocalResolutionStatus describes how a LocalDateTime maps into a Zone.
type LocalResolutionStatus string

const (
	// LocalResolved means the local time maps to exactly one DateTime.
	LocalResolved LocalResolutionStatus = "resolved"
	// LocalNonexistent means the local time falls in a DST gap or skipped calendar day.
	LocalNonexistent LocalResolutionStatus = "nonexistent"
	// LocalAmbiguous means the local time maps to multiple DateTime candidates.
	LocalAmbiguous LocalResolutionStatus = "ambiguous"
)

// LocalResolution holds the immutable outcome of resolving a LocalDateTime in a Zone.
// Use [LocalResolution.Only] to require a unique match, or inspect
// [LocalResolution.Candidates] to choose among repeated local times.
type LocalResolution struct {
	status LocalResolutionStatus
	zone   Zone
	local  LocalDateTime
	count  int
	inline [2]DateTime
	extra  []DateTime
}

// Status reports whether resolution yielded a unique time, a gap, or an overlap.
// A zero LocalResolution has an empty status.
func (r LocalResolution) Status() LocalResolutionStatus { return r.status }

// Zone returns the zone used for resolution.
func (r LocalResolution) Zone() Zone { return r.zone }

// Local returns the unresolved local date-time.
func (r LocalResolution) Local() LocalDateTime { return r.local }

// Candidates returns a caller-owned slice of matches in chronological order.
// It returns nil for a gap or a zero LocalResolution.
func (r LocalResolution) Candidates() []DateTime {
	if r.count == 0 {
		return nil
	}
	out := make([]DateTime, r.count)
	n := min(r.count, len(r.inline))
	copy(out, r.inline[:n])
	if r.count > len(r.inline) {
		copy(out[len(r.inline):], r.extra)
	}
	return out
}

func (r LocalResolution) candidateAt(i int) DateTime {
	if i < len(r.inline) {
		return r.inline[i]
	}
	return r.extra[i-len(r.inline)]
}

// Resolve projects ldt into z and classifies DST gaps and overlaps explicitly.
func (ldt LocalDateTime) Resolve(z Zone) LocalResolution {
	return ldt.resolveValidated(z)
}

func (ldt LocalDateTime) resolveValidated(z Zone) LocalResolution {
	z = normalizeZone(z)
	res := ianazone.ProjectLocalTime(
		z.rules,
		ldt.date.Year(),
		ldt.date.Month(),
		ldt.date.Day(),
		ldt.time.Hour(),
		ldt.time.Minute(),
		ldt.time.Second(),
	)
	out := LocalResolution{
		zone:  z,
		local: ldt,
		count: res.Count,
	}
	switch res.Status {
	case ianazone.DSTNormal:
		out.status = LocalResolved
		out.inline[0] = ldt.dateTimeAt(z, res.Inline[0])
	case ianazone.DSTNonexistent:
		out.status = LocalNonexistent
	case ianazone.DSTAmbiguous:
		out.status = LocalAmbiguous
		out.inline[0] = ldt.dateTimeAt(z, res.Inline[0])
		out.inline[1] = ldt.dateTimeAt(z, res.Inline[1])
		if res.Count > len(out.inline) {
			out.extra = make([]DateTime, res.Count-len(out.inline))
			for i := range out.extra {
				out.extra[i] = ldt.dateTimeAt(z, res.Extra[i])
			}
		}
	}
	return out
}

func (ldt LocalDateTime) dateTimeAt(z Zone, t time.Time) DateTime {
	inst := InstantFromStd(t)
	inst.nsec = int32(ldt.time.Nanosecond()) //nolint:gosec // Time nanosecond is always in 0..999_999_999.
	return DateTime{instant: inst, zone: z}
}

// Only returns the unique match. A gap returns [ErrNonexistentTime], an
// overlap returns [ErrDuplicateTime], and a zero result returns [ErrInvalidTime].
func (r LocalResolution) Only() (DateTime, error) {
	switch r.status {
	case LocalResolved:
		return r.inline[0], nil
	case LocalNonexistent:
		return DateTime{}, nonexistentLocalTimeError(r.input())
	case LocalAmbiguous:
		return DateTime{}, newTimeError(
			ErrDuplicateTime,
			"local time occurs more than once in zone",
			r.input(),
			"call Earliest, Latest, or inspect Candidates to choose an occurrence",
		)
	default:
		return DateTime{}, unresolvedLocalTimeError(r.input())
	}
}

// Earliest returns the earliest matching DateTime (unique or first fold
// occurrence). Gaps still return ErrNonexistentTime.
func (r LocalResolution) Earliest() (DateTime, error) {
	switch r.status {
	case LocalResolved, LocalAmbiguous:
		return r.inline[0], nil
	case LocalNonexistent:
		return DateTime{}, nonexistentLocalTimeError(r.input())
	default:
		return DateTime{}, unresolvedLocalTimeError(r.input())
	}
}

// Latest returns the latest matching DateTime (unique or last fold
// occurrence). Gaps still return ErrNonexistentTime.
func (r LocalResolution) Latest() (DateTime, error) {
	switch r.status {
	case LocalResolved:
		return r.inline[0], nil
	case LocalAmbiguous:
		return r.candidateAt(r.count - 1), nil
	case LocalNonexistent:
		return DateTime{}, nonexistentLocalTimeError(r.input())
	default:
		return DateTime{}, unresolvedLocalTimeError(r.input())
	}
}

func unresolvedLocalTimeError(input string) *TimeError {
	return newTimeError(
		ErrInvalidTime,
		"local time has not been resolved",
		input,
		"call LocalDateTime.Resolve with a Zone before extracting a DateTime",
	)
}

func (r LocalResolution) input() string {
	return fmt.Sprintf("%s[%s]", r.local, r.zoneID())
}

func (r LocalResolution) zoneID() string {
	return normalizeZone(r.zone).ID()
}

func nonexistentLocalTimeError(input string) *TimeError {
	return newTimeError(
		ErrNonexistentTime,
		"local time does not exist in zone",
		input,
		"choose an existing full local date and time in this zone, or specify an explicit UTC offset for an absolute instant",
	)
}
