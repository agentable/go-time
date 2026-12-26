package zone

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"math"
	"slices"
	"strings"
	"time"
)

const fastPathMarginSec int64 = 366 * 86400

// UTCRules is the immutable static sentinel backing gotime.UTC().
var UTCRules = &Rules{
	id:              "UTC",
	location:        time.UTC,
	offsets:         []int{0},
	safeFastPathEnd: math.MaxInt64,
}

// Rules holds one immutable snapshot of a location, its identity, and its
// possible UTC offsets. A nil Rules represents the zero UTC Zone.
type Rules struct {
	id              string
	custom          bool
	location        *time.Location
	offsets         []int
	minOffset       int
	maxOffset       int
	safeFastPathEnd int64
	digest          [sha256.Size]byte
}

// ID returns the timezone identifier ("UTC" for nil Rules).
func (r *Rules) ID() string {
	if r == nil {
		return "UTC"
	}
	return r.id
}

// Custom reports whether r was loaded from caller-supplied TZif data.
func (r *Rules) Custom() bool {
	return r != nil && r.custom
}

// Equal compares identifier, source kind, and exact TZif snapshot.
// A nil Rules and UTCRules both represent named UTC and compare equal.
func (r *Rules) Equal(other *Rules) bool {
	if r == other {
		return true
	}
	rUTC := r == nil || r == UTCRules
	oUTC := other == nil || other == UTCRules
	if rUTC || oUTC {
		return rUTC && oUTC
	}
	return r.id == other.id && r.custom == other.custom && r.digest == other.digest
}

// Location returns the stdlib projection of the held rules.
func (r *Rules) Location() *time.Location {
	if r == nil {
		return time.UTC
	}
	return r.location
}

var errInvalidTZif = errors.New("invalid TZif data")

// LoadData uses the same snapshot reader as named lookup without caching or registering it.
func LoadData(name string, data []byte) (*Rules, error) {
	if len(data) > maxTZifSize {
		return nil, errInvalidTZif
	}
	return loadRules(name, data, true)
}

func loadRules(name string, data []byte, custom bool) (*Rules, error) {
	offsets, safeEnd, err := parseTZifMetadata(data)
	if err != nil {
		return nil, err
	}
	loc, err := time.LoadLocationFromTZData(name, data)
	if err != nil {
		return nil, err
	}
	slices.Sort(offsets)
	offsets = slices.Compact(offsets)
	return &Rules{
		id:              name,
		custom:          custom,
		location:        loc,
		offsets:         offsets,
		minOffset:       offsets[0],
		maxOffset:       offsets[len(offsets)-1],
		safeFastPathEnd: safeEnd,
		digest:          sha256.Sum256(data),
	}, nil
}

// parseTZifMetadata reads offset metadata and the safe ZoneBounds fast-path
// upper bound without reimplementing stdlib's transition evaluator.
func parseTZifMetadata(data []byte) (offsets []int, safeFastPathEnd int64, err error) {
	if len(data) < 44 || string(data[:4]) != "TZif" {
		return nil, 0, errInvalidTZif
	}
	version := data[4]
	if version != 0 && version != '2' && version != '3' {
		return nil, 0, errInvalidTZif
	}
	block, rest, lastTx, hasTx, err := tzifBlock(data, 4)
	if err != nil {
		return nil, 0, err
	}
	if version != 0 {
		// The 64-bit block must repeat the TZif signature and version.
		if !bytes.HasPrefix(rest, data[:5]) {
			return nil, 0, errInvalidTZif
		}
		block, rest, lastTx, hasTx, err = tzifBlock(rest, 8)
		if err != nil {
			return nil, 0, err
		}
	}
	offsets = make([]int, 0, len(block)/6)
	for len(block) >= 6 {
		// TZif stores UTC offsets as signed, two's-complement 32-bit seconds.
		offsets = append(offsets, int(int32(binary.BigEndian.Uint32(block)))) //nolint:gosec // Intentional signed reinterpretation of TZif int32.
		block = block[6:]
	}
	hasFooter := false
	// Match the footer envelope accepted by LoadLocationFromTZData, including
	// v1 files with an extension. Extra inactive offsets are safe: resolution
	// always checks the actual stdlib projection before accepting a candidate.
	if len(rest) > 2 && rest[0] == '\n' && rest[len(rest)-1] == '\n' {
		footer := string(rest[1 : len(rest)-1])
		if footer != "" {
			hasFooter = true
			offsets = append(offsets, footerOffsets(footer)...)
		}
	}
	switch {
	case !hasFooter:
		safeFastPathEnd = math.MaxInt64
	case !hasTx:
		safeFastPathEnd = math.MinInt64
	case lastTx < math.MinInt64+fastPathMarginSec:
		safeFastPathEnd = math.MinInt64
	default:
		safeFastPathEnd = lastTx - fastPathMarginSec
	}
	return offsets, safeFastPathEnd, nil
}

// tzifBlock bounds every count before either reader allocates from input.
// It returns local-time type records, trailing bytes, and the last transition time.
func tzifBlock(data []byte, width uint64) (types, rest []byte, lastTx int64, hasTx bool, err error) {
	if len(data) < 44 {
		return nil, nil, 0, false, errInvalidTZif
	}
	var n [6]uint64
	for i := range n {
		n[i] = uint64(binary.BigEndian.Uint32(data[20+i*4:]))
	}
	txBytes := n[3] * width
	start := 44 + n[3]*(width+1)
	end := start + n[4]*6
	total := end + n[5] + n[2]*(width+4) + n[1] + n[0]
	if n[4] == 0 || total > uint64(len(data)) {
		return nil, nil, 0, false, errInvalidTZif
	}
	if n[3] > 0 {
		hasTx = true
		pos := 44 + txBytes - width
		if width == 4 {
			lastTx = int64(int32(binary.BigEndian.Uint32(data[pos:]))) //nolint:gosec // TZif v1 transition times are signed 32-bit seconds.
		} else {
			lastTx = int64(binary.BigEndian.Uint64(data[pos:])) //nolint:gosec // TZif v2/v3 transition times are signed 64-bit seconds.
		}
	}
	return data[start:end], data[total:], lastTx, hasTx, nil
}

// footerOffsets reads the POSIX std/DST prefix, not the transition rules.
// Its accepted prefix covers time.tzset; invalid trailing rules merely leave
// unused candidate offsets, which the stdlib forward check rejects.
func footerOffsets(s string) []int {
	s, ok := skipTZName(s)
	if !ok {
		return nil
	}
	standard, s, ok := readTZOffset(s)
	if !ok {
		return nil
	}
	// POSIX offsets are added to local time to obtain UTC.
	offsets := []int{-standard}
	if s == "" || s[0] == ',' {
		return offsets
	}
	s, ok = skipTZName(s)
	if !ok {
		return offsets
	}
	if s == "" || s[0] == ',' {
		return append(offsets, -standard+3600)
	}
	daylight, _, ok := readTZOffset(s)
	if ok {
		offsets = append(offsets, -daylight)
	}
	return offsets
}

func skipTZName(s string) (string, bool) {
	if strings.HasPrefix(s, "<") {
		_, after, ok := strings.Cut(s, ">")
		if !ok {
			return "", false
		}
		return after, true
	}
	end := strings.IndexAny(s, "0123456789,-+")
	if end < 0 {
		return "", len(s) >= 3
	}
	return s[end:], end >= 3
}

func readTZOffset(s string) (int, string, bool) {
	sign := 1
	if s != "" && (s[0] == '+' || s[0] == '-') {
		if s[0] == '-' {
			sign = -1
		}
		s = s[1:]
	}
	var offset int
	for i, limit := range []int{168, 59, 59} {
		value, digits := 0, 0
		for digits < len(s) && s[digits] >= '0' && s[digits] <= '9' {
			value = value*10 + int(s[digits]-'0')
			if value > limit {
				return 0, "", false
			}
			digits++
		}
		if digits == 0 {
			return 0, "", false
		}
		s = s[digits:]
		switch i {
		case 0:
			offset += value * 3600
		case 1:
			offset += value * 60
		case 2:
			offset += value
		}
		if i == 2 || s == "" || s[0] != ':' {
			return sign * offset, s, true
		}
		s = s[1:]
	}
	return 0, "", false
}
