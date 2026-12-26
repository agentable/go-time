package gotime

import (
	"strings"
	"time"
)

func isASCIIDigit(b byte) bool {
	return b >= '0' && b <= '9'
}

func allASCIIDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := range len(s) {
		if !isASCIIDigit(s[i]) {
			return false
		}
	}
	return true
}

func parseTwoDigits(a, b byte) (int, bool) {
	if a < '0' || a > '9' || b < '0' || b > '9' {
		return 0, false
	}
	return int(a-'0')*10 + int(b-'0'), true
}

func parseFourDigits(s string) (int, bool) {
	if len(s) < 4 {
		return 0, false
	}
	hi, okHi := parseTwoDigits(s[0], s[1])
	lo, okLo := parseTwoDigits(s[2], s[3])
	if !okHi || !okLo {
		return 0, false
	}
	return hi*100 + lo, true
}

func scan1Or2Digits(s string, i int) (val, next int, ok bool) {
	if i >= len(s) || !isASCIIDigit(s[i]) {
		return 0, i, false
	}
	val = int(s[i] - '0')
	i++
	if i < len(s) && isASCIIDigit(s[i]) {
		val = val*10 + int(s[i]-'0')
		i++
	}
	return val, i, true
}

func scanFraction(s string, i int, allowComma bool) (frac string, next int, ok bool) {
	if i >= len(s) || (s[i] != '.' && (!allowComma || s[i] != ',')) {
		return "", i, true
	}
	start := i + 1
	end := start
	for end < len(s) && isASCIIDigit(s[end]) {
		end++
	}
	if end == start {
		return "", i, false
	}
	return s[start:end], end, true
}

// scanOffsetSeconds parses a UTC offset suffix without allocating.
// When strictWire is true, only "Z" and "[+-]HH:MM" are accepted.
// When strictWire is false, "Z", "z", "[+-]HHMM", and "[+-]HH:MM" are valid;
// hour-only "[+-]HH" returns shapeOK=true, rangeOK=false so formal parsers
// reject reduced-precision offsets with ErrInvalidZone.
// shapeOK reports whether s has the syntax of an offset; rangeOK reports whether
// its hours (00..23) and minutes (00..59) are valid.
func scanOffsetSeconds(s string, strictWire bool) (offsetSec int, rangeOK, shapeOK bool) {
	if s == "" {
		return 0, false, false
	}
	if s == "Z" || (!strictWire && s == "z") {
		return 0, true, true
	}
	sign := 1
	switch s[0] {
	case '+':
	case '-':
		sign = -1
	default:
		return 0, false, false
	}

	var h, m int
	var okH, okM bool
	switch len(s) {
	case 6:
		if s[3] != ':' {
			return 0, false, false
		}
		h, okH = parseTwoDigits(s[1], s[2])
		m, okM = parseTwoDigits(s[4], s[5])
	case 5:
		if strictWire {
			return 0, false, false
		}
		h, okH = parseTwoDigits(s[1], s[2])
		m, okM = parseTwoDigits(s[3], s[4])
	case 3:
		if strictWire {
			return 0, false, false
		}
		if _, okH = parseTwoDigits(s[1], s[2]); okH {
			return 0, false, true
		}
		return 0, false, false
	default:
		return 0, false, false
	}
	if !okH || !okM {
		return 0, false, false
	}
	if h > 23 || m > 59 {
		return 0, false, true
	}
	return sign * (h*3600 + m*60), true, true
}

// scanISODate parses an exact 10-byte YYYY-MM-DD ASCII date without calendar validation.
func scanISODate(s string) (year, month, day int, ok bool) {
	if len(s) != 10 || s[4] != '-' || s[7] != '-' {
		return 0, 0, 0, false
	}
	year, okY := parseFourDigits(s[0:4])
	month, okM := parseTwoDigits(s[5], s[6])
	day, okD := parseTwoDigits(s[8], s[9])
	if !okY || !okM || !okD {
		return 0, 0, 0, false
	}
	return year, month, day, true
}

// scanWireClock parses HH:MM:SS[.<digits>] using '.' only, without range validation.
func scanWireClock(s string) (hour, min, sec, nsec int, precisionExceeded, shapeOK bool) {
	if len(s) < 8 || s[2] != ':' || s[5] != ':' {
		return 0, 0, 0, 0, false, false
	}
	var okH, okM, okS bool
	hour, okH = parseTwoDigits(s[0], s[1])
	min, okM = parseTwoDigits(s[3], s[4])
	sec, okS = parseTwoDigits(s[6], s[7])
	if !okH || !okM || !okS {
		return 0, 0, 0, 0, false, false
	}
	if len(s) == 8 {
		return hour, min, sec, 0, false, true
	}
	frac, next, okF := scanFraction(s, 8, false)
	if !okF || next != len(s) {
		return 0, 0, 0, 0, false, false
	}
	if len(frac) > 9 {
		return hour, min, sec, 0, true, true
	}
	nsec, _ = parseSecondFraction(frac)
	return hour, min, sec, nsec, false, true
}

// buildOffsetInstant converts a validated Gregorian civil datetime and UTC
// offset in seconds into an Instant in O(1) integer arithmetic.
func buildOffsetInstant(year, month, day, hour, min, sec, nsec, offsetSec int) Instant {
	days := daysFromCivil(int64(year), time.Month(month), day) - civilEpoch01
	totalSec := days*86400 + int64(hour*3600+min*60+sec-offsetSec)
	return Instant{sec: totalSec, nsec: int32(nsec)} //nolint:gosec // Callers validate nsec in 0..999_999_999.
}

type isoSpanMode uint8

const (
	isoSpanAny          isoSpanMode = iota // Human ParseDuration / ParsePeriod
	isoSpanWireDuration                    // Wire Duration (-?PT...)
	isoSpanWirePeriod                      // Wire Period (-?P...)
)

type isoSpan struct {
	neg       bool
	hasT      bool
	y, mo     string
	w, d      string
	h, min, s string
}

// scanISO8601Span scans ISO 8601 duration and period strings in one zero-alloc pass.
func scanISO8601Span(input string, mode isoSpanMode) (isoSpan, bool) {
	var p isoSpan
	s := input
	if rest, cut := strings.CutPrefix(s, "-"); cut {
		p.neg = true
		s = rest
	}
	s, ok := strings.CutPrefix(s, "P")
	if !ok {
		return isoSpan{}, false
	}
	if mode == isoSpanWireDuration {
		if len(s) < 2 || s[0] != 'T' {
			return isoSpan{}, false
		}
	}

	i := 0
	if mode != isoSpanWireDuration {
		stage := 0
		for i < len(s) && s[i] != 'T' {
			start := i
			if s[i] == '+' || s[i] == '-' {
				i++
			}
			digStart := i
			for i < len(s) && isASCIIDigit(s[i]) {
				i++
			}
			if i == digStart {
				return isoSpan{}, false
			}
			if mode == isoSpanAny && i < len(s) && (s[i] == '.' || s[i] == ',') {
				i++
				fracStart := i
				for i < len(s) && isASCIIDigit(s[i]) {
					i++
				}
				if i == fracStart {
					return isoSpan{}, false
				}
			}
			if i >= len(s) {
				return isoSpan{}, false
			}
			raw := s[start:i]
			switch s[i] {
			case 'Y':
				if stage > 0 {
					return isoSpan{}, false
				}
				p.y = raw
				stage = 1
			case 'M':
				if stage > 1 {
					return isoSpan{}, false
				}
				p.mo = raw
				stage = 2
			case 'W':
				if stage > 2 {
					return isoSpan{}, false
				}
				p.w = raw
				stage = 3
			case 'D':
				if stage > 3 {
					return isoSpan{}, false
				}
				p.d = raw
				stage = 4
			default:
				return isoSpan{}, false
			}
			i++
		}
	}

	if i < len(s) && s[i] == 'T' {
		if mode == isoSpanWirePeriod {
			return isoSpan{}, false
		}
		p.hasT = true
		i++
		stage := 0
		for i < len(s) {
			start := i
			for i < len(s) && isASCIIDigit(s[i]) {
				i++
			}
			if i == start {
				return isoSpan{}, false
			}
			hasFrac := false
			if i < len(s) && (s[i] == '.' || (mode == isoSpanAny && s[i] == ',')) {
				hasFrac = true
				i++
				fracStart := i
				for i < len(s) && isASCIIDigit(s[i]) {
					i++
				}
				if i == fracStart {
					return isoSpan{}, false
				}
			}
			if i >= len(s) {
				return isoSpan{}, false
			}
			raw := s[start:i]
			switch s[i] {
			case 'H':
				if stage > 0 || (mode == isoSpanWireDuration && hasFrac) {
					return isoSpan{}, false
				}
				p.h = raw
				stage = 1
			case 'M':
				if stage > 1 || (mode == isoSpanWireDuration && hasFrac) {
					return isoSpan{}, false
				}
				p.min = raw
				stage = 2
			case 'S':
				if stage > 2 {
					return isoSpan{}, false
				}
				p.s = raw
				stage = 3
			default:
				return isoSpan{}, false
			}
			i++
		}
	}

	if i != len(s) {
		return isoSpan{}, false
	}
	if mode == isoSpanWireDuration && p.h == "" && p.min == "" && p.s == "" {
		return isoSpan{}, false
	}
	if mode == isoSpanWirePeriod && p.y == "" && p.mo == "" && p.w == "" && p.d == "" {
		return isoSpan{}, false
	}
	return p, true
}
