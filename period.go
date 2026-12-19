package gotime

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"encoding/json/v2"
)

// errInvalidPeriodText is returned when period text cannot be parsed.
var errInvalidPeriodText = errors.New("invalid period text")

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

// NewPeriod creates a Period from calendar year, month, and day components.
func NewPeriod(years, months, days int32) Period {
	return Period{Years: years, Months: months, Days: days}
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
	neg := p.Years < 0 || p.Months < 0 || p.Days < 0
	mixed := neg && (p.Years > 0 || p.Months > 0 || p.Days > 0)

	var b strings.Builder
	if neg && !mixed {
		b.WriteByte('-')
	}
	b.WriteByte('P')
	if mixed {
		// Mixed signs: render each component with its own sign.
		writeSigned(&b, p.Years, 'Y')
		writeSigned(&b, p.Months, 'M')
		writeSigned(&b, p.Days, 'D')
		return b.String()
	}
	if p.Years != 0 {
		fmt.Fprintf(&b, "%dY", int64Magnitude(p.Years))
	}
	if p.Months != 0 {
		fmt.Fprintf(&b, "%dM", int64Magnitude(p.Months))
	}
	if p.Days != 0 {
		fmt.Fprintf(&b, "%dD", int64Magnitude(p.Days))
	}
	return b.String()
}

// MarshalJSON encodes the period as a JSON string.
// The period text is the single source of truth; callers that need
// structured slots can read p.Years / p.Months / p.Days directly.
func (p Period) MarshalJSON() ([]byte, error) {
	return json.Marshal(p.String())
}

// UnmarshalJSON decodes the period from a JSON string
// and replaces p. Callers must not read or write the same receiver concurrently.
func (p *Period) UnmarshalJSON(b []byte) error {
	value, err := unmarshalJSONString(b, "period")
	if err != nil {
		return err
	}
	parsed, err := parsePeriodText(value)
	if err != nil {
		return newTimeErrorWithCause(
			ErrInvalidPeriod,
			err,
			"period value is not valid period text",
			value,
			"use period text such as P1Y2M3D or P+1Y-2M+3D",
		)
	}
	*p = parsed
	return nil
}

// scanWirePeriod scans (-?)P([+-]?\d+Y)?([+-]?\d+M)?([+-]?\d+W)?([+-]?\d+D)? without regexes.
func scanWirePeriod(s string) (neg bool, y, mo, w, d string, ok bool) {
	if rest, cut := strings.CutPrefix(s, "-"); cut {
		neg = true
		s = rest
	}
	s, ok = strings.CutPrefix(s, "P")
	if !ok || s == "" {
		return false, "", "", "", "", false
	}
	units := [4]byte{'Y', 'M', 'W', 'D'}
	dests := [4]*string{&y, &mo, &w, &d}
	unitIdx := 0
	i := 0
	for i < len(s) {
		start := i
		if s[i] == '+' || s[i] == '-' {
			i++
		}
		digStart := i
		for i < len(s) && isASCIIDigit(s[i]) {
			i++
		}
		if i == digStart || i >= len(s) {
			return false, "", "", "", "", false
		}
		tag := s[i]
		matched := false
		for unitIdx < len(units) {
			if units[unitIdx] == tag {
				*dests[unitIdx] = s[start:i]
				unitIdx++
				matched = true
				break
			}
			unitIdx++
		}
		if !matched {
			return false, "", "", "", "", false
		}
		i++
	}
	if y == "" && mo == "" && w == "" && d == "" {
		return false, "", "", "", "", false
	}
	return neg, y, mo, w, d, true
}

// parsePeriodText parses wire period text with integer calendar components.
func parsePeriodText(s string) (Period, error) {
	neg, y, mo, w, d, ok := scanWirePeriod(s)
	if !ok {
		return Period{}, fmt.Errorf("period %q: %w", s, errInvalidPeriodText)
	}
	p, _, err := accumulatePeriodComponents(neg, y, mo, w, d)
	if err != nil {
		if errors.Is(err, ErrOverflow) {
			return Period{}, fmt.Errorf("period %q: %w: %w", s, errInvalidPeriodText, ErrOverflow)
		}
		return Period{}, fmt.Errorf("period %q: %w", s, errInvalidPeriodText)
	}
	return p, nil
}

// accumulatePeriodComponents is the single owner for Period component sign,
// integer, and int32-range validation across ParsePeriod and Period.UnmarshalJSON.
func accumulatePeriodComponents(neg bool, yRaw, mRaw, wRaw, dRaw string) (Period, string, error) {
	raws := [4]string{yRaw, mRaw, wRaw, dRaw}
	if neg && hasSignedPeriodComponent(raws[:]) {
		return Period{}, "", fmt.Errorf("period combines a leading sign with component signs: %w", ErrInvalidPeriod)
	}
	var years, months, weeks, days int64
	for _, component := range [...]struct {
		raw    string
		name   string
		target *int64
	}{
		{yRaw, "year", &years},
		{mRaw, "month", &months},
		{wRaw, "week", &weeks},
		{dRaw, "day", &days},
	} {
		if component.raw == "" {
			continue
		}
		n, ok := parsePeriodWireMagnitude(component.raw)
		if !ok {
			if strings.ContainsAny(component.raw, ".,") {
				return Period{}, component.name, ErrInvalidPeriod
			}
			return Period{}, component.name, ErrOverflow
		}
		*component.target = n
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

func hasSignedPeriodComponent(components []string) bool {
	for _, component := range components {
		if strings.HasPrefix(component, "+") || strings.HasPrefix(component, "-") {
			return true
		}
	}
	return false
}

func parsePeriodWireMagnitude(s string) (int64, bool) {
	if s == "" {
		return 0, true
	}
	if strings.ContainsAny(s, ".,") {
		return 0, false
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil || n < math.MinInt32 || n > int64(math.MaxInt32)+1 {
		return 0, false
	}
	return n, true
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

func writeSigned(b *strings.Builder, n int32, suffix byte) {
	if n == 0 {
		return
	}
	fmt.Fprintf(b, "%+d%c", n, suffix)
}

func periodFromInt64(years, months, days int64) (Period, bool) {
	if years < math.MinInt32 || years > math.MaxInt32 ||
		months < math.MinInt32 || months > math.MaxInt32 ||
		days < math.MinInt32 || days > math.MaxInt32 {
		return Period{}, false
	}
	return Period{Years: int32(years), Months: int32(months), Days: int32(days)}, true
}
