package gotime

import (
	"encoding/json/jsontext"
	"time"
)

// DateTime is a date and time in a specific timezone.
// It pairs an absolute Instant with an immutable Zone rule snapshot.
type DateTime struct {
	instant Instant
	zone    Zone
}

// NewDateTime requires the local date and time to occur exactly once in z.
// It returns [ErrNonexistentTime] for a gap or [ErrDuplicateTime] for an
// overlap. Use [LocalDateTime.Resolve] to inspect all matches.
func NewDateTime(d Date, t Time, z Zone) (DateTime, error) {
	return NewLocalDateTime(d, t).resolveValidated(z).Only()
}

// DateTimeFromStd creates a DateTime from a stdlib time.Time and a Zone.
// It returns ErrOverflow when projection into z produces a year outside 0000..9999.
func DateTimeFromStd(t time.Time, z Zone) (DateTime, error) {
	z = normalizeZone(z)
	projected := t.In(z.Location())
	if _, err := DateFromStd(projected); err != nil {
		return DateTime{}, err
	}
	return DateTime{instant: InstantFromStd(projected), zone: z}, nil
}

func dateTimeFromTimeTrusted(t time.Time, z Zone) DateTime {
	z = normalizeZone(z)
	return DateTime{instant: InstantFromStd(t), zone: z}
}

// Date returns the calendar date component of dt.
func (dt DateTime) Date() Date { return dateFromTimeTrusted(dt.Std()) }

// Time returns the clock time component of dt.
func (dt DateTime) Time() Time { return TimeFromStd(dt.Std()) }

// Std returns the underlying time.Time in dt's zone. Use this to bridge
// dt to any API expecting a stdlib time.Time (e.g. a formatter).
func (dt DateTime) Std() time.Time { return dt.instant.Std().In(dt.zone.Location()) }

// Zone returns the timezone of dt.
func (dt DateTime) Zone() Zone { return dt.zone }

// Instant converts dt to an absolute UTC Instant.
func (dt DateTime) Instant() Instant { return dt.instant }

// In converts dt to the same absolute moment expressed in zone z.
// It returns ErrOverflow when the projected year is outside 0000..9999.
func (dt DateTime) In(z Zone) (DateTime, error) {
	return DateTimeFromStd(dt.instant.Std(), z)
}

// Add returns a new DateTime advanced by d using exact (nanosecond) arithmetic.
// To move back, pass a negative Duration: dt.Add(-30 * gotime.Minute).
// It returns ErrOverflow when the result leaves the supported civil year domain.
func (dt DateTime) Add(d Duration) (DateTime, error) {
	next, err := dt.instant.Add(d)
	if err != nil {
		return DateTime{}, err
	}
	return next.In(dt.zone)
}

// AddPeriod advances dt by p using calendar arithmetic and resolves the target
// local time in the same zone. Gaps and overlaps remain explicit in the result.
func (dt DateTime) AddPeriod(p Period) (LocalResolution, error) {
	std := dt.Std()
	targetDate, err := dateFromTimeTrusted(std).Add(p)
	if err != nil {
		return LocalResolution{}, err
	}
	return NewLocalDateTime(targetDate, TimeFromStd(std)).Resolve(dt.zone), nil
}

// Sub returns the elapsed time from other to dt, regardless of their zones.
// It returns ErrOverflow when the exact difference does not fit Duration.
func (dt DateTime) Sub(other DateTime) (Duration, error) {
	return dt.instant.Sub(other.instant)
}

// Before reports whether dt is before other.
func (dt DateTime) Before(other DateTime) bool { return dt.instant.Before(other.instant) }

// After reports whether dt is after other.
func (dt DateTime) After(other DateTime) bool { return dt.instant.After(other.instant) }

// Equal reports whether dt and other represent the same absolute moment.
func (dt DateTime) Equal(other DateTime) bool { return dt.instant.Equal(other.instant) }

// Compare returns -1 if dt < other, 0 if equal, 1 if dt > other.
func (dt DateTime) Compare(other DateTime) int { return dt.instant.Compare(other.instant) }

// IsZero reports whether dt is the zero value.
func (dt DateTime) IsZero() bool { return dt.instant.IsZero() && dt.zone.IsZero() }

// String uses the local offset when RFC3339Nano can represent it exactly.
// Offsets with fractional minutes or outside ±23:59 fall back to UTC.
func (dt DateTime) String() string {
	const maxOffsetSeconds = 23*3600 + 59*60
	t := dt.Std()
	if _, offset := t.Zone(); offset%60 != 0 || offset < -maxOffsetSeconds || offset > maxOffsetSeconds {
		return dt.instant.String()
	}
	return t.Format(time.RFC3339Nano)
}

// MarshalJSONTo encodes dt as {"instant":"<RFC3339Nano UTC>","zone":"<IANA id>"}.
// It returns [ErrInvalidZone] for custom rules because the identifier alone
// cannot reconstruct the rule snapshot.
func (dt DateTime) MarshalJSONTo(enc *jsontext.Encoder) error {
	z := normalizeZone(dt.zone)
	zoneID, err := z.wireID()
	if err != nil {
		return err
	}
	projected, err := DateTimeFromStd(dt.instant.Std(), z)
	if err != nil {
		return err
	}
	if err := projected.instant.validateWire(); err != nil {
		return err
	}
	var buf [30]byte
	instantText := string(appendInstant(buf[:0], projected.instant))
	if err := enc.WriteToken(jsontext.BeginObject); err != nil {
		return err
	}
	if err := enc.WriteToken(jsontext.String("instant")); err != nil {
		return err
	}
	if err := enc.WriteToken(jsontext.String(instantText)); err != nil {
		return err
	}
	if err := enc.WriteToken(jsontext.String("zone")); err != nil {
		return err
	}
	if err := enc.WriteToken(jsontext.String(zoneID)); err != nil {
		return err
	}
	return enc.WriteToken(jsontext.EndObject)
}

// UnmarshalJSONFrom decodes dt from {"instant":"<RFC3339Nano UTC>","zone":"<IANA id>"}
// and replaces dt only after validation succeeds. JSON null resets dt to its zero value.
// Callers must not read or write the same receiver concurrently.
func (dt *DateTime) UnmarshalJSONFrom(dec *jsontext.Decoder) error {
	switch dec.PeekKind() {
	case 0:
		_, err := dec.ReadToken()
		return err
	case 'n':
		if _, err := dec.ReadToken(); err != nil {
			return err
		}
		*dt = DateTime{}
		return nil
	case '{':
	default:
		if err := dec.SkipValue(); err != nil {
			return err
		}
		return newTimeError(
			ErrInvalidFormat,
			"datetime JSON must be an object",
			"",
			"provide {\"instant\":\"<RFC3339Nano UTC>\",\"zone\":\"<IANA id>\"}",
		)
	}
	if _, err := dec.ReadToken(); err != nil {
		return err
	}
	var instantText, zoneText string
	var seenInstant, seenZone bool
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
		if key != "instant" && key != "zone" {
			if err := dec.SkipValue(); err != nil {
				return err
			}
			return newTimeError(ErrInvalidFormat, "unknown field in datetime JSON", "", "provide only instant and zone fields")
		}
		if valKind != '"' {
			if err := dec.SkipValue(); err != nil {
				return err
			}
			return newTimeError(
				ErrInvalidFormat,
				"datetime field value must be a JSON string",
				"",
				"provide string values for instant and zone",
			)
		}
		valTok, err := dec.ReadToken()
		if err != nil {
			return err
		}
		switch key {
		case "instant":
			if seenInstant {
				return newTimeError(ErrInvalidFormat, "duplicate instant field in datetime JSON", "", "include instant at most once")
			}
			seenInstant = true
			instantText = valTok.String()
		case "zone":
			if seenZone {
				return newTimeError(ErrInvalidFormat, "duplicate zone field in datetime JSON", "", "include zone at most once")
			}
			seenZone = true
			zoneText = valTok.String()
		}
	}
	if _, err := dec.ReadToken(); err != nil {
		return err
	}
	if !seenInstant || instantText == "" {
		return newTimeError(ErrInvalidFormat, "datetime instant is required", "", "include a non-empty instant field in datetime JSON")
	}
	if !seenZone || zoneText == "" {
		return newTimeError(ErrInvalidFormat, "datetime zone is required", "", "include a non-empty zone field in datetime JSON")
	}
	instant, err := parseWireInstant(instantText)
	if err != nil {
		return attachStringInput(err, instantText)
	}
	var canonicalBuf [30]byte
	if string(appendInstant(canonicalBuf[:0], instant)) != instantText {
		return newTimeError(
			ErrInvalidFormat,
			"datetime instant is not canonical UTC",
			instantText,
			"use canonical UTC RFC3339Nano ending in Z without trailing fractional zeros",
		)
	}
	z, err := LoadZone(zoneText)
	if err != nil {
		return err
	}
	parsed, err := instant.In(z)
	if err != nil {
		return err
	}
	*dt = parsed
	return nil
}
