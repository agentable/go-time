package gotime

import (
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	ianazone "github.com/agentable/go-time/internal/zone"
)

// Zone holds a named, immutable timezone rule snapshot.
// The zero Zone has UTC value semantics across ID, String, Equal, Location,
// and wire encoding.
type Zone struct {
	rules *ianazone.Rules
}

// UTC returns the immutable named UTC Zone.
func UTC() Zone {
	return Zone{rules: ianazone.UTCRules}
}

// LoadZone loads an exact IANA name or link from the bundled time zone database.
// Named zones share immutable rules within a build, independent of ZONEINFO
// and system files. Use [LoadZoneFromTZData] to supply different rules.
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
			"unknown time zone",
			id,
			"use IANA zone ids like Asia/Tokyo; call gotime.Zones() for the generated IANA catalog",
		)
	}
	return Zone{rules: rules}, nil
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
	return z.rules.ID()
}

// Location returns the rule snapshot used by z, or time.UTC for a zero Zone.
// Loading z.ID() separately with time.LoadLocation may select different rules.
func (z Zone) Location() *time.Location {
	return z.rules.Location()
}

func normalizeZone(z Zone) Zone {
	if z.IsZero() {
		return UTC()
	}
	return z
}

// String returns the zone identifier.
func (z Zone) String() string { return z.ID() }

// Equal compares the identifier, rule source kind, and exact TZif snapshot.
// It does not prove semantic equivalence between differently encoded rules.
func (z Zone) Equal(other Zone) bool {
	return z.rules.Equal(other.rules)
}

// IsZero reports whether z is the Go zero value.
func (z Zone) IsZero() bool { return z.rules == nil }

// AppendText appends the canonical IANA zone identifier to b.
// Custom zones loaded from raw TZif data cannot be encoded and return ErrInvalidZone.
func (z Zone) AppendText(b []byte) ([]byte, error) {
	id, err := normalizeZone(z).wireID()
	if err != nil {
		return nil, err
	}
	return append(b, id...), nil
}

// MarshalText encodes the zone identifier or returns [ErrInvalidZone] for
// custom rules loaded with [LoadZoneFromTZData].
func (z Zone) MarshalText() ([]byte, error) {
	return z.AppendText(nil)
}

func (z Zone) wireID() (string, error) {
	if z.rules.Custom() {
		return "", newTimeError(ErrInvalidZone, "text encoding cannot preserve custom timezone rules", z.ID(), "retain the original rule data, or explicitly convert a DateTime to UTC")
	}
	return z.ID(), nil
}

// isReservedOffsetLabel reports whether id has the shape of a reserved numeric
// UTC offset label (Z, ±H, ±HH, ±HHMM, ±H:MM, ±HH:MM, ±H:MM:SS, ±HH:MM:SS, or UTC±...).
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
		return isASCIIDigit(rest[0])
	case 2: // HH
		return isASCIIDigit(rest[0]) && isASCIIDigit(rest[1])
	case 4: // HHMM or H:MM
		if rest[1] == ':' {
			return isASCIIDigit(rest[0]) && allASCIIDigits(rest[2:4])
		}
		return allASCIIDigits(rest)
	case 5: // HH:MM
		return rest[2] == ':' && allASCIIDigits(rest[0:2]) && allASCIIDigits(rest[3:5])
	case 7: // H:MM:SS
		return rest[1] == ':' && rest[4] == ':' && isASCIIDigit(rest[0]) && allASCIIDigits(rest[2:4]) && allASCIIDigits(rest[5:7])
	case 8: // HH:MM:SS
		return rest[2] == ':' && rest[5] == ':' && allASCIIDigits(rest[0:2]) && allASCIIDigits(rest[3:5]) && allASCIIDigits(rest[6:8])
	default:
		return false
	}
}

// UnmarshalText decodes the zone from an exact IANA identifier and replaces z
// only after validation succeeds. Callers must not read or write the same receiver concurrently.
func (z *Zone) UnmarshalText(text []byte) error {
	if len(text) == 0 {
		return emptyTextError("zone")
	}
	loaded, err := LoadZone(string(text))
	if err != nil {
		return err
	}
	*z = loaded
	return nil
}

// ResolveZone resolves a timezone identifier by trying exact IANA names,
// ASCII case-insensitive IANA matches, and ASCII case-insensitive Windows
// timezone names.
func ResolveZone(id string) (Zone, error) {
	if id == "" || strings.EqualFold(id, "Local") {
		return Zone{}, newTimeError(
			ErrInvalidZone,
			"zone id must be an explicit IANA identity",
			id,
			"provide a non-empty IANA id or Windows zone name",
		)
	}
	if _, rules, ok := ianazone.ResolveLocation(id); ok {
		return Zone{rules: rules}, nil
	}
	return Zone{}, newTimeError(
		ErrInvalidZone,
		"cannot resolve timezone",
		id,
		"use a canonical IANA id (e.g. Asia/Tokyo); call gotime.Zones() for the generated IANA catalog",
	)
}

// Zones returns a sorted caller-owned copy of the generated IANA catalog.
// LoadZone also accepts IANA links that are absent from this catalog.
func Zones() []string {
	return slices.Clone(ianazone.Zones)
}

// ZoneCatalogVersion returns the IANA tzdb version of the bundled catalog
// and named rules. It does not describe caller-supplied TZif data.
func ZoneCatalogVersion() string {
	return ianazone.CatalogVersion
}

// LoadZoneFromTZData loads an isolated, uncached rule snapshot from
// caller-supplied TZif data, limited to 10 MiB. It does not register the
// identifier for named lookup. The identifier must be nonblank UTF-8 without
// leading/trailing whitespace or control characters and cannot be UTC, Local,
// or a numeric offset. Custom zones and their DateTimes cannot use the
// IANA-only JSON format and return ErrInvalidZone.
func LoadZoneFromTZData(id string, data []byte) (Zone, error) {
	if id == "" || strings.TrimSpace(id) != id || !utf8.ValidString(id) || strings.ContainsFunc(id, unicode.IsControl) ||
		strings.EqualFold(id, "UTC") || strings.EqualFold(id, "Local") || isReservedOffsetLabel(id) {
		return Zone{}, newTimeError(ErrInvalidZone, "invalid custom timezone identifier", id, "use a nonblank name without leading/trailing whitespace or controls, distinct from UTC, Local, and numeric offsets")
	}
	rules, err := ianazone.LoadData(id, data)
	if err != nil {
		return Zone{}, newTimeErrorWithCause(ErrInvalidZone, err, "cannot load TZif rules", id, "supply valid TZif data")
	}
	return Zone{rules: rules}, nil
}
