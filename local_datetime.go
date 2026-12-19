package gotime

import (
	"cmp"
	"fmt"
	"strings"
	"time"

	"encoding/json/v2"

	ianazone "github.com/agentable/go-time/internal/zone"
)

// LocalDateTime is a calendar date plus a clock time, without a zone.
// Resolving it in a Zone may produce zero, one, or multiple DateTime candidates.
type LocalDateTime struct {
	// Date is the calendar date component.
	Date Date
	// Time is the clock time component.
	Time Time
}

// NewLocalDateTime combines a Date and Time without resolving them into a zone.
func NewLocalDateTime(d Date, t Time) LocalDateTime {
	return LocalDateTime{Date: d, Time: t}
}

// IsZero reports whether both Date and Time are their Go zero values.
func (ldt LocalDateTime) IsZero() bool { return ldt.Date.IsZero() && ldt.Time.IsZero() }

// Equal reports whether ldt and other represent the same civil date and clock time.
func (ldt LocalDateTime) Equal(other LocalDateTime) bool {
	return ldt.Date.Equal(other.Date) && ldt.Time.Equal(other.Time)
}

// Compare orders civil wall-clock values lexicographically by Date then Time.
// It does not compare timeline instants across zones or DST transitions.
func (ldt LocalDateTime) Compare(other LocalDateTime) int {
	return cmp.Or(ldt.Date.Compare(other.Date), ldt.Time.Compare(other.Time))
}

// Before reports whether ldt is lexicographically before other in civil wall-clock order.
func (ldt LocalDateTime) Before(other LocalDateTime) bool { return ldt.Compare(other) < 0 }

// After reports whether ldt is lexicographically after other in civil wall-clock order.
func (ldt LocalDateTime) After(other LocalDateTime) bool { return ldt.Compare(other) > 0 }

// String returns the ISO 8601 local date-time string "YYYY-MM-DDTHH:MM:SS[.fraction]".
func (ldt LocalDateTime) String() string {
	d, t := ldt.Date, ldt.Time
	if d.year < 0 || d.year > 9999 || d.month < 0 || d.month > 99 || d.day < 0 || d.day > 99 ||
		t.hour < 0 || t.hour > 99 || t.minute < 0 || t.minute > 99 || t.second < 0 || t.second > 99 || t.nanosecond < 0 || t.nanosecond > 999_999_999 {
		return d.String() + "T" + t.String()
	}
	var buf [29]byte
	b := appendDate(buf[:0], d)
	b = append(b, 'T')
	b = appendTime(b, t)
	return string(b)
}

// MarshalJSON encodes the local date-time as a JSON string.
func (ldt LocalDateTime) MarshalJSON() ([]byte, error) {
	if msg := validateDateComponents(ldt.Date.year, int(ldt.Date.month), ldt.Date.day); msg != "" {
		return nil, newTimeError(
			ErrInvalidDate,
			msg,
			ldt.String(),
			"marshal a LocalDateTime containing a Date constructed with NewDate",
		)
	}
	if msg := validateTimeComponents(ldt.Time.hour, ldt.Time.minute, ldt.Time.second, ldt.Time.nanosecond); msg != "" {
		return nil, newTimeError(
			ErrInvalidTime,
			msg,
			ldt.String(),
			"marshal a LocalDateTime containing a Time constructed with NewTime or NewTimeNanos",
		)
	}
	return json.Marshal(ldt.String())
}

// UnmarshalJSON decodes the local date-time from a JSON string
// and replaces ldt. Callers must not read or write the same receiver concurrently.
func (ldt *LocalDateTime) UnmarshalJSON(b []byte) error {
	value, err := unmarshalJSONString(b, "local_datetime")
	if err != nil {
		return err
	}
	parsed, err := time.Parse("2006-01-02T15:04:05", value)
	if err != nil {
		sentinel := ErrInvalidFormat
		message := "local datetime value is not valid"
		hint := "use a local datetime such as 2026-03-27T13:30:45"
		if dateText, timeText, ok := strings.Cut(value, "T"); ok {
			if _, dateErr := time.Parse("2006-01-02", dateText); dateErr != nil {
				sentinel = ErrInvalidDate
				message = "local datetime contains an invalid calendar date"
				hint = "use a real calendar date such as 2026-03-27"
			} else if _, timeErr := time.Parse("15:04:05", timeText); timeErr != nil {
				sentinel = ErrInvalidTime
				message = "local datetime contains an invalid clock time"
				hint = "use a clock time such as 13:30:45 or 13:30:45.123"
			}
		}
		return newTimeErrorWithCause(sentinel, err, message, value, hint)
	}
	_, clock, _ := strings.Cut(value, "T")
	if err := requireJSONClock(clock); err != nil {
		return err
	}
	date, err := DateFromTime(parsed)
	if err != nil {
		return err
	}
	*ldt = NewLocalDateTime(date, TimeFromTime(parsed))
	return nil
}

// LocalResolutionStatus describes how a LocalDateTime maps into a Zone.
type LocalResolutionStatus string

const (
	// LocalInvalid means the local date or clock time is invalid.
	LocalInvalid LocalResolutionStatus = "invalid"
	// LocalResolved means the local time maps to exactly one DateTime.
	LocalResolved LocalResolutionStatus = "resolved"
	// LocalNonexistent means the local time falls in a DST gap.
	LocalNonexistent LocalResolutionStatus = "nonexistent"
	// LocalAmbiguous means the local time maps to multiple DateTime candidates.
	LocalAmbiguous LocalResolutionStatus = "ambiguous"
)

// LocalResolution holds the result of resolving a LocalDateTime in a Zone.
type LocalResolution struct {
	// Status classifies the local time projection.
	Status LocalResolutionStatus
	// Zone is the zone used for resolution. A zero Zone resolves as UTC.
	Zone Zone
	// Local is the unresolved local date-time.
	Local LocalDateTime
	// Candidates is a caller-owned slice of matching DateTime values in
	// chronological order. Copying LocalResolution aliases its backing array.
	Candidates []DateTime
}

// Resolve projects ldt into z and classifies DST gaps and overlaps explicitly.
func (ldt LocalDateTime) Resolve(z Zone) LocalResolution {
	z = normalizeZone(z)
	if msg := validateDateComponents(ldt.Date.year, int(ldt.Date.month), ldt.Date.day); msg != "" {
		return LocalResolution{Status: LocalInvalid, Zone: z, Local: ldt}
	}
	if msg := validateTimeComponents(ldt.Time.hour, ldt.Time.minute, ldt.Time.second, ldt.Time.nanosecond); msg != "" {
		return LocalResolution{Status: LocalInvalid, Zone: z, Local: ldt}
	}
	return ldt.resolveValidated(z)
}

func (ldt LocalDateTime) resolveValidated(z Zone) LocalResolution {
	z = normalizeZone(z)
	result := LocalResolution{
		Status: LocalInvalid,
		Zone:   z,
		Local:  ldt,
	}
	res := ianazone.ProjectLocalTime(
		z.rules,
		ldt.Date.year,
		ldt.Date.month,
		ldt.Date.day,
		ldt.Time.hour,
		ldt.Time.minute,
		ldt.Time.second,
	)
	switch res.Status {
	case ianazone.DSTNormal:
		result.Status = LocalResolved
		result.Candidates = []DateTime{ldt.dateTimeAt(z, res.Times[0])}
	case ianazone.DSTNonexistent:
		result.Status = LocalNonexistent
	case ianazone.DSTAmbiguous:
		result.Status = LocalAmbiguous
		result.Candidates = make([]DateTime, 0, len(res.Times))
		for _, candidate := range res.Times {
			result.Candidates = append(result.Candidates, ldt.dateTimeAt(z, candidate))
		}
	}
	return result
}

func (ldt LocalDateTime) dateTimeAt(z Zone, t time.Time) DateTime {
	return DateTime{t: t.Add(time.Duration(ldt.Time.nanosecond)), zone: z}
}

// Only returns the single resolved DateTime, or an error if resolution did not
// produce exactly one candidate.
func (r LocalResolution) Only() (DateTime, error) {
	switch r.Status {
	case LocalResolved:
		if len(r.Candidates) == 1 {
			return r.Candidates[0], nil
		}
		return DateTime{}, newTimeError(
			ErrInvalidTime,
			"resolved local time must have exactly one candidate",
			r.input(),
			"resolve the LocalDateTime again and use the returned candidate",
		)
	case LocalNonexistent:
		return DateTime{}, nonexistentLocalTimeError(r.Local, r.zoneID(), r.input())
	case LocalAmbiguous:
		return DateTime{}, newTimeError(
			ErrDuplicateTime,
			fmt.Sprintf("local time %s occurs more than once in %s", r.Local, r.zoneID()),
			r.input(),
			"choose one of LocalResolution.Candidates",
		)
	case LocalInvalid:
		if msg := validateDateComponents(r.Local.Date.year, int(r.Local.Date.month), r.Local.Date.day); msg != "" {
			return DateTime{}, newTimeError(
				ErrInvalidDate,
				msg,
				r.input(),
				"construct Date with NewDate before resolving a LocalDateTime",
			)
		}
		if msg := validateTimeComponents(r.Local.Time.hour, r.Local.Time.minute, r.Local.Time.second, r.Local.Time.nanosecond); msg != "" {
			return DateTime{}, newTimeError(
				ErrInvalidTime,
				msg,
				r.input(),
				"construct Time with NewTime or NewTimeNanos before resolving a LocalDateTime",
			)
		}
		return DateTime{}, newTimeError(
			ErrInvalidTime,
			"local time resolution is invalid",
			r.input(),
			"resolve the LocalDateTime in a Zone before asking for one DateTime",
		)
	default:
		return DateTime{}, newTimeError(
			ErrInvalidTime,
			"local time has not been resolved",
			r.input(),
			"call LocalDateTime.Resolve with a Zone before asking for one DateTime",
		)
	}
}

func (r LocalResolution) input() string {
	return fmt.Sprintf("%s[%s]", r.Local, r.zoneID())
}

func (r LocalResolution) zoneID() string {
	return normalizeZone(r.Zone).ID()
}

func nonexistentLocalTimeError(local LocalDateTime, zoneID, input string) *TimeError {
	return newTimeError(
		ErrNonexistentTime,
		fmt.Sprintf("local time %s does not exist in %s", local, zoneID),
		input,
		"choose an existing full local date and time in this zone, or specify an explicit UTC offset for an absolute instant",
	)
}
