package gotime

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Period represents a calendar offset in years, months, and days.
// It is the calendar-aware counterpart to Duration: Period operations
// preserve wall-clock time across DST transitions and apply
// end-of-month clamping for month/year arithmetic.
//
// Use Period for "next month", "in 7 days", recurring schedules.
// Use Duration for exact-time math.
//
// Fields are exported so callers can construct via struct literal:
//
//	p := gotime.Period{Years: 1, Months: 3, Days: 7}
type Period struct {
	// Years is the calendar-year offset.
	Years int32
	// Months is the calendar-month offset.
	Months int32
	// Days is the calendar-day offset.
	Days int32
}

// Years returns Period{Years: n}. Sugar for the struct literal.
func Years(n int32) Period { return Period{Years: n} }

// Months returns Period{Months: n}. Sugar for the struct literal.
func Months(n int32) Period { return Period{Months: n} }

// Days returns Period{Days: n}. These are calendar days (not 24-hour spans);
// they preserve wall-clock time across DST boundaries. For exact 24-hour math
// write 24 * gotime.Hour.
func Days(n int32) Period { return Period{Days: n} }

// IsZero reports whether p has no calendar offset.
func (p Period) IsZero() bool { return p.Years == 0 && p.Months == 0 && p.Days == 0 }

// Negate returns -p (all fields flipped), or ErrOverflow when a component is math.MinInt32.
func (p Period) Negate() (Period, error) {
	if p.Years == math.MinInt32 || p.Months == math.MinInt32 || p.Days == math.MinInt32 {
		return Period{}, newTimeError(
			ErrOverflow,
			"period negation overflows int32",
			fmt.Sprintf("years=%d months=%d days=%d", p.Years, p.Months, p.Days),
			"use smaller period components before negating",
		)
	}
	return Period{Years: -p.Years, Months: -p.Months, Days: -p.Days}, nil
}

// Abs returns p with all fields made non-negative, or ErrOverflow when a component is math.MinInt32.
func (p Period) Abs() (Period, error) {
	if p.Years == math.MinInt32 || p.Months == math.MinInt32 || p.Days == math.MinInt32 {
		return Period{}, newTimeError(
			ErrOverflow,
			"period absolute value overflows int32",
			fmt.Sprintf("years=%d months=%d days=%d", p.Years, p.Months, p.Days),
			"use smaller period components before taking the absolute value",
		)
	}
	return Period{Years: int32Magnitude(p.Years), Months: int32Magnitude(p.Months), Days: int32Magnitude(p.Days)}, nil
}

// Add returns p + other componentwise, or ErrOverflow when a component exceeds int32.
func (p Period) Add(other Period) (Period, error) {
	result, ok := periodFromInt64(
		int64(p.Years)+int64(other.Years),
		int64(p.Months)+int64(other.Months),
		int64(p.Days)+int64(other.Days),
	)
	if !ok {
		return Period{}, newTimeError(
			ErrOverflow,
			"period addition overflows int32",
			fmt.Sprintf("left=%s right=%s", p.String(), other.String()),
			"use smaller period components before adding",
		)
	}
	return result, nil
}

// Sub returns p - other componentwise, or ErrOverflow when a component exceeds int32.
func (p Period) Sub(other Period) (Period, error) {
	result, ok := periodFromInt64(
		int64(p.Years)-int64(other.Years),
		int64(p.Months)-int64(other.Months),
		int64(p.Days)-int64(other.Days),
	)
	if !ok {
		return Period{}, newTimeError(
			ErrOverflow,
			"period subtraction overflows int32",
			fmt.Sprintf("left=%s right=%s", p.String(), other.String()),
			"use smaller period components before subtracting",
		)
	}
	return result, nil
}

// String returns the canonical period text, e.g. "P1Y3M7D".
// Zero is "P0D"; all-negative components use a leading "-".
// Mixed signs are retained per component, e.g. "P+1Y-2M+3D".
// This package-defined extension round-trips through ParsePeriod.
func (p Period) String() string {
	if p.IsZero() {
		return "P0D"
	}
	var buf [40]byte
	return string(appendPeriod(buf[:0], p))
}

func appendPeriod(dst []byte, p Period) []byte {
	if p.IsZero() {
		return append(dst, "P0D"...)
	}
	neg := p.Years < 0 || p.Months < 0 || p.Days < 0
	mixed := neg && (p.Years > 0 || p.Months > 0 || p.Days > 0)
	if neg && !mixed {
		dst = append(dst, '-')
	}
	dst = append(dst, 'P')
	if mixed {
		dst = appendSignedPeriodComponent(dst, p.Years, 'Y')
		dst = appendSignedPeriodComponent(dst, p.Months, 'M')
		return appendSignedPeriodComponent(dst, p.Days, 'D')
	}
	if p.Years != 0 {
		dst = strconv.AppendInt(dst, int64Magnitude(p.Years), 10)
		dst = append(dst, 'Y')
	}
	if p.Months != 0 {
		dst = strconv.AppendInt(dst, int64Magnitude(p.Months), 10)
		dst = append(dst, 'M')
	}
	if p.Days != 0 {
		dst = strconv.AppendInt(dst, int64Magnitude(p.Days), 10)
		dst = append(dst, 'D')
	}
	return dst
}

func appendSignedPeriodComponent(dst []byte, n int32, suffix byte) []byte {
	if n == 0 {
		return dst
	}
	if n > 0 {
		dst = append(dst, '+')
	}
	dst = strconv.AppendInt(dst, int64(n), 10)
	return append(dst, suffix)
}

// AppendText appends the canonical period text to b.
func (p Period) AppendText(b []byte) ([]byte, error) {
	return appendPeriod(b, p), nil
}

// MarshalText encodes p as canonical period text.
func (p Period) MarshalText() ([]byte, error) {
	return p.AppendText(make([]byte, 0, 40))
}

// UnmarshalText decodes p from wire period text and replaces p only after
// validation succeeds. Callers must not read or write the same receiver concurrently.
func (p *Period) UnmarshalText(text []byte) error {
	if len(text) == 0 {
		return emptyTextError("period")
	}
	s := string(text)
	span, ok := scanISO8601Span(s, isoSpanWirePeriod)
	if !ok {
		return newTimeError(
			ErrInvalidPeriod,
			"period value is not valid period text",
			s,
			"use period text such as P1Y2M3D or P+1Y-2M+3D",
		)
	}
	parsed, _, err := accumulatePeriodComponents(span.neg, span.y, span.mo, span.w, span.d)
	if err != nil {
		return newTimeErrorWithCause(
			ErrInvalidPeriod,
			err,
			"period value is not valid period text",
			s,
			"use period text such as P1Y2M3D or P+1Y-2M+3D",
		)
	}
	*p = parsed
	return nil
}

// accumulatePeriodComponents is the single owner for Period component sign,
// integer, and int32-range validation across ParsePeriod and Period.UnmarshalText.
func accumulatePeriodComponents(neg bool, yRaw, mRaw, wRaw, dRaw string) (Period, string, error) {
	if neg && (hasLeadingSign(yRaw) || hasLeadingSign(mRaw) || hasLeadingSign(wRaw) || hasLeadingSign(dRaw)) {
		return Period{}, "", ErrInvalidPeriod
	}
	years, err := parsePeriodComponent(yRaw)
	if err != nil {
		return Period{}, "year", err
	}
	months, err := parsePeriodComponent(mRaw)
	if err != nil {
		return Period{}, "month", err
	}
	weeks, err := parsePeriodComponent(wRaw)
	if err != nil {
		return Period{}, "week", err
	}
	days, err := parsePeriodComponent(dRaw)
	if err != nil {
		return Period{}, "day", err
	}

	totalDays := weeks*7 + days
	if neg {
		years, months, totalDays = -years, -months, -totalDays
	}
	p, ok := periodFromInt64(years, months, totalDays)
	if !ok {
		switch {
		case years < math.MinInt32 || years > math.MaxInt32:
			return Period{}, "year", ErrOverflow
		case months < math.MinInt32 || months > math.MaxInt32:
			return Period{}, "month", ErrOverflow
		default:
			return Period{}, "day", ErrOverflow
		}
	}
	return p, "", nil
}

func hasLeadingSign(s string) bool {
	return s != "" && (s[0] == '+' || s[0] == '-')
}

func parsePeriodComponent(raw string) (int64, error) {
	if raw == "" {
		return 0, nil
	}
	if strings.ContainsAny(raw, ".,") {
		return 0, ErrInvalidPeriod
	}
	n, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || n < math.MinInt32 || n > int64(math.MaxInt32)+1 {
		return 0, ErrOverflow
	}
	return n, nil
}

func int32Magnitude(n int32) int32 {
	if n < 0 {
		return -n
	}
	return n
}

func int64Magnitude(n int32) int64 {
	v := int64(n)
	if v < 0 {
		return -v
	}
	return v
}

func periodFromInt64(years, months, days int64) (Period, bool) {
	if years < math.MinInt32 || years > math.MaxInt32 ||
		months < math.MinInt32 || months > math.MaxInt32 ||
		days < math.MinInt32 || days > math.MaxInt32 {
		return Period{}, false
	}
	return Period{Years: int32(years), Months: int32(months), Days: int32(days)}, true
}
