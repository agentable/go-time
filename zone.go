package gotime

import (
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"encoding/json/v2"

	ianazone "github.com/agentable/go-time/internal/zone"
)

var utcZone = Zone{id: "UTC"}

// UTC is the named UTC value. Treat it as read-only; assigning to it does not
// configure package defaults or change zero-Zone semantics.
var UTC = utcZone

// Zone holds a named, immutable timezone rule snapshot.
type Zone struct {
	id     string
	rules  *ianazone.Rules
	custom bool
}

// LoadZone loads a Zone using an exact IANA name from the bundled rule archive.
// Host sources may override its rules, but cannot introduce additional names.
func LoadZone(id string) (Zone, error) {
	if id == "" || id == "Local" {
		return Zone{}, newTimeError(
			ErrInvalidZone,
			"zone id must be an explicit IANA identity",
			id,
			"provide a non-empty IANA zone id like Asia/Tokyo",
		)
	}
	rules, err := ianazone.Load(id)
	if err != nil {
		return Zone{}, newTimeErrorWithCause(
			ErrInvalidZone,
			err,
			fmt.Sprintf("unknown time zone: %s", id),
			id,
			"use IANA zone ids like Asia/Tokyo; call gotime.Zones() for the generated IANA catalog",
		)
	}
	return Zone{id: id, rules: rules}, nil
}

// MustLoadZone is like LoadZone but panics if id is invalid.
// It is intended for use with fixed IANA identifiers in variable initializations.
func MustLoadZone(id string) Zone {
	z, err := LoadZone(id)
	if err != nil {
		panic(fmt.Errorf("gotime.MustLoadZone: %w", err))
	}
	return z
}

// ID returns the timezone identifier, which alone does not identify its rules.
func (z Zone) ID() string {
	if z.IsZero() {
		return "UTC"
	}
	return z.id
}

// Location returns the underlying *time.Location for stdlib interop.
// The zero Zone falls back to time.UTC.
func (z Zone) Location() *time.Location {
	return z.rules.Location()
}

func normalizeZone(z Zone) Zone {
	if z.IsZero() {
		return utcZone
	}
	return z
}

// String returns the zone identifier.
func (z Zone) String() string { return z.ID() }

// Equal compares the identifier, rule source kind, and exact TZif snapshot.
// It does not prove semantic equivalence between differently encoded rules.
func (z Zone) Equal(other Zone) bool {
	return z.ID() == other.ID() && z.custom == other.custom && z.rules.Equal(other.rules)
}

// IsZero reports whether z is the Go zero value.
func (z Zone) IsZero() bool { return z.id == "" && z.rules == nil }

// MarshalJSON encodes the zone as a JSON string.
// The output is deterministic and never depends on time.Now().
func (z Zone) MarshalJSON() ([]byte, error) {
	id, err := normalizeZone(z).wireID()
	if err != nil {
		return nil, err
	}
	return json.Marshal(id)
}

func (z Zone) wireID() (string, error) {
	if z.custom {
		return "", newTimeError(ErrInvalidZone, "JSON cannot preserve custom timezone rules", z.ID(), "retain the original rule data, or explicitly convert a DateTime to UTC")
	}
	id := z.ID()
	if isReservedOffsetLabel(id) {
		return "", newTimeError(
			ErrInvalidZone,
			"fixed UTC offsets are not IANA zones",
			id,
			"represent numeric offsets as instant syntax, not as zone identity",
		)
	}
	return id, nil
}

// isReservedOffsetLabel reports whether id is a reserved numeric UTC offset
// label (Z, ±H, ±HH, ±HHMM, ±H:MM, ±HH:MM, ±H:MM:SS, ±HH:MM:SS, or UTC±...).
func isReservedOffsetLabel(id string) bool {
	if id == "Z" || id == "z" {
		return true
	}
	rest := id
	if len(rest) >= 4 && strings.EqualFold(rest[:3], "UTC") {
		rest = rest[3:]
	}
	if len(rest) < 2 || (rest[0] != '+' && rest[0] != '-') {
		return false
	}
	rest = rest[1:]
	switch len(rest) {
	case 1: // H
		return rest[0] >= '0' && rest[0] <= '9'
	case 2: // HH
		h, ok := parseTwoDigits(rest[0], rest[1])
		return ok && h <= 23
	case 4: // HHMM or H:MM
		if rest[1] == ':' {
			h := int(rest[0] - '0')
			m, ok := parseTwoDigits(rest[2], rest[3])
			return rest[0] >= '0' && rest[0] <= '9' && ok && h <= 23 && m <= 59
		}
		h, okH := parseTwoDigits(rest[0], rest[1])
		m, okM := parseTwoDigits(rest[2], rest[3])
		return okH && okM && h <= 23 && m <= 59
	case 5: // HH:MM
		h, okH := parseTwoDigits(rest[0], rest[1])
		m, okM := parseTwoDigits(rest[3], rest[4])
		return rest[2] == ':' && okH && okM && h <= 23 && m <= 59
	case 7: // H:MM:SS
		m, okM := parseTwoDigits(rest[2], rest[3])
		s, okS := parseTwoDigits(rest[5], rest[6])
		return rest[1] == ':' && rest[4] == ':' && rest[0] >= '0' && rest[0] <= '9' && okM && okS && m <= 59 && s <= 59
	case 8: // HH:MM:SS
		h, okH := parseTwoDigits(rest[0], rest[1])
		m, okM := parseTwoDigits(rest[3], rest[4])
		s, okS := parseTwoDigits(rest[6], rest[7])
		return rest[2] == ':' && rest[5] == ':' && okH && okM && okS && h <= 23 && m <= 59 && s <= 59
	default:
		return false
	}
}

// UnmarshalJSON decodes the zone from a JSON string
// and replaces z. Callers must not read or write the same receiver concurrently.
func (z *Zone) UnmarshalJSON(b []byte) error {
	value, err := unmarshalJSONString(b, "zone")
	if err != nil {
		return err
	}
	loaded, err := LoadZone(value)
	if err != nil {
		return err
	}
	*z = loaded
	return nil
}

// ResolveZone resolves a timezone identifier by trying exact IANA names,
// case-insensitive IANA matches, and Windows timezone names.
// Legacy IANA aliases such as "US/Eastern" are handled by the IANA rule sources.
func ResolveZone(id string) (Zone, error) {
	if id == "" || id == "Local" {
		return Zone{}, newTimeError(
			ErrInvalidZone,
			"zone id must be an explicit IANA identity",
			id,
			"provide a non-empty IANA id or Windows zone name",
		)
	}
	if canonical, rules, ok := ianazone.ResolveLocation(id); ok {
		return Zone{id: canonical, rules: rules}, nil
	}
	return Zone{}, newTimeError(
		ErrInvalidZone,
		fmt.Sprintf("cannot resolve timezone: %s", id),
		id,
		"use a canonical IANA id (e.g. Asia/Tokyo); call gotime.Zones() for the generated IANA catalog",
	)
}

// Zones returns a sorted caller-owned copy of the generated IANA catalog.
// LoadZone also accepts IANA links that are absent from this catalog.
func Zones() []string {
	return slices.Clone(ianazone.Zones)
}

// ZoneCatalogVersion returns the IANA tzdb version used to generate Zones.
// It does not describe the transition-rule data held by a Zone.
func ZoneCatalogVersion() string {
	return ianazone.CatalogVersion
}

// LoadZoneFromTZData loads an isolated rule snapshot from caller-supplied TZif
// data, limited to 10 MiB. It does not register the identifier for named lookup.
// The identifier must be nonblank UTF-8 without control characters and cannot
// be UTC, Local, or a numeric offset. The data must not change during the call;
// subsequent changes do not affect the returned Zone. Custom zones and their
// DateTimes cannot use the IANA-only JSON format and return ErrInvalidZone.
func LoadZoneFromTZData(id string, data []byte) (Zone, error) {
	if strings.TrimSpace(id) == "" || !utf8.ValidString(id) || strings.ContainsFunc(id, unicode.IsControl) ||
		id == "UTC" || id == "Local" || isReservedOffsetLabel(id) {
		return Zone{}, newTimeError(ErrInvalidZone, "invalid custom timezone identifier", id, "use a nonblank name without controls, distinct from UTC, Local, and numeric offsets")
	}
	rules, err := ianazone.LoadData(id, data)
	if err != nil {
		return Zone{}, newTimeErrorWithCause(ErrInvalidZone, err, "cannot load TZif rules", id, "supply valid TZif data")
	}
	return Zone{id: id, rules: rules, custom: true}, nil
}
